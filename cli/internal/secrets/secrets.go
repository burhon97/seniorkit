// Package secrets finds hardcoded credentials in text. The hooks use it to
// block writes and commits; audit (S3) reuses the same rules. It never
// returns or logs a full secret: findings carry a redacted preview only.
package secrets

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"

	"github.com/burhon97/senior-kit/cli/internal/scan"
)

// AllowFile is the allowlist location relative to the project root.
const AllowFile = ".seniorkit/secrets-allow.yaml"

// InlineAllow on a line suppresses findings on that line.
const InlineAllow = "seniorkit:allow-secret"

// maxLine bounds the part of a line the regexes look at (minified files).
const maxLine = 16 << 10

// Finding is one suspected secret.
type Finding struct {
	RuleID      string `json:"ruleId"`
	Description string `json:"description"`
	File        string `json:"file"`
	Line        int    `json:"line"`
	Redacted    string `json:"redacted"`
}

func (f Finding) String() string {
	loc := f.File
	if f.Line > 0 {
		loc = fmt.Sprintf("%s:%d", f.File, f.Line)
	}
	return fmt.Sprintf("%s: %s (%s)", loc, f.Description, f.Redacted)
}

// Allow is one allowlist entry. Reason is required so suppressions stay
// reviewable.
type Allow struct {
	Path   string `yaml:"path"`
	Rule   string `yaml:"rule"`
	Reason string `yaml:"reason"`
}

// Scanner applies Rules to content, honoring an allowlist.
type Scanner struct {
	allow []Allow
}

// New returns a scanner with no allowlist.
func New() *Scanner { return &Scanner{} }

