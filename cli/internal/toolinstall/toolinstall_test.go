package toolinstall

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestCatalogIsWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, tool := range catalog {
		if seen[tool.Name] {
			t.Errorf("%s listed twice", tool.Name)
		}
		seen[tool.Name] = true
		if tool.Package == "" {
			t.Errorf("%s has no package name", tool.Name)
		}
		if tool.Script != (len(tool.Methods) == 0 && tool.Manual == "") {
			t.Errorf("%s: a script has no install methods and no manual link; a tool has a manual link", tool.Name)
		}
		for _, n := range tool.Needs {
			if _, ok := Find(n); !ok {
				t.Errorf("%s needs %s, which is not in the catalog", tool.Name, n)
			}
		}
		for _, m := range tool.Methods {
			if len(m.Argv) < 2 || strings.ContainsAny(strings.Join(m.Argv, " "), "|;&$`<>") {
				t.Errorf("%s: %q must be a plain command", tool.Name, m.Argv)
			}
		}
	}
}

func onPath(names ...string) func(string) bool {
	return func(n string) bool { return slices.Contains(names, n) }
}

func TestPick(t *testing.T) {
	java, _ := Find("java")
	for _, tc := range []struct {
		goos      string
		installed []string
		want      string
	}{
		{"darwin", []string{"brew"}, "brew install --cask temurin@21"},
		{"windows", []string{"winget"}, "winget install --id EclipseAdoptium.Temurin.21.JDK -e --accept-source-agreements --accept-package-agreements"},
		{"linux", []string{"brew"}, ""}, // the cask is macOS only
		{"darwin", nil, ""},
	} {
		m, ok := java.Pick(tc.goos, onPath(tc.installed...))
		if got := strings.Join(m.Argv, " "); got != tc.want || ok != (tc.want != "") {
			t.Errorf("%s %v: got %q %v, want %q", tc.goos, tc.installed, got, ok, tc.want)
		}
	}
	// Falls through to the next installer that is present.
	pnpm, _ := Find("pnpm")
	if m, _ := pnpm.Pick("linux", onPath("npm")); strings.Join(m.Argv, " ") != "npm install --global pnpm" {
		t.Errorf("pnpm via npm: %q", m.Argv)
	}
}

func TestWorksAndMissingNeed(t *testing.T) {
	origLook, origProbe := LookPath, Probe
	t.Cleanup(func() { LookPath, Probe = origLook, origProbe })
	LookPath = func(n string) (string, error) {
		if n == "java" {
			return "/usr/bin/java", nil
		}
		return "", errors.New("not found")
	}
	Probe = func(context.Context, string, []string) error { return errors.New("Unable to locate a Java Runtime") }
	ctx := context.Background()
	if p, ok := Works(ctx, "java"); ok || p != "/usr/bin/java" {
		t.Fatalf("stub java: %q %v", p, ok)
	}
	if n := MissingNeed(ctx, "./mvnw"); n != "java" {
		t.Fatalf("./mvnw needs %q", n)
	}
	Probe = func(context.Context, string, []string) error { return nil }
	if n := MissingNeed(ctx, "./mvnw"); n != "" {
		t.Fatalf("with a JDK: %q", n)
	}
	if n := MissingNeed(ctx, "unknown-tool"); n != "" {
		t.Fatalf("unknown: %q", n)
	}
}
