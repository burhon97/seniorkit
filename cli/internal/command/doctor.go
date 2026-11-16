package command

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"slices"

	"github.com/spf13/cobra"

	"github.com/burhon97/senior-kit/cli/internal/buildinfo"
	"github.com/burhon97/senior-kit/cli/internal/doctor"
)

// installResult is one --fix install in the JSON output.
type installResult struct {
	doctor.Install
	Status string `json:"status"` // installed, failed, skipped (declined), pending (not approved)
	Error  string `json:"error,omitempty"`
}

func newDoctorCmd() *cobra.Command {
	var (
		dir    string
		asJSON bool
		fix    bool
		yes    bool
		tools  []string
		opts   doctor.Options
	)
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check that SeniorKit's config, hooks, and tools work in this project",
		Long: `Checks the seniorkit binary the hooks call, the state and config files, the hooks registered in
.claude/settings.json, whether the config is current, and the tools the checks need.

--fix installs the missing tools that have a known installer on this computer (Homebrew, winget,
go install, npm, pipx, or uv), one at a time: it shows the exact command and asks before each.
--yes approves them without asking, and --tool limits --fix to the named tools. Nothing is ever
installed without --fix, and a non-interactive --fix without --yes installs nothing.

Exit codes: 0 healthy (warnings allowed), 1 at least one check or install failed, 3 installs
planned but not approved (non-interactive --fix without --yes).`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := filepath.Abs(dir)
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			if !fix && (yes || len(tools) > 0) {
				return &ExitError{Code: ExitFailure, Err: fmt.Errorf("--yes and --tool need --fix")}
			}
			ctx, in, out := cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout()
			checks := doctor.Run(ctx, root, opts)

			var results []installResult
			pending, failed := false, false
			if fix {
				// Install output goes to stderr so --json stays parseable.
				log := out
				if asJSON {
					log = cmd.ErrOrStderr()
				}
				installs := doctor.Installs(checks, tools)
				for _, t := range tools {
					if !slices.ContainsFunc(installs, func(i doctor.Install) bool { return i.Tool == t }) {
						fmt.Fprintf(log, "Nothing to install for %s: it works already, is not needed here, or has no installer on this computer.\n", t)
					}
				}
				interactive := !asJSON && !yes && isInteractive(in, out)
				switch {
				case len(installs) == 0:
					if len(tools) == 0 {
						fmt.Fprintln(log, "Nothing to install.")
					}
				case !yes && !interactive:
					pending = true
					fmt.Fprintln(log, "Not a terminal, so nothing was installed. Re-run with --yes to run:")
					for _, i := range installs {
						fmt.Fprintf(log, "  %s\n", i.Command())
						results = append(results, installResult{Install: i, Status: "pending"})
					}
				default:
					results, failed = runInstalls(cmd, installs, interactive, in, out, log)
					if len(results) > 0 {
						checks = doctor.Run(ctx, root, opts) // report the state after the installs
					}
				}
			}

			healthy := doctor.Healthy(checks)
			if asJSON {
				doc := map[string]any{
					"schemaVersion": 1, "toolVersion": buildinfo.Version, "root": root, "healthy": healthy, "checks": checks,
				}
				if fix {
					doc["installs"] = results
				}
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				if err := enc.Encode(doc); err != nil {
					return &ExitError{Code: ExitFailure, Err: err}
				}
			} else {
				printDoctor(out, checks, healthy)
			}
			switch {
			case !healthy || failed:
				return &ExitError{Code: ExitFailure}
			case pending:
				return &ExitError{Code: ExitPending}
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "C", ".", "project root")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON (schemas/doctor-output.v1.json)")
	cmd.Flags().StringVar(&opts.MinVersion, "min-version", "", "fail unless seniorkit is at least this version")
	cmd.Flags().BoolVar(&fix, "fix", false, "install the missing tools the checks need, asking before each")
	cmd.Flags().BoolVar(&yes, "yes", false, "with --fix: install without asking")
	cmd.Flags().StringSliceVar(&tools, "tool", nil, "with --fix: install only these tools (as doctor names them, e.g. mvn,java)")
	return cmd
}

// runInstalls asks for each install (unless approved with --yes), runs the
// approved ones in order, and reports whether any failed.
func runInstalls(cmd *cobra.Command, installs []doctor.Install, interactive bool, in io.Reader, out, log io.Writer) ([]installResult, bool) {
	r := bufio.NewReader(in)
	var results []installResult
	failed := false
	for _, i := range installs {
		if interactive && !confirm(r, out, fmt.Sprintf("Install %s with `%s`?", i.Package, i.Command())) {
			results = append(results, installResult{Install: i, Status: "skipped"})
			continue
		}
		fmt.Fprintf(log, "Installing %s: %s\n", i.Package, i.Command())
		if err := i.Run(cmd.Context(), log); err != nil {
			fmt.Fprintf(log, "Could not install %s: %v\n", i.Package, err)
			results = append(results, installResult{Install: i, Status: "failed", Error: err.Error()})
			failed = true
			continue
		}
		fmt.Fprintf(log, "Installed %s.\n", i.Package)
		results = append(results, installResult{Install: i, Status: "installed"})
	}
	if len(results) > 0 {
		fmt.Fprintln(log)
	}
	return results, failed
}

func printDoctor(out io.Writer, checks []doctor.Check, healthy bool) {
	for _, c := range checks {
		fmt.Fprintf(out, "%-5s %-22s %s\n", c.Status, c.ID, c.Message)
		if c.Fix != "" && c.Status != doctor.StatusOK {
			fmt.Fprintf(out, "      %-22s fix: %s\n", "", c.Fix)
		}
	}
	if healthy {
		fmt.Fprintln(out, "\nHealthy.")
	} else {
		fmt.Fprintln(out, "\nNot healthy: fix the failed checks above.")
	}
}
