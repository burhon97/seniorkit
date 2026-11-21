package scan

import (
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/modfile"
)

// packageManifests mark a directory as a package.
var packageManifests = []string{"package.json", "go.mod", "pyproject.toml", "pom.xml", "build.gradle", "build.gradle.kts", "CMakeLists.txt", "meson.build"}

// rootBuildFiles mark a Maven, Gradle, CMake, or Meson build at the root,
// whose modules and subdirectories are one build rather than separate packages.
var rootBuildFiles = []string{"pom.xml", "build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts", "CMakeLists.txt", "meson.build"}

// MaxWorkspaces bounds how many workspace packages one project may have.
const MaxWorkspaces = 64

// discoverWorkspaces lists the directories of a monorepo's packages: those
// named by go.work, package.json "workspaces", pnpm-workspace.yaml, or uv's
// [tool.uv.workspace], plus, when the root has no manifest of its own, each
// top-level directory with a package.json, go.mod, pyproject.toml, pom.xml, build.gradle,
// CMakeLists.txt, or meson.build. Only one level is followed: a package's own
// workspace declarations are ignored (SPRINT_PLAN OQ9).
func discoverWorkspaces(idx *FileIndex) ([]string, error) {
	var dirs []string
	add := func(dir string) {
		dir = path.Clean(dir)
		if !fs.ValidPath(dir) || dir == "." || slices.Contains(dirs, dir) {
			return
		}
		if slices.ContainsFunc(packageManifests, func(m string) bool { return idx.Has(dir + "/" + m) }) {
			dirs = append(dirs, dir)
		}
	}

	if idx.Has("go.work") {
		data, err := idx.Read("go.work", 0)
		if err != nil {
			return nil, fmt.Errorf("read go.work: %w", err)
		}
		f, err := modfile.ParseWork("go.work", data, nil)
		if err != nil {
			return nil, fmt.Errorf("parse go.work: %w", err)
		}
		for _, u := range f.Use {
			add(filepath.ToSlash(u.Path))
		}
	}

	patterns, err := jsWorkspacePatterns(idx)
	if err != nil {
		return nil, err
	}
	var include, exclude []string
	for _, p := range patterns {
		if neg, ok := strings.CutPrefix(p, "!"); ok {
			exclude = append(exclude, path.Clean(neg))
		} else {
			include = append(include, path.Clean(p))
		}
	}
	for _, p := range include {
		for _, f := range idx.files {
			dir, name := path.Split(f.Path)
			dir = strings.TrimSuffix(dir, "/")
			// The glob names folders; a folder is a package when it has any
			// manifest, so a Go or Python service next to the JS packages
			// (apps/api beside apps/web) is not left out.
			if slices.Contains(packageManifests, name) && dir != "" && MatchGlob(p, dir) && !slices.ContainsFunc(exclude, func(e string) bool { return MatchGlob(e, dir) }) {
				add(dir)
			}
		}
	}

	if py := idx.Manifests.Python; py != nil {
		for _, dir := range pyWorkspaceDirs(idx, py.WorkspaceMembers, py.WorkspaceExclude) {
			add(dir)
		}
	}

	if idx.Manifests.PackageJSON == nil && idx.Manifests.GoMod == nil && idx.Manifests.Python == nil && !slices.ContainsFunc(rootBuildFiles, idx.Has) {
		for _, f := range idx.files {
			dir, name := path.Split(f.Path)
			if slices.Contains(packageManifests, name) && strings.Count(dir, "/") == 1 {
				add(dir)
			}
		}
	}

	slices.Sort(dirs)
	if len(dirs) > MaxWorkspaces {
		return nil, fmt.Errorf("more than %d workspace packages; run seniorkit in a smaller part of the repository", MaxWorkspaces)
	}
	return dirs, nil
}

// jsWorkspacePatterns returns the package globs of package.json
// "workspaces" (array or {packages: [...]}) and pnpm-workspace.yaml.
func jsWorkspacePatterns(idx *FileIndex) ([]string, error) {
	var out []string
	if pj := idx.Manifests.PackageJSON; pj != nil {
		ws := pj.Raw["workspaces"]
		if obj, ok := ws.(map[string]any); ok {
			ws = obj["packages"]
		}
		if list, ok := ws.([]any); ok {
			for _, v := range list {
				if s, ok := v.(string); ok {
					out = append(out, s)
				}
			}
		}
	}
	if idx.Has("pnpm-workspace.yaml") {
		data, err := idx.Read("pnpm-workspace.yaml", 0)
		if err != nil {
			return nil, fmt.Errorf("read pnpm-workspace.yaml: %w", err)
		}
		var doc struct {
			Packages []string `yaml:"packages"`
		}
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return nil, fmt.Errorf("parse pnpm-workspace.yaml: %w", err)
		}
		out = append(out, doc.Packages...)
	}
	return out, nil
}

// Sub returns the index of one workspace package: its files with paths
// relative to dir, and its own manifests. It has no workspaces of its own.
func (x *FileIndex) Sub(dir string) (*FileIndex, error) {
	fsys, err := fs.Sub(x.fsys, dir)
	if err != nil {
		return nil, err
	}
	s := &FileIndex{root: filepath.Join(x.root, filepath.FromSlash(dir)), fsys: fsys, byPath: map[string]int{}, parent: x}
	prefix := dir + "/"
	for _, f := range x.files {
		if rest, ok := strings.CutPrefix(f.Path, prefix); ok {
			s.byPath[rest] = len(s.files)
			s.files = append(s.files, File{Path: rest, Size: f.Size})
		}
	}
	if s.Manifests, err = parseManifests(s); err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	return s, nil
}

// Parent returns the repository index a Sub index came from, or nil.
func (x *FileIndex) Parent() *FileIndex { return x.parent }

// Outside returns an index of the repository's files that lie in no
// workspace package and in none of the skip directories: the root's own
// files in a monorepo.
func (x *FileIndex) Outside(skip ...string) (*FileIndex, error) {
	s := &FileIndex{root: x.root, fsys: x.fsys, byPath: map[string]int{}, parent: x}
	for _, f := range x.files {
		inside := slices.ContainsFunc(append(slices.Clip(x.Workspaces), skip...), func(dir string) bool { return strings.HasPrefix(f.Path, dir+"/") })
		if !inside {
			s.byPath[f.Path] = len(s.files)
			s.files = append(s.files, f)
		}
	}
	var err error
	if s.Manifests, err = parseManifests(s); err != nil {
		return nil, err
	}
	return s, nil
}
