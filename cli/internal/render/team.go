package render

import "github.com/burhon97/senior-kit/cli/internal/pack"

// File is a whole generated file.
type File struct {
	Path    string // slash path relative to the project root
	Content []byte
}

// Side is one side of the project (frontend or backend). In a monorepo it
// covers the packages that provide that side, listed in Dirs.
type Side struct {
	Role  string // one of pack.Roles
	Stack string // detected stack for this side, e.g. "Go (chi)"
	Dirs  []string
}

// Member is one agent the project's team needs. SeniorKit writes a built-in
// agent for each (see Agents); /seniorkit:skills searches the web for a
// better agent and for skills that fit each member, reviews them, and
// installs the ones the user approves under Name, so the other commands
// can find them by role.
type Member struct {
	Name  string   `json:"name"`           // agent file name, e.g. backend-dev
	Kind  string   `json:"kind"`           // pack.Agent*
	Side  string   `json:"side,omitempty"` // one of pack.Roles; empty for the whole project
	Stack string   `json:"stack"`          // e.g. "Go (chi)"
	Dirs  []string `json:"dirs,omitempty"` // the side's packages in a monorepo
	// Agent says whose agent file the member has after this run:
	// AgentBuiltin (SeniorKit's, kept current), AgentOwn (the user's, or one
	// installed from the web), or AgentNone (the user deleted the built-in one).
	Agent string `json:"agent"`
}

// Member.Agent values.
const (
	AgentBuiltin = "builtin"
	AgentOwn     = "own"
	AgentNone    = "none"
)

// Team lists the agents a project needs: a developer and a reviewer for each
// detected side (or one general pair when no side was detected), then a
// security reviewer and a test writer for the whole project, and a QA
// engineer only when the project runs as an app or API (runs).
func Team(whole Side, sides []Side, runs bool) []Member {
	var out []Member
	if len(sides) == 0 {
		out = append(out,
			Member{Name: "developer", Kind: pack.AgentDev, Stack: whole.Stack},
			Member{Name: "code-reviewer", Kind: pack.AgentReviewer, Stack: whole.Stack})
	}
	for _, s := range sides {
		out = append(out,
			Member{Name: s.Role + "-dev", Kind: pack.AgentDev, Side: s.Role, Stack: s.Stack, Dirs: s.Dirs},
			Member{Name: s.Role + "-reviewer", Kind: pack.AgentReviewer, Side: s.Role, Stack: s.Stack, Dirs: s.Dirs})
	}
	out = append(out,
		Member{Name: "security-reviewer", Kind: pack.AgentSecurity, Stack: whole.Stack},
		Member{Name: "test-writer", Kind: pack.AgentTest, Stack: whole.Stack})
	if runs {
		out = append(out, Member{Name: "qa-engineer", Kind: pack.AgentQA, Stack: whole.Stack})
	}
	return out
}

// GitHookPath is where --git-hooks installs the pre-commit hook.
const GitHookPath = ".git/hooks/pre-commit"

// GitHookMarker identifies a pre-commit hook SeniorKit wrote.
const GitHookMarker = "# seniorkit:managed"

// GitHook is the pre-commit script for agents without Claude Code hooks
// (Codex and plain git). It degrades to a warning when seniorkit is missing
// so a fresh clone can still commit.
const GitHook = `#!/bin/sh
` + GitHookMarker + ` (installed by seniorkit init --git-hooks; remove this file to opt out)
if ! command -v seniorkit >/dev/null 2>&1; then
  echo "seniorkit: not installed, skipping pre-commit checks" >&2
  exit 0
fi
exec seniorkit hook git-pre-commit
`
