// Package upload sends an audit report to the SeniorKit API, opt-in only.
// The payload is the audit report (metadata, never code) plus a project id
// and name; it is checked against the report schema before it leaves the
// machine, and the user sees exactly what will be sent first.
package upload

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/burhon97/senior-kit/cli/internal/audit"
)

// A copy of /schemas/audit-report.v1.json; a test keeps the two identical.
//
//go:embed audit-report.v1.json
var schemaJSON []byte

var schema = func() *jsonschema.Schema {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaJSON))
	if err != nil {
		panic(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("audit-report.v1.json", doc); err != nil {
		panic(err)
	}
	return c.MustCompile("audit-report.v1.json")
}()

// Payload is the request body of POST /v1/reports.
type Payload struct {
	ProjectID   string        `json:"projectId"`
	ProjectName string        `json:"projectName"`
	Report      *audit.Report `json:"report"`
}

// Options shape the payload.
type Options struct {
	// RedactPaths replaces file paths with a stable hash, so the dashboard
	// can group findings by file without learning names.
	RedactPaths bool
}

// Build returns the payload, validated against the report schema.
func Build(projectID, projectName string, rep *audit.Report, opts Options) (*Payload, []byte, error) {
	r := *rep
	// Fingerprints hash the flagged line, so a guessable line (a weak
	// password) could be confirmed from one: they stay on the machine, with
	// the baseline state that comes from them.
	r.Findings = slices.Clone(r.Findings)
	for i := range r.Findings {
		r.Findings[i].Fingerprint = ""
		r.Findings[i].BaselineState = ""
	}
	if opts.RedactPaths {
		for i := range r.Findings {
			r.Findings[i].File = redact(r.Findings[i].File)
		}
		r.Suppressed = slices.Clone(r.Suppressed)
		for i := range r.Suppressed {
			r.Suppressed[i].File = redact(r.Suppressed[i].File)
		}
	}
	p := &Payload{ProjectID: projectID, ProjectName: projectName, Report: &r}
	data, err := json.Marshal(p)
	if err != nil {
		return nil, nil, err
	}
	report, _ := json.Marshal(p.Report)
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(report))
	if err != nil {
		return nil, nil, err
	}
	if err := schema.Validate(inst); err != nil {
		return nil, nil, fmt.Errorf("report does not match the upload schema, nothing was sent: %w", err)
	}
	return p, data, nil
}

func redact(path string) string {
	if path == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(path))
	return "redacted/" + hex.EncodeToString(sum[:6])
}

// Preview describes exactly what an upload contains, for consent.
func Preview(url string, p *Payload) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Upload to %s/v1/reports:\n", url)
	fmt.Fprintf(&b, "  project:   %s (id %s)\n", p.ProjectName, p.ProjectID)
	fmt.Fprintf(&b, "  score:     %d overall; security %d, AI setup %d, quality %d\n", p.Report.Score.Overall,
		p.Report.Score.Categories[audit.Security], p.Report.Score.Categories[audit.AISetup], p.Report.Score.Categories[audit.Quality])
	fmt.Fprintf(&b, "  findings:  %d (check id, severity, file path, line number, fixed message and fix text)\n", len(p.Report.Findings))
	fmt.Fprintf(&b, "  also:      detected packs and facets, %d suppression(s) with their reasons, the list of checks run\n", len(p.Report.Suppressed))
	files := map[string]bool{}
	for _, f := range p.Report.Findings {
		if f.File != "" {
			files[f.File] = true
		}
	}
	if len(files) > 0 {
		names := make([]string, 0, len(files))
		for f := range files {
			names = append(names, f)
		}
		slices.Sort(names)
		if len(names) > 8 {
			names = append(names[:8], fmt.Sprintf("and %d more", len(names)-8))
		}
		fmt.Fprintf(&b, "  paths:     %s\n", strings.Join(names, ", "))
	}
	b.WriteString("No source code, code snippets, or secret values are uploaded. See the full payload with --print-payload.\n")
	return b.String()
}

// Result is the server's summary of a stored report.
type Result struct {
	ID    string `json:"id"`
	Score int    `json:"score"`
}

// Error is a failed upload with a message for the user.
type Error struct {
	Status int
	Msg    string
}

func (e *Error) Error() string { return e.Msg }

// Send posts the payload.
func Send(ctx context.Context, client *http.Client, url, key string, body []byte, userAgent string) (*Result, error) {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/v1/reports", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("upload: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusCreated {
		var r Result
		if err := json.Unmarshal(data, &r); err != nil {
			return nil, fmt.Errorf("upload: unexpected response: %w", err)
		}
		return &r, nil
	}
	var p struct {
		Detail string `json:"detail"`
		Errors []struct {
			Field   string `json:"field"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(data, &p)
	msg := map[int]string{
		http.StatusUnauthorized:    "the API key was rejected (revoked or mistyped): create a new one in the dashboard and run `seniorkit login`",
		http.StatusConflict:        "this project id belongs to another account; delete projectId from .seniorkit/state.json to start a new project",
		http.StatusTooManyRequests: "rate limited by the server; try again in a minute",
	}[resp.StatusCode]
	if msg == "" {
		msg = fmt.Sprintf("upload failed (HTTP %d)", resp.StatusCode)
		if p.Detail != "" {
			msg += ": " + p.Detail
		}
		for _, f := range p.Errors {
			msg += fmt.Sprintf("\n  %s: %s", f.Field, f.Message)
		}
	}
	return nil, &Error{Status: resp.StatusCode, Msg: msg}
}

// IsAuth reports a rejected key.
func IsAuth(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == http.StatusUnauthorized
}
