package codemap

import (
	"fmt"
	"math"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Roles of a file in a context package, in the order they are kept when
// the budget is tight.
const (
	RoleTask   = "task"    // matches the task itself
	RoleUses   = "uses"    // a file the task's files depend on
	RoleUsedBy = "used-by" // a file that depends on the task's files
	RoleTest   = "test"    // a test of the task's files
)

var roleOrder = map[string]int{RoleTask: 0, RoleUses: 1, RoleUsedBy: 2, RoleTest: 3}

// File is one file in a context package.
type File struct {
	Path    string   `json:"path"`
	Role    string   `json:"role"`
	Symbols []string `json:"symbols,omitempty"` // "Name L12"
	Via     []string `json:"via,omitempty"`     // the task files it is linked to
	Matches []string `json:"matches,omitempty"` // the task words it matches
}

// Package is the context one task's agent gets from the map.
type Package struct {
	Commit  string   `json:"commit"`
	Terms   []string `json:"terms"`
	Files   []File   `json:"files"`
	Tokens  int      `json:"tokens"`            // about how many tokens Render adds to the prompt
	Dropped int      `json:"dropped,omitempty"` // linked files left out to keep to the budget
	Note    string   `json:"note,omitempty"`    // why it is empty or partial
}

// Query is what to look for.
type Query struct {
	Text     string // the task: title, why, done-when, area; or an agent's question
	Budget   int    // tokens for the rendered package; default 1500
	MaxFiles int    // task files at most; default 6
}

// DefaultBudget is the context budget when none is configured.
const DefaultBudget = 1500

// stop words are too common in task text to point at code.
var stop = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "that": true, "this": true, "from": true, "into": true, "when": true,
	"shows": true, "show": true, "has": true, "have": true, "are": true, "can": true, "not": true, "all": true, "each": true,
	"new": true, "add": true, "make": true, "use": true, "uses": true, "user": true, "users": true, "should": true, "must": true,
	"done": true, "why": true, "after": true, "before": true, "only": true, "they": true, "their": true, "them": true, "its": true,
	"one": true, "two": true, "three": true, "want": true, "without": true, "nothing": true,
	"anywhere": true, "there": true, "what": true, "which": true, "who": true, "how": true, "same": true, "few": true, "short": true,
	"site": true, "style": true, "via": true, "any": true, "every": true, "set": true, "get": true, "you": true, "our": true,
}

var wordRe = regexp.MustCompile(`[A-Za-z][A-Za-z0-9]*`)
var camelRe = regexp.MustCompile(`[A-Z]+(?:[a-z0-9]+)?|[a-z0-9]+`)

