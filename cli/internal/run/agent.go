package run

import "context"

// Agent is the AI coding tool that runs the tasks: Claude Code or Codex.
// Each starts headless sessions that build one task, reports the usage left
// on the user's plan, and says how to run SeniorKit's build command.
type Agent interface {
	Name() string // "claude" or "codex"
	Binary() string
	// Probe reads the current usage with the smallest possible session.
	Probe(ctx context.Context) (Usage, error)
	Start(ctx context.Context, s SessionSpec) (*Session, error)
	// DetectTier reads the user's plan from the tool's local config.
	DetectTier(home string) Tier
	// BuildCommand is how a session runs SeniorKit's build for a task.
	BuildCommand(id string) string
}

// Name is the agent's id.
func (Claude) Name() string { return "claude" }

// Binary is the claude binary.
func (c Claude) Binary() string { return c.bin() }

// DetectTier reads the Claude plan.
func (Claude) DetectTier(home string) Tier { return DetectTier(home) }

// BuildCommand runs the plugin command.
func (Claude) BuildCommand(id string) string { return "/seniorkit:build " + id }
