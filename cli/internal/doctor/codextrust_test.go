package doctor

import (
	"os"
	"path/filepath"
	"testing"
)

func withCodexConfig(t *testing.T, body string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.toml")
	if body != "" {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	orig := codexConfigPath
	codexConfigPath = func() string { return p }
	t.Cleanup(func() { codexConfigPath = orig })
}

func TestCodexTrustCheck(t *testing.T) {
	root := t.TempDir()
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, "api")
	if err := os.Mkdir(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	// A literal (single-quoted) key, as Codex writes it: Windows paths hold
	// backslashes, which a basic string reads as escapes (\U...).
	entry := func(dir, level string) string {
		return "[projects.'" + dir + "']\ntrust_level = \"" + level + "\"\n"
	}
	cases := []struct {
		name, cfg, dir string
		want           Status
	}{
		{"no config", "", root, StatusWarn},
		{"other project only", entry("/elsewhere", "trusted"), root, StatusWarn},
		{"trusted", entry(real, "trusted"), root, StatusOK},
		{"trusted parent (git root)", entry(real, "trusted"), sub, StatusOK},
		{"untrusted", entry(real, "untrusted"), root, StatusWarn},
		{"invalid toml", "[projects", root, StatusWarn},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			withCodexConfig(t, c.cfg)
			got := codexTrustCheck(c.dir)
			if got.Status != c.want {
				t.Errorf("status %s, want %s (%s)", got.Status, c.want, got.Message)
			}
			if got.Status == StatusWarn && c.name != "invalid toml" && got.Fix == "" {
				t.Error("warning without a fix")
			}
		})
	}
}
