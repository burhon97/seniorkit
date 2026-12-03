package doctor

import (
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// codexConfigPath is Codex's user config ($CODEX_HOME/config.toml, else
// ~/.codex/config.toml); replaced in tests.
var codexConfigPath = func() string {
	if h := os.Getenv("CODEX_HOME"); h != "" {
		return filepath.Join(h, "config.toml")
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(h, ".codex", "config.toml")
}

// codexTrustCheck reports whether Codex trusts the project. Codex ignores a
// project's whole .codex/ folder (hooks.json and agents) until the project
// is trusted, so without it no SeniorKit hook runs in Codex. Codex records
// trust by real path for the project or a folder above it (the git root).
func codexTrustCheck(root string) Check {
	c := Check{ID: "codex-trust"}
	fix := "open the project in Codex and trust it when asked (or run `codex --trust` there once)"
	var cfg struct {
		Projects map[string]struct {
			TrustLevel string `toml:"trust_level"`
		} `toml:"projects"`
	}
	if p := codexConfigPath(); p != "" {
		if _, err := toml.DecodeFile(p, &cfg); err != nil && !os.IsNotExist(err) {
			c.Status, c.Message = StatusWarn, "could not read Codex's config: "+err.Error()
			return c
		}
	}
	dir := root
	if real, err := filepath.EvalSymlinks(root); err == nil {
		dir = real
	}
	for {
		if p, ok := cfg.Projects[dir]; ok {
			if p.TrustLevel == "trusted" {
				c.Status, c.Message = StatusOK, "Codex trusts this project, so it loads .codex/hooks.json and .codex/agents/"
				return c
			}
			c.Status, c.Message, c.Fix = StatusWarn, "Codex marks this project "+p.TrustLevel+", so it ignores .codex/ and no SeniorKit hook runs in Codex", "trust the project in Codex (change its trust_level in "+codexConfigPath()+")"
			return c
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	c.Status, c.Message, c.Fix = StatusWarn, "Codex does not trust this project yet, so it ignores .codex/ (hooks and agents) and no SeniorKit hook runs in Codex", fix
	return c
}
