// Package audit is the engine behind `seniorkit audit`: the Check type, a
// bounded parallel runner with deterministic output, scoring, and
// suppressions. Checks live in audit/checks (built in) and
// audit/declarative (from packs); audit/project wires them to a project.
package audit

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/burhon97/senior-kit/cli/internal/detect"
	"github.com/burhon97/senior-kit/cli/internal/scan"
	"github.com/burhon97/senior-kit/cli/internal/state"
)

// Severity of a finding.
type Severity string

// Severities, most severe first.
const (
	Critical Severity = "critical"
	High     Severity = "high"
	Medium   Severity = "medium"
	Low      Severity = "low"
)

// Severities lists every severity, most severe first.
var Severities = []Severity{Critical, High, Medium, Low}

// Weight is the score penalty of one finding at full confidence.
func (s Severity) Weight() float64 {
	switch s {
	case Critical:
		return 25
	case High:
		return 10
	case Medium:
		return 4
	case Low:
		return 1
	}
	return 0
}

// AtLeast reports whether s is as severe as o or more.
func (s Severity) AtLeast(o Severity) bool { return s.rank() <= o.rank() }

func (s Severity) rank() int {
	if i := slices.Index(Severities, s); i >= 0 {
		return i
	}
	return len(Severities)
}

// Category groups checks into the three scores.
type Category string

// Categories.
const (
	AISetup  Category = "ai_setup"
	Security Category = "security"
	Quality  Category = "quality"
)

// Categories lists every category in report order.
var Categories = []Category{Security, AISetup, Quality}

// Meta describes a check. ID is stable: suppressions and CI gates use it.
type Meta struct {
	ID         string
	Category   Category
	Severity   Severity
	Confidence float64 // 0..1; heuristic checks are below 1
	Title      string  // short, also the default finding message
	Fix        string
	// Experimental checks are reported but excluded from the score.
	Experimental bool
	// Source is "core" or the pack id that declares the check.
	Source string
}

// Finding is one issue. It never carries source code: only a location and
// a fixed message, so reports are safe to upload.
type Finding struct {
	CheckID      string   `json:"checkId"`
	Category     Category `json:"category"`
	Severity     Severity `json:"severity"`
	Confidence   float64  `json:"confidence"`
	File         string   `json:"file,omitempty"`
	Line         int      `json:"line,omitempty"`
	Message      string   `json:"message"`
	Fix          string   `json:"fix"`
	Experimental bool     `json:"experimental,omitempty"`
	// Fingerprint identifies the finding across runs (see Fingerprint).
	Fingerprint string `json:"fingerprint,omitempty"`
	// BaselineState is set when a baseline was applied: "new" or "unchanged".
	BaselineState BaselineState `json:"baselineState,omitempty"`
}

// Input is what checks read. Everything is read-only.
type Input struct {
	Root   string
	Index  *scan.FileIndex
	Facets detect.Facets
	// Packs are the applied pack ids.
	Packs []string
	// State is the last init/update run, nil when SeniorKit was never run.
	State *state.State
	// Workspaces are a monorepo's packages (see detect.Result).
	Workspaces []detect.Workspace

	memo sync.Map // key -> *memoEntry
}

type memoEntry struct {
	once sync.Once
	v    any
}

// Memo computes fn once per key and input, for work several checks share
// (e.g. parsing every Go file). Safe for concurrent use.
func (in *Input) Memo(key string, fn func() any) any {
	e, _ := in.memo.LoadOrStore(key, &memoEntry{})
	m := e.(*memoEntry)
	m.once.Do(func() { m.v = fn() })
	return m.v
}

// HasPack reports whether pack id applies to the project.
func (in *Input) HasPack(id string) bool { return slices.Contains(in.Packs, id) }

// Scope is one package of the project: the whole project, or one workspace
// of a monorepo with an index relative to its directory.
type Scope struct {
	Dir    string // "" for the root
	Index  *scan.FileIndex
	Packs  []string
	Facets detect.Facets
}

// Path turns a path relative to the scope into one relative to the root.
// An empty path (a finding about the whole package) becomes the directory.
func (s Scope) Path(p string) string {
	switch {
	case s.Dir == "":
		return p
	case p == "":
		return s.Dir
	}
	return s.Dir + "/" + p
}

// HasPack reports whether pack id applies to the scope.
func (s Scope) HasPack(id string) bool { return slices.Contains(s.Packs, id) }