// terms splits text into lower-case search words: camelCase and snake_case
// parts, three letters or more, without stop words, plural "s" folded.
func terms(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, w := range wordRe.FindAllString(text, -1) {
		for _, p := range camelRe.FindAllString(w, -1) {
			t := fold(strings.ToLower(p))
			if len(t) < 3 || stop[t] || seen[t] {
				continue
			}
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

func fold(t string) string {
	switch {
	case len(t) > 4 && strings.HasSuffix(t, "ies"):
		return t[:len(t)-3] + "y"
	case len(t) > 3 && strings.HasSuffix(t, "s") && !strings.HasSuffix(t, "ss"):
		return t[:len(t)-1]
	}
	return t
}

var testRe = regexp.MustCompile(`(?i)(^|/)(tests?|__tests__|spec|e2e)/|[._-](test|spec)\.[a-z]+$|_test\.go$|^test_.*\.py$`)

// IsTest reports a test file by its path.
func IsTest(p string) bool { return testRe.MatchString(p) || testRe.MatchString(path.Base(p)) }

// fileInfo is what the selection knows about one file.
type fileInfo struct {
	path    string
	symbols []Node
	words   map[string]bool // from its path and its symbols' names
	pathW   map[string]bool // from its path only
}

// Select finds the files a task needs: the files whose path or symbols
// match the task's words (weighted by how rare each word is in the code,
// so a word every file shares counts for nothing), then the files they
// import or call, the files that use them, and their tests. Package names
// (react, next, ...) are not files and are never followed, so a shared
// library does not pull in the whole project.
func (m *Map) Select(q Query) Package {
	pkg := Package{Terms: terms(q.Text)}
	if m == nil || m.Graph == nil || len(m.Graph.Nodes) == 0 {
		pkg.Note = "the code map is empty"
		return pkg
	}
	pkg.Commit = m.Commit
	if q.Budget <= 0 {
		q.Budget = DefaultBudget
	}
	if q.MaxFiles <= 0 {
		q.MaxFiles = 6
	}
	if len(pkg.Terms) == 0 {
		pkg.Note = "the task has no words to look up"
		return pkg
	}
	g := m.Graph
	files := map[string]*fileInfo{}
	fileOf := make(map[string]string, len(g.Nodes))
	for _, n := range g.Nodes {
		if n.File == "" || strings.HasPrefix(n.ID, "ref_") || !isCode(n.File) {
			continue
		}
		fileOf[n.ID] = n.File
		f := files[n.File]
		if f == nil {
			f = &fileInfo{path: n.File, words: map[string]bool{}, pathW: map[string]bool{}}
			for _, t := range terms(strings.TrimSuffix(n.File, path.Ext(n.File))) {
				f.words[t], f.pathW[t] = true, true
			}
			files[n.File] = f
		}
		// The file's own node (labelled page.tsx or contact/page.tsx) is not a symbol.
		if n.Label != "" && n.Label != n.File && !strings.HasSuffix(n.File, "/"+n.Label) {
			f.symbols = append(f.symbols, n)
			for _, t := range terms(n.Label) {
				f.words[t] = true
			}
		}
	}
	if len(files) == 0 {
		pkg.Note = "the code map has no code files"
		return pkg
	}
	// How strongly each task word matches each file: the same word counts
	// fully, a word the other starts with (nav for navigation, auth for
	// authentication) half; a match in the path counts twice.
	strength := map[string]map[string]float64{}
	df := map[string]int{}
	for _, t := range pkg.Terms {
		strength[t] = map[string]float64{}
		for p, f := range files {
			if m := match(f, t); m > 0 {
				strength[t][p] = m
				df[t]++
			}
		}
	}
	// How rare each word is: a word in most files (page, app, index) does not
	// point at any of them, so it counts only when no other word matches.
	common := func(t string) bool { return len(files) >= 4 && df[t]*2 >= len(files) }
	useful := 0
	for _, t := range pkg.Terms {
		if df[t] > 0 && !common(t) {
			useful++
		}
	}
	idf := func(t string) float64 { return math.Log(float64(len(files)+1) / float64(df[t]+1)) }
	type scored struct {
		f       *fileInfo
		score   float64
		matches []string
	}
	var ranked []scored
	for _, f := range files {
		s := scored{f: f}
		for _, t := range pkg.Terms {
			m := strength[t][f.path]
			if m == 0 || (useful > 0 && common(t)) {
				continue
			}
			s.score += m * idf(t)
			s.matches = append(s.matches, t)
		}
		if s.score > 0 && !IsTest(f.path) {
			ranked = append(ranked, s)
		}
	}
	if len(ranked) == 0 {
		pkg.Note = "no file in the code map matches the task's words"
		return pkg
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		return ranked[i].f.path < ranked[j].f.path
	})
	top := ranked[0].score
	chosen := map[string]*File{}
	var order []string
	add := func(p, role string) *File {
		if f, ok := chosen[p]; ok {
			return f
		}
		f := &File{Path: p, Role: role}
		chosen[p] = f
		order = append(order, p)
		return f
	}
	for _, s := range ranked {
		if len(order) >= q.MaxFiles || s.score < top/2 {
			break
		}
		f := add(s.f.path, RoleTask)
		f.Matches = s.matches
		f.Symbols = symbolList(s.f.symbols, pkg.Terms, 6)
	}
	seeds := slices.Clone(order)
	isSeed := func(p string) bool { return slices.Contains(seeds, p) }
	link := func(p, role, via string) {
		f := add(p, role)
		if f.Role == RoleTask {
			return
		}
		if roleOrder[role] < roleOrder[f.Role] {
			f.Role = role
		}
		if !slices.Contains(f.Via, via) {
			f.Via = append(f.Via, via)
		}
	}
	for _, e := range g.Edges {
		from, to := fileOf[e.Source], fileOf[e.Target]
		if from == "" || to == "" || from == to {
			continue
		}
		switch {
		case isSeed(from) && !isSeed(to):
			link(to, RoleUses, from)
		case isSeed(to) && !isSeed(from):
			role := RoleUsedBy
			if IsTest(from) {
				role = RoleTest
			}
			link(from, role, to)
		}
	}
	// Tests named after a task file, even when the map has no edge to them.
	for p := range files {
		if !IsTest(p) || chosen[p] != nil {
			continue
		}
		for _, s := range seeds {
			if stem(p) == stem(s) {
				link(p, RoleTest, s)
			}
		}
	}
	for _, p := range order {
		f := chosen[p]
		slices.Sort(f.Via)
		pkg.Files = append(pkg.Files, *f)
	}
	sort.SliceStable(pkg.Files, func(i, j int) bool {
		a, b := pkg.Files[i], pkg.Files[j]
		if roleOrder[a.Role] != roleOrder[b.Role] {
			return roleOrder[a.Role] < roleOrder[b.Role]
		}
		if a.Role == RoleTask {
			return false // keep the score order
		}
		if len(a.Via) != len(b.Via) {
			return len(a.Via) > len(b.Via)
		}
		return a.Path < b.Path
	})
	pkg.fit(q.Budget)
	return pkg
}

// fit keeps the package within budget tokens: the task's own files always
// stay (with fewer symbols when tight); linked files are kept by role, then
// by how many task files they link to, and the rest are counted as dropped.
func (p *Package) fit(budget int) {
	var kept []File
	used := tokens(header(p))
	for _, f := range p.Files {
		cost := tokens(line(f))
		if f.Role == RoleTask {
			if used+cost > budget && len(f.Symbols) > 2 {
				f.Symbols = f.Symbols[:2]
				cost = tokens(line(f))
			}
			kept = append(kept, f)
			used += cost
			continue
		}
		if used+cost > budget {
			p.Dropped++
			continue
		}
		kept = append(kept, f)
		used += cost
	}
	p.Files = kept
	p.Tokens = used
	if p.Dropped > 0 {
		p.Note = fmt.Sprintf("%d linked files left out to stay within %d tokens", p.Dropped, budget)
	}
}

// symbolList names a file's symbols, the ones matching the task first.
func symbolList(nodes []Node, ts []string, limit int) []string {
	type sym struct {
		text  string
		match bool
	}
	var out []sym
	seen := map[string]bool{}
	for _, n := range nodes {
		text := n.Label
		if n.Location != "" {
			text += " " + n.Location
		}
		if seen[text] {
			continue
		}
		seen[text] = true
		match := false
		for _, t := range terms(n.Label) {
			if slices.Contains(ts, t) {
				match = true
			}
		}
		out = append(out, sym{text, match})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].match && !out[j].match })
	var names []string
	for i, s := range out {
		if i == limit {
			break
		}
		names = append(names, s.text)
	}
	return names
}

