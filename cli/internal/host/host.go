// Package host works out which AI coding tool SeniorKit runs in, so `init`
// sets the project up for it: Claude Code or Codex.
package host

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// The AI coding tools SeniorKit sets up.
const (
	Claude = "claude"
	Codex  = "codex"
)

// All lists every host, in the order files are generated.
var All = []string{Claude, Codex}

// EnvOverride names the variable that forces the hosts (claude, codex, or both).
const EnvOverride = "SENIORKIT_AGENT"

// Detection is which tool started SeniorKit, and how SeniorKit knows.
type Detection struct {
	Host string `json:"host,omitempty"` // Claude, Codex, or "" from a plain terminal
	Why  string `json:"why"`
}

// proc is one process: its parent and its command line (or file name).
type proc struct {
	ppid int
	args string
}

// Detect reports the tool SeniorKit runs in: the nearest parent process
// that is Claude Code or Codex, else the variables each sets in its shell.
func Detect() Detection {
	return detect(os.Getppid(), processTable, os.Getenv)
}

func detect(ppid int, table func() map[int]proc, getenv func(string) string) Detection {
	if t := table(); t != nil {
		seen := map[int]bool{}
		for pid := ppid; pid > 1 && !seen[pid]; pid = t[pid].ppid {
			seen[pid] = true
			p, ok := t[pid]
			if !ok {
				break
			}
			if h := hostOf(p.args); h != "" {
				return Detection{Host: h, Why: "started by " + name(h)}
			}
		}
	}
	// Codex first: Codex started from Claude Code inherits CLAUDECODE, while
	// Claude Code never sets the CODEX_* variables, so they mean Codex is
	// the innermost tool.
	switch {
	case getenv("CODEX_THREAD_ID") != "" || getenv("CODEX_SANDBOX") != "" ||
		getenv("CODEX_SANDBOX_NETWORK_DISABLED") != "" || getenv("CODEX_CI") != "":
		return Detection{Host: Codex, Why: "running in a Codex shell"}
	case getenv("CLAUDECODE") != "" || getenv("CLAUDE_CODE_ENTRYPOINT") != "":
		return Detection{Host: Claude, Why: "running in a Claude Code shell"}
	}
	return Detection{Why: "not started by Claude Code or Codex"}
}

// hostOf recognizes Claude Code or Codex from a process's command line:
// the native binaries, or Node running their npm packages.
func hostOf(args string) string {
	low := strings.ToLower(args)
	switch {
	case strings.Contains(low, "@anthropic-ai/claude-code"):
		return Claude
	case strings.Contains(low, "@openai/codex"):
		return Codex
	}
	fields := strings.Fields(low)
	for i, f := range fields {
		if i > 1 {
			break
		}
		base := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(strings.ReplaceAll(f, `\`, "/")), ".exe"), ".js")
		switch base {
		case Claude:
			return Claude
		case Codex:
			return Codex
		}
		if i == 0 && base != "node" && base != "bun" && base != "deno" {
			break
		}
	}
	return ""
}

func name(h string) string {
	if h == Codex {
		return "Codex"
	}
	return "Claude Code"
}

// Name is how users know a host.
func Name(h string) string { return name(h) }

// Installed lists the hosts whose command is on PATH.
func Installed() []string {
	var out []string
	for _, h := range All {
		if _, err := exec.LookPath(h); err == nil {
			out = append(out, h)
		}
	}
	return out
}

// Parse reads "claude", "codex", or "both" (comma lists too).
func Parse(s string) ([]string, bool) {
	var out []string
	for part := range strings.SplitSeq(strings.ToLower(s), ",") {
		switch p := strings.TrimSpace(part); p {
		case "both", "all":
			out = append(out, All...)
		case Claude, "claude-code":
			out = append(out, Claude)
		case Codex:
			out = append(out, Codex)
		case "":
		default:
			return nil, false
		}
	}
	return Sorted(out), len(out) > 0
}

// Sorted returns hosts in All order without duplicates.
func Sorted(hs []string) []string {
	out := make([]string, 0, len(All))
	for _, h := range All {
		if slices.Contains(hs, h) {
			out = append(out, h)
		}
	}
	return out
}
