package scan

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func write(t testing.TB, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func paths(idx *FileIndex) []string {
	var out []string
	for _, f := range idx.Files() {
		out = append(out, f.Path)
	}
	return out
}

func TestScanSkipsIgnoredAndVendoredDirs(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".gitignore", "*.log\nsecret/\n")
	write(t, root, "src/app.ts", "x")
	write(t, root, "debug.log", "x")
	write(t, root, "secret/key.txt", "x")
	write(t, root, "node_modules/a/index.js", "x")
	write(t, root, "vendor/b/b.go", "x")
	write(t, root, ".git/config", "x")

	idx, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".gitignore", "src/app.ts"}
	if got := paths(idx); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// Git submodules (Foundry's lib/forge-std) are other repositories: skipped.
func TestScanSkipsGitSubmodules(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".gitmodules", "[submodule \"lib/forge-std\"]\n\tpath = lib/forge-std\n\turl = https://github.com/foundry-rs/forge-std\n")
	write(t, root, "lib/forge-std/src/Test.sol", "x")
	write(t, root, "lib/own/Helper.sol", "x")
	write(t, root, "src/Vault.sol", "x")

	idx, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".gitmodules", "lib/own/Helper.sol", "src/Vault.sol"}
	if got := paths(idx); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// Regexp metacharacters in .gitignore are literal: git's own .gitignore has
// "*+", which must not ignore every file.
func TestScanGitignoreMetacharactersAreLiteral(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".gitignore", "*+\n(tmp)\nlog{1}\n")
	write(t, root, "main.c", "x")
	write(t, root, "a+", "x")
	write(t, root, "(tmp)", "x")
	write(t, root, "log{1}", "x")

	idx, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".gitignore", "main.c"}
	if got := paths(idx); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// A .gitignore in a subdirectory applies to it with paths relative to it, and
// the deepest matching pattern wins: Laravel ignores its generated caches with
// bootstrap/cache/.gitignore ("*", "!.gitignore"), not the root file.
func TestScanHonorsNestedGitignores(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".gitignore", "*.log\n")
	write(t, root, "bootstrap/cache/.gitignore", "*\n!.gitignore\n")
	write(t, root, "bootstrap/cache/services.php", "x")
	write(t, root, "bootstrap/app.php", "x")
	write(t, root, "storage/logs/.gitignore", "*\n!.gitignore\n")
	write(t, root, "storage/logs/laravel.log", "x")
	write(t, root, "storage/app/public/.gitignore", "*\n!.gitignore\n")
	write(t, root, "storage/app/public/avatar.png", "x")
	write(t, root, "docs/.gitignore", "/out\n")
	write(t, root, "docs/out/index.html", "x")
	write(t, root, "docs/guide/out/keep.md", "x") // "/out" is anchored to docs/
	write(t, root, "docs/notes.log", "x")         // still ignored by the root file

	idx, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".gitignore", "bootstrap/app.php", "bootstrap/cache/.gitignore", "docs/.gitignore",
		"docs/guide/out/keep.md", "storage/app/public/.gitignore", "storage/logs/.gitignore"}
	if got := paths(idx); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// Virtualenvs are skipped even without a .gitignore (uv init skips writing one
// inside an existing git repo), by name or by their pyvenv.cfg marker.
func TestScanSkipsPythonVirtualenvs(t *testing.T) {
	root := t.TempDir()
	write(t, root, "pyproject.toml", "[project]\nname = \"x\"\n")
	write(t, root, "app/main.py", "x")
	write(t, root, ".venv/lib/python3.13/site-packages/django/x.py", "x")
	write(t, root, "venv/lib/y.py", "x")
	write(t, root, "app/__pycache__/main.cpython-313.pyc", "x")
	write(t, root, "pyenv-custom/pyvenv.cfg", "home = /usr/bin")
	write(t, root, "pyenv-custom/lib/z.py", "x")

	idx, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"app/main.py", "pyproject.toml"}
	if got := paths(idx); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestScanDoesNotFollowSymlinkOutsideRoot(t *testing.T) {
	outside := t.TempDir()
	write(t, outside, "stolen.txt", "secret")
	root := t.TempDir()
	write(t, root, "main.go", "package main")
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}
	if err := os.Symlink(filepath.Join(outside, "stolen.txt"), filepath.Join(root, "link.txt")); err != nil {
		t.Fatal(err)
	}

	idx, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := paths(idx); !slices.Equal(got, []string{"main.go"}) {
		t.Fatalf("symlinks leaked into index: %v", got)
	}
	if _, err := idx.Read("link.txt", 0); err == nil {
		t.Fatal("read through symlink should fail")
	}
}

func TestReadRefusesLargeFiles(t *testing.T) {
	root := t.TempDir()
	write(t, root, "big.bin", string(make([]byte, MaxReadSize+1)))
	write(t, root, "small.txt", "0123456789")
	idx, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := idx.Read("big.bin", 10); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v, want ErrTooLarge", err)
	}
	got, err := idx.Read("small.txt", 4)
	if err != nil || string(got) != "0123" {
		t.Fatalf("limited read: %q %v", got, err)
	}
}

func TestManifests(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"name":"app","scripts":{"test":"vitest"},"dependencies":{"next":"15.0.0"}}`)
	write(t, root, "go.mod", "module example.com/x\n\ngo 1.27\n\nrequire github.com/jackc/pgx/v5 v5.7.0\n\nrequire github.com/go-sql-driver/mysql v1.9.0 // indirect\n")
	idx, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	pj := idx.Manifests.PackageJSON
	if pj == nil || pj.Scripts["test"] != "vitest" || pj.Dependencies["next"] == "" {
		t.Fatalf("package.json: %+v", pj)
	}
	gm := idx.Manifests.GoMod
	if gm == nil || gm.GoVersion != "1.27" || !slices.Equal(gm.Requires, []string{"github.com/jackc/pgx/v5"}) {
		t.Fatalf("go.mod: %+v", gm)
	}
}

func TestManifestParseErrorIsReported(t *testing.T) {
	root := t.TempDir()
	write(t, root, "package.json", `{"name":`)
	if _, err := Scan(root); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestMatchGlob(t *testing.T) {
	tests := []struct {
		pattern, name string
		want          bool
	}{
		{"**/*.go", "main.go", true},
		{"**/*.go", "a/b/c.go", true},
		{"src/**/*.ts", "src/x.ts", true},
		{"src/**/*.ts", "lib/x.ts", false},
		{"*.yaml", "a/b.yaml", false},
		{"app/**/route.ts", "app/api/users/route.ts", true},
		{"[", "x", false},
	}
	for _, tt := range tests {
		if got := MatchGlob(tt.pattern, tt.name); got != tt.want {
			t.Errorf("MatchGlob(%q, %q) = %v", tt.pattern, tt.name, got)
		}
	}
}

func TestScan10kFiles(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	root := t.TempDir()
	for i := range 10_000 {
		write(t, root, fmt.Sprintf("pkg%03d/file%04d.ts", i%100, i), "x")
	}
	start := time.Now()
	idx, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)
	t.Logf("indexed %d files in %v", len(idx.Files()), elapsed)
	// Budget is 300ms on a dev machine (SPRINT_PLAN S1-T3); CI runners and
	// -race are slower, so the hard bound here is looser.
	if elapsed > 2*time.Second {
		t.Fatalf("scan too slow: %v", elapsed)
	}
}
