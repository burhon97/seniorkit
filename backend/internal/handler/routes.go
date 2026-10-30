package handler

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/burhon97/senior-kit/backend/internal/apigen"
	"github.com/burhon97/senior-kit/backend/internal/auth"
	"github.com/burhon97/senior-kit/backend/internal/repository/db"
	"github.com/burhon97/senior-kit/backend/internal/service"
)

const (
	refreshCookie = "seniorkit_refresh"
	oauthCookie   = "seniorkit_oauth"
)

// refreshSetCookie scopes the refresh token to /v1/auth so it is sent only
// to refresh and logout, never to the rest of the API.
func refreshSetCookie(token string, maxAge time.Duration) *string {
	c := (&http.Cookie{
		Name: refreshCookie, Value: token, Path: "/v1/auth", MaxAge: int(maxAge.Seconds()),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	}).String()
	if maxAge < 0 {
		c = (&http.Cookie{Name: refreshCookie, Path: "/v1/auth", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode}).String()
	}
	return &c
}

func toUser(u db.User) apigen.User {
	return apigen.User{Id: u.ID, Email: u.Email, CreatedAt: u.CreatedAt}
}

func toSession(s *service.Session) apigen.Session {
	return apigen.Session{AccessToken: s.AccessToken, TokenType: apigen.Bearer, ExpiresIn: int(auth.AccessTTL.Seconds()), User: toUser(s.User)}
}

// Register implements POST /v1/auth/register.
func (h *Handler) Register(ctx context.Context, req apigen.RegisterRequestObject) (apigen.RegisterResponseObject, error) {
	sess, err := h.svc.Register(ctx, string(req.Body.Email), req.Body.Password)
	if err != nil {
		p := h.problem(ctx, err)
		return apigen.RegisterdefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}, nil
	}
	return apigen.Register201JSONResponse{Body: toSession(sess), Headers: apigen.Register201ResponseHeaders{SetCookie: refreshSetCookie(sess.RefreshToken, auth.RefreshTTL)}}, nil
}

// Login implements POST /v1/auth/login.
func (h *Handler) Login(ctx context.Context, req apigen.LoginRequestObject) (apigen.LoginResponseObject, error) {
	sess, err := h.svc.Login(ctx, string(req.Body.Email), req.Body.Password)
	if err != nil {
		p := h.problem(ctx, err)
		return apigen.LogindefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}, nil
	}
	return apigen.Login200JSONResponse{Body: toSession(sess), Headers: apigen.Login200ResponseHeaders{SetCookie: refreshSetCookie(sess.RefreshToken, auth.RefreshTTL)}}, nil
}

// Refresh implements POST /v1/auth/refresh.
func (h *Handler) Refresh(ctx context.Context, req apigen.RefreshRequestObject) (apigen.RefreshResponseObject, error) {
	var token string
	if req.Params.SeniorkitRefresh != nil {
		token = *req.Params.SeniorkitRefresh
	}
	sess, err := h.svc.Refresh(ctx, token)
	if err != nil {
		p := h.problem(ctx, err)
		return refreshProblem{p}, nil
	}
	return apigen.Refresh200JSONResponse{Body: toSession(sess), Headers: apigen.Refresh200ResponseHeaders{SetCookie: refreshSetCookie(sess.RefreshToken, auth.RefreshTTL)}}, nil
}

// refreshProblem is a failed refresh that also clears the dead cookie.
type refreshProblem struct{ p apigen.Problem }

func (r refreshProblem) VisitRefreshResponse(w http.ResponseWriter) error {
	w.Header().Add("Set-Cookie", *refreshSetCookie("", -1))
	return apigen.RefreshdefaultApplicationProblemPlusJSONResponse{Body: r.p, StatusCode: r.p.Status}.VisitRefreshResponse(w)
}

// Logout implements POST /v1/auth/logout.
func (h *Handler) Logout(ctx context.Context, req apigen.LogoutRequestObject) (apigen.LogoutResponseObject, error) {
	var token string
	if req.Params.SeniorkitRefresh != nil {
		token = *req.Params.SeniorkitRefresh
	}
	if err := h.svc.Logout(ctx, token); err != nil {
		p := h.problem(ctx, err)
		return apigen.LogoutdefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}, nil
	}
	return apigen.Logout204Response{Headers: apigen.Logout204ResponseHeaders{SetCookie: refreshSetCookie("", -1)}}, nil
}

