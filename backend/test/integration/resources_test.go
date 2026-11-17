//go:build integration

package integration

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// regexpInstance strips the per-request instance URN when comparing bodies.
var regexpInstance = regexp.MustCompile(`"instance":"[^"]*",?`)

func report(score int, extra func(map[string]any)) map[string]any {
	r := map[string]any{
		"schemaVersion": 1, "toolVersion": "v0.1.0", "generatedAt": "2026-10-30T12:00:00Z",
		"packs": []any{map[string]any{"id": "go", "version": "0.1.0"}}, "facets": map[string]any{"language": []any{"go"}},
		"score":   map[string]any{"overall": score, "categories": map[string]any{"security": score, "ai_setup": 100, "quality": 100}},
		"summary": map[string]any{"critical": 0, "high": 1, "medium": 0, "low": 0},
		"findings": []any{map[string]any{"checkId": "go.shell-exec", "category": "security", "severity": "high", "confidence": 0.9,
			"file": "internal/admin/admin.go", "line": 12, "message": "Shell command built from a variable", "fix": "Call it directly."}},
		"suppressed": []any{}, "checks": []any{map[string]any{"id": "go.shell-exec", "category": "security", "severity": "high", "title": "Shell"}},
		"errors": []any{},
	}
	if extra != nil {
		extra(r)
	}
	return r
}

func upload(project uuid.UUID, rep map[string]any) map[string]any {
	return map[string]any{"projectId": project.String(), "projectName": "my-api", "report": rep}
}

func TestAPIKeysAndUpload(t *testing.T) {
	c, _ := signUp(t)
	cli, key, keyID := apiKey(t, c)
	if !strings.HasPrefix(key, "sk_live_") || len(key) != len("sk_live_")+43 {
		t.Fatalf("key format %q", key)
	}

	var list struct {
		Items []map[string]any `json:"items"`
	}
	r := c.expect(http.StatusOK, "GET", "/v1/api-keys", nil)
	r.json(t, &list)
	if len(list.Items) != 1 || strings.Contains(string(r.body), key) || list.Items[0]["prefix"] != key[:12] {
		t.Fatalf("list %s", r.body)
	}

	project := uuid.New()
	var sum struct {
		ID    string `json:"id"`
		Score int    `json:"score"`
	}
	cli.expect(http.StatusCreated, "POST", "/v1/reports", upload(project, report(72, nil))).json(t, &sum)
	if sum.Score != 72 {
		t.Fatalf("summary %+v", sum)
	}

	// The key works for uploads only, never for dashboard routes.
	cli.expect(http.StatusUnauthorized, "GET", "/v1/projects", nil)
	// A dashboard token cannot upload.
	c.expect(http.StatusUnauthorized, "POST", "/v1/reports", upload(project, report(72, nil)))

	var used struct {
		Items []struct {
			LastUsedAt *string `json:"lastUsedAt"`
		} `json:"items"`
	}
	c.expect(http.StatusOK, "GET", "/v1/api-keys", nil).json(t, &used)
	if used.Items[0].LastUsedAt == nil {
		t.Fatal("last use not recorded")
	}

	c.expect(http.StatusNoContent, "DELETE", "/v1/api-keys/"+keyID, nil)
	cli.expect(http.StatusUnauthorized, "POST", "/v1/reports", upload(project, report(72, nil)))
	c.expect(http.StatusNotFound, "DELETE", "/v1/api-keys/"+keyID, nil)

	// SC10/S4-T6: the plaintext key is never stored or logged.
	var stored int
	if err := newPool(t).QueryRow(t.Context(), "SELECT count(*) FROM api_keys WHERE key_hash::text LIKE $1 OR prefix = $2", "%"+key+"%", key).Scan(&stored); err != nil || stored != 0 {
		t.Fatalf("plaintext key stored (%d, %v)", stored, err)
	}
	if strings.Contains(logs.String(), key) {
		t.Fatal("API key in logs")
	}
}

