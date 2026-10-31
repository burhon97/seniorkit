package audit

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/burhon97/senior-kit/cli/internal/detect"
	"github.com/burhon97/senior-kit/cli/internal/scan"
)

// ReportSchemaVersion is the audit-report schema (schemas/audit-report.v1.json).
const ReportSchemaVersion = 1

// Report is the audit result. It holds metadata only, never source code,
// so it can be uploaded (S4) without leaking the project.
type Report struct {
	SchemaVersion int              `json:"schemaVersion"`
	ToolVersion   string           `json:"toolVersion"`
	GeneratedAt   string           `json:"generatedAt"` // RFC 3339, UTC
	Packs         []detect.PackRef `json:"packs"`
	Facets        detect.Facets    `json:"facets"`
	Score         Score            `json:"score"`
	Summary       map[Severity]int `json:"summary"`
	Findings      []Finding        `json:"findings"`
	Suppressed    []Suppressed     `json:"suppressed"`
	Checks        []CheckInfo      `json:"checks"`
	Errors        []string         `json:"errors"`

	// Baseline counts findings against an applied baseline (Baseline.Apply).
	Baseline *BaselineSummary `json:"-"`
	// Index is the scanned project, for writers that need to know which
	// files exist (SARIF anchors). Nil for a decoded report.
	Index *scan.FileIndex `json:"-"`
	// rules are the checks that ran, by id, for writers that need the fix.
	rules map[string]Meta
}

// CheckInfo describes a check that ran.
type CheckInfo struct {
	ID           string   `json:"id"`
	Category     Category `json:"category"`
	Severity     Severity `json:"severity"`
	Title        string   `json:"title"`
	Experimental bool     `json:"experimental,omitempty"`
}

// NewReport assembles a report.
func NewReport(toolVersion, generatedAt string, det *detect.Result, res *Result, kept []Finding, suppressed []Suppressed) *Report {
	r := &Report{
		SchemaVersion: ReportSchemaVersion,
		ToolVersion:   toolVersion,
		GeneratedAt:   generatedAt,
		Packs:         nonNilSlice(det.Packs),
		Facets:        det.Facets,
		Score:         ComputeScore(kept),
		Summary:       map[Severity]int{},
		Findings:      nonNilSlice(kept),
		Suppressed:    nonNilSlice(suppressed),
		Checks:        []CheckInfo{},
		Errors:        []string{},
		rules:         map[string]Meta{},
	}
	if r.Facets == nil {
		r.Facets = detect.Facets{}
	}
	for _, s := range Severities {
		r.Summary[s] = 0
	}
	for _, f := range kept {
		r.Summary[f.Severity]++
	}
	for _, m := range res.Ran {
		r.Checks = append(r.Checks, CheckInfo{ID: m.ID, Category: m.Category, Severity: m.Severity, Title: m.Title, Experimental: m.Experimental})
		r.rules[m.ID] = m
	}
	for _, e := range res.Errors {
		r.Errors = append(r.Errors, e.Error())
	}
	return r
}

func nonNilSlice[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// Top returns the n findings to fix first: the largest impact on the
// overall score (severity weight × confidence × category weight), one per
// check so the list is not five copies of the same issue.
func (r *Report) Top(n int) []Finding {
	var fs []Finding
	seen := map[string]bool{}
	for _, f := range r.Findings {
		if !f.Experimental && !seen[f.CheckID] {
			seen[f.CheckID] = true
			fs = append(fs, f)
		}
	}
	slices.SortStableFunc(fs, func(a, b Finding) int {
		return cmp.Compare(impact(b), impact(a))
	})
	return fs[:min(n, len(fs))]
}

func impact(f Finding) float64 {
	return f.Severity.Weight() * f.Confidence * categoryWeight[f.Category]
}

// WriteJSON writes the report as indented JSON.
func (r *Report) WriteJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

var categoryNames = map[Category]string{Security: "Security", AISetup: "AI setup", Quality: "Quality"}

// WriteText writes the human report: scores, the fix-first list, then every
// finding grouped by severity. It uses no color or terminal control codes.
func (r *Report) WriteText(w io.Writer) {
	fmt.Fprintf(w, "SeniorKit audit score: %d/100\n", r.Score.Overall)
	for _, c := range Categories {
		fmt.Fprintf(w, "  %-9s %3d\n", categoryNames[c], r.Score.Categories[c])
	}
	if len(r.Packs) == 0 {
		// Without a stack, only cross-stack checks ran: a high score here
		// says little about AI setup or quality.
		fmt.Fprintln(w, "\nNo supported stack detected (looked for package.json, go.mod, and pyproject.toml or requirements.txt),")
		fmt.Fprintln(w, "so only the cross-stack security checks ran. In a monorepo, audit each package directory.")
	}
	if len(r.Findings) == 0 {
		fmt.Fprintln(w, "\nNo findings.")
		r.writeFooter(w)
		return
	}

	fmt.Fprintln(w, "\nFix these first:")
	for i, f := range r.Top(5) {
		fmt.Fprintf(w, "  %d. [%s] %s%s\n     %s\n", i+1, f.Severity, f.Message, textLocation(f), f.Fix)
	}

	for _, s := range Severities {
		var group []Finding
		for _, f := range r.Findings {
			if f.Severity == s {
				group = append(group, f)
			}
		}
		if len(group) == 0 {
			continue
		}
		fmt.Fprintf(w, "\n%s (%d)\n", strings.ToUpper(string(s)), len(group))
		for _, f := range group {
			exp := ""
			if f.Experimental {
				exp = " (experimental, not scored)"
			}
			if f.BaselineState == BaselineUnchanged {
				exp += " (in baseline)"
			}
			fmt.Fprintf(w, "  %-34s %s%s%s\n", f.CheckID, f.Message, textLocation(f), exp)
		}
	}
	r.writeFooter(w)
}

func (r *Report) writeFooter(w io.Writer) {
	fmt.Fprintf(w, "\n%d finding(s), %d suppressed, %d check(s) run.\n", len(r.Findings), len(r.Suppressed), len(r.Checks))
	if b := r.Baseline; b != nil {
		fmt.Fprintf(w, "Against the baseline: %d new, %d already there, %d fixed.\n", b.New, b.Existing, b.Fixed)
	}
	for _, e := range r.Errors {
		fmt.Fprintf(w, "warning: check failed to run: %s\n", e)
	}
}

func location(f Finding) string {
	switch {
	case f.File == "":
		return ""
	case f.Line == 0:
		return f.File
	default:
		return fmt.Sprintf("%s:%d", f.File, f.Line)
	}
}

// textLocation is location in parentheses, or "".
func textLocation(f Finding) string {
	if loc := location(f); loc != "" {
		return " (" + loc + ")"
	}
	return ""
}
