// Package doctor checks that a project's SeniorKit setup works: the binary
// the hooks call, the state and config files, the registered hooks, and the
// tools the checks need.
package doctor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/burhon97/senior-kit/cli/internal/buildinfo"
	"github.com/burhon97/senior-kit/cli/internal/generate"
	"github.com/burhon97/senior-kit/cli/internal/hook"
	"github.com/burhon97/senior-kit/cli/internal/host"
	"github.com/burhon97/senior-kit/cli/internal/model"
	"github.com/burhon97/senior-kit/cli/internal/render"
	"github.com/burhon97/senior-kit/cli/internal/settings"
	"github.com/burhon97/senior-kit/cli/internal/state"
)

// Status of one check.
type Status string

// Check statuses. Only StatusFail makes the setup unhealthy.
const (
	StatusOK   Status = "ok"
	StatusWarn Status = "warn"
	StatusFail Status = "fail"
)

// Check is one diagnostic.
type Check struct {
	ID      string `json:"id"`
	Status  Status `json:"status"`
	Message string `json:"message"`
	Fix     string `json:"fix,omitempty"`
}

// Options tunes a run.
type Options struct {
	// MinVersion is the oldest CLI the caller (the plugin) supports.
	MinVersion string
}

// lookPath and pathVersion are replaced in tests.
var (
	lookPath    = exec.LookPath
	pathVersion = func(ctx context.Context, bin string) (string, error) {
		out, err := exec.CommandContext(ctx, bin, "version", "--json").Output() //nolint:gosec // G204: the seniorkit binary found on PATH
		if err != nil {
			return "", err
		}
		var info buildinfo.Info
		if err := json.Unmarshal(out, &info); err != nil {
			return "", err
		}
		return info.Version, nil
	}
)

// Run performs every check for the project at root.
func Run(ctx context.Context, root string, opts Options) []Check {
	var out []Check
	add := func(id string, st Status, msg, fix string) {
		out = append(out, Check{ID: id, Status: st, Message: msg, Fix: fix})
	}

	v := buildinfo.Version
	switch {
	case opts.MinVersion != "" && !buildinfo.AtLeast(v, opts.MinVersion):
		add("cli-version", StatusFail, fmt.Sprintf("seniorkit %s is older than the required %s", v, opts.MinVersion),
			"brew upgrade seniorkit, or go install github.com/burhon97/senior-kit/cli/cmd/seniorkit@latest")
	default:
		add("cli-version", StatusOK, "seniorkit "+v, "")
	}

	// The hooks call `seniorkit` by name, so it must resolve on PATH.
	if bin, err := lookPath("seniorkit"); err != nil {
		add("on-path", StatusFail, "seniorkit is not on PATH, so the hooks cannot run it",
			"install seniorkit (brew install seniorkit) or add its directory to PATH")
	} else {
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		pv, err := pathVersion(cctx, bin)
		cancel()
		switch {
		case err != nil:
			add("on-path", StatusFail, fmt.Sprintf("%s does not run: %v", bin, err), "reinstall seniorkit")
		case pv != v && v != "dev":
			add("on-path", StatusWarn, fmt.Sprintf("the hooks run %s (%s), not this binary (%s)", bin, pv, v), "upgrade the seniorkit on PATH")
		default:
			add("on-path", StatusOK, bin, "")
		}
	}

	st, err := state.Load(root)
	switch {
	case err != nil:
		add("state", StatusFail, err.Error(), "fix or delete "+state.Path+", then run seniorkit init")
	case len(st.Packs) == 0:
		add("state", StatusFail, "SeniorKit has not been set up here ("+state.Path+" is missing)", "seniorkit init")
	default:
		add("state", StatusOK, fmt.Sprintf("%s: %d pack(s), written by seniorkit %s", state.Path, len(st.Packs), st.ToolVersion), "")
	}

	hosts := []string{host.Claude}
	if st != nil && len(st.Hosts) > 0 {
		hosts = st.Hosts
	}
	for _, t := range render.Targets {
		if t.Name == model.TargetClaude && !slices.Contains(hosts, host.Claude) {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, t.File)); err != nil {
			add("config:"+t.File, StatusWarn, t.File+" is missing", "seniorkit update")
		} else {
			add("config:"+t.File, StatusOK, t.File, "")
		}
	}

	if slices.Contains(hosts, host.Claude) {
		out = append(out, hooksCheck(root, "hooks", settings.Path, settings.Desired(), "Claude Code"))
	}
	if slices.Contains(hosts, host.Codex) {
		c := hooksCheck(root, "hooks:codex", settings.CodexPath, settings.DesiredCodex(), "Codex")
		if c.Status == StatusOK {
			c.Message += "; Codex runs them once you trust them (/hooks in Codex)"
		}
		out = append(out, c)
	}
	if st != nil && len(st.Packs) > 0 {
		out = append(out, staleCheck(root))
		out = append(out, toolChecks(root)...)
	}
	if _, err := lookPath("git"); err != nil {
		add("tool:git", StatusFail, "git is not installed; commit checks cannot inspect changes", "install git")
	}
	if data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(render.GitHookPath))); err == nil && strings.Contains(string(data), render.GitHookMarker) { //nolint:gosec // G304: fixed path under root
		add("git-hook", StatusOK, render.GitHookPath+" runs seniorkit hook git-pre-commit", "")
	}
	return out
}

