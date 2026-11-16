package doctor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/burhon97/senior-kit/cli/internal/toolinstall"
)

// installTimeout bounds one install; a JDK download can take minutes.
const installTimeout = 20 * time.Minute

// Install is a missing tool that `seniorkit doctor --fix` can install.
type Install struct {
	Tool    string   `json:"tool"`
	Package string   `json:"package"`
	Argv    []string `json:"command"`
}

// Command is the install command as the user sees it before approving.
func (i Install) Command() string { return strings.Join(i.Argv, " ") }

// Installs lists the installs the checks offer, in check order (a tool's
// dependencies come before it). only, when not empty, keeps those tools.
func Installs(cs []Check, only []string) []Install {
	var out []Install
	for _, c := range cs {
		name, ok := strings.CutPrefix(c.ID, "tool:")
		if !ok || len(c.Install) == 0 || (len(only) > 0 && !slices.Contains(only, name)) {
			continue
		}
		pkg := name
		if t, ok := toolinstall.Find(name); ok {
			pkg = t.Package
		}
		out = append(out, Install{Tool: name, Package: pkg, Argv: c.Install})
	}
	return out
}

// runInstall executes an install command; tests replace it. The user's
// terminal stays attached, so an installer can ask for a password.
var runInstall = func(ctx context.Context, argv []string, out io.Writer) error {
	bin, err := exec.LookPath(argv[0])
	if err != nil {
		return fmt.Errorf("%s is not installed", argv[0])
	}
	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, argv[1:]...) //nolint:gosec // G204: a fixed command from the tool catalog, approved by the user
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, out, out
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("timed out after %s", installTimeout)
		}
		return err
	}
	return nil
}

// Run installs the tool and confirms it now works.
func (i Install) Run(ctx context.Context, out io.Writer) error {
	if err := runInstall(ctx, i.Argv, out); err != nil {
		return fmt.Errorf("`%s` failed: %w", i.Command(), err)
	}
	if _, ok := toolinstall.Works(ctx, i.Tool); !ok {
		return fmt.Errorf("`%s` finished, but %s still does not run here; open a new terminal (so PATH is reloaded) and run seniorkit doctor again", i.Command(), i.Tool)
	}
	return nil
}
