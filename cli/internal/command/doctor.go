package command

import (
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/burhon97/senior-kit/cli/internal/buildinfo"
	"github.com/burhon97/senior-kit/cli/internal/doctor"
)

func newDoctorCmd() *cobra.Command {
	var (
		dir    string
		asJSON bool
		opts   doctor.Options
	)
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check that SeniorKit's config, hooks, and tools work in this project",
		Long: `Checks the seniorkit binary the hooks call, the state and config files, the hooks registered in
.claude/settings.json, whether the config is current, and the tools the checks need.

Exit codes: 0 healthy (warnings allowed), 1 at least one check failed.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := filepath.Abs(dir)
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			checks := doctor.Run(cmd.Context(), root, opts)
			healthy := doctor.Healthy(checks)
			out := cmd.OutOrStdout()
			if asJSON {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				if err := enc.Encode(map[string]any{
					"schemaVersion": 1, "toolVersion": buildinfo.Version, "root": root, "healthy": healthy, "checks": checks,
				}); err != nil {
					return &ExitError{Code: ExitFailure, Err: err}
				}
			} else {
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
			if !healthy {
				return &ExitError{Code: ExitFailure}
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "C", ".", "project root")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON (schemas/doctor-output.v1.json)")
	cmd.Flags().StringVar(&opts.MinVersion, "min-version", "", "fail unless seniorkit is at least this version")
	return cmd
}
