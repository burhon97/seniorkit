package command

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/burhon97/senior-kit/cli/internal/audience"
)

const configKeyAudience = "audience"

func newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Read or change your SeniorKit settings (audience: developer or non-developer)",
		Long: `Reads or changes your personal SeniorKit settings. The only setting is audience:

  developer      SeniorKit's commands ask the technical questions too (stack, database,
                 architecture) and offer diffs and a review of each agent and skill.
  non-developer  They ask only about the business, make technical choices for you with safe
                 defaults (each named in one line), and ask one plain yes or no to apply.
  auto           Not set: they start in everyday words and match your level (the default).

In every mode they still ask before anything that costs money, cannot be undone, loses data,
or weakens security.

The setting is yours, not the project's: it is saved in your user config, or with --local in
the project's .seniorkit/local.yaml, which is git-ignored and wins over the user config.
SENIORKIT_AUDIENCE overrides both.`,
		Args: cobra.NoArgs,
	}
	cmd.AddCommand(newConfigGetCmd(), newConfigSetCmd())
	return cmd
}

func checkKey(key string) error {
	if key != configKeyAudience {
		return fmt.Errorf("unknown setting %q: the only setting is %s", key, configKeyAudience)
	}
	return nil
}

func newConfigGetCmd() *cobra.Command {
	var dir string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "get audience",
		Short: "Print a setting, where it comes from, and (with --json) the guidance the commands follow",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkKey(args[0]); err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			root, err := filepath.Abs(dir)
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			s, err := audience.Resolve(root)
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			out := cmd.OutOrStdout()
			if asJSON {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				return enc.Encode(struct {
					Key string `json:"key"`
					audience.Setting
					Guidance string `json:"guidance"`
				}{configKeyAudience, s, audience.Guidance(s.Value)})
			}
			fmt.Fprintf(out, "%s (%s)\n", s.Value, describeSource(s))
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", ".", "project root, for its .seniorkit/local.yaml")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON with the value, its source, and the guidance")
	return cmd
}

func newConfigSetCmd() *cobra.Command {
	var dir string
	var local bool
	cmd := &cobra.Command{
		Use:   "set audience <" + strings.Join(audience.Values, "|") + ">",
		Short: "Change a setting, in your user config or (--local) only for this project",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkKey(args[0]); err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			root, err := filepath.Abs(dir)
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			path, err := audience.Set(root, args[1], local)
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			v, _ := audience.Normalize(args[1])
			fmt.Fprintf(cmd.OutOrStdout(), "audience: %s (saved in %s)\n", v, path)
			if s, err := audience.Resolve(root); err == nil && s.Value != v {
				fmt.Fprintf(cmd.OutOrStdout(), "Note: %s still applies here (%s).\n", s.Value, describeSource(s))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", ".", "project root, for --local")
	cmd.Flags().BoolVar(&local, "local", false, "save in this project's .seniorkit/local.yaml (git-ignored) instead of your user config")
	return cmd
}

func describeSource(s audience.Setting) string {
	switch s.Source {
	case audience.SourceEnv:
		return "from " + audience.EnvVar
	case audience.SourceLocal, audience.SourceUser:
		return "from " + s.Path
	default:
		return "not set: commands match your level as you go; set it with `seniorkit config set audience developer|non-developer`"
	}
}