func TestUploadRejectsNonAllowlistedContent(t *testing.T) {
	c, _ := signUp(t)
	cli, _, _ := apiKey(t, c)
	project := uuid.New()
	for name, tc := range map[string]struct {
		body any
		want int
	}{
		"snippet field": {upload(project, report(50, func(r map[string]any) {
			r["findings"].([]any)[0].(map[string]any)["snippet"] = `exec.Command("sh", "-c", cmd)`
		})), http.StatusUnprocessableEntity},
		"source field":         {upload(project, report(50, func(r map[string]any) { r["source"] = "package main" })), http.StatusUnprocessableEntity},
		"absolute path":        {upload(project, report(50, func(r map[string]any) { r["findings"].([]any)[0].(map[string]any)["file"] = "/Users/me/app/main.go" })), http.StatusUnprocessableEntity},
		"bad score":            {upload(project, report(140, nil)), http.StatusUnprocessableEntity},
		"extra envelope field": {map[string]any{"projectId": project.String(), "projectName": "x", "report": report(50, nil), "code": "..."}, http.StatusBadRequest},
		"bad project id":       {map[string]any{"projectId": "nope", "projectName": "x", "report": report(50, nil)}, http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			r := cli.expect(tc.want, "POST", "/v1/reports", tc.body)
			if r.Header.Get("Content-Type") != "application/problem+json" {
				t.Fatalf("content type %s", r.Header.Get("Content-Type"))
			}
		})
	}
	var projects struct{ Items []any }
	c.expect(http.StatusOK, "GET", "/v1/projects", nil).json(t, &projects)
	if len(projects.Items) != 0 {
		t.Fatal("a rejected upload created a project")
	}

	// 2000 findings is the cap; a body over 1 MiB is refused before parsing.
	huge := strings.Repeat("x", 1<<20)
	cli.expect(http.StatusRequestEntityTooLarge, "POST", "/v1/reports", fmt.Sprintf(`{"projectId":%q,"projectName":"x","report":{"pad":%q}}`, project, huge))
}

func TestHistoryAndPagination(t *testing.T) {
	c, _ := signUp(t)
	cli, _, _ := apiKey(t, c)
	project := uuid.New()
	for _, score := range []int{40, 55, 70} {
		cli.expect(http.StatusCreated, "POST", "/v1/reports", upload(project, report(score, nil)))
	}

	var projects struct {
		Items []struct {
			ID             string `json:"id"`
			LatestScore    int    `json:"latestScore"`
			LatestReportID string `json:"latestReportId"`
			RecentScores   []int  `json:"recentScores"`
			ReportCount    int    `json:"reportCount"`
		} `json:"items"`
	}
	c.expect(http.StatusOK, "GET", "/v1/projects", nil).json(t, &projects)
	if len(projects.Items) != 1 || projects.Items[0].LatestScore != 70 || projects.Items[0].ReportCount != 3 ||
		!slices.Equal(projects.Items[0].RecentScores, []int{40, 55, 70}) {
		t.Fatalf("projects %+v", projects)
	}
	var latest struct{ Score int }
	c.expect(http.StatusOK, "GET", "/v1/reports/"+projects.Items[0].LatestReportID, nil).json(t, &latest)
	if latest.Score != 70 {
		t.Fatalf("latest report score %d", latest.Score)
	}

	type page struct {
		Items []struct {
			ID    string `json:"id"`
			Score int    `json:"score"`
		} `json:"items"`
		NextCursor *string `json:"nextCursor"`
	}
	var p1, p2 page
	c.expect(http.StatusOK, "GET", "/v1/projects/"+project.String()+"/reports?limit=2", nil).json(t, &p1)
	if len(p1.Items) != 2 || p1.Items[0].Score != 70 || p1.NextCursor == nil {
		t.Fatalf("page 1 %+v", p1)
	}
	c.expect(http.StatusOK, "GET", "/v1/projects/"+project.String()+"/reports?limit=2&cursor="+*p1.NextCursor, nil).json(t, &p2)
	if len(p2.Items) != 1 || p2.Items[0].Score != 40 || p2.NextCursor != nil {
		t.Fatalf("page 2 %+v", p2)
	}
	c.expect(http.StatusUnprocessableEntity, "GET", "/v1/projects/"+project.String()+"/reports?cursor=garbage", nil)
	c.expect(http.StatusBadRequest, "GET", "/v1/projects/"+project.String()+"/reports?limit=500", nil)

	var full struct {
		Report map[string]any `json:"report"`
	}
	c.expect(http.StatusOK, "GET", "/v1/reports/"+p2.Items[0].ID, nil).json(t, &full)
	if full.Report["toolVersion"] != "v0.1.0" {
		t.Fatalf("report body %+v", full)
	}
}

// IDOR: user B never sees or touches user A's resources, and gets 404 (not
// 403) so ids do not leak.
func TestCrossUserAccessIsNotFound(t *testing.T) {
	a, _ := signUp(t)
	aCLI, _, aKeyID := apiKey(t, a)
	project := uuid.New()
	var rep struct{ ID string }
	aCLI.expect(http.StatusCreated, "POST", "/v1/reports", upload(project, report(60, nil))).json(t, &rep)

	b, _ := signUp(t)
	b.expect(http.StatusNotFound, "GET", "/v1/projects/"+project.String()+"/reports", nil)
	b.expect(http.StatusNotFound, "GET", "/v1/reports/"+rep.ID, nil)
	b.expect(http.StatusNotFound, "DELETE", "/v1/api-keys/"+aKeyID, nil)
	var bp struct{ Items []any }
	b.expect(http.StatusOK, "GET", "/v1/projects", nil).json(t, &bp)
	if len(bp.Items) != 0 {
		t.Fatal("B lists A's project")
	}
	var bk struct{ Items []any }
	b.expect(http.StatusOK, "GET", "/v1/api-keys", nil).json(t, &bk)
	if len(bk.Items) != 0 {
		t.Fatal("B lists A's keys")
	}

	// B cannot hijack A's project id with an upload either.
	bCLI, _, _ := apiKey(t, b)
	bCLI.expect(http.StatusConflict, "POST", "/v1/reports", upload(project, report(99, nil)))
	var still struct {
		Items []struct{ Score int } `json:"items"`
	}
	a.expect(http.StatusOK, "GET", "/v1/projects/"+project.String()+"/reports", nil).json(t, &still)
	if len(still.Items) != 1 {
		t.Fatalf("A's history changed: %+v", still)
	}
}

