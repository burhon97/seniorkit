package command

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/burhon97/seniorkit/cli/internal/buildinfo"
	"github.com/burhon97/seniorkit/cli/internal/selfupdate"
)

// newUpdater and executable are replaced in tests.
var (
	newUpdater = selfupdate.New
	executable = os.Executable
)

func newUpgradeCmd() *cobra.Command {
	var (
		check   bool
		version string
	)
	cmd := &cobra.Command{
		Use:   "upgrade",
		Short: "Upgrade seniorkit to the latest release",
		Long: `Downloads the latest seniorkit release (or --version) for this computer from GitHub,
checks it against the release's checksums.txt, and, when cosign is installed, verifies the
release signature too. Then it replaces this binary. Nothing is changed unless every check
passes. This is the only command that uses the network on its own, and only when you run it.

A seniorkit installed with Homebrew is upgraded with brew upgrade seniorkit instead. A
development build (go install from a branch, or make build) has no release to compare:
pass --version to replace it with a release.

--check only reports whether a newer release exists.

Exit codes: 0 upgraded or already up to date, 1 error, 3 a newer release exists (--check).`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			current := buildinfo.Version
			exe, err := executable()
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			if resolved, err := filepath.EvalSymlinks(exe); err == nil {
				exe = resolved
			}
			if brew := selfupdate.Managed(exe); brew != "" && !check {
				return &ExitError{Code: ExitFailure, Err: fmt.Errorf("seniorkit was installed with Homebrew (%s): upgrade it with `%s`", exe, brew)}
			}
			if buildinfo.Development(current) && version == "" && !check {
				return &ExitError{Code: ExitFailure, Err: fmt.Errorf("this is a development build (%s) with no release to compare: pass --version vX.Y.Z to replace it with a release", current)}
			}

			u := newUpdater()
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			target := version
			if target == "" {
				if target, err = u.Latest(ctx); err != nil {
					return &ExitError{Code: ExitFailure, Err: err}
				}
			} else if target, err = selfupdate.Normalize(target); err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}

			newer := selfupdate.Newer(current, target)
			if check {
				if !newer {
					fmt.Fprintf(out, "seniorkit %s is up to date (latest release: %s).\n", current, target)
					return nil
				}
				fmt.Fprintf(out, "seniorkit %s is available (this is %s). Run `seniorkit upgrade` to install it.\n", target, current)
				return &ExitError{Code: ExitPending, Err: errors.New("a newer release exists")}
			}
			if version == "" && !newer {
				fmt.Fprintf(out, "seniorkit %s is up to date (latest release: %s).\n", current, target)
				return nil
			}

			fmt.Fprintf(out, "Downloading seniorkit %s for %s/%s...\n", target, u.GOOS, u.GOARCH)
			res, err := u.Install(ctx, target, exe)
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			if res.Signature {
				fmt.Fprintln(out, "Signature and checksum OK.")
			} else {
				fmt.Fprintln(out, "Checksum OK (install cosign to also verify the release signature).")
			}
			fmt.Fprintf(out, "Upgraded seniorkit %s to %s: %s.\n", current, target, exe)
			fmt.Fprintln(out, "Run `seniorkit setup` to refresh SeniorKit's commands in Codex, and `seniorkit update` in each project for the new agents and rules.")
			return nil
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "only report whether a newer release exists")
	cmd.Flags().StringVar(&version, "version", "", "install this release (e.g. v0.2.0) instead of the latest, also to go back to an older one")
	return cmd
}
