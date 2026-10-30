package command

import "github.com/spf13/cobra"

func newUpdateCmd() *cobra.Command {
	var f planFlags
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Refresh the generated config after the project's stack changed",
		Long: `Re-scans the project, compares the stack with the last run (.seniorkit/state.json), prints what
changed, and shows the diff of the managed blocks and generated files, including blocks that no
longer apply. Consent works as for init: per file in a terminal, --yes elsewhere.

Exit codes: 0 done (or up to date), 1 error, 3 changes pending (not confirmed).`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runPlan(cmd, "update", f)
		},
	}
	addPlanFlags(cmd, &f)
	return cmd
}
