package command

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/burhon97/senior-kit/cli/internal/buildinfo"
)

// upgradeHint tells users how to get a current binary.
const upgradeHint = "upgrade with `brew upgrade seniorkit` or `go install github.com/burhon97/senior-kit/cli/cmd/seniorkit@latest`"

func newVersionCmd() *cobra.Command {
	var (
		asJSON bool
		min    string
	)
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print the seniorkit version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			info := buildinfo.Get()
			out := cmd.OutOrStdout()
			if min != "" && !buildinfo.AtLeast(info.Version, min) {
				return &ExitError{Code: ExitFailure, Err: fmt.Errorf("seniorkit %s is older than the required %s; %s", info.Version, min, upgradeHint)}
			}
			if asJSON {
				enc := json.NewEncoder(out)
				return enc.Encode(info)
			}
			_, err := fmt.Fprintf(out, "seniorkit %s (commit %s, built %s)\n", info.Version, info.Commit, info.Date)
			return err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")
	cmd.Flags().StringVar(&min, "min-version", "", "exit 1 unless this binary is at least this version (used by the plugin)")
	return cmd
}
