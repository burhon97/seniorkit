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
	"regexp"
	"slices"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"

	"github.com/burhon97/seniorkit/cli/internal/scan"
)

// AllowFile is the allowlist location relative to the project root.
const AllowFile = ".seniorkit/secrets-allow.yaml"

// InlineAllow on a line suppresses findings on that line.
const InlineAllow = "seniorkit:allow-secret"

// A long line (minified code) is scanned in windows of maxLine bytes that
// overlap by lineOverlap, so a secret anywhere in it is found, including one
// that straddles two windows (the longest provider token, a JWT, stays well
// under the overlap).
const (
	maxLine     = 16 << 10
	lineOverlap = 4 << 10
)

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
	// envDefaults: the project ignores .env.local, so .env and .env.<name> are
	// committed defaults (Symfony, Next.js, Vite), see IsLocalEnvFile.
	envDefaults bool
}

// New returns a scanner with no allowlist.
func New() *Scanner { return &Scanner{} }

// localEnvIgnoredRe matches a .gitignore line that ignores .env.local: the
// convention in which .env and .env.<name> hold committed, secret-free
// defaults and every secret goes in a .local file.
var localEnvIgnoredRe = regexp.MustCompile(`(?m)^[ \t]*/?(?:\.env(?:\*|\.\*)?\.local|\*\.local)[ \t]*$`)

// Load returns a scanner using root's allowlist file, if any. When the file
// cannot be read or is invalid, it returns the error together with a scanner
// that has no allowlist entries, so a caller can still scan, strictly.
func Load(root string) (*Scanner, error) {
	gi, _ := os.ReadFile(filepath.Join(root, ".gitignore")) //nolint:gosec // G304: fixed path under the project root
	envDefaults := localEnvIgnoredRe.Match(gi)
	data, err := os.ReadFile(filepath.Join(root, AllowFile)) //nolint:gosec // G304: fixed path under the project root
	strict := &Scanner{envDefaults: envDefaults}
	if errors.Is(err, fs.ErrNotExist) {
		return strict, nil
	}
	if err != nil {
		return strict, err
	}
	var doc struct {
		Allow []Allow `yaml:"allow"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return strict, fmt.Errorf("%s: %w", AllowFile, err)
	}
	for i, a := range doc.Allow {
		if a.Path == "" || strings.TrimSpace(a.Reason) == "" {
			return strict, fmt.Errorf("%s: allow[%d]: path and reason are required", AllowFile, i)
		}
	}
	return &Scanner{allow: doc.Allow, envDefaults: envDefaults}, nil
}

// IsLocalEnvFile reports an env file that holds this machine's secrets and
// must not be committed. In a project that ignores .env.local, .env and
// .env.<name> are committed defaults: only the .local files are private, and
// the defaults are scanned like any other file.
func (s *Scanner) IsLocalEnvFile(p string) bool {
	if !IsEnvFile(p) {
		return false
	}
	return !s.envDefaults || strings.Contains(path.Base(p), ".local")
}

// generatedFile reports lockfiles, checksums, and minified or source-map
// files: they are full of high-entropy strings that are not secrets, so only
// the provider rules (keys with a recognizable format) run on them.
func generatedFile(p string) bool {
	switch path.Base(p) {
	case "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb", "go.sum", "Cargo.lock":
		return true
	}
	return strings.HasSuffix(p, ".min.js") || strings.HasSuffix(p, ".map")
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
	// Real env files are where secrets belong; committing one is caught
	// separately (see IsEnvFile).
	committedEnv := IsEnvFile(name) && !s.IsLocalEnvFile(name)
	if IsEnvFile(name) && !committedEnv || isBinary(content) {
		return nil
	}
	if generatedFile(name) {
		return s.scan(name, content, providerRules())
	}
	// Committed development and test defaults hold throwaway values by design
	// (Symfony generates APP_SECRET in .env.dev and .env.test); only a real
	// provider key there is a leak.
	if committedEnv && devEnvFiles[path.Base(name)] {
		return s.scan(name, content, providerRules())
	}
	// An installed skill is documentation that shows insecure code as
	// counter-examples (`password := "hunter2"`); only a real provider key
	// there is a leak.
	if isSkillDoc(name) {
		return s.scan(name, content, providerRules())
	}
	return s.scan(name, content, Rules)
}

// isSkillDoc reports a Markdown file of an agent skill: .claude/skills/ or
// .agents/skills/, at the root or in a package.
func isSkillDoc(name string) bool {
	if !strings.HasSuffix(name, ".md") {
		return false
	}
	p := "/" + name
	return strings.Contains(p, "/.claude/skills/") || strings.Contains(p, "/.agents/skills/")
}

// devEnvFiles are the committed env defaults for development and tests.
var devEnvFiles = map[string]bool{".env.dev": true, ".env.development": true, ".env.test": true, ".env.testing": true}

func providerRules() []Rule {
	var out []Rule
	for _, r := range Rules {
		if r.Provider {
			out = append(out, r)
		}
	}
	return out
}

// ScanCommand scans a shell command line with the provider rules only:
// variable-name heuristics are too noisy for commands.
func (s *Scanner) ScanCommand(cmd string) []Finding {
	out := s.scan("command", []byte(cmd), providerRules())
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
		if bytes.Contains(line, []byte(InlineAllow)) {
			continue
		}
		provider := false
		seen := map[[2]int]bool{} // rule index and start offset in the line
		for start := 0; ; start += maxLine - lineOverlap {
			win := line[start:min(start+maxLine, len(line))]
			text := string(win)
			lower := asciiLower(text)
			for i := range rules {
				r := &rules[i]
				if !hasKeyword(lower, r.Keywords) {
					continue
				}
				// Rules run provider-first; a line with a provider match does
				// not also report the generic rule for the same value.
				if r.Generic && provider {
					continue
				}
				subject := text
				if r.Fold {
					subject = lower
				}
				for _, m := range matches(r, subject) {
					key := [2]int{i, start + m[2*r.Group]}
					if seen[key] { // found again in the overlap
						continue
					}
					seen[key] = true
					val := text[m[2*r.Group]:m[2*r.Group+1]]
					if !plausible(r, val) || s.allowed(name, r.ID) {
						continue
					}
					provider = provider || r.Provider
					out = append(out, Finding{RuleID: r.ID, Description: r.Description, File: name, Line: lineNo, Redacted: Redact(val)})
				}
			}
			if start+maxLine >= len(line) {
				break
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
