// Package scan walks a project and builds the FileIndex that detection,
// rendering, and audit read from. It never follows symlinks, honors the root
// .gitignore, and refuses to read files above a size cap.
package scan

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	gitignore "github.com/sabhiram/go-gitignore"
)

const (
	// MaxReadSize is the largest file the index will ever read.
	MaxReadSize = 1 << 20
	// MaxFiles bounds the walk so a mis-pointed scan (e.g. $HOME) fails fast.
	MaxFiles = 200_000
)

// ErrTooLarge is returned when reading a file above the size cap.
var ErrTooLarge = errors.New("file exceeds read limit")

// skipDirs are never descended into, regardless of .gitignore.
var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "dist": true, "build": true,
	".next": true, ".nuxt": true, ".output": true, ".angular": true, ".svelte-kit": true, ".gradle": true, ".kotlin": true, ".build": true, ".swiftpm": true, "DerivedData": true, "Pods": true, ".dart_tool": true, ".fvm": true, ".turbo": true, ".cache": true, "coverage": true, ".seniorkit": true,
	// Python: virtualenvs and tool caches hold third-party or generated code.
	".venv": true, "venv": true, "__pycache__": true, ".tox": true, ".nox": true,
	".mypy_cache": true, ".pytest_cache": true, ".ruff_cache": true,
}

// isVirtualenv reports whether dir is a Python virtualenv under any name:
// every venv has a pyvenv.cfg at its top. Projects often create one before
// they have a .gitignore that excludes it.
func isVirtualenv(fsys fs.FS, dir string) bool {
	_, err := fs.Stat(fsys, path.Join(dir, "pyvenv.cfg"))
	return err == nil
}

// File is one indexed regular file.
type File struct {
	Path string // slash-separated, relative to the root
	Size int64
}

// FileIndex is an immutable snapshot of a project's files and parsed manifests.
type FileIndex struct {
	root      string
	fsys      fs.FS
	files     []File
	byPath    map[string]int
	Manifests Manifests
	// Workspaces are the monorepo package directories (slash-separated,
	// sorted), empty for a single-package project.
	Workspaces []string
	parent     *FileIndex
}

// Scan indexes the project at root.
func Scan(root string) (*FileIndex, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve root: %w", err)
	}
	info, err := os.Stat(abs)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s does not exist", abs)
	}
	if err != nil {
		return nil, fmt.Errorf("read the project folder: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", abs)
	}
	return scanFS(abs, os.DirFS(abs))
}

// submodulePathRe matches a `path = lib/forge-std` line of .gitmodules.
var submodulePathRe = regexp.MustCompile(`(?m)^\s*path\s*=\s*(.+?)\s*$`)

// gitSubmodules lists the root .gitmodules paths. Submodules are other
// repositories (Foundry's lib/forge-std, vendored C libraries): their code is
// not the project's, so it is neither detected nor audited.
func gitSubmodules(fsys fs.FS) map[string]bool {
	data, err := fs.ReadFile(fsys, ".gitmodules")
	if err != nil {
		return nil
	}
	paths := map[string]bool{}
	for _, m := range submodulePathRe.FindAllStringSubmatch(string(data), -1) {
		if p := path.Clean(strings.Trim(m[1], `"`)); p != "." && !strings.HasPrefix(p, "..") {
			paths[p] = true
		}
	}
	return paths
}

func scanFS(root string, fsys fs.FS) (*FileIndex, error) {
	ignore := newIgnores(fsys)
	submodules := gitSubmodules(fsys)
	idx := &FileIndex{root: root, fsys: fsys, byPath: map[string]int{}}

	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == "." {
				return err
			}
			// One unreadable entry must not abort the whole scan.
			return nil //nolint:nilerr // skipping is the intended handling
		}
		if p == "." {
			return nil
		}
		// Symlinks are skipped outright so the scan can never escape root.
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			if skipDirs[d.Name()] || submodules[p] || ignore.matches(p, true) || isVirtualenv(fsys, p) {
				return fs.SkipDir
			}
			ignore.load(p)
			return nil
		}
		if !d.Type().IsRegular() || ignore.matches(p, false) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			// The file vanished between listing and stat: skip it.
			return nil //nolint:nilerr // skipping is the intended handling
		}
		if len(idx.files) >= MaxFiles {
			return fmt.Errorf("more than %d files under %s; is this the project root?", MaxFiles, root)
		}
		idx.byPath[p] = len(idx.files)
		idx.files = append(idx.files, File{Path: p, Size: info.Size()})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk %s: %w", root, err)
	}
	sort.Slice(idx.files, func(i, j int) bool { return idx.files[i].Path < idx.files[j].Path })
	for i, f := range idx.files {
		idx.byPath[f.Path] = i
	}

	idx.Manifests, err = parseManifests(idx)
	if err != nil {
		return nil, err
	}
	if idx.Workspaces, err = discoverWorkspaces(idx); err != nil {
		return nil, err
	}
	return idx, nil
}

