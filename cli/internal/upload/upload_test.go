package upload

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/audit"
	"github.com/burhon97/senior-kit/cli/internal/detect"
)

func TestSchemaCopyMatchesRepository(t *testing.T) {
	want, err := os.ReadFile("../../../schemas/audit-report.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(want, schemaJSON) {
		t.Fatal("internal/upload/audit-report.v1.json differs from /schemas; copy it again")
	}
}

func sample() *audit.Report {
	res := &audit.Result{Ran: []audit.Meta{{ID: "go.shell-exec", Category: audit.Security, Severity: audit.High, Title: "Shell"}}}
	fs := []audit.Finding{{CheckID: "go.shell-exec", Category: audit.Security, Severity: audit.High, Confidence: 0.9,
		File: "internal/admin/admin.go", Line: 12, Message: "Shell command built from a variable", Fix: "Call it directly."}}
	return audit.NewReport("v0.1.0", "2026-10-30T12:00:00Z", &detect.Result{Packs: []detect.PackRef{{ID: "go", Version: "0.1.0"}}}, res, fs,
		[]audit.Suppressed{{CheckID: "go.weak-rand-token", File: "internal/auth/auth.go", Line: 3, Reason: "test helper"}})
}

func TestBuildAndRedact(t *testing.T) {
	rep := sample()
	rep.Findings[0].Fingerprint = strings.Repeat("a", 32)
	rep.Findings[0].BaselineState = audit.BaselineNew
	p, data, err := Build("6f1c2c4e-8c47-4f3f-9a2e-1d2b3c4d5e6f", "my-api", rep, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("fingerprint")) || bytes.Contains(data, []byte("baselineState")) || rep.Findings[0].Fingerprint == "" {
		t.Fatalf("fingerprints must stay local (and the caller's report intact): %s", data)
	}
	if p.Report.Findings[0].File != "internal/admin/admin.go" || !bytes.Contains(data, []byte(`"projectName":"my-api"`)) {
		t.Fatalf("payload %s", data)
	}
	_, data, err = Build("6f1c2c4e-8c47-4f3f-9a2e-1d2b3c4d5e6f", "my-api", rep, Options{RedactPaths: true})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("admin.go")) || bytes.Contains(data, []byte("auth.go")) || !bytes.Contains(data, []byte(`"file":"redacted/`)) {
		t.Fatalf("paths not redacted: %s", data)
	}
	if rep.Findings[0].File != "internal/admin/admin.go" {
		t.Fatal("redaction modified the caller's report")
	}

	bad := sample()
	bad.Findings[0].File = "/home/me/app/main.go"
	if _, _, err := Build("6f1c2c4e-8c47-4f3f-9a2e-1d2b3c4d5e6f", "x", bad, Options{}); err == nil || !strings.Contains(err.Error(), "nothing was sent") {
		t.Fatalf("absolute path passed the client-side check: %v", err)
	}
}

func TestPreviewSaysWhatIsSent(t *testing.T) {
	p, _, _ := Build("6f1c2c4e-8c47-4f3f-9a2e-1d2b3c4d5e6f", "my-api", sample(), Options{})
	s := Preview("https://api.example.test", p)
	for _, want := range []string{"https://api.example.test/v1/reports", "my-api", "1 (check id", "internal/admin/admin.go", "No source code", "--print-payload"} {
		if !strings.Contains(s, want) {
			t.Errorf("preview missing %q:\n%s", want, s)
		}
	}
}

func TestSend(t *testing.T) {
	var got struct {
		auth, ua string
		body     map[string]any
	}
	status := http.StatusCreated
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.auth, got.ua = r.Header.Get("Authorization"), r.Header.Get("User-Agent")
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got.body)
		w.WriteHeader(status)
		switch status {
		case http.StatusCreated:
			_, _ = io.WriteString(w, `{"id":"r1","score":72}`)
		case http.StatusUnprocessableEntity:
			_, _ = io.WriteString(w, `{"status":422,"detail":"the request content is invalid","errors":[{"field":"report/findings/0/file","message":"bad"}]}`)
		}
	}))
	defer srv.Close()
	_, body, _ := Build("6f1c2c4e-8c47-4f3f-9a2e-1d2b3c4d5e6f", "my-api", sample(), Options{})

	res, err := Send(context.Background(), srv.Client(), srv.URL, "sk_live_x", body, "seniorkit/test")
	if err != nil || res.ID != "r1" || got.auth != "Bearer sk_live_x" || got.ua != "seniorkit/test" || got.body["projectId"] == nil {
		t.Fatalf("%+v %v %+v", res, err, got)
	}
	for code, want := range map[int]string{
		http.StatusUnauthorized:        "seniorkit login",
		http.StatusConflict:            "projectId",
		http.StatusUnprocessableEntity: "report/findings/0/file: bad",
		http.StatusInternalServerError: "HTTP 500",
	} {
		status = code
		_, err := Send(context.Background(), srv.Client(), srv.URL, "k", body, "ua")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%d: %v", code, err)
		}
		if IsAuth(err) != (code == http.StatusUnauthorized) {
			t.Errorf("%d: IsAuth wrong", code)
		}
	}
}
