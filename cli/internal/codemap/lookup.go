package codemap

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
)

// Lookup is one `seniorkit context` question.
type Lookup struct {
	Dir      string // the project, or a task's worktree
	Text     string
	Budget   int
	CacheDir string
	Bin      string
	// Env reads the environment (tests replace it); default os.Getenv.
	Env func(string) string
}

// Answer is a lookup's result: the package, and notes on how current it is.
type Answer struct {
	Package
	Map   *Map     `json:"map"`
	Notes []string `json:"notes,omitempty"`
}

// Ask answers a lookup. In a task's session (SENIORKIT_MAP is set) it reads
// the run's map and never builds; elsewhere it builds or reuses the map of
// the checkout's commit.
func Ask(ctx context.Context, l Lookup) (*Answer, error) {
	env := l.Env
	if env == nil {
		env = os.Getenv
	}
	cfgDir := l.Dir
	if root, err := gitOut(ctx, l.Dir, "rev-parse", "--show-toplevel"); err == nil {
		cfgDir = root
	}
	cfg, err := LoadConfig(cfgDir)
	if err != nil {
		return nil, err
	}
	if !cfg.On() {
		return nil, errors.New("the code map is turned off in " + ConfigPath)
	}
	if l.Budget <= 0 {
		l.Budget = cfg.Budget
	}
	var a Answer
	var m *Map
	if p := env("SENIORKIT_MAP"); p != "" {
		if m, err = Open(p); err != nil {
			return nil, err
		}
		if c := env("SENIORKIT_MAP_COMMIT"); c != "" && c != m.Commit {
			a.Notes = append(a.Notes, "the map now shows commit "+short(m.Commit)+", newer than the one this task started from ("+short(c)+"): it includes tasks merged since")
		}
	} else {
		root, err := gitOut(ctx, l.Dir, "rev-parse", "--show-toplevel")
		if err != nil {
			return nil, errors.New(l.Dir + " is not a git repository")
		}
		gitDir, err := gitOut(ctx, root, "rev-parse", "--path-format=absolute", "--git-common-dir")
		if err != nil {
			return nil, err
		}
		head, err := gitOut(ctx, root, "rev-parse", "HEAD")
		if err != nil {
			return nil, errors.New("the repository has no commit yet, so there is nothing to map")
		}
		b := Builder{Bin: l.Bin, CacheDir: l.CacheDir}
		if m, err = b.Build(ctx, root, gitDir, head); err != nil {
			return nil, err
		}
		if dirty, _ := gitOut(ctx, root, "status", "--porcelain", "--untracked-files=no"); dirty != "" {
			a.Notes = append(a.Notes, "uncommitted changes are not in the map: it shows the last commit")
		}
	}
	a.Map = m
	a.Package = m.Select(Query{Text: l.Text, Budget: l.Budget, MaxFiles: cfg.MaxFiles})
	return &a, nil
}

func gitOut(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // G204: fixed git commands
	cmd.Dir = dir
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}
