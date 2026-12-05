// Package command wires the seniorkit cobra commands.
package command

import (
	"github.com/spf13/cobra"
)

// NewRoot builds the root command. Subcommands are added here as they land.
func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:           "seniorkit",
		Short:         "Make AI coding assistants produce senior-level, secure code",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(newVersionCmd(), newInitCmd(), newUpdateCmd(), newAuditCmd(), newDoctorCmd(), newRunCmd(), newOptimizeCmd(), newContextCmd(), newSetupCmd(), newSkillCmd(), newAgentCmd(), newUpgradeCmd(), newFetchCmd(), newHookCmd(), newConfigCmd())
	return root
}