// GithubStart implements GET /v1/auth/github/start.
func (h *Handler) GithubStart(ctx context.Context, _ apigen.GithubStartRequestObject) (apigen.GithubStartResponseObject, error) {
	if h.cfg.GitHub == nil {
		p := h.problem(ctx, service.ErrNotFound)
		return apigen.GithubStartdefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}, nil
	}
	state, err := auth.RandomToken(24)
	if err != nil {
		return nil, err
	}
	verifier, err := auth.RandomToken(48)
	if err != nil {
		return nil, err
	}
	// Lax, not Strict: GitHub's redirect back is a cross-site navigation.
	cookie := (&http.Cookie{
		Name: oauthCookie, Value: h.sign(state + "~" + verifier), Path: "/v1/auth/github", MaxAge: 600,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	}).String()
	loc := h.cfg.GitHub.AuthCodeURL(state, verifier)
	return apigen.GithubStart302Response{Headers: apigen.GithubStart302ResponseHeaders{Location: &loc, SetCookie: &cookie}}, nil
}

// redirect is a 302 that may set several cookies.
type redirect struct {
	location string
	cookies  []string
}

func (r redirect) VisitGithubCallbackResponse(w http.ResponseWriter) error {
	for _, c := range r.cookies {
		w.Header().Add("Set-Cookie", c)
	}
	w.Header().Set("Location", r.location)
	w.WriteHeader(http.StatusFound)
	return nil
}

// GithubCallback implements GET /v1/auth/github/callback. Every outcome is
// a redirect to the dashboard; failures carry only an error code.
func (h *Handler) GithubCallback(ctx context.Context, req apigen.GithubCallbackRequestObject) (apigen.GithubCallbackResponseObject, error) {
	clear := (&http.Cookie{Name: oauthCookie, Path: "/v1/auth/github", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode}).String()
	fail := func(code string) (apigen.GithubCallbackResponseObject, error) {
		return redirect{location: h.cfg.FrontendURL + "/login?error=" + url.QueryEscape(code), cookies: []string{clear}}, nil
	}
	if h.cfg.GitHub == nil {
		return fail("github_disabled")
	}
	p := req.Params
	if p.Error != nil {
		return fail("github_denied")
	}
	if p.Code == nil || p.State == nil || p.SeniorkitOauth == nil {
		return fail("invalid_state")
	}
	payload, ok := h.verifySigned(*p.SeniorkitOauth)
	state, verifier, found := strings.Cut(payload, "~")
	if !ok || !found || state != *p.State {
		return fail("invalid_state")
	}
	gh, err := h.cfg.GitHub.Exchange(ctx, *p.Code, verifier)
	if err != nil {
		h.log.WarnContext(ctx, "github exchange failed", "err", err)
		return fail("github_failed")
	}
	sess, err := h.svc.GitHubLogin(ctx, service.GitHubIdentity{ID: gh.ID, Email: gh.Email})
	switch {
	case errors.Is(err, service.ErrAccountExists):
		return fail("account_exists")
	case err != nil:
		return nil, err
	}
	return redirect{location: h.cfg.FrontendURL + "/auth/callback", cookies: []string{clear, *refreshSetCookie(sess.RefreshToken, auth.RefreshTTL)}}, nil
}

// GetMe implements GET /v1/me.
func (h *Handler) GetMe(ctx context.Context, _ apigen.GetMeRequestObject) (apigen.GetMeResponseObject, error) {
	uid, err := user(ctx)
	if err == nil {
		var u db.User
		if u, err = h.svc.Me(ctx, uid); err == nil {
			return apigen.GetMe200JSONResponse(toUser(u)), nil
		}
	}
	p := h.problem(ctx, err)
	return apigen.GetMedefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}, nil
}

func toAPIKey(id uuid.UUID, name, prefix string, created time.Time, used, revoked *time.Time) apigen.APIKey {
	return apigen.APIKey{Id: id, Name: name, Prefix: prefix, CreatedAt: created, LastUsedAt: used, RevokedAt: revoked}
}

