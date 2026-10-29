// Package detect evaluates the declarative detection rules of every pack
// against a FileIndex and produces the project's facets.
package detect

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/burhon97/senior-kit/cli/internal/pack"
	"github.com/burhon97/senior-kit/cli/internal/scan"
)

const (
	// contentReadLimit bounds how much of each file content_regex reads.
	contentReadLimit = 64 << 10
	// contentMaxFiles bounds how many files one content_regex inspects.
	contentMaxFiles = 500
	// maxEvidence bounds the evidence paths kept per facet value.
	maxEvidence = 3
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
	Packs  []PackRef `json:"packs"`
	Facets Facets    `json:"facets"`
	// Evidence maps "facet=value" to the files that produced it.
	Evidence map[string][]string `json:"evidence"`
}

// Detect runs every pack's rules against idx. A pack contributes facets only
// when one of its applies conditions matches.
func Detect(idx *scan.FileIndex, packs []*pack.Pack) (*Result, error) {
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
	case c.Glob != "":
		if hits := e.idx.Glob(c.Glob); len(hits) > 0 {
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
		files := e.idx.Glob(c.ContentRegex.Files)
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
