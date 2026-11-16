package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/burhon97/senior-kit/cli/internal/codemap"
)

func newContextCmd() *cobra.Command {
	var dir string
	var budget int
	var asJSON bool
	cmd := &cobra.Command{
		Use:   `context "<what you look for>"`,
		Short: "Find the files, symbols, and dependencies a task needs, from the project's code map",
		Long: `Looks the words up in SeniorKit's code map of the project, built by Graphify
(pip install graphifyy) from the code's structure, and prints the files that match, the files
they use, the files that use them, and their tests, within a token budget.

The map is of the last commit: SeniorKit builds it from a copy of the commit's tracked files
in its cache, with Graphify's --code-only mode (local parsing, no AI calls), and rebuilds only
the files that changed. Env files and keys are never mapped, and nothing is written to the
project. In a task started by ` + "`seniorkit run`" + ` it reads that run's map.

The map shows names and links, not the code: read a file before changing it.
Settings: ` + codemap.ConfigPath + ` ({"graphify": "auto" or "off", "budget": 1500, "maxFiles": 6}).

Exit codes: 0 done (also when nothing matched), 1 no map (Graphify missing, off, or failed).`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			cache, err := os.UserCacheDir()
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			a, err := codemap.Ask(ctx, codemap.Lookup{Dir: dir, Text: strings.Join(args, " "), Budget: budget, CacheDir: filepath.Join(cache, "seniorkit")})
			if err != nil {
				if errors.Is(err, codemap.ErrNotInstalled) {
					err = fmt.Errorf("%w; explore the code with search instead", err)
				}
				return &ExitError{Code: ExitFailure, Err: err}
			}
			out := cmd.OutOrStdout()
			if asJSON {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				if err := enc.Encode(a); err != nil {
					return err
				}
			} else {
				for _, n := range a.Notes {
					fmt.Fprintf(out, "Note: %s\n", n)
				}
				if text := a.Render(); text != "" {
					fmt.Fprint(out, text)
				} else {
					fmt.Fprintf(out, "Nothing found: %s. Search the code instead.\n", a.Note)
				}
			}
			return nil
		},
	}
	fl := cmd.Flags()
	fl.StringVarP(&dir, "dir", "C", ".", "project root or worktree")
	fl.IntVar(&budget, "budget", 0, fmt.Sprintf("the most tokens to print (default %d, or budget in %s)", codemap.DefaultBudget, codemap.ConfigPath))
	fl.BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}