// ListAPIKeys implements GET /v1/api-keys.
func (h *Handler) ListAPIKeys(ctx context.Context, _ apigen.ListAPIKeysRequestObject) (apigen.ListAPIKeysResponseObject, error) {
	uid, err := user(ctx)
	var rows []db.ListAPIKeysRow
	if err == nil {
		rows, err = h.svc.ListAPIKeys(ctx, uid)
	}
	if err != nil {
		p := h.problem(ctx, err)
		return apigen.ListAPIKeysdefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}, nil
	}
	out := apigen.ListAPIKeys200JSONResponse{Items: make([]apigen.APIKey, 0, len(rows))}
	for _, r := range rows {
		out.Items = append(out.Items, toAPIKey(r.ID, r.Name, r.Prefix, r.CreatedAt, r.LastUsedAt, r.RevokedAt))
	}
	return out, nil
}

// CreateAPIKey implements POST /v1/api-keys.
func (h *Handler) CreateAPIKey(ctx context.Context, req apigen.CreateAPIKeyRequestObject) (apigen.CreateAPIKeyResponseObject, error) {
	uid, err := user(ctx)
	var row db.CreateAPIKeyRow
	var key string
	if err == nil {
		row, key, err = h.svc.CreateAPIKey(ctx, uid, req.Body.Name)
	}
	if err != nil {
		p := h.problem(ctx, err)
		return apigen.CreateAPIKeydefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}, nil
	}
	return apigen.CreateAPIKey201JSONResponse{Id: row.ID, Name: row.Name, Prefix: row.Prefix, CreatedAt: row.CreatedAt, Key: key}, nil
}

// RevokeAPIKey implements DELETE /v1/api-keys/{id}.
func (h *Handler) RevokeAPIKey(ctx context.Context, req apigen.RevokeAPIKeyRequestObject) (apigen.RevokeAPIKeyResponseObject, error) {
	uid, err := user(ctx)
	if err == nil {
		err = h.svc.RevokeAPIKey(ctx, uid, req.Id)
	}
	if err != nil {
		p := h.problem(ctx, err)
		return apigen.RevokeAPIKeydefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}, nil
	}
	return apigen.RevokeAPIKey204Response{}, nil
}

func toSummary(id, project uuid.UUID, score int16, findings int32, tool string, generated, created time.Time) apigen.ReportSummary {
	return apigen.ReportSummary{Id: id, ProjectId: project, Score: int(score), Findings: int(findings), ToolVersion: tool, GeneratedAt: generated, CreatedAt: created}
}

// UploadReport implements POST /v1/reports (API key only).
func (h *Handler) UploadReport(ctx context.Context, req apigen.UploadReportRequestObject) (apigen.UploadReportResponseObject, error) {
	uid, err := apiKeyUser(ctx)
	var row db.CreateReportRow
	if err == nil {
		var raw []byte
		if raw, err = json.Marshal(req.Body.Report); err == nil {
			row, err = h.svc.UploadReport(ctx, uid, req.Body.ProjectId, req.Body.ProjectName, raw)
		}
	}
	if err != nil {
		p := h.problem(ctx, err)
		return apigen.UploadReportdefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}, nil
	}
	return apigen.UploadReport201JSONResponse(toSummary(row.ID, row.ProjectID, row.Score, row.Findings, row.ToolVersion, row.GeneratedAt, row.CreatedAt)), nil
}

// GetReport implements GET /v1/reports/{id}.
func (h *Handler) GetReport(ctx context.Context, req apigen.GetReportRequestObject) (apigen.GetReportResponseObject, error) {
	uid, err := user(ctx)
	var r db.Report
	if err == nil {
		r, err = h.svc.GetReport(ctx, uid, req.Id)
	}
	var body map[string]any
	if err == nil {
		err = json.Unmarshal(r.Body, &body)
	}
	if err != nil {
		p := h.problem(ctx, err)
		return apigen.GetReportdefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}, nil
	}
	s := toSummary(r.ID, r.ProjectID, r.Score, r.Findings, r.ToolVersion, r.GeneratedAt, r.CreatedAt)
	return apigen.GetReport200JSONResponse{Id: s.Id, ProjectId: s.ProjectId, Score: s.Score, Findings: s.Findings,
		ToolVersion: s.ToolVersion, GeneratedAt: s.GeneratedAt, CreatedAt: s.CreatedAt, Report: body}, nil
}

