// Package state reads and writes .seniorkit/state.json: what SeniorKit last
// detected and which managed blocks it wrote to each file. Commit it, so a
// teammate's run knows which blocks were deleted on purpose.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/burhon97/seniorkit/cli/internal/detect"
	"github.com/burhon97/seniorkit/cli/internal/fsx"
)

// Path is the state file location relative to the project root.
const Path = ".seniorkit/state.json"

// SchemaVersion is the current state file format.
const SchemaVersion = 1

// State is the persisted state.
type State struct {
	SchemaVersion int              `json:"schemaVersion"`
	ToolVersion   string           `json:"toolVersion"`
	Packs         []detect.PackRef `json:"packs"`
	Facets        detect.Facets    `json:"facets"`
	// Workspaces are a monorepo's packages; the hooks run each package's
	// checks in its directory.
	Workspaces []detect.Workspace  `json:"workspaces,omitempty"`
	Files      map[string]FileInfo `json:"files"`
	// Hosts are the AI coding tools the project is set up for: claude,
	// codex. Missing in older files, which were set up for Claude Code.
	Hosts []string `json:"hosts,omitempty"`
	// BundledSkills are the fallback skills from SeniorKit's packs the user
	// chose to install (--bundled-skills): names, or "*" for every one that
	// fits the stack. Empty: none, skills come from the web only.
	BundledSkills []string `json:"bundledSkills,omitempty"`
}

// FileInfo records what SeniorKit owns in one file: managed block ids for
// Markdown files with markers, or the content hash for files SeniorKit
// generates whole (agents, skills).
type FileInfo struct {
	Blocks []string `json:"blocks,omitempty"`
	Hash   string   `json:"hash,omitempty"`
	// Removed marks a team member's agent file the user removed with
	// `seniorkit agent remove`: it stays removed, even on a plain
	// `seniorkit init`, until `--reset-block` brings it back.
	Removed bool `json:"removed,omitempty"`
}

// Load reads the state under root. A missing file yields an empty state.
func Load(root string) (*State, error) {
	data, err := os.ReadFile(filepath.Join(root, Path)) //nolint:gosec // G304: fixed path under the project root
	if errors.Is(err, fs.ErrNotExist) {
		return &State{SchemaVersion: SchemaVersion, Files: map[string]FileInfo{}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", Path, err)
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("parse %s: %w (delete it to start over)", Path, err)
	}
	if s.SchemaVersion != SchemaVersion {
		return nil, fmt.Errorf("%s has schemaVersion %d; this seniorkit understands %d", Path, s.SchemaVersion, SchemaVersion)
	}
	if s.Files == nil {
		s.Files = map[string]FileInfo{}
	}
	// The file is committed, so it may come from someone else's repository:
	// its paths decide what SeniorKit rewrites and deletes.
	for p := range s.Files {
		if !localPath(p) {
			return nil, fmt.Errorf("%s lists %q, which is not a path inside the project (delete the entry to continue)", Path, p)
		}
	}
	return &s, nil
}

// Save writes the state under root atomically.
func (s *State) Save(root string) error {
	p := filepath.Join(root, Path)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(p), err)
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return fsx.WriteFileAtomic(p, append(data, '\n'), 0o644)
}

// localPath reports whether p is a clean, slash-separated path that stays
// under the project root.
func localPath(p string) bool {
	return p != "" && p != "." && path.Clean(p) == p && !strings.Contains(p, `\`) && filepath.IsLocal(filepath.FromSlash(p))
}
