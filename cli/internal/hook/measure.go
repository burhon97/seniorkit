package hook

import (
	"context"
	"path/filepath"
	"time"

	"github.com/burhon97/senior-kit/cli/internal/model"
)

// Timing is one timed run of a project command.
type Timing struct {
	Command  string        // as the user would type it, with its directory
	Duration time.Duration // wall time; zero when it did not run
	ExitCode int
	// Skipped says why the command did not run (a missing tool, nothing to
	// check); empty when it ran.
	Skipped  string
	TimedOut bool
	// Tail is the end of the output of a run that failed, for the report.
	Tail string
}

// OK reports whether the command ran and passed.
func (t Timing) OK() bool { return t.Skipped == "" && !t.TimedOut && t.ExitCode == 0 }

// Time runs c in root the way the pre-commit hook does (no shell, CI=true,
// the whole process tree stopped at the timeout, missing tools reported
// rather than failed) and measures how long it takes. c must come from the
// embedded packs or SeniorKit's own tables, never from repository files.
// env adds environment variables for this run only.
func Time(ctx context.Context, root string, c model.Command, timeout time.Duration, env ...string) Timing {
	t := Timing{Command: c.String()}
	argv, skip, nothing := prepare(ctx, root, c)
	switch {
	case nothing:
		t.Skipped = "no files to check"
		return t
	case skip != "":
		t.Skipped = skip
		return t
	}
	start := time.Now()
	r := runEnv(ctx, filepath.Join(root, filepath.FromSlash(c.Dir)), argv, timeout, env)
	t.Duration = time.Since(start)
	switch {
	case r.NotFound:
		t.Skipped = "`" + c.String() + "` skipped: " + argv[0] + " is not installed"
		t.Duration = 0
	case r.Err != nil && !r.TimedOut:
		t.Skipped = "`" + c.String() + "` could not run: " + r.Err.Error()
		t.Duration = 0
	case r.ExitCode == exitNotFound:
		t.Skipped = "`" + c.String() + "` skipped: a tool it calls is not installed (exit 127)"
		t.Duration = 0
	default:
		t.TimedOut, t.ExitCode = r.TimedOut, r.ExitCode
		if !t.OK() {
			t.Tail = lastLines(r.Output, 15)
		}
	}
	return t
}
