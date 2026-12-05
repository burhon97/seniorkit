// Package detect evaluates the declarative detection rules of every pack
// against a FileIndex and produces the project's facets.
package detect

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/burhon97/seniorkit/cli/internal/pack"
	"github.com/burhon97/seniorkit/cli/internal/scan"
)

const (
	// contentReadLimit bounds how much of each file content_regex reads.
	contentReadLimit = 64 << 10
	// contentMaxFiles bounds how many files one content_regex inspects.
	contentMaxFiles = 500
	// maxEvidence bounds the evidence paths kept per facet value.
	maxEvidence = 3
	// rootRelative marks workspace evidence found at the repository root.
	rootRelative = "/"
)

// Facets maps a facet name to its sorted, de-duplicated values.
type Facets map[string][]string

// Has reports whether facet contains value.
func (f Facets) Has(facet, value string) bool {
	return slices.Contains(f[facet], value)
}

// PackRef identifies an applied pack.
type PackRef struct {
	ID      string `json:"id"`
	Version string `json:"version"`
}

// Result is the outcome of detection.
type Result struct {
	// Packs and Facets cover the whole project; in a monorepo, the union of
	// its workspaces.
	Packs  []PackRef `json:"packs"`
	Facets Facets    `json:"facets"`
	// Evidence maps "facet=value" to the files that produced it.
	Evidence map[string][]string `json:"evidence"`
	// Workspaces is set only for a monorepo: each package (and the root,
	// when a pack applies there) with its own packs and facets.
	Workspaces []Workspace `json:"workspaces,omitempty"`
}

// Workspace is one detected package of a monorepo. Dir is "" for the root.
type Workspace struct {
	Dir       string   `json:"dir"`
	Packs     []string `json:"packs"`
	Facets    Facets   `json:"facets"`
	GoVersion string   `json:"goVersion,omitempty"`
}

// Detect runs every pack's rules against idx and, in a monorepo, against
// each workspace package with paths relative to it.
func Detect(idx *scan.FileIndex, packs []*pack.Pack) (*Result, error) {
	res, err := detectOne(idx, packs)
	if err != nil || len(idx.Workspaces) == 0 {
		return res, err
	}
	var wss []Workspace
	// The root's own stack comes from the files outside every package: a
	// pattern such as */src/main/java/** must not give the root the stack
	// of backend/.
	outside, err := idx.Outside()
	if err != nil {
		return nil, err
	}
	own, err := detectOne(outside, packs)
	if err != nil {
		return nil, err
	}
	root, err := rootIsWorkspace(idx, packs, own)
	if err != nil {
		return nil, err
	}
	if root {
		wss = append(wss, workspaceOf("", own, outside))
	}
	for _, dir := range idx.Workspaces {
		sub, err := idx.Sub(dir)
		if err != nil {
			return nil, err
		}
		r, err := detectOne(sub, packs)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", dir, err)
		}
		if len(r.Packs) == 0 {
			continue
		}
		wss = append(wss, workspaceOf(dir, r, sub))
		for _, p := range r.Packs {
			if !slices.Contains(res.Packs, p) {
				res.Packs = append(res.Packs, p)
			}
		}
		for f, vs := range r.Facets {
			res.Facets[f] = append(res.Facets[f], vs...)
		}
		for k, ev := range r.Evidence {
			for _, e := range ev {
				if rest, ok := strings.CutPrefix(e, rootRelative); ok {
					res.Evidence[k] = append(res.Evidence[k], rest)
				} else {
					res.Evidence[k] = append(res.Evidence[k], dir+"/"+e)
				}
			}
		}
	}
	// Only the root matched: an ordinary single-package project.
	if len(wss) == 0 || len(wss) == 1 && wss[0].Dir == "" {
		return res, nil
	}
	res.Workspaces = wss
	slices.SortStableFunc(res.Packs, func(a, b PackRef) int {
		return slices.IndexFunc(packs, func(p *pack.Pack) bool { return p.ID == a.ID }) -
			slices.IndexFunc(packs, func(p *pack.Pack) bool { return p.ID == b.ID })
	})
	res.normalize()
	return res, nil
}

