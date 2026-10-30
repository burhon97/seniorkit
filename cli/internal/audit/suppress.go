package audit

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/burhon97/senior-kit/cli/internal/scan"
)

// IgnoreFile is the suppression file relative to the project root.
const IgnoreFile = ".seniorkit/audit-ignore.yaml"

// ExpiredCheckID reports a suppression whose expiry date has passed.
const ExpiredCheckID = "audit.expired-suppression"

// inlineRe matches `seniorkit-ignore <check-id>: <reason>` in a comment.
var inlineRe = regexp.MustCompile(`seniorkit-ignore\s+([a-z0-9_.-]+)\s*:\s*(\S.*?)\s*(?:\*/|-->)?\s*$`)

// Suppression is one entry of the ignore file.
type Suppression struct {
	Check   string `yaml:"check"`
	Path    string `yaml:"path"`    // glob; empty matches every file
	Reason  string `yaml:"reason"`  // required
	Expires string `yaml:"expires"` // optional YYYY-MM-DD; the day itself still counts
}

// Suppressed is a finding a suppression silenced, kept in the report so
// suppressions stay reviewable.
type Suppressed struct {
	CheckID string `json:"checkId"`
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
	Reason  string `json:"reason"`
	Inline  bool   `json:"inline,omitempty"`
}

// Suppressions holds the ignore file entries.
type Suppressions struct {
	entries []Suppression
}

// LoadSuppressions reads the ignore file under root. An entry without a
// check or a reason, or with a malformed date, is an error.
func LoadSuppressions(root string) (*Suppressions, error) {
	data, err := os.ReadFile(filepath.Join(root, IgnoreFile)) //nolint:gosec // G304: fixed path under the project root
	if errors.Is(err, fs.ErrNotExist) {
		return &Suppressions{}, nil
	}
	if err != nil {
		return nil, err
	}
	var doc struct {
		Ignore []Suppression `yaml:"ignore"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", IgnoreFile, err)
	}
	for i, s := range doc.Ignore {
		if s.Check == "" || strings.TrimSpace(s.Reason) == "" {
			return nil, fmt.Errorf("%s: ignore[%d]: check and reason are required", IgnoreFile, i)
		}
		if s.Expires != "" {
			if _, err := time.Parse(time.DateOnly, s.Expires); err != nil {
				return nil, fmt.Errorf("%s: ignore[%d]: expires %q: want YYYY-MM-DD", IgnoreFile, i, s.Expires)
			}
		}
	}
	return &Suppressions{entries: doc.Ignore}, nil
}

// Apply splits findings into kept and suppressed. Expired file entries do
// not suppress and are reported as findings of their own. Inline comments
// on the finding's line or the line above suppress it when they name the
// check and give a reason.
func (s *Suppressions) Apply(fs []Finding, idx *scan.FileIndex, now time.Time) ([]Finding, []Suppressed) {
	today := now.Format(time.DateOnly)
	var kept []Finding
	var out []Suppressed
	lines := map[string][]string{}
	for _, f := range fs {
		if sp, ok := s.match(f, today); ok {
			out = append(out, Suppressed{CheckID: f.CheckID, File: f.File, Line: f.Line, Reason: sp.Reason})
			continue
		}
		if reason, ok := inline(f, idx, lines); ok {
			out = append(out, Suppressed{CheckID: f.CheckID, File: f.File, Line: f.Line, Reason: reason, Inline: true})
			continue
		}
		kept = append(kept, f)
	}
	for _, sp := range s.entries {
		if sp.Expires != "" && sp.Expires < today {
			kept = append(kept, Finding{
				CheckID: ExpiredCheckID, Category: Quality, Severity: Low, Confidence: 1, File: IgnoreFile,
				Message: fmt.Sprintf("suppression of %s expired on %s", sp.Check, sp.Expires),
				Fix:     "fix the finding, or extend the suppression with a fresh reason",
			})
		}
	}
	SortFindings(kept)
	return kept, out
}

func (s *Suppressions) match(f Finding, today string) (Suppression, bool) {
	for _, sp := range s.entries {
		if sp.Check != f.CheckID || (sp.Expires != "" && sp.Expires < today) {
			continue
		}
		if sp.Path == "" || scan.MatchGlob(sp.Path, f.File) {
			return sp, true
		}
	}
	return Suppression{}, false
}

func inline(f Finding, idx *scan.FileIndex, cache map[string][]string) (string, bool) {
	if f.File == "" || f.Line == 0 || idx == nil || !idx.Has(f.File) {
		return "", false
	}
	ls, ok := cache[f.File]
	if !ok {
		data, err := idx.Read(f.File, 0)
		if err == nil {
			ls = strings.Split(string(data), "\n")
		}
		cache[f.File] = ls
	}
	for _, n := range []int{f.Line, f.Line - 1} {
		if n < 1 || n > len(ls) {
			continue
		}
		if m := inlineRe.FindStringSubmatch(ls[n-1]); m != nil && m[1] == f.CheckID {
			return m[2], true
		}
	}
	return "", false
}
