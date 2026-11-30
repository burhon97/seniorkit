package command

import (
	"bytes"
	"fmt"
	"io"
	"slices"

	"github.com/spf13/cobra"

	"github.com/burhon97/senior-kit/cli/internal/audit"
	"github.com/burhon97/senior-kit/cli/internal/audit/project"
	"github.com/burhon97/senior-kit/cli/internal/buildinfo"
	"github.com/burhon97/senior-kit/cli/internal/fsx"
	"github.com/burhon97/senior-kit/cli/internal/optimize"
)

var auditFormats = []string{"text", "json", "sarif", "markdown"}

func newAuditCmd() *cobra.Command {
	var (
		dir           string
		format        string
		output        string
		failUnder     int
		baselinePath  string
		writeBaseline string
		failOnNew     string
		up            uploadFlags
	)
	cmd := &cobra.Command{
		Use:   "audit",
		Short: "Score the project's AI setup, security, and quality, with fixes",
		Long: `Runs every check that applies to the detected stack and prints a 0-100 score per category
(security, AI setup, quality), the findings to fix first, and every finding by severity.
Nothing leaves your machine. The JSON report (schemas/audit-report.v1.json) holds file paths,
line numbers, and fixed messages only, never source code. --format sarif writes SARIF 2.1.0
for code scanning, and --format markdown a short summary for a CI job or pull request.

Suppress a finding with an entry (check, path, reason, optional expires) in
.seniorkit/audit-ignore.yaml, or a "seniorkit-ignore <check-id>: <reason>" comment on or
above the line.

To adopt SeniorKit on a codebase that already has findings, record them once with
--write-baseline FILE and commit the file. Later runs with --baseline FILE --fail-on-new medium
fail only on findings the baseline does not have. Findings are matched by a fingerprint of the
check, file, and flagged line, so moving code does not make old findings new. The baseline
holds check ids and fingerprints only.

Uploading is opt-in: --upload sends the report (never code) to the SeniorKit API after showing
exactly what it contains and asking you, or with --yes. --print-payload prints the JSON instead.

Exit codes: 0 done, 1 error, 3 upload not confirmed, 4 a CI gate failed (score below
--fail-under, or a new finding at or above --fail-on-new).`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !slices.Contains(auditFormats, format) {
				return usageError("--format %q: want text, json, sarif, or markdown", format)
			}
			if failUnder < 0 || failUnder > 100 {
				return usageError("--fail-under %d: want 0-100", failUnder)
			}
			var gate audit.Severity
			if failOnNew != "" {
				sev, err := audit.ParseSeverity(failOnNew)
				if err != nil {
					return usageError("--fail-on-new: %v", err)
				}
				gate = sev
			}
			var base *audit.Baseline
			if baselinePath != "" {
				b, err := audit.LoadBaseline(baselinePath)
				if err != nil {
					return &ExitError{Code: ExitFailure, Err: err}
				}
				base = b
			}

			rep, err := project.Audit(cmd.Context(), dir, project.Options{ToolVersion: buildinfo.Version})
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			if up.printPayload {
				return printPayload(cmd, dir, rep, up)
			}
			if base != nil {
				base.Apply(rep)
			}
			if writeBaseline != "" {
				data, err := audit.NewBaseline(rep).Marshal()
				if err == nil {
					err = fsx.WriteFileAtomic(writeBaseline, data, 0o600)
				}
				if err != nil {
					return &ExitError{Code: ExitFailure, Err: fmt.Errorf("write baseline: %w", err)}
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "Wrote a baseline of %d finding(s) to %s.\n", len(rep.Findings), writeBaseline)
			}
			if err := writeReport(cmd.OutOrStdout(), output, format, rep); err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			// The text report also says when an optimization pass looks worth
			// it. Machine formats stay as their schemas say, and a failed
			// analysis only drops the hint.
			if format == "text" && output == "" {
				if r, err := optimize.Analyze(cmd.Context(), dir, nil); err == nil {
					if s := optimize.Suggest(r); s != nil {
						fmt.Fprintln(cmd.OutOrStdout())
						s.Write(cmd.OutOrStdout())
					}
				}
			}
			if up.upload {
				if err := runUpload(cmd, dir, rep, up, format != "text" && output == ""); err != nil {
					return err
				}
			}

			stderr := cmd.ErrOrStderr()
			failed := false
			if rep.Score.Overall < failUnder {
				fmt.Fprintf(stderr, "Score %d is below --fail-under %d.\n", rep.Score.Overall, failUnder)
				failed = true
			}
			if gate != "" {
				if fresh := rep.NewAtLeast(gate); len(fresh) > 0 {
					what := "finding(s)"
					if base != nil {
						what = "finding(s) not in the baseline"
					}
					fmt.Fprintf(stderr, "%d %s at %s or above (--fail-on-new %s).\n", len(fresh), what, gate, gate)
					failed = true
				}
			}
			if failed {
				return &ExitError{Code: ExitBelowThreshold}
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "C", ".", "project root")
	cmd.Flags().StringVar(&format, "format", "text", "output format: text, json, sarif, or markdown")
	cmd.Flags().StringVarP(&output, "output", "o", "", "write the report to this file instead of stdout")
	cmd.Flags().IntVar(&failUnder, "fail-under", 0, "exit 4 when the overall score is below this (for CI)")
	cmd.Flags().StringVar(&writeBaseline, "write-baseline", "", "record the current findings in this file, to commit as the accepted state")
	cmd.Flags().StringVar(&baselinePath, "baseline", "", "mark findings recorded in this baseline file as existing")
	cmd.Flags().StringVar(&failOnNew, "fail-on-new", "", "exit 4 when a finding at or above this severity (critical, high, medium, low) is not in the baseline")
	cmd.Flags().BoolVar(&up.upload, "upload", false, "upload the report (metadata only) after confirmation (run seniorkit login first)")
	cmd.Flags().BoolVarP(&up.yes, "yes", "y", false, "with --upload: do not ask for confirmation")
	cmd.Flags().BoolVar(&up.printPayload, "print-payload", false, "print the exact upload payload as JSON and send nothing")
	cmd.Flags().BoolVar(&up.redactPaths, "redact-paths", false, "replace file paths in the upload with hashes")
	cmd.Flags().StringVar(&up.projectName, "project-name", "", "project name shown in the dashboard (default: the directory name)")
	cmd.MarkFlagsMutuallyExclusive("upload", "print-payload")
	cmd.MarkFlagsMutuallyExclusive("baseline", "write-baseline")
	return cmd
}

func usageError(format string, args ...any) error {
	return &ExitError{Code: ExitFailure, Err: fmt.Errorf(format, args...)}
}

// writeReport writes the report in format to stdout, or atomically to a
// file when output is set.
func writeReport(stdout io.Writer, output, format string, rep *audit.Report) error {
	var buf bytes.Buffer
	var err error
	switch format {
	case "json":
		err = rep.WriteJSON(&buf)
	case "sarif":
		err = rep.WriteSARIF(&buf)
	case "markdown":
		rep.WriteMarkdown(&buf)
	default:
		rep.WriteText(&buf)
	}
	if err != nil {
		return err
	}
	if output == "" {
		_, err = stdout.Write(buf.Bytes())
		return err
	}
	if err := fsx.WriteFileAtomic(output, buf.Bytes(), 0o600); err != nil {
		return fmt.Errorf("write --output: %w", err)
	}
	return nil
}
