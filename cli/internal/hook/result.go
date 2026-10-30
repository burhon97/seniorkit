package hook

import (
	"fmt"
	"io"
	"strings"
)

// Result is the outcome of one hook.
type Result struct {
	// Blocked stops the tool call (Claude Code) or the commit (git).
	Blocked bool
	// Reason explains a block; it is shown to Claude, which acts on it.
	Reason string
	// Warnings never block.
	Warnings []string
}

func (r *Result) warn(format string, args ...any) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(format, args...))
}

func (r *Result) block(reason string) {
	r.Blocked = true
	if r.Reason != "" {
		r.Reason += "\n\n"
	}
	r.Reason += reason
}

// merge folds o into r.
func (r *Result) merge(o Result) {
	if o.Blocked {
		r.block(o.Reason)
	}
	r.Warnings = append(r.Warnings, o.Warnings...)
}

// Write prints warnings and the block reason to w (stderr).
func (r Result) Write(w io.Writer) {
	for _, m := range r.Warnings {
		fmt.Fprintln(w, "seniorkit: warning:", m)
	}
	if r.Blocked {
		fmt.Fprintln(w, strings.TrimRight(r.Reason, "\n"))
	}
}