// match is how strongly task word t matches file f: 2 or 1 for the word in
// its path or its symbols, half that when one word starts the other (each
// at least three letters), 0 for no match.
func match(f *fileInfo, t string) float64 {
	if f.pathW[t] {
		return 2
	}
	if f.words[t] {
		return 1
	}
	best := 0.0
	for w := range f.words {
		if w == t || (!strings.HasPrefix(t, w) && !strings.HasPrefix(w, t)) {
			continue
		}
		m := 0.5
		if f.pathW[w] {
			m = 1
		}
		best = max(best, m)
	}
	return best
}

func stem(p string) string {
	b := path.Base(p)
	b = strings.TrimSuffix(b, path.Ext(b))
	for _, s := range []string{".test", ".spec", "_test", "-test"} {
		b = strings.TrimSuffix(b, s)
	}
	return strings.TrimPrefix(b, "test_")
}

// Render writes the package as compact prompt text. It is only names and
// paths from the code, so the prompt marks it as data.
func (p Package) Render() string {
	if len(p.Files) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(header(&p))
	for _, f := range p.Files {
		b.WriteString(line(f))
	}
	if p.Dropped > 0 {
		fmt.Fprintf(&b, "(%d more linked files left out; ask `seniorkit context` for them)\n", p.Dropped)
	}
	return b.String()
}

func header(p *Package) string {
	return fmt.Sprintf("Code map of commit %s, looked up for: %s\n", short(p.Commit), strings.Join(p.Terms, ", "))
}

var roleText = map[string]string{RoleTask: "", RoleUses: "used by the task's files", RoleUsedBy: "uses the task's files", RoleTest: "tests them"}

func line(f File) string {
	var b strings.Builder
	fmt.Fprintf(&b, "- `%s`", f.Path)
	if f.Role == RoleTask {
		if len(f.Symbols) > 0 {
			fmt.Fprintf(&b, ": %s", strings.Join(f.Symbols, ", "))
		}
	} else {
		fmt.Fprintf(&b, " (%s", roleText[f.Role])
		if len(f.Via) > 0 {
			via := make([]string, len(f.Via))
			for i, v := range f.Via {
				via[i] = path.Base(v)
			}
			fmt.Fprintf(&b, ": %s", strings.Join(via, ", "))
		}
		b.WriteString(")")
	}
	b.WriteString("\n")
	return b.String()
}

// tokens estimates the tokens of prompt text: about four characters each.
func tokens(s string) int { return (len(s) + 3) / 4 }
