package doctor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/buildinfo"
	"github.com/burhon97/senior-kit/cli/internal/generate"
)

func stub(t *testing.T, onPath map[string]bool, version string) {
	t.Helper()
	origLook, origVer := lookPath, pathVersion
	t.Cleanup(func() { lookPath, pathVersion = origLook, origVer })
	lookPath = func(name string) (string, error) {
		if onPath[name] {
			return "/usr/local/bin/" + name, nil
		}
		return "", errors.New("not found")
	}
	pathVersion = func(context.Context, string) (string, error) { return version, nil }
}

func byID(cs []Check) map[string]Check {
	m := map[string]Check{}
	for _, c := range cs {
		m[c.ID] = c
	}
	return m
}

func setUp(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n\ngo 1.27\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	plan, err := generate.Build(dir, generate.Options{ToolVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Apply(func(generate.FilePlan) bool { return true }); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestHealthyProject(t *testing.T) {
	stub(t, map[string]bool{"seniorkit": true, "git": true, "go": true, "govulncheck": true}, "dev")
	cs := Run(context.Background(), setUp(t), Options{})
	m := byID(cs)
	for _, id := range []string{"cli-version", "on-path", "state", "config:CLAUDE.md", "hooks", "up-to-date", "tool:go", "tool:govulncheck"} {
		if m[id].Status != StatusOK {
			t.Errorf("%s = %+v", id, m[id])
		}
	}
	if !Healthy(cs) {
		t.Fatal("want healthy")
	}
}

func TestUnhealthy(t *testing.T) {
	stub(t, map[string]bool{"git": true}, "")
	dir := t.TempDir()
	cs := Run(context.Background(), dir, Options{})
	m := byID(cs)
	if m["on-path"].Status != StatusFail || m["state"].Status != StatusFail || m["hooks"].Status != StatusFail || Healthy(cs) {
		t.Fatalf("got %+v", cs)
	}
	for _, c := range cs {
		if c.Status != StatusOK && c.Fix == "" && c.ID != "config:CLAUDE.md" {
			t.Errorf("%s has no fix", c.ID)
		}
	}
}

func TestHooksRemovedAndToolsMissing(t *testing.T) {
	stub(t, map[string]bool{"seniorkit": true, "git": true}, "dev")
	dir := setUp(t)
	if err := os.WriteFile(filepath.Join(dir, ".claude", "settings.json"), []byte(`{"hooks": {}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	m := byID(Run(context.Background(), dir, Options{}))
	if m["hooks"].Status != StatusFail || m["tool:govulncheck"].Status != StatusWarn {
		t.Fatalf("hooks=%+v govulncheck=%+v", m["hooks"], m["tool:govulncheck"])
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude", "settings.json"), []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	if m := byID(Run(context.Background(), dir, Options{})); m["hooks"].Status != StatusFail {
		t.Fatalf("invalid JSON: %+v", m["hooks"])
	}
}

func TestMinVersion(t *testing.T) {
	stub(t, map[string]bool{"seniorkit": true, "git": true}, "v0.1.0")
	orig := buildinfo.Version
	t.Cleanup(func() { buildinfo.Version = orig })
	buildinfo.Version = "v0.1.0"
	if m := byID(Run(context.Background(), t.TempDir(), Options{MinVersion: "0.2.0"})); m["cli-version"].Status != StatusFail {
		t.Fatalf("got %+v", m["cli-version"])
	}
	if m := byID(Run(context.Background(), t.TempDir(), Options{MinVersion: "0.1.0"})); m["cli-version"].Status != StatusOK || m["on-path"].Status != StatusOK {
		t.Fatalf("got %+v %+v", m["cli-version"], m["on-path"])
	}
	pathVersion = func(context.Context, string) (string, error) { return "v0.0.9", nil }
	if m := byID(Run(context.Background(), t.TempDir(), Options{})); m["on-path"].Status != StatusWarn {
		t.Fatalf("version skew: %+v", m["on-path"])
	}
}
