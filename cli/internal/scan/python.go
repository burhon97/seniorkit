package scan

import (
	"cmp"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// Python is what SeniorKit reads from a Python project's manifests:
// pyproject.toml (PEP 621, PEP 735, Poetry, uv), Pipfile, and requirements
// files at the package root.
type Python struct {
	Name           string
	RequiresPython string
	// Deps and DevDeps are PEP 503-normalized distribution names.
	Deps, DevDeps []string
	// Tools are the [tool.*] tables of pyproject.toml, e.g. "ruff", "uv".
	Tools []string
	// Requirements is true when a requirements file exists, and Pinned when
	// every requirement in those files has an exact version (pip-tools
	// output), so they work as a lockfile.
	Requirements, Pinned bool
	// WorkspaceMembers are the globs of [tool.uv.workspace] members.
	WorkspaceMembers, WorkspaceExclude []string
	// Sources are the manifest files read, in order.
	Sources []string
}

// HasDep reports whether name (any spelling) is a runtime or dev dependency.
func (p *Python) HasDep(name string) bool {
	n := NormalizePyName(name)
	return slices.Contains(p.Deps, n) || slices.Contains(p.DevDeps, n)
}

var (
	pyNameRe      = regexp.MustCompile(`^([A-Za-z0-9](?:[A-Za-z0-9._-]*[A-Za-z0-9])?)`)
	pyNormalizeRe = regexp.MustCompile(`[-_.]+`)
	devReqRe      = regexp.MustCompile(`^(?:requirements[-_.].+|.+[-_.]requirements|requirements/.+)\.txt$`)
)

// NormalizePyName applies PEP 503: lowercase, runs of -_. become one dash.
func NormalizePyName(s string) string {
	return pyNormalizeRe.ReplaceAllString(strings.ToLower(s), "-")
}

// pep508Name returns the normalized distribution name a PEP 508
// requirement starts with, or "".
func pep508Name(req string) string {
	m := pyNameRe.FindString(strings.TrimSpace(req))
	if m == "" {
		return ""
	}
	return NormalizePyName(m)
}

func parsePython(idx *FileIndex) (*Python, error) {
	p := &Python{}
	found := false
	if idx.Has("pyproject.toml") {
		found = true
		if err := p.readPyproject(idx); err != nil {
			return nil, err
		}
	}
	if idx.Has("Pipfile") {
		found = true
		if err := p.readPipfile(idx); err != nil {
			return nil, err
		}
	}
	reqs := reqFiles(idx)
	if len(reqs) > 0 {
		found = true
		p.Requirements, p.Pinned = true, true
	}
	for _, f := range reqs {
		data, err := idx.Read(f, 0)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", f, err)
		}
		names, pinned := parseRequirements(string(data))
		if f == "requirements.txt" {
			p.Deps = append(p.Deps, names...)
		} else {
			p.DevDeps = append(p.DevDeps, names...)
		}
		p.Pinned = p.Pinned && pinned
		p.Sources = append(p.Sources, f)
	}
	if !found {
		return nil, nil
	}
	for _, s := range []*[]string{&p.Deps, &p.DevDeps, &p.Tools} {
		slices.Sort(*s)
		*s = slices.Compact(*s)
	}
	return p, nil
}

// reqFiles lists the requirements files at the package root (and under a
// requirements/ directory), requirements.txt first.
func reqFiles(idx *FileIndex) []string {
	var out []string
	for _, f := range idx.Files() {
		if f.Path == "requirements.txt" || devReqRe.MatchString(f.Path) && strings.Count(f.Path, "/") <= 1 {
			out = append(out, f.Path)
		}
	}
	slices.SortStableFunc(out, func(a, b string) int {
		if a == "requirements.txt" {
			return -1
		}
		if b == "requirements.txt" {
			return 1
		}
		return strings.Compare(a, b)
	})
	return out
}

// parseRequirements reads a pip requirements file. Options (-r, -c, -e,
// --index-url), comments, and blank lines are skipped. pinned is true when
// every requirement uses == or ===, or is a direct URL.
func parseRequirements(src string) (names []string, pinned bool) {
	pinned = true
	src = strings.ReplaceAll(src, "\\\n", " ") // line continuations (--hash lists)
	for _, line := range strings.Split(src, "\n") {
		if i := strings.Index(line, " #"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "-") {
			continue
		}
		name := pep508Name(line)
		if name == "" {
			continue // a bare URL or path: nothing to name
		}
		names = append(names, name)
		spec := line[len(name):]
		if !strings.Contains(spec, "==") && !strings.Contains(spec, "@") {
			pinned = false
		}
	}
	return names, pinned
}