// rootIsWorkspace reports whether the monorepo root is a package of its own:
// a stack pack applies to its own files (own, detected outside every
// package), or an add-on pack (shell, SQL) matches files
// outside every workspace and outside .github/. An add-on that only sees api/migrations/*.sql
// belongs to api/, not the root.
func rootIsWorkspace(idx *scan.FileIndex, packs []*pack.Pack, res *Result) (bool, error) {
	var addons []*pack.Pack
	for _, ref := range res.Packs {
		i := slices.IndexFunc(packs, func(p *pack.Pack) bool { return p.ID == ref.ID })
		if i < 0 || !packs[i].Addon {
			return true, nil
		}
		addons = append(addons, packs[i])
	}
	if len(addons) == 0 {
		return false, nil
	}
	// Every monorepo keeps its workflows in the root .github/; they do not
	// make the root a package (the GitHub Actions checks run repo-wide).
	outside, err := idx.Outside(".github")
	if err != nil {
		return false, err
	}
	r, err := detectOne(outside, addons)
	if err != nil {
		return false, err
	}
	return len(r.Packs) > 0, nil
}

func workspaceOf(dir string, r *Result, idx *scan.FileIndex) Workspace {
	w := Workspace{Dir: dir, Facets: Facets{}}
	for _, p := range r.Packs {
		w.Packs = append(w.Packs, p.ID)
	}
	for f, vs := range r.Facets {
		w.Facets[f] = slices.Clone(vs)
	}
	if gm := idx.Manifests.GoMod; gm != nil {
		w.GoVersion = gm.GoVersion
	}
	return w
}

// fixtureDirs hold sample projects for a project's own tests; their build
// files are not the project's stack (SeniorKit's own Kotlin fixtures must not
// make it a Kotlin project).
var fixtureDirs = []string{"testdata", "fixtures", "__fixtures__"}

// projectFiles drops, for a pattern that searches subdirectories (**), the
// files inside test fixture directories. A pattern naming a fixture
// directory itself keeps them.
func projectFiles(files []string, pattern string) []string {
	if !strings.Contains(pattern, "**") || slices.ContainsFunc(fixtureDirs, func(d string) bool { return strings.Contains(pattern, d) }) {
		return files
	}
	return slices.DeleteFunc(files, func(f string) bool {
		for _, d := range fixtureDirs {
			if strings.HasPrefix(f, d+"/") || strings.Contains(f, "/"+d+"/") {
				return true
			}
		}
		return false
	})
}

// detectOne runs every pack's rules against idx. A pack contributes facets
// only when one of its applies conditions matches.
func detectOne(idx *scan.FileIndex, packs []*pack.Pack) (*Result, error) {
	e := &evaluator{idx: idx, jsonCache: map[string]any{}}
	res := &Result{Packs: []PackRef{}, Facets: Facets{}, Evidence: map[string][]string{}}

	for _, p := range packs {
		applies := false
		for _, c := range p.Detect.Applies {
			m, err := e.eval(c)
			if err != nil {
				return nil, fmt.Errorf("pack %s: %w", p.ID, err)
			}
			if m.ok {
				applies = true
				break
			}
		}
		for _, c := range p.Detect.Unless {
			if !applies {
				break
			}
			m, err := e.eval(c)
			if err != nil {
				return nil, fmt.Errorf("pack %s: %w", p.ID, err)
			}
			if m.ok {
				applies = false
			}
		}
		if !applies {
			continue
		}
		res.Packs = append(res.Packs, PackRef{ID: p.ID, Version: p.Version})

		for _, fr := range p.Detect.Facets {
			for _, c := range fr.Any {
				m, err := e.eval(c)
				if err != nil {
					return nil, fmt.Errorf("pack %s facet %s: %w", p.ID, fr.Facet, err)
				}
				if !m.ok {
					continue
				}
				values := m.values
				if fr.Value != "" {
					values = []string{fr.Value}
				}
				for _, v := range values {
					res.add(fr.Facet, v, m.evidence)
				}
				break
			}
		}
	}
	res.normalize()
	return res, nil
}

func (r *Result) add(facet, value string, evidence []string) {
	r.Facets[facet] = append(r.Facets[facet], value)
	key := facet + "=" + value
	r.Evidence[key] = append(r.Evidence[key], evidence...)
}