// ignores holds the .gitignore of each directory walked so far. Git reads
// one in every directory, with patterns relative to it, and the deepest file
// with a matching pattern decides: Laravel's bootstrap/cache/.gitignore ("*",
// "!.gitignore") hides generated files the root one never mentions.
type ignores struct {
	fsys  fs.FS
	byDir map[string]*gitignore.GitIgnore
}

func newIgnores(fsys fs.FS) *ignores {
	ig := &ignores{fsys: fsys, byDir: map[string]*gitignore.GitIgnore{}}
	ig.load(".")
	return ig
}

// load reads dir's .gitignore, if it has one; the walk calls it on entering dir.
func (ig *ignores) load(dir string) {
	if g := loadGitignore(ig.fsys, path.Join(dir, ".gitignore")); g != nil {
		ig.byDir[dir] = g
	}
}

// matches reports whether git ignores p (a directory when dir is true).
func (ig *ignores) matches(p string, dir bool) bool {
	for d := path.Dir(p); ; d = path.Dir(d) {
		if g := ig.byDir[d]; g != nil {
			rel := p
			if d != "." {
				rel = strings.TrimPrefix(p, d+"/")
			}
			if dir {
				rel += "/"
			}
			// A file whose only match is a negation reports no pattern, so its
			// parent decides; git would re-include the path (rare, and the safe side).
			if ignored, how := g.MatchesPathHow(rel); how != nil {
				return ignored
			}
		}
		if d == "." {
			return false
		}
	}
}

func loadGitignore(fsys fs.FS, name string) *gitignore.GitIgnore {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil
	}
	lines := strings.Split(string(data), "\n")
	for i, l := range lines {
		lines[i] = gitignoreMeta.Replace(l)
	}
	return gitignore.CompileIgnoreLines(lines...)
}

// gitignoreMeta escapes the regexp metacharacters that go-gitignore passes
// through unescaped (it escapes only "."), so a literal one in a pattern
// stays literal: git's own "*+" otherwise compiles to ([^/]*)+ and ignores
// every file.
var gitignoreMeta = strings.NewReplacer("+", `\+`, "(", `\(`, ")", `\)`, "{", `\{`, "}", `\}`, "|", `\|`, "^", `\^`, "$", `\$`)

// Root returns the absolute project root.
func (x *FileIndex) Root() string { return x.root }

// Files returns every indexed file, sorted by path. Callers must not modify it.
func (x *FileIndex) Files() []File { return x.files }

// Has reports whether p (slash-separated, relative) is an indexed file.
func (x *FileIndex) Has(p string) bool {
	_, ok := x.byPath[p]
	return ok
}

// Glob returns indexed paths matching pattern. "**" matches any number of
// path segments; other segments use path.Match syntax.
func (x *FileIndex) Glob(pattern string) []string {
	var out []string
	for _, f := range x.files {
		if MatchGlob(pattern, f.Path) {
			out = append(out, f.Path)
		}
	}
	return out
}

// Read returns at most limit bytes of p. Files above MaxReadSize are never
// opened, and limit is clamped to MaxReadSize.
func (x *FileIndex) Read(p string, limit int64) ([]byte, error) {
	i, ok := x.byPath[p]
	if !ok {
		return nil, fmt.Errorf("%s: %w", p, fs.ErrNotExist)
	}
	if x.files[i].Size > MaxReadSize {
		return nil, fmt.Errorf("%s (%d bytes): %w", p, x.files[i].Size, ErrTooLarge)
	}
	if limit <= 0 || limit > MaxReadSize {
		limit = MaxReadSize
	}
	f, err := x.fsys.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit))
}

// MatchGlob matches a slash path against a pattern where "**" spans zero or
// more segments.
func MatchGlob(pattern, name string) bool {
	return matchSegments(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func matchSegments(pat, name []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			rest := pat[1:]
			for i := 0; i <= len(name); i++ {
				if matchSegments(rest, name[i:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		if ok, err := path.Match(pat[0], name[0]); err != nil || !ok {
			return false
		}
		pat, name = pat[1:], name[1:]
	}
	return len(name) == 0
}
