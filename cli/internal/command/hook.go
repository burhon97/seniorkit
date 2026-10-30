package command

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/burhon97/senior-kit/cli/internal/hook"
)

func newHookCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "hook",
		Short: "Run a check from a Claude Code or git hook",
		Long: `Runs one of the checks behind the hooks that seniorkit init writes to .claude/settings.json.
Claude Code passes the tool call as JSON on stdin.

Exit codes: 0 allow, 2 block (the reason is printed to stderr for Claude). If the hook itself
cannot run (bad input, missing tool), it warns on stderr and allows the action.`,
	}
	var timeout time.Duration
	type check func(context.Context, *hook.Input, hook.Options) hook.Result
	add := func(name, short string, fn check) {
		c := &cobra.Command{
			Use:   name,
			Short: short,
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				return runHook(cmd, ExitBlock, func(ctx context.Context) hook.Result {
					in, err := hook.ParseInput(cmd.InOrStdin())
					if err != nil {
						return hook.Result{Warnings: []string{fmt.Sprintf("%s skipped: %v", name, err)}}
					}
					return fn(ctx, in, hook.Options{Timeout: timeout})
				})
			},
		}
		c.Flags().DurationVar(&timeout, "timeout", hook.DefaultTimeout, "limit for the commands this hook runs")
		cmd.AddCommand(c)
	}
	add("secret-scan", "Block writes and commits that contain secrets",
		func(ctx context.Context, in *hook.Input, _ hook.Options) hook.Result { return hook.SecretScan(ctx, in) })
	add("pre-commit", "Run the project's lint, typecheck, and test commands before git commit", hook.PreCommit)
	add("dep-audit", "Audit dependencies when a commit changes a manifest or lockfile", hook.DepAudit)

	git := &cobra.Command{
		Use:   "git-pre-commit",
		Short: "All checks, for the git pre-commit hook installed by --git-hooks",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// git blocks on any non-zero exit; 1 is conventional.
			return runHook(cmd, ExitFailure, func(ctx context.Context) hook.Result {
				out, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
				if err != nil {
					return hook.Result{Warnings: []string{fmt.Sprintf("not in a git work tree: %v", err)}}
				}
				return hook.GitPreCommit(ctx, strings.TrimSpace(string(out)), hook.Options{Timeout: timeout})
			})
		},
	}
	git.Flags().DurationVar(&timeout, "timeout", hook.DefaultTimeout, "limit for the commands this hook runs")
	cmd.AddCommand(git)
	return cmd
}

// runHook runs fn and maps its result to an exit code. A panic is reported
// as a warning and allows the action: a broken hook must not wedge the user.
func runHook(cmd *cobra.Command, blockCode int, fn func(context.Context) hook.Result) (err error) {
	stderr := cmd.ErrOrStderr()
	defer func() {
		if p := recover(); p != nil {
			fmt.Fprintf(stderr, "seniorkit: warning: hook failed internally, action allowed: %v\n", p)
			err = nil
		}
	}()
	res := fn(cmd.Context())
	res.Write(stderr)
	if res.Blocked {
		return &ExitError{Code: blockCode}
	}
	return nil
}