// Load returns a scanner using root's allowlist file, if any.
func Load(root string) (*Scanner, error) {
	data, err := os.ReadFile(filepath.Join(root, AllowFile)) //nolint:gosec // G304: fixed path under the project root
	if errors.Is(err, fs.ErrNotExist) {
		return New(), nil
	}
	if err != nil {
		return nil, err
	}
	var doc struct {
		Allow []Allow `yaml:"allow"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", AllowFile, err)
	}
	for i, a := range doc.Allow {
		if a.Path == "" || strings.TrimSpace(a.Reason) == "" {
			return nil, fmt.Errorf("%s: allow[%d]: path and reason are required", AllowFile, i)
		}
	}
	return &Scanner{allow: doc.Allow}, nil
}

// skipFile reports files never scanned: lockfiles and checksums are full of
// high-entropy strings that are not secrets, and real env files are where
// secrets belong (committing them is caught separately, see IsEnvFile).
func skipFile(p string) bool {
	switch path.Base(p) {
	case "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb", "go.sum", "Cargo.lock":
		return true
	}
	return IsEnvFile(p) || strings.HasSuffix(p, ".min.js") || strings.HasSuffix(p, ".map")
}

// IsEnvFile reports a local env file (.env, .env.local, ...). Templates such
// as .env.example are not env files: they are committed and must hold only
// placeholders.
func IsEnvFile(p string) bool {
	base := path.Base(p)
	if base != ".env" && !strings.HasPrefix(base, ".env.") {
		return false
	}
	switch strings.TrimPrefix(base, ".env.") {
	case "example", "sample", "template", "dist", "defaults":
		return false
	}
	return true
}

// ScanFile scans one file's content. name is the slash path reported in
// findings and matched against the allowlist.
func (s *Scanner) ScanFile(name string, content []byte) []Finding {
	if skipFile(name) || isBinary(content) {
		return nil
	}
	return s.scan(name, content, Rules)
}

// ScanCommand scans a shell command line with the provider rules only:
// variable-name heuristics are too noisy for commands.
func (s *Scanner) ScanCommand(cmd string) []Finding {
	var provider []Rule
	for _, r := range Rules {
		if r.Provider {
			provider = append(provider, r)
		}
	}
	out := s.scan("command", []byte(cmd), provider)
	for i := range out {
		out[i].Line = 0
	}
	return out
}

func (s *Scanner) scan(name string, content []byte, rules []Rule) []Finding {
	var out []Finding
	lineNo := 0
	for len(content) > 0 {
		lineNo++
		line := content
		if i := bytes.IndexByte(content, '\n'); i >= 0 {
			line, content = content[:i], content[i+1:]
		} else {
			content = nil
		}
		if len(line) > maxLine {
			line = line[:maxLine]
		}
		text := string(line)
		if strings.Contains(text, InlineAllow) {
			continue
		}
		lower := asciiLower(text)
		provider := false
		for i := range rules {
			r := &rules[i]
			if !hasKeyword(lower, r.Keywords) {
				continue
			}
			// Rules run provider-first; a line with a provider match does not
			// also report the generic rule for the same value.
			if r.Generic && provider {
				continue
			}
			subject := text
			if r.Fold {
				subject = lower
			}
			for _, m := range matches(r, subject) {
				val := text[m[2*r.Group]:m[2*r.Group+1]]
				if !plausible(r, val) || s.allowed(name, r.ID) {
					continue
				}
				provider = provider || r.Provider
				out = append(out, Finding{RuleID: r.ID, Description: r.Description, File: name, Line: lineNo, Redacted: Redact(val)})
			}
		}
	}
	return out
}

// matches returns submatch indices into subject, like FindAllStringSubmatchIndex.
func matches(r *Rule, subject string) [][]int {
	if len(r.Anchors) == 0 {
		return r.Re.FindAllStringSubmatchIndex(subject, -1)
	}
	var starts []int
	for _, a := range r.Anchors {
		for off := 0; ; {
			i := strings.Index(subject[off:], a)
			if i < 0 {
				break
			}
			starts = append(starts, off+i)
			off += i + 1
		}
	}
	slices.Sort(starts)
	var out [][]int
	end := 0 // matches must not overlap
	for _, i := range starts {
		if i < end {
			continue
		}
		m := r.Re.FindStringSubmatchIndex(subject[i:])
		if m == nil {
			continue
		}
		for k := range m {
			if m[k] >= 0 {
				m[k] += i
			}
		}
		out = append(out, m)
		end = m[1]
	}
	return out
}

func hasKeyword(lower string, kws []string) bool {
	for _, k := range kws {
		if strings.Contains(lower, k) {
			return true
		}
	}
	return len(kws) == 0
}

func (s *Scanner) allowed(name, rule string) bool {
	for _, a := range s.allow {
		if (a.Rule == "" || a.Rule == rule) && scan.MatchGlob(a.Path, name) {
			return true
		}
	}
	return false
}

// placeholders mark values that are documentation, not credentials.
var placeholders = []string{
	"example", "changeme", "change-me", "change_me", "placeholder", "your", "xxx", "dummy",
	"sample", "fake", "redacted", "<", ">", "${", "{{", "%s", "process.env", "getenv", "env(",
	"***", "...",
}

// autocompleteTokens are HTML autocomplete values that sit next to the word
// "password" in every sign-in form.
var autocompleteTokens = []string{"current-password", "new-password", "one-time-code"}

// locator reports a path or a URL without credentials: where a secret lives,
// not the secret. A URL with user:pass@ is left to the other checks.
func locator(v string) bool {
	if strings.HasPrefix(v, "/") || strings.HasPrefix(v, "./") || strings.HasPrefix(v, "../") {
		return true
	}
	rest, ok := strings.CutPrefix(v, "https://")
	if !ok {
		rest, ok = strings.CutPrefix(v, "http://")
	}
	host, _, _ := strings.Cut(rest, "/")
	return ok && !strings.Contains(host, "@")
}

func plausible(r *Rule, val string) bool {
	lower := strings.ToLower(val)
	if strings.Contains(lower, "example") {
		return false
	}
	if r.Generic {
		for _, p := range placeholders {
			if strings.Contains(lower, p) {
				return false
			}
		}
		if strings.Trim(val, val[:1]) == "" { // one repeated character
			return false
		}
		if strings.IndexFunc(val, func(c rune) bool { return !unicode.IsLetter(c) }) < 0 {
			return false // a plain word such as "Authorization" is a name, not a secret
		}
		if locator(lower) || slices.Contains(autocompleteTokens, lower) {
			return false
		}
	}
	return r.MinEntropy == 0 || entropy(val) >= r.MinEntropy
}

// entropy is the Shannon entropy of s in bits per character.
func entropy(s string) float64 {
	if s == "" {
		return 0
	}
	counts := map[rune]int{}
	n := 0
	for _, c := range s {
		counts[c]++
		n++
	}
	var h float64
	for _, c := range counts {
		p := float64(c) / float64(n)
		h -= p * math.Log2(p)
	}
	return h
}

// Redact keeps a short prefix so the user can find the value, and nothing
// that would let someone use it.
func Redact(val string) string {
	keep := 4
	if len(val) < 12 {
		keep = 2
	}
	if len(val) <= keep {
		return strings.Repeat("*", len(val))
	}
	return val[:keep] + strings.Repeat("*", 8)
}

// asciiLower lowercases ASCII letters only, so byte offsets are preserved.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

func isBinary(b []byte) bool {
	if len(b) > 8000 {
		b = b[:8000]
	}
	return bytes.IndexByte(b, 0) >= 0
}
