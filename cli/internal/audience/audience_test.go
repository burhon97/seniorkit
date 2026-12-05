package audience

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func isolate(t *testing.T) (root, userDir string) {
	t.Helper()
	t.Setenv(EnvVar, "")
	userDir = t.TempDir()
	orig := userConfigDir
	userConfigDir = func() (string, error) { return userDir, nil }
	t.Cleanup(func() { userConfigDir = orig })
	return t.TempDir(), userDir
}

func TestResolveOrder(t *testing.T) {
	root, _ := isolate(t)
	if s, err := Resolve(root); err != nil || s.Value != Auto || s.Source != SourceDefault {
		t.Fatalf("unset: %+v %v", s, err)
	}
	if _, err := Set(root, NonDeveloper, false); err != nil {
		t.Fatal(err)
	}
	if s, _ := Resolve(root); s.Value != NonDeveloper || s.Source != SourceUser {
		t.Errorf("user: %+v", s)
	}
	if _, err := Set(root, Developer, true); err != nil {
		t.Fatal(err)
	}
	if s, _ := Resolve(root); s.Value != Developer || s.Source != SourceLocal {
		t.Errorf("local over user: %+v", s)
	}
	t.Setenv(EnvVar, "non-dev")
	if s, _ := Resolve(root); s.Value != NonDeveloper || s.Source != SourceEnv {
		t.Errorf("env over local: %+v", s)
	}
}

// A typo in a stored value is an error, never a silent auto.
func TestResolveInvalid(t *testing.T) {
	root, userDir := isolate(t)
	p := filepath.Join(userDir, "seniorkit", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("audience: senior\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(root); err == nil || !strings.Contains(err.Error(), "senior") {
		t.Errorf("want an error naming the bad value, got %v", err)
	}
	t.Setenv(EnvVar, "expert")
	if _, err := Resolve(root); err == nil {
		t.Error("invalid env accepted")
	}
}

func TestSetRejectsInvalidAndWritesNothing(t *testing.T) {
	root, userDir := isolate(t)
	if _, err := Set(root, "expert", false); err == nil {
		t.Fatal("invalid value accepted")
	}
	if _, err := os.Stat(filepath.Join(userDir, "seniorkit")); !os.IsNotExist(err) {
		t.Error("config written for an invalid value")
	}
}

// The local file is personal: .seniorkit/.gitignore keeps it out of git,
// once, without dropping lines already there.
func TestSetLocalIgnoresFile(t *testing.T) {
	root, _ := isolate(t)
	ig := filepath.Join(root, ".seniorkit", ".gitignore")
	if err := os.MkdirAll(filepath.Dir(ig), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ig, []byte("cache"), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := Set(root, Developer, true); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(ig)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "cache\nlocal.yaml\n" {
		t.Errorf(".gitignore = %q", data)
	}
}

func TestGuidance(t *testing.T) {
	for _, v := range Values {
		g := Guidance(v)
		// The decisions the user always makes appear in every mode.
		for _, must := range []string{"costs money", "cannot be undone", "weakens security", "secrets"} {
			if !strings.Contains(g, must) {
				t.Errorf("%s guidance lacks %q", v, must)
			}
		}
	}
	if !strings.Contains(Guidance(NonDeveloper), "Ask only about the business") {
		t.Error("non-developer guidance asks technical questions")
	}
	if !strings.Contains(Guidance(Developer), "Offer the diff") {
		t.Error("developer guidance lacks the diff")
	}
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{"Developer": Developer, " dev ": Developer, "NON-DEV": NonDeveloper, "auto": Auto} {
		if got, err := Normalize(in); err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v", in, got, err)
		}
	}
}

// config --local writes inside the project only: a committed local.yaml or
// .seniorkit symlink pointing elsewhere is refused, and its target unchanged.
func TestSetLocalRefusesSymlinkOutOfProject(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs symlinks")
	}
	for _, link := range []string{".seniorkit/local.yaml", ".seniorkit"} {
		t.Run(link, func(t *testing.T) {
			root, _ := isolate(t)
			outside := t.TempDir()
			target := filepath.Join(outside, "victim")
			if err := os.WriteFile(target, []byte("keep\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if link == ".seniorkit" {
				target = outside
			}
			if err := os.MkdirAll(filepath.Join(root, ".seniorkit"), 0o755); err != nil {
				t.Fatal(err)
			}
			if link == ".seniorkit" {
				_ = os.Remove(filepath.Join(root, ".seniorkit"))
			}
			if err := os.Symlink(target, filepath.Join(root, filepath.FromSlash(link))); err != nil {
				t.Fatal(err)
			}
			if _, err := Set(root, Developer, true); err == nil {
				t.Fatal("wrote through a symlink that leaves the project")
			}
			if data, _ := os.ReadFile(filepath.Join(outside, "victim")); string(data) != "keep\n" {
				t.Fatalf("file outside the project changed: %q", data)
			}
			for _, name := range []string{"local.yaml", ".gitignore"} {
				if _, err := os.Stat(filepath.Join(outside, name)); !os.IsNotExist(err) {
					t.Errorf("%s written outside the project", name)
				}
			}
		})
	}
}
