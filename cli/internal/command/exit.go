package command

import "fmt"

// Exit codes, documented in `seniorkit --help` and docs/commands.md.
const (
	ExitOK      = 0
	ExitFailure = 1
	ExitBlock   = 2 // a hook blocked the action (the code Claude Code expects)
	ExitPending = 3 // changes planned but not written (non-interactive without --yes)

	ExitBelowThreshold = 4 // an audit CI gate failed (--fail-under, --fail-on-new)
)

// ExitError carries a process exit code out of a command. Err may be nil
// when the command already reported everything it needed to.
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("exit status %d", e.Code)
	}
	return e.Err.Error()
}

func (e *ExitError) Unwrap() error { return e.Err }