func (p *Python) readPyproject(idx *FileIndex) error {
	data, err := idx.Read("pyproject.toml", 0)
	if err != nil {
		return fmt.Errorf("read pyproject.toml: %w", err)
	}
	var doc struct {
		Project struct {
			Name                 string              `toml:"name"`
			RequiresPython       string              `toml:"requires-python"`
			Dependencies         []string            `toml:"dependencies"`
			OptionalDependencies map[string][]string `toml:"optional-dependencies"`
		} `toml:"project"`
		DependencyGroups map[string][]any `toml:"dependency-groups"`
		Tool             map[string]any   `toml:"tool"`
	}
	if _, err := toml.Decode(string(data), &doc); err != nil {
		return fmt.Errorf("parse pyproject.toml: %w", err)
	}
	p.Sources = append(p.Sources, "pyproject.toml")
	p.Name, p.RequiresPython = doc.Project.Name, doc.Project.RequiresPython
	p.Deps = append(p.Deps, names(doc.Project.Dependencies)...)
	for _, reqs := range doc.Project.OptionalDependencies {
		p.DevDeps = append(p.DevDeps, names(reqs)...)
	}
	for _, group := range doc.DependencyGroups {
		p.DevDeps = append(p.DevDeps, names(strs(group))...) // {include-group = ...} entries are skipped
	}
	for tool := range doc.Tool {
		p.Tools = append(p.Tools, tool)
	}
	if poetry, ok := doc.Tool["poetry"].(map[string]any); ok {
		p.Name = cmp.Or(p.Name, str(poetry["name"]))
		p.Deps = append(p.Deps, keys(poetry["dependencies"])...)
		p.DevDeps = append(p.DevDeps, keys(poetry["dev-dependencies"])...)
		if groups, ok := poetry["group"].(map[string]any); ok {
			for _, g := range groups {
				if gm, ok := g.(map[string]any); ok {
					p.DevDeps = append(p.DevDeps, keys(gm["dependencies"])...)
				}
			}
		}
		if deps, ok := poetry["dependencies"].(map[string]any); ok && p.RequiresPython == "" {
			p.RequiresPython = str(deps["python"])
		}
	}
	if uv, ok := doc.Tool["uv"].(map[string]any); ok {
		p.DevDeps = append(p.DevDeps, names(strs(anySlice(uv["dev-dependencies"])))...)
		if ws, ok := uv["workspace"].(map[string]any); ok {
			p.WorkspaceMembers = strs(anySlice(ws["members"]))
			p.WorkspaceExclude = strs(anySlice(ws["exclude"]))
		}
	}
	return nil
}

func (p *Python) readPipfile(idx *FileIndex) error {
	data, err := idx.Read("Pipfile", 0)
	if err != nil {
		return fmt.Errorf("read Pipfile: %w", err)
	}
	var doc map[string]any
	if _, err := toml.Decode(string(data), &doc); err != nil {
		return fmt.Errorf("parse Pipfile: %w", err)
	}
	p.Sources = append(p.Sources, "Pipfile")
	p.Deps = append(p.Deps, keys(doc["packages"])...)
	p.DevDeps = append(p.DevDeps, keys(doc["dev-packages"])...)
	return nil
}

// DepLine finds the manifest line that declares name: the file and the
// 1-based line, or line 0 when it is declared inline with others.
func (p *Python) DepLine(idx *FileIndex, name string) (string, int) {
	want := NormalizePyName(name)
	for _, f := range p.Sources {
		data, err := idx.Read(f, 0)
		if err != nil {
			continue
		}
		for i, line := range strings.Split(string(data), "\n") {
			if pep508Name(strings.TrimLeft(strings.TrimSpace(line), `"'`)) == want {
				return f, i + 1
			}
		}
	}
	if len(p.Sources) == 0 {
		return "", 0
	}
	return p.Sources[0], 0
}

func names(reqs []string) []string {
	var out []string
	for _, r := range reqs {
		if n := pep508Name(r); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// keys returns the normalized keys of a TOML table, without "python".
func keys(v any) []string {
	m, _ := v.(map[string]any)
	var out []string
	for k := range m {
		if n := NormalizePyName(k); n != "python" {
			out = append(out, n)
		}
	}
	return out
}

func anySlice(v any) []any {
	s, _ := v.([]any)
	return s
}

func strs(vs []any) []string {
	var out []string
	for _, v := range vs {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// pyWorkspaceDirs returns the directories that match uv workspace globs and
// hold a pyproject.toml.
func pyWorkspaceDirs(idx *FileIndex, include, exclude []string) []string {
	var out []string
	for _, f := range idx.files {
		dir, name := path.Split(f.Path)
		dir = strings.TrimSuffix(dir, "/")
		if name != "pyproject.toml" || dir == "" {
			continue
		}
		match := func(g string) bool { return MatchGlob(path.Clean(g), dir) }
		if slices.ContainsFunc(include, match) && !slices.ContainsFunc(exclude, match) {
			out = append(out, dir)
		}
	}
	return out
}
