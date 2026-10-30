package command

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/burhon97/senior-kit/cli/internal/audit/project"
	"github.com/burhon97/senior-kit/cli/internal/buildinfo"
)

func newAuditCmd() *cobra.Command {
	var (
		dir       string
		format    string
		failUnder int
		up        uploadFlags
	)
	cmd := &cobra.Command{
		Use:   "audit",
		Short: "Score the project's AI setup, security, and quality, with fixes",
		Long: `Runs every check that applies to the detected stack and prints a 0-100 score per category
(security, AI setup, quality), the findings to fix first, and every finding by severity.
Nothing leaves your machine. The JSON report (schemas/audit-report.v1.json) holds file paths,
line numbers, and fixed messages only, never source code.

Suppress a finding with an entry (check, path, reason, optional expires) in
.seniorkit/audit-ignore.yaml, or a "seniorkit-ignore <check-id>: <reason>" comment on or
above the line.

Uploading is opt-in: --upload sends the report (never code) to the SeniorKit API after showing
exactly what it contains and asking you, or with --yes. --print-payload prints the JSON instead.

Exit codes: 0 done, 1 error, 3 upload not confirmed, 4 score below --fail-under.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if format != "text" && format != "json" {
				return &ExitError{Code: ExitFailure, Err: fmt.Errorf("--format %q: want text or json", format)}
			}
			if failUnder < 0 || failUnder > 100 {
				return &ExitError{Code: ExitFailure, Err: fmt.Errorf("--fail-under %d: want 0-100", failUnder)}
			}
			rep, err := project.Audit(cmd.Context(), dir, project.Options{ToolVersion: buildinfo.Version})
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			out := cmd.OutOrStdout()
			if up.printPayload {
				return printPayload(cmd, dir, rep, up)
			}
			if format == "json" {
				if err := rep.WriteJSON(out); err != nil {
					return &ExitError{Code: ExitFailure, Err: err}
				}
			} else {
				rep.WriteText(out)
			}
			if up.upload {
				if err := runUpload(cmd, dir, rep, up, format == "json"); err != nil {
					return err
				}
			}
			if rep.Score.Overall < failUnder {
				if format == "text" {
					fmt.Fprintf(cmd.ErrOrStderr(), "Score %d is below --fail-under %d.\n", rep.Score.Overall, failUnder)
				}
				return &ExitError{Code: ExitBelowThreshold}
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "C", ".", "project root")
	cmd.Flags().StringVar(&format, "format", "text", "output format: text or json")
	cmd.Flags().IntVar(&failUnder, "fail-under", 0, "exit 4 when the overall score is below this (for CI)")
	cmd.Flags().BoolVar(&up.upload, "upload", false, "upload the report (metadata only) after confirmation (run seniorkit login first)")
	cmd.Flags().BoolVarP(&up.yes, "yes", "y", false, "with --upload: do not ask for confirmation")
	cmd.Flags().BoolVar(&up.printPayload, "print-payload", false, "print the exact upload payload as JSON and send nothing")
	cmd.Flags().BoolVar(&up.redactPaths, "redact-paths", false, "replace file paths in the upload with hashes")
	cmd.Flags().StringVar(&up.projectName, "project-name", "", "project name shown in the dashboard (default: the directory name)")
	cmd.MarkFlagsMutuallyExclusive("upload", "print-payload")
	return cmd
}