func (r *Result) normalize() {
	for k, v := range r.Facets {
		sort.Strings(v)
		r.Facets[k] = slices.Compact(v)
	}
	for k, v := range r.Evidence {
		sort.Strings(v)
		v = slices.Compact(v)
		if len(v) > maxEvidence {
			v = v[:maxEvidence]
		}
		r.Evidence[k] = v
	}
}

type match struct {
	ok       bool
	evidence []string
	values   []string // json_keys only
}

type evaluator struct {
	idx       *scan.FileIndex
	jsonCache map[string]any
}

func (e *evaluator) eval(c pack.Condition) (match, error) {
	switch {
	case c.FileExists != "":
		if e.idx.Has(c.FileExists) {
			return match{ok: true, evidence: []string{c.FileExists}}, nil
		}
	case c.ConfigFile != "":
		if e.idx.Has(c.ConfigFile) {
			return match{ok: true, evidence: []string{c.ConfigFile}}, nil
		}
		if p := e.idx.Parent(); p != nil && p.Has(c.ConfigFile) {
			return match{ok: true, evidence: []string{rootRelative + c.ConfigFile}}, nil
		}
	case c.Glob != "":
		if hits := projectFiles(e.idx.Glob(c.Glob), c.Glob); len(hits) > 0 {
			return match{ok: true, evidence: hits}, nil
		}
	case c.GomodRequire != "":
		gm := e.idx.Manifests.GoMod
		if gm == nil {
			return match{}, nil
		}
		for _, r := range gm.Requires {
			if r == c.GomodRequire || strings.HasPrefix(r, c.GomodRequire+"/") {
				return match{ok: true, evidence: []string{"go.mod"}}, nil
			}
		}
	case c.PyRequire != "":
		if py := e.idx.Manifests.Python; py != nil && py.HasDep(c.PyRequire) {
			return match{ok: true, evidence: py.Sources[:1]}, nil
		}
	case c.JSONPath != nil:
		v, err := e.jsonAt(*c.JSONPath)
		if err != nil {
			return match{}, err
		}
		if v != nil {
			return match{ok: true, evidence: []string{c.JSONPath.File}}, nil
		}
	case c.JSONKeys != nil:
		v, err := e.jsonAt(*c.JSONKeys)
		if err != nil {
			return match{}, err
		}
		obj, ok := v.(map[string]any)
		if !ok || len(obj) == 0 {
			return match{}, nil
		}
		keys := make([]string, 0, len(obj))
		for k := range obj {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return match{ok: true, evidence: []string{c.JSONKeys.File}, values: keys}, nil
	case c.ContentRegex != nil:
		files := projectFiles(e.idx.Glob(c.ContentRegex.Files), c.ContentRegex.Files)
		if len(files) > contentMaxFiles {
			files = files[:contentMaxFiles]
		}
		for _, f := range files {
			data, err := e.idx.Read(f, contentReadLimit)
			if err != nil {
				continue // too large or unreadable: not evidence either way
			}
			if c.Compiled.Match(data) {
				return match{ok: true, evidence: []string{f}}, nil
			}
		}
	default:
		return match{}, fmt.Errorf("condition has no known rule type")
	}
	return match{}, nil
}

// jsonAt returns the value at ref.Path in ref.File, or nil when the file or
// path is absent. A malformed file is an error so detection never guesses.
func (e *evaluator) jsonAt(ref pack.JSONRef) (any, error) {
	doc, ok := e.jsonCache[ref.File]
	if !ok {
		if ref.File == "package.json" && e.idx.Manifests.PackageJSON != nil {
			doc = e.idx.Manifests.PackageJSON.Raw
		} else if e.idx.Has(ref.File) {
			data, err := e.idx.Read(ref.File, 0)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", ref.File, err)
			}
			if err := json.Unmarshal(data, &doc); err != nil {
				return nil, fmt.Errorf("parse %s: %w", ref.File, err)
			}
		}
		e.jsonCache[ref.File] = doc
	}
	cur := doc
	for _, seg := range strings.Split(ref.Path, ".") {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil, nil
		}
		if cur, ok = obj[seg]; !ok {
			return nil, nil
		}
	}
	return cur, nil
}
