package run

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/burhon97/senior-kit/cli/internal/codemap"
)

// MapReport says whether this run had a code map, and from where. Nothing
// here is a guess presented as measured: Files and CodeTokens describe the
// map, and each task's Context says what its prompt got from it.
type MapReport struct {
	Source     string `json:"source,omitempty"`    // "graphify", or empty without a map
	Version    string `json:"version,omitempty"`   // Graphify's version
	Commit     string `json:"commit,omitempty"`    // the commit the current map shows
	Files      int    `json:"files,omitempty"`     // code files it covers
	CodeTokens int64  `json:"codeTokens,omitzero"` // about how many tokens those files hold
	Builds     int    `json:"builds,omitempty"`    // maps built or updated this run
	Reused     int    `json:"reused,omitempty"`    // times a cached map was still current
	Lookups    int    `json:"lookups,omitempty"`   // task context packages made
	Fallback   string `json:"fallback,omitempty"`  // why the agents explore without a map
}

// ContextUse is what one task's prompt got from the code map.
type ContextUse struct {
	Commit  string `json:"commit"`
	Files   int    `json:"files"`
	Tokens  int    `json:"tokens"` // about how many prompt tokens it added
	Dropped int    `json:"dropped,omitempty"`
	Note    string `json:"note,omitempty"`
}

// codeMap returns the map of the commit the next task starts from, building
// or updating it when the branch moved (each merge moves it). Without
// Graphify, or when it fails, it returns nil and the report says why: the
// agents then explore the code as before.
func (r *runner) codeMap(ctx context.Context) *codemap.Map {
	if r.report.Map == nil {
		r.report.Map = &MapReport{}
	}
	rep := r.report.Map
	if !r.mapCfg.On() {
		rep.Fallback = "turned off in " + codemap.ConfigPath
		return nil
	}
	head, err := r.repo.head(ctx)
	if err != nil {
		rep.Fallback = "could not read the branch's commit"
		return nil
	}
	if r.cmap != nil && r.cmap.Commit == head {
		return r.cmap
	}
	if r.mapFailed == head {
		return nil // it failed for this commit already; do not retry every task
	}
	gitDir, err := r.repo.gitDir(ctx)
	if err != nil {
		rep.Fallback = "could not find the repository's git folder"
		return nil
	}
	b := codemap.Builder{Bin: r.opts.Graphify, CacheDir: r.opts.CacheDir}
	m, err := b.Build(ctx, r.repo.Root, gitDir, head)
	if err != nil {
		r.mapFailed, r.cmap = head, nil
		rep.Source, rep.Fallback = "", err.Error()
		fmt.Fprintf(r.opts.Progress, "code map: not used (%s); the agents explore the code themselves\n", err)
		return nil
	}
	if m.Reused {
		rep.Reused++
	} else {
		rep.Builds++
	}
	r.cmap = m
	rep.Source, rep.Version, rep.Commit, rep.Fallback = "graphify", m.Version, head, ""
	rep.Files, rep.CodeTokens = m.Files, m.Tokens
	return m
}

// taskContext is the code map context for one task, or "" without one. It
// is computed per task, so each agent gets only what its task touches.
func (r *runner) taskContext(ctx context.Context, t Task, run *TaskRun) (string, *codemap.Map) {
	m := r.codeMap(ctx)
	if m == nil {
		return "", nil
	}
	pkg := m.Select(codemap.Query{Text: taskQuery(t), Budget: r.mapCfg.Budget, MaxFiles: r.mapCfg.MaxFiles})
	r.report.Map.Lookups++
	run.Context = &ContextUse{Commit: pkg.Commit, Files: len(pkg.Files), Tokens: pkg.Tokens, Dropped: pkg.Dropped, Note: pkg.Note}
	return pkg.Render(), m
}

// planFieldRe drops a task's bookkeeping lines (size, area, dependencies,
// model) so only what it is about is looked up.
var planFieldRe = regexp.MustCompile(`(?mi)^\s*[-*]?\s*\**(Depends on|Size|Model)\**\s*:.*$`)

func taskQuery(t Task) string {
	// The first line is the task's own (- [ ] **T-1** Title): the title is
	// already in the query, and the id is not a word of the code.
	_, body, _ := strings.Cut(t.text, "\n")
	text := planFieldRe.ReplaceAllString(body, "")
	return strings.Join([]string{t.Title, t.Area, text}, "\n")
}

// mapEnv lets `seniorkit context` in the task's session read the same map
// without building one (Codex's sandbox cannot write the cache).
func mapEnv(m *codemap.Map) []string {
	if m == nil {
		return nil
	}
	return []string{"SENIORKIT_MAP=" + filepath.Clean(m.Path), "SENIORKIT_MAP_COMMIT=" + m.Commit}
}