func TestPackRegistry(t *testing.T) {
	c := newClient(t)
	var packs struct {
		Items []struct {
			ID, Version, Sha256 string
		} `json:"items"`
	}
	c.expect(http.StatusOK, "GET", "/v1/packs", nil).json(t, &packs)
	if len(packs.Items) < 2 {
		t.Fatalf("packs %+v", packs)
	}
	p := packs.Items[0]
	c.expect(http.StatusOK, "GET", "/v1/packs/"+p.ID+"/versions", nil)
	r := c.expect(http.StatusOK, "GET", "/v1/packs/"+p.ID+"/versions/"+p.Version+"/download", nil)
	sum := sha256.Sum256(r.body)
	if r.Header.Get("Digest") != "sha-256="+base64.StdEncoding.EncodeToString(sum[:]) || r.Header.Get("Content-Type") != "application/gzip" {
		t.Fatalf("digest %q, content type %q", r.Header.Get("Digest"), r.Header.Get("Content-Type"))
	}
	if fmt.Sprintf("%x", sum) != p.Sha256 {
		t.Fatal("listed checksum does not match the archive")
	}
	// A valid id that no pack uses (a real stack name breaks once its pack ships, as rust did).
	c.expect(http.StatusNotFound, "GET", "/v1/packs/nosuchpack/versions", nil)
	c.expect(http.StatusNotFound, "GET", "/v1/packs/"+p.ID+"/versions/9.9.9/download", nil)
	for _, bad := range []string{"/v1/packs/..%2F..%2Fetc/versions", "/v1/packs/Go/versions", "/v1/packs/go/versions/1.0/download", "/v1/packs/go/versions/..%2F1.0.0/download"} {
		if r := c.do("GET", bad, nil); r.StatusCode != http.StatusBadRequest && r.StatusCode != http.StatusNotFound {
			t.Errorf("%s: status %d", bad, r.StatusCode)
		}
	}
}

func TestCrossCutting(t *testing.T) {
	c := newClient(t)
	r := c.expect(http.StatusOK, "GET", "/readyz", nil)
	for h, want := range map[string]string{"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY"} {
		if r.Header.Get(h) != want {
			t.Errorf("%s = %q", h, r.Header.Get(h))
		}
	}
	if r.Header.Get("X-Request-ID") == "" {
		t.Error("no request id")
	}
	p := c.expect(http.StatusNotFound, "GET", "/v1/nope", nil)
	var prob map[string]any
	_ = json.Unmarshal(p.body, &prob)
	if prob["status"] != float64(404) || !strings.HasPrefix(fmt.Sprint(prob["instance"]), "urn:request:") {
		t.Fatalf("problem %s", p.body)
	}

	pre := c.do("OPTIONS", "/v1/me", nil, "Origin", "https://app.example.test", "Access-Control-Request-Method", "GET")
	if pre.StatusCode != http.StatusNoContent || pre.Header.Get("Access-Control-Allow-Origin") != "https://app.example.test" || pre.Header.Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("preflight %d %v", pre.StatusCode, pre.Header)
	}
	if evil := c.do("OPTIONS", "/v1/me", nil, "Origin", "https://evil.test", "Access-Control-Request-Method", "GET"); evil.StatusCode != http.StatusForbidden || evil.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("evil preflight %d %v", evil.StatusCode, evil.Header)
	}
}

// Runs last by name order within the package is not guaranteed, so this
// re-checks the captured logs at the end of its own flow.
func TestSecretsNeverLogged(t *testing.T) {
	c, s := signUp(t)
	r := c.expect(http.StatusOK, "POST", "/v1/auth/refresh", nil)
	refresh := cookie(t, r, "seniorkit_refresh").Value
	_, key, _ := apiKey(t, c)
	c.expect(http.StatusOK, "POST", "/v1/auth/login", map[string]string{"email": s.User.Email, "password": password})
	out := logs.String()
	for name, secret := range map[string]string{"access token": s.AccessToken, "refresh token": refresh, "api key": key, "password": password} {
		if strings.Contains(out, secret) {
			t.Errorf("%s found in logs", name)
		}
	}
	if !strings.Contains(out, `"path":"/v1/auth/login"`) {
		t.Fatal("access log not captured")
	}
}