// Scopes lists the packages that manifest checks inspect one by one.
func (in *Input) Scopes() []Scope {
	return in.Memo("scopes", func() any {
		if len(in.Workspaces) == 0 {
			return []Scope{{Index: in.Index, Packs: in.Packs, Facets: in.Facets}}
		}
		out := make([]Scope, 0, len(in.Workspaces))
		for _, w := range in.Workspaces {
			idx := in.Index
			if w.Dir != "" {
				sub, err := in.Index.Sub(w.Dir)
				if err != nil {
					continue // detection already read it; it cannot fail now
				}
				idx = sub
			}
			out = append(out, Scope{Dir: w.Dir, Index: idx, Packs: w.Packs, Facets: w.Facets})
		}
		return out
	}).([]Scope)
}

// Check is one audit check.
type Check struct {
	Meta
	// Applies gates the check on the project (nil: always).
	Applies func(*Input) bool
	Run     func(context.Context, *Input) ([]Finding, error)
}

// Finding returns a finding of this check with the default message.
func (c *Check) Finding(file string, line int) Finding {
	return c.FindingMsg(file, line, c.Title)
}

// FindingMsg returns a finding of this check with a custom message.
func (c *Check) FindingMsg(file string, line int, msg string) Finding {
	return Finding{
		CheckID: c.ID, Category: c.Category, Severity: c.Severity, Confidence: c.Confidence,
		File: file, Line: line, Message: msg, Fix: c.Fix, Experimental: c.Experimental,
	}
}

// Validate rejects malformed check metadata.
func (m Meta) Validate() error {
	switch {
	case m.ID == "" || strings.ToLower(m.ID) != m.ID || !strings.Contains(m.ID, "."):
		return fmt.Errorf("check id %q: want lowercase <area>.<name>", m.ID)
	case !slices.Contains(Categories, m.Category):
		return fmt.Errorf("check %s: unknown category %q", m.ID, m.Category)
	case m.Severity.rank() == len(Severities):
		return fmt.Errorf("check %s: unknown severity %q", m.ID, m.Severity)
	case m.Confidence <= 0 || m.Confidence > 1:
		return fmt.Errorf("check %s: confidence %v not in (0, 1]", m.ID, m.Confidence)
	case m.Title == "" || m.Fix == "":
		return fmt.Errorf("check %s: title and fix are required", m.ID)
	}
	return nil
}

// Result is the outcome of running checks.
type Result struct {
	Findings []Finding
	// Ran lists the checks that applied, sorted by id.
	Ran []Meta
	// Errors are checks that failed to run; the rest of the audit stands.
	Errors []error
}

// Run runs every applicable check with at most workers in parallel. The
// result is deterministic regardless of scheduling. It returns ctx.Err()
// when cancelled.
func Run(ctx context.Context, in *Input, checks []*Check, workers int) (*Result, error) {
	if workers < 1 {
		workers = 1
	}
	var todo []*Check
	for _, c := range checks {
		if c.Applies == nil || c.Applies(in) {
			todo = append(todo, c)
		}
	}

	res := &Result{}
	var mu sync.Mutex
	jobs := make(chan *Check)
	var wg sync.WaitGroup
	for range min(workers, len(todo)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for c := range jobs {
				fs, err := c.Run(ctx, in)
				mu.Lock()
				if err != nil && ctx.Err() == nil {
					res.Errors = append(res.Errors, fmt.Errorf("%s: %w", c.ID, err))
				}
				res.Findings = append(res.Findings, fs...)
				res.Ran = append(res.Ran, c.Meta)
				mu.Unlock()
			}
		}()
	}
feed:
	for _, c := range todo {
		select {
		case jobs <- c:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	SortFindings(res.Findings)
	slices.SortFunc(res.Ran, func(a, b Meta) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(res.Errors, func(a, b error) int { return cmp.Compare(a.Error(), b.Error()) })
	return res, nil
}

// SortFindings orders findings by severity, check id, file, and line.
func SortFindings(fs []Finding) {
	slices.SortFunc(fs, func(a, b Finding) int {
		return cmp.Or(
			cmp.Compare(a.Severity.rank(), b.Severity.rank()),
			cmp.Compare(a.CheckID, b.CheckID),
			cmp.Compare(a.File, b.File),
			cmp.Compare(a.Line, b.Line),
			cmp.Compare(a.Message, b.Message),
		)
	})
}
