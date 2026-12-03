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
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/burhon97/senior-kit/cli/internal/audience"
	"github.com/burhon97/senior-kit/cli/internal/buildinfo"
	"github.com/burhon97/senior-kit/cli/internal/generate"
	"github.com/burhon97/senior-kit/cli/internal/hook"
	"github.com/burhon97/senior-kit/cli/internal/host"
	"github.com/burhon97/senior-kit/cli/internal/model"
	"github.com/burhon97/senior-kit/cli/internal/render"
	"github.com/burhon97/senior-kit/cli/internal/settings"
	"github.com/burhon97/senior-kit/cli/internal/state"
	"github.com/burhon97/senior-kit/cli/internal/toolinstall"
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
	// Install is the command `seniorkit doctor --fix` runs, after asking, to
	// install the missing tool; empty when no known installer is available.
	Install []string `json:"install,omitempty"`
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
	case opts.MinVersion != "" && buildinfo.Development(v):
		add("cli-version", StatusOK, fmt.Sprintf("seniorkit %s (a development build: not compared with the required %s)", v, opts.MinVersion), "")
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
		out = append(out, hooksCheck(root, "hooks", settings.Path, settings.Desired(), "Claude Code", st))
	}
	if slices.Contains(hosts, host.Codex) {
		c := hooksCheck(root, "hooks:codex", settings.CodexPath, settings.DesiredCodex(), "Codex", st)
		if c.Status == StatusOK {
			c.Message += "; Codex runs them once you trust them (/hooks in Codex)"
		}
		out = append(out, c, codexTrustCheck(root))
	}
	if st != nil && len(st.Packs) > 0 {
		out = append(out, staleCheck(root))
		out = append(out, toolChecks(ctx, root)...)
	}
	out = append(out, audienceCheck(root))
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

func hooksCheck(root, id, path string, desired []settings.Group, tool string, st *state.State) Check {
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
	// A hook the state file says SeniorKit wrote, and that is gone, was
	// removed by the user: update keeps it removed, so it is a warning.
	// With every hook gone nothing enforces the rules: that stays a failure.
	removedByUser := st != nil && len(missing) < len(settings.Commands(desired)) && !slices.ContainsFunc(missing, func(name string) bool {
		return !slices.Contains(st.Files[path].Blocks, "hook:"+settings.CommandPrefix+name)
	})
	switch {
	case len(missing) > 0 && removedByUser:
		c.Status, c.Message = StatusWarn, "hooks you removed, so they do not run: "+strings.Join(missing, ", ")
		c.Fix = "to put them back: seniorkit update --reset-block " + path
		return c
	case len(missing) > 0:
		c.Status, c.Message = StatusFail, "hooks not registered: "+strings.Join(missing, ", ")
		c.Fix = "seniorkit update"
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

// goos is the platform installs are picked for; tests replace it.
var goos = runtime.GOOS

// toolChecks reports the external programs the verify commands and audits
// need, and what those need in turn (a JDK for Maven and the wrappers),
// dependencies first so --fix installs them in order. A missing one makes
// its check skip with a warning, so it is a warn.
func toolChecks(ctx context.Context, root string) []Check {
	checks, err := hook.Resolve(root)
	if err != nil || checks == nil {
		return nil
	}
	dirs := map[string][]string{} // project scripts (./mvnw) by package directory
	var names []string
	var add func(string)
	add = func(name string) {
		if slices.Contains(names, name) {
			return
		}
		if t, ok := toolinstall.Find(name); ok {
			for _, n := range t.Needs {
				add(n)
			}
		}
		names = append(names, name)
	}
	use := func(argv []string, dir string) {
		if strings.HasPrefix(argv[0], "./") && !slices.Contains(dirs[argv[0]], dir) {
			dirs[argv[0]] = append(dirs[argv[0]], dir)
		}
		add(argv[0])
	}
	for _, c := range checks.Verify {
		use(c.Argv, c.Dir)
	}
	for _, a := range checks.Audits {
		use(a.Argv, a.Dir)
	}
	out := make([]Check, 0, len(names))
	for _, name := range names {
		if strings.HasPrefix(name, "./") {
			out = append(out, scriptCheck(root, name, dirs[name]))
			continue
		}
		out = append(out, toolCheck(ctx, name))
	}
	return out
}

// scriptCheck reports a committed project script such as ./mvnw in each
// package that runs it.
func scriptCheck(root, name string, dirs []string) Check {
	c := Check{ID: "tool:" + name}
	var missing []string
	for _, d := range dirs {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(d), filepath.FromSlash(name))); err != nil {
			missing = append(missing, path.Join(d, name))
		}
	}
	if len(missing) > 0 {
		c.Status, c.Message = StatusWarn, strings.Join(missing, ", ")+" is missing, so the checks that run it are skipped"
		c.Fix = "commit the build wrapper, or run seniorkit update if the project no longer has one"
		return c
	}
	c.Status, c.Message = StatusOK, name+" is committed"
	return c
}

func toolCheck(ctx context.Context, name string) Check {
	c := Check{ID: "tool:" + name}
	p, works := toolinstall.Works(ctx, name)
	if works {
		c.Status, c.Message = StatusOK, p
		return c
	}
	t, known := toolinstall.Find(name)
	what := name
	if known {
		what = t.Package
	}
	c.Status = StatusWarn
	if p != "" {
		c.Message = fmt.Sprintf("%s does not run (%s is not installed); checks that use it are skipped", p, what)
	} else {
		c.Message = name + " is not installed; checks that use it are skipped"
	}
	onPath := func(bin string) bool { _, err := toolinstall.LookPath(bin); return err == nil }
	switch m, ok := t.Pick(goos, onPath); {
	case known && ok:
		c.Install = m.Argv
		c.Fix = fmt.Sprintf("seniorkit doctor --fix (runs `%s`)", strings.Join(m.Argv, " "))
	case known:
		c.Fix = fmt.Sprintf("install %s: %s", what, t.Manual)
	default:
		c.Fix = "install " + name
	}
	return c
}

// audienceCheck shows who the commands talk to; an invalid stored value
// warns, since the commands then fall back to matching the user's level.
func audienceCheck(root string) Check {
	s, err := audience.Resolve(root)
	if err != nil {
		return Check{ID: "audience", Status: StatusWarn, Message: err.Error(), Fix: "seniorkit config set audience developer|non-developer|auto"}
	}
	msg := "audience: " + s.Value
	switch s.Source {
	case audience.SourceDefault:
		msg += " (not set; commands match your level as you go)"
	case audience.SourceEnv:
		msg += " (from " + audience.EnvVar + ")"
	default:
		msg += " (from " + s.Path + ")"
	}
	return Check{ID: "audience", Status: StatusOK, Message: msg}
}
