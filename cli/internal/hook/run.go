package hook

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/burhon97/senior-kit/cli/internal/toolinstall"
)

// tailSize is how much command output is kept for the block message.
const tailSize = 64 << 10

type runResult struct {
	Output   string
	ExitCode int
	TimedOut bool
	NotFound bool
	Err      error // could not start, or failed other than by exit code
}

// lookPath and missingNeed are replaced in tests.
var (
	lookPath    = exec.LookPath
	missingNeed = toolinstall.MissingNeed
)

// exitNotFound is the shell's "command not found" status: a script such as
// `npm test` ran, but the tool it calls is not installed.
const exitNotFound = 127

// run executes argv in dir without a shell. CI=true keeps test runners such
// as Vitest out of watch mode; color is off so output reads well in a message.
func run(ctx context.Context, dir string, argv []string, timeout time.Duration) runResult {
	return runEnv(ctx, dir, argv, timeout, nil)
}

// runEnv is run with extra environment variables, which win over the
// user's own (measurements point tool caches at a fresh folder).
func runEnv(ctx context.Context, dir string, argv []string, timeout time.Duration, env []string) runResult {
	if len(argv) == 0 {
		return runResult{Err: errors.New("empty command")}
	}
	name := argv[0]
	if strings.HasPrefix(name, "./") {
		// A script in the package, like ./mvnw or ./gradlew: resolve it against
		// dir, not the hook's own working directory.
		abs, err := filepath.Abs(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			return runResult{Err: err}
		}
		name = abs
	}
	bin, err := lookPath(name)
	if err != nil {
		return runResult{NotFound: true, Err: err}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, argv[1:]...) //nolint:gosec // G204: argv comes from the embedded packs, not from the repo
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), "CI=true", "NO_COLOR=1", "FORCE_COLOR=0"), env...)
	killGroup(cmd)
	cmd.WaitDelay = 2 * time.Second
	out := &tail{max: tailSize}
	cmd.Stdout, cmd.Stderr = out, out

	err = cmd.Run()
	res := runResult{Output: out.String()}
	var ee *exec.ExitError
	switch {
	case ctx.Err() != nil && errors.Is(ctx.Err(), context.DeadlineExceeded):
		res.TimedOut = true
	case errors.As(err, &ee):
		res.ExitCode = ee.ExitCode()
	case err != nil:
		res.Err = err
	}
	return res
}

// tail keeps the last max bytes written to it.
type tail struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if over := len(t.buf) - t.max; over > 0 {
		t.buf = t.buf[over:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}

// lastLines returns at most n trailing lines of s.
func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
