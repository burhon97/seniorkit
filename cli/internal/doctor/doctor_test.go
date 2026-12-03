package doctor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/buildinfo"
	"github.com/burhon97/senior-kit/cli/internal/generate"
	"github.com/burhon97/senior-kit/cli/internal/toolinstall"
)

func stub(t *testing.T, onPath map[string]bool, version string) {
	t.Helper()
	origLook, origVer, origTool, origProbe, origOS := lookPath, pathVersion, toolinstall.LookPath, toolinstall.Probe, goos
	t.Cleanup(func() {
		lookPath, pathVersion, toolinstall.LookPath, toolinstall.Probe, goos = origLook, origVer, origTool, origProbe, origOS
	})
	lookPath = func(name string) (string, error) {
		if onPath[name] {
			return "/usr/local/bin/" + name, nil
		}
		return "", errors.New("not found")
	}
	toolinstall.LookPath = lookPath
	toolinstall.Probe = func(context.Context, string, []string) error { return nil }
	goos = "darwin"
	pathVersion = func(context.Context, string) (string, error) { return version, nil }
	withCodexConfig(t, "") // never read the developer's ~/.codex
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
	if m["hooks"].Status != StatusFail || m["tool:govulncheck"].Status != StatusWarn || len(m["tool:govulncheck"].Install) != 0 {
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

// setUpFiles initializes a project made of the given files.
func setUpFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for p, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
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

func TestJavaToolsOfferInstalls(t *testing.T) {
	stub(t, map[string]bool{"seniorkit": true, "git": true, "brew": true}, "dev")
	// A Maven project without a wrapper needs mvn, and mvn needs a JDK.
	dir := setUpFiles(t, map[string]string{"pom.xml": "<project/>", "src/main/java/App.java": "class App {}"})
	cs := Run(context.Background(), dir, Options{})
	m := byID(cs)
	java, mvn := m["tool:java"], m["tool:mvn"]
	if java.Status != StatusWarn || strings.Join(java.Install, " ") != "brew install --cask temurin@21" {
		t.Fatalf("java = %+v", java)
	}
	if mvn.Status != StatusWarn || strings.Join(mvn.Install, " ") != "brew install maven" || !strings.Contains(mvn.Fix, "seniorkit doctor --fix") {
		t.Fatalf("mvn = %+v", mvn)
	}
	got := Installs(cs, nil)
	if len(got) != 2 || got[0].Tool != "java" || got[1].Tool != "mvn" {
		t.Fatalf("installs (a dependency first): %+v", got)
	}
	if only := Installs(cs, []string{"mvn"}); len(only) != 1 || only[0].Package != "Maven" {
		t.Fatalf("--tool mvn: %+v", only)
	}

	// Without an installer for the platform, the fix is a link, not a command.
	goos = "linux"
	stub := byID(Run(context.Background(), dir, Options{}))["tool:java"]
	if len(stub.Install) != 0 || !strings.Contains(stub.Fix, "https://adoptium.net") {
		t.Fatalf("linux java = %+v", stub)
	}
}

func TestJavaWrapperAndBrokenJava(t *testing.T) {
	stub(t, map[string]bool{"seniorkit": true, "git": true, "java": true}, "dev")
	// macOS has a /usr/bin/java stub that fails without a JDK.
	toolinstall.Probe = func(context.Context, string, []string) error { return errors.New("no runtime") }
	dir := setUpFiles(t, map[string]string{"pom.xml": "<project/>", "mvnw": "#!/bin/sh\n", "src/main/java/App.java": "class App {}"})
	m := byID(Run(context.Background(), dir, Options{}))
	if c := m["tool:./mvnw"]; c.Status != StatusOK {
		t.Fatalf("wrapper = %+v", c)
	}
	if c := m["tool:java"]; c.Status != StatusWarn || !strings.Contains(c.Message, "does not run") || len(c.Install) != 0 {
		t.Fatalf("java = %+v (no brew, so no install)", c)
	}
	if err := os.Remove(filepath.Join(dir, "mvnw")); err != nil {
		t.Fatal(err)
	}
	if c := byID(Run(context.Background(), dir, Options{}))["tool:./mvnw"]; c.Status != StatusWarn || !strings.Contains(c.Message, "mvnw is missing") {
		t.Fatalf("removed wrapper = %+v", c)
	}
}
