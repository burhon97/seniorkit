// Package generate builds the plan behind `seniorkit init` and `update`:
// scan, detect, select rules, render blocks, and merge them into the existing
// files. Building a plan never writes; Apply does, file by file.
package generate

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/burhon97/senior-kit/cli/internal/detect"
	"github.com/burhon97/senior-kit/cli/internal/fsx"
	"github.com/burhon97/senior-kit/cli/internal/merge"
	"github.com/burhon97/senior-kit/cli/internal/model"
	"github.com/burhon97/senior-kit/cli/internal/pack"
	"github.com/burhon97/senior-kit/cli/internal/render"
	"github.com/burhon97/senior-kit/cli/internal/scan"
	"github.com/burhon97/senior-kit/cli/internal/state"
)

// Status summarizes what will happen to one file.
type Status string

// File statuses.
const (
	StatusCreate    Status = "create"
	StatusUpdate    Status = "update"
	StatusUnchanged Status = "unchanged"
	StatusSkipped   Status = "skipped"
)

// FilePlan is the planned change to one managed file.
type FilePlan struct {
	Path    string // relative to the root
	Status  Status
	Reason  string // set when skipped
	Before  []byte // nil when the file does not exist
	After   []byte
	Changes []merge.Change
}

// Pending reports whether applying the plan would write this file.
func (f FilePlan) Pending() bool {
	return f.Status == StatusCreate || f.Status == StatusUpdate
}

// Plan is the full set of planned changes.
type Plan struct {
	Root      string
	Detection *detect.Result
	Files     []FilePlan
	state     *state.State
}

// Options tunes plan building.
type Options struct {
	// Reset maps a file path to block ids whose hand edits may be overwritten.
	Reset map[string][]string
	// ToolVersion is recorded in the state file.
	ToolVersion string
}

// Pending reports whether any file would be written.
func (p *Plan) Pending() bool {
	return slices.ContainsFunc(p.Files, FilePlan.Pending)
}

// Build scans root and plans every managed file. It does not write.
func Build(root string, opts Options) (*Plan, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	packs, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		return nil, fmt.Errorf("load packs: %w", err)
	}
	m, err := model.New(packs)
	if err != nil {
		return nil, fmt.Errorf("build rule model: %w", err)
	}
	idx, err := scan.Scan(abs)
	if err != nil {
		return nil, err
	}
	det, err := detect.Detect(idx, packs)
	if err != nil {
		return nil, err
	}
	st, err := state.Load(abs)
	if err != nil {
		return nil, err
	}

	plan := &Plan{Root: abs, Detection: det, state: st}
	if len(det.Packs) == 0 {
		return plan, nil
	}

	applied := make([]string, len(det.Packs))
	for i, p := range det.Packs {
		applied[i] = p.ID
	}
	data := model.Data{Facets: det.Facets}
	if gm := idx.Manifests.GoMod; gm != nil {
		data.GoVersion = gm.GoVersion
	}

	for _, t := range render.Targets {
		fp, err := planFile(abs, t, m.Select(applied, det.Facets, t.Name), data, st, opts)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", t.File, err)
		}
		plan.Files = append(plan.Files, fp)
	}
	st.ToolVersion = opts.ToolVersion
	st.Packs = det.Packs
	st.Facets = det.Facets
	return plan, nil
}

func planFile(root string, t render.Target, rules []*model.Rule, data model.Data, st *state.State, opts Options) (FilePlan, error) {
	fp := FilePlan{Path: t.File}
	abs := filepath.Join(root, t.File)

	// Writing via rename would replace a symlink (e.g. CLAUDE.md -> AGENTS.md)
	// with a regular file, so symlinked targets are left alone.
	link, err := fsx.IsSymlink(abs)
	if err != nil {
		return fp, err
	}
	if link {
		fp.Status, fp.Reason = StatusSkipped, "is a symlink; edit its target instead"
		return fp, nil
	}

	existing, err := os.ReadFile(abs) //nolint:gosec // G304: fixed file name under the root the user chose to scan
	switch {
	case errors.Is(err, fs.ErrNotExist):
		existing = nil
	case err != nil:
		return fp, err
	case existing == nil:
		existing = []byte{} // exists but empty: merge, don't create
	}

	blocks, err := render.Blocks(t, rules, data)
	if err != nil {
		return fp, err
	}
	res, err := merge.Merge(existing, blocks, merge.Options{
		Written: st.Files[t.File].Blocks,
		Reset:   opts.Reset[t.File],
	})
	if err != nil {
		return fp, err
	}
	fp.Before, fp.After, fp.Changes = existing, res.Content, res.Changes
	switch {
	case existing == nil:
		fp.Status = StatusCreate
	case string(existing) != string(res.Content):
		fp.Status = StatusUpdate
	default:
		fp.Status = StatusUnchanged
	}
	return fp, nil
}

// Conflicts returns "file: block" for every hand-edited block that was kept.
func (p *Plan) Conflicts() []string {
	var out []string
	for _, f := range p.Files {
		for _, c := range f.Changes {
			if c.Action == merge.Conflict {
				out = append(out, f.Path+": "+c.ID)
			}
		}
	}
	return out
}

// Apply writes the files for which approve returns true, then the state
// file. It returns the paths written.
func (p *Plan) Apply(approve func(FilePlan) bool) ([]string, error) {
	var written []string
	for _, f := range p.Files {
		if !f.Pending() || !approve(f) {
			continue
		}
		if err := fsx.WriteFileAtomic(filepath.Join(p.Root, f.Path), f.After, 0o644); err != nil {
			return written, err
		}
		written = append(written, f.Path)
		p.state.Files[f.Path] = state.FileInfo{Blocks: owned(f.Changes)}
	}
	if len(written) == 0 {
		return nil, nil
	}
	if err := p.state.Save(p.Root); err != nil {
		return written, fmt.Errorf("save %s: %w", state.Path, err)
	}
	return written, nil
}

// owned returns the block ids SeniorKit is responsible for after a write:
// everything still in the file plus blocks the user deleted on purpose.
func owned(changes []merge.Change) []string {
	var ids []string
	for _, c := range changes {
		if c.Action != merge.Remove {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

// LineCount returns the number of lines in content.
func LineCount(content []byte) int {
	return strings.Count(string(content), "\n")
}
