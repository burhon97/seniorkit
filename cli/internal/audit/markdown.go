package audit

import (
	"fmt"
	"io"
	"strings"
)

// maxMarkdownNew bounds the new findings the markdown summary lists.
const maxMarkdownNew = 20

// WriteMarkdown writes a short summary for a CI job summary or a pull
// request comment: scores, counts, and the fixes to make first. Its size
// does not grow with the number of findings beyond a fixed cap, so it stays
// far below GitHub's 1 MiB summary limit.
func (r *Report) WriteMarkdown(w io.Writer) {
	fmt.Fprintf(w, "## SeniorKit audit: %d/100\n\n", r.Score.Overall)
	fmt.Fprintln(w, "| Security | AI setup | Quality |\n|---:|---:|---:|")
	fmt.Fprintf(w, "| %d | %d | %d |\n\n", r.Score.Categories[Security], r.Score.Categories[AISetup], r.Score.Categories[Quality])

	var counts []string
	for _, s := range Severities {
		counts = append(counts, fmt.Sprintf("%d %s", r.Summary[s], s))
	}
	fmt.Fprintf(w, "**Findings:** %s (%d suppressed)\n", strings.Join(counts, " · "), len(r.Suppressed))
	if b := r.Baseline; b != nil {
		fmt.Fprintf(w, "\n**Against the baseline:** %d new, %d already there, %d fixed\n", b.New, b.Existing, b.Fixed)
	}
	if len(r.Packs) == 0 {
		fmt.Fprintln(w, "\n> No supported stack detected, so only the cross-stack security checks ran.")
	}

	if top := r.Top(5); len(top) > 0 {
		fmt.Fprintln(w, "\n### Fix these first")
		for i, f := range top {
			fmt.Fprintf(w, "%d. **%s** %s%s<br>%s\n", i+1, f.Severity, mdEscape(f.Message), mdLocation(f), f.Fix)
		}
	}

	if r.Baseline != nil && r.Baseline.New > 0 {
		fmt.Fprintln(w, "\n### New findings\n\n| Severity | Check | Location |\n|---|---|---|")
		n := 0
		for _, f := range r.Findings {
			if f.BaselineState != BaselineNew {
				continue
			}
			if n == maxMarkdownNew {
				fmt.Fprintf(w, "\n…and %d more. Run `seniorkit audit` locally for the full list.\n", r.Baseline.New-n)
				break
			}
			fmt.Fprintf(w, "| %s | `%s` | %s |\n", f.Severity, f.CheckID, mdEscape(location(f)))
			n++
		}
	}

	for _, e := range r.Errors {
		fmt.Fprintf(w, "\n> Warning: check failed to run: %s\n", mdEscape(e))
	}
	fmt.Fprintf(w, "\n<sub>%d check(s) run by SeniorKit %s. No source code is included in this summary.</sub>\n", len(r.Checks), mdEscape(r.ToolVersion))
}

func mdLocation(f Finding) string {
	if loc := location(f); loc != "" {
		return " (" + mdEscape(loc) + ")"
	}
	return ""
}

var mdReplacer = func() *strings.Replacer {
	pairs := []string{"&", "&amp;", "<", "&lt;", ">", "&gt;", "\n", " ", "\r", " "}
	for _, c := range "\\`*_{}[]()#+!|~" {
		pairs = append(pairs, string(c), "\\"+string(c))
	}
	return strings.NewReplacer(pairs...)
}()

// mdEscape makes repository text (file names are chosen by whoever opens a
// pull request) inert in markdown: no links, images, HTML, tables, or line
// breaks.
func mdEscape(s string) string { return mdReplacer.Replace(s) }
