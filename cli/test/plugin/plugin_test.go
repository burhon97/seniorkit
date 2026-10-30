// Package plugin checks that the Claude Code plugin's manifests and commands
// agree on versions, so a release cannot ship a plugin that asks for a CLI
// version that does not exist yet.
package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"golang.org/x/mod/semver"
)

const root = "../../.."

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

var minVersionRe = regexp.MustCompile(`--min-version (\S+?)[` + "`" + `\s]`)

func TestVersionsAgree(t *testing.T) {
	var plugin struct{ Name, Version string }
	readJSON(t, "plugin/.claude-plugin/plugin.json", &plugin)
	var market struct {
		Plugins []struct{ Name, Source, Version string }
	}
	readJSON(t, ".claude-plugin/marketplace.json", &market)

	if len(market.Plugins) != 1 || market.Plugins[0].Name != plugin.Name || market.Plugins[0].Source != "./plugin" {
		t.Fatalf("marketplace entry %+v does not point at plugin %q", market.Plugins, plugin.Name)
	}
	if market.Plugins[0].Version != plugin.Version {
		t.Fatalf("marketplace version %s, plugin.json %s", market.Plugins[0].Version, plugin.Version)
	}

	cmds, err := filepath.Glob(filepath.Join(root, "plugin/commands/*.md"))
	if err != nil || len(cmds) == 0 {
		t.Fatalf("no plugin commands (%v)", err)
	}
	mins := map[string]bool{}
	for _, c := range cmds {
		data, err := os.ReadFile(c)
		if err != nil {
			t.Fatal(err)
		}
		m := minVersionRe.FindAllSubmatch(data, -1)
		if len(m) == 0 {
			t.Errorf("%s does not check the CLI version", filepath.Base(c))
		}
		for _, v := range m {
			mins[string(v[1])] = true
		}
	}
	if len(mins) != 1 {
		t.Fatalf("commands disagree on the minimum CLI version: %v", mins)
	}
	for v := range mins {
		if semver.Compare("v"+v, "v"+plugin.Version) > 0 {
			t.Fatalf("commands require CLI %s, newer than the plugin release %s", v, plugin.Version)
		}
	}
}