// Healthy reports whether no check failed.
func Healthy(cs []Check) bool {
	return !slices.ContainsFunc(cs, func(c Check) bool { return c.Status == StatusFail })
}

func hooksCheck(root, id, path string, desired []settings.Group, tool string) Check {
	c := Check{ID: id}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path))) //nolint:gosec // G304: fixed path under root
	if errors.Is(err, fs.ErrNotExist) {
		c.Status, c.Message, c.Fix = StatusFail, path+" is missing, so no hooks enforce the rules", "seniorkit update"
		return c
	}
	if err != nil {
		c.Status, c.Message = StatusFail, err.Error()
		return c
	}
	var doc struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		c.Status, c.Message, c.Fix = StatusFail, path+" is not valid JSON: "+err.Error(), "fix the file; "+tool+" ignores it until then"
		return c
	}
	have := map[string]bool{}
	for _, groups := range doc.Hooks {
		for _, g := range groups {
			for _, h := range g.Hooks {
				have[h.Command] = true
			}
		}
	}
	var missing []string
	for _, g := range desired {
		for _, h := range g.Hooks {
			if !have[h.Command] {
				missing = append(missing, strings.TrimPrefix(h.Command, settings.CommandPrefix))
			}
		}
	}
	if len(missing) > 0 {
		c.Status, c.Message = StatusFail, "hooks not registered: "+strings.Join(missing, ", ")
		c.Fix = "seniorkit update (if you removed them on purpose, this is expected)"
		return c
	}
	c.Status, c.Message = StatusOK, tool+": secret-scan, pre-commit, and dep-audit hooks registered"
	return c
}

// staleCheck compares the state file with a fresh scan.
func staleCheck(root string) Check {
	c := Check{ID: "up-to-date"}
	plan, err := generate.Build(root, generate.Options{})
	if err != nil {
		c.Status, c.Message = StatusWarn, "could not re-scan: "+err.Error()
		return c
	}
	added, removed := plan.FacetDelta()
	if len(added)+len(removed) > 0 || plan.Pending() {
		c.Status, c.Message, c.Fix = StatusWarn, "the generated config is out of date with the project", "seniorkit update"
		return c
	}
	c.Status, c.Message = StatusOK, "generated config matches the project"
	return c
}

// toolChecks reports the external programs the verify commands and audits
// need. A missing one makes that check skip with a warning, so it is a warn.
func toolChecks(root string) []Check {
	checks, err := hook.Resolve(root)
	if err != nil || checks == nil {
		return nil
	}
	var tools []string
	for _, c := range checks.Verify {
		tools = append(tools, c.Argv[0])
	}
	for _, a := range checks.Audits {
		tools = append(tools, a.Argv[0])
	}
	slices.Sort(tools)
	var out []Check
	for _, t := range slices.Compact(tools) {
		if p, err := lookPath(t); err != nil {
			out = append(out, Check{ID: "tool:" + t, Status: StatusWarn, Message: t + " is not installed; checks that use it are skipped", Fix: "install " + t})
		} else {
			out = append(out, Check{ID: "tool:" + t, Status: StatusOK, Message: p})
		}
	}
	return out
}