// ListProjects implements GET /v1/projects.
func (h *Handler) ListProjects(ctx context.Context, _ apigen.ListProjectsRequestObject) (apigen.ListProjectsResponseObject, error) {
	uid, err := user(ctx)
	var rows []db.ListProjectsRow
	if err == nil {
		rows, err = h.svc.ListProjects(ctx, uid)
	}
	if err != nil {
		p := h.problem(ctx, err)
		return apigen.ListProjectsdefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}, nil
	}
	out := apigen.ListProjects200JSONResponse{Items: make([]apigen.Project, 0, len(rows))}
	for _, r := range rows {
		p := apigen.Project{Id: r.ID, Name: r.Name, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
			ReportCount: int(r.ReportCount), RecentScores: make([]int, 0, len(r.RecentScores))}
		if r.LatestScore >= 0 {
			score, id, at := int(r.LatestScore), r.LatestReportID, r.LatestReportAt
			p.LatestScore, p.LatestReportId, p.LatestReportAt = &score, &id, &at
		}
		for _, s := range r.RecentScores {
			p.RecentScores = append(p.RecentScores, int(s))
		}
		out.Items = append(out.Items, p)
	}
	return out, nil
}

// ListProjectReports implements GET /v1/projects/{id}/reports.
func (h *Handler) ListProjectReports(ctx context.Context, req apigen.ListProjectReportsRequestObject) (apigen.ListProjectReportsResponseObject, error) {
	uid, err := user(ctx)
	limit, cursor := 20, ""
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	if req.Params.Cursor != nil {
		cursor = *req.Params.Cursor
	}
	var page *service.Page
	if err == nil {
		page, err = h.svc.ListReports(ctx, uid, req.Id, cursor, limit)
	}
	if err != nil {
		p := h.problem(ctx, err)
		return apigen.ListProjectReportsdefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}, nil
	}
	out := apigen.ListProjectReports200JSONResponse{Items: make([]apigen.ReportSummary, 0, len(page.Items))}
	for _, r := range page.Items {
		out.Items = append(out.Items, toSummary(r.ID, r.ProjectID, r.Score, r.Findings, r.ToolVersion, r.GeneratedAt, r.CreatedAt))
	}
	if page.NextCursor != "" {
		out.NextCursor = &page.NextCursor
	}
	return out, nil
}

func toPack(r db.ListPackVersionsRow) apigen.PackVersion {
	return apigen.PackVersion{Id: r.PackID, Version: r.Version, Name: r.Name, Sha256: hex.EncodeToString(r.Sha256), CreatedAt: r.CreatedAt}
}

// ListPacks implements GET /v1/packs.
func (h *Handler) ListPacks(ctx context.Context, _ apigen.ListPacksRequestObject) (apigen.ListPacksResponseObject, error) {
	rows, err := h.svc.ListPackVersions(ctx)
	if err != nil {
		p := h.problem(ctx, err)
		return apigen.ListPacksdefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}, nil
	}
	out := apigen.ListPacks200JSONResponse{Items: make([]apigen.PackVersion, 0, len(rows))}
	for _, r := range rows {
		out.Items = append(out.Items, toPack(r))
	}
	return out, nil
}

// ListPackVersions implements GET /v1/packs/{packId}/versions.
func (h *Handler) ListPackVersions(ctx context.Context, req apigen.ListPackVersionsRequestObject) (apigen.ListPackVersionsResponseObject, error) {
	rows, err := h.svc.ListPackVersions(ctx)
	out := apigen.ListPackVersions200JSONResponse{Items: []apigen.PackVersion{}}
	for _, r := range rows {
		if r.PackID == req.PackId {
			out.Items = append(out.Items, toPack(r))
		}
	}
	if err == nil && len(out.Items) == 0 {
		err = service.ErrNotFound
	}
	if err != nil {
		p := h.problem(ctx, err)
		return apigen.ListPackVersionsdefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}, nil
	}
	return out, nil
}

// DownloadPack implements GET /v1/packs/{packId}/versions/{version}/download.
func (h *Handler) DownloadPack(ctx context.Context, req apigen.DownloadPackRequestObject) (apigen.DownloadPackResponseObject, error) {
	pv, err := h.svc.GetPackVersion(ctx, req.PackId, req.Version)
	if err != nil {
		p := h.problem(ctx, err)
		return apigen.DownloadPackdefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}, nil
	}
	sum := sha256.Sum256(pv.Archive) // computed from the bytes served, not trusted from the row
	digest := "sha-256=" + base64.StdEncoding.EncodeToString(sum[:])
	return apigen.DownloadPack200ApplicationgzipResponse{
		Body: bytes.NewReader(pv.Archive), ContentLength: int64(len(pv.Archive)),
		Headers: apigen.DownloadPack200ResponseHeaders{Digest: &digest},
	}, nil
}
