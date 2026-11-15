package command

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/burhon97/senior-kit/cli/internal/codexskills"
	"github.com/burhon97/senior-kit/cli/internal/fsx"
	"github.com/burhon97/senior-kit/cli/internal/host"
)

// codexSkillsDir is where Codex reads a user's own skills.
func codexSkillsDir(home string) string { return filepath.Join(home, ".agents", "skills") }

func newSetupCmd() *cobra.Command {
	var agent, home string
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Add SeniorKit's commands to Claude Code and Codex",
		Long: `Makes SeniorKit's commands available in the AI tools on this computer, once after
installing or upgrading:

  Codex        installs the commands as skills in ~/.agents/skills (run $seniorkit-init,
               $seniorkit-plan, $seniorkit-build, ...). Only SeniorKit's own skills are
               written or replaced.
  Claude Code  prints the two commands that add the SeniorKit plugin (/seniorkit:init, ...).

By default it sets up the tools that are installed; --agent chooses.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			hosts := host.Installed()
			if agent != "" {
				hs, ok := host.Parse(agent)
				if !ok {
					return &ExitError{Code: ExitFailure, Err: fmt.Errorf("--agent %q: want claude, codex, or both", agent)}
				}
				hosts = hs
			}
			out := cmd.OutOrStdout()
			if len(hosts) == 0 {
				fmt.Fprintln(out, "Neither Claude Code nor Codex is installed (no `claude` or `codex` command found).")
				fmt.Fprintln(out, "Install one, then run `seniorkit setup` again, or choose with --agent claude|codex.")
				return nil
			}
			if home == "" {
				h, err := os.UserHomeDir()
				if err != nil {
					return &ExitError{Code: ExitFailure, Err: err}
				}
				home = h
			}
			for _, h := range hosts {
				switch h {
				case host.Codex:
					if err := setupCodex(out, codexSkillsDir(home), dryRun); err != nil {
						return &ExitError{Code: ExitFailure, Err: err}
					}
				case host.Claude:
					fmt.Fprintln(out, "Claude Code: add the SeniorKit plugin by typing these two commands in Claude Code:")
					fmt.Fprintln(out, "  /plugin marketplace add burhon97/senior-kit")
					fmt.Fprintln(out, "  /plugin install seniorkit@seniorkit")
					fmt.Fprintln(out, "Then run /seniorkit:init in your project.")
				}
				fmt.Fprintln(out)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&agent, "agent", "", "the AI tools to set up: claude, codex, or both (default: the installed ones)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show what would be installed without writing")
	cmd.Flags().StringVar(&home, "home", "", "home directory (default: yours)")
	_ = cmd.Flags().MarkHidden("home")
	return cmd
}

// setupCodex writes SeniorKit's skills into dir, replacing only skills that
// carry the SeniorKit marker, and removes SeniorKit skills that no longer exist.
func setupCodex(out io.Writer, dir string, dryRun bool) error {
	skills, err := codexskills.All()
	if err != nil {
		return err
	}
	var wrote, same, kept []string
	want := map[string]bool{}
	for _, s := range skills {
		want[s.Name] = true
		p := filepath.Join(dir, filepath.FromSlash(s.Path))
		existing, err := os.ReadFile(p) //nolint:gosec // G304: a fixed skill path under the user's skills folder
		switch {
		case err == nil && bytes.Equal(existing, s.Content):
			same = append(same, s.Name)
			continue
		case err == nil && !bytes.Contains(existing, []byte(codexskills.Marker)):
			kept = append(kept, s.Name)
			continue
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return err
		}
		if !dryRun {
			if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
				return sandboxHint(err)
			}
			if err := fsx.WriteFileAtomic(p, s.Content, 0o644); err != nil {
				return sandboxHint(err)
			}
		}
		wrote = append(wrote, s.Name)
	}
	var removed []string
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), codexskills.Prefix) || want[e.Name()] {
			continue
		}
		p := filepath.Join(dir, e.Name(), "SKILL.md")
		data, err := os.ReadFile(p) //nolint:gosec // G304: a skill under the user's skills folder
		if err != nil || !bytes.Contains(data, []byte(codexskills.Marker)) {
			continue
		}
		if !dryRun {
			if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
		removed = append(removed, e.Name())
	}
	verb := "Installed"
	if dryRun {
		verb = "Would install"
	}
	switch {
	case len(wrote) > 0:
		fmt.Fprintf(out, "Codex: %s %d SeniorKit skills in %s.\n", verb, len(wrote), dir)
	default:
		fmt.Fprintf(out, "Codex: SeniorKit's %d skills in %s are up to date.\n", len(same), dir)
	}
	if len(removed) > 0 {
		fmt.Fprintf(out, "  Removed old ones: %s\n", strings.Join(removed, ", "))
	}
	for _, k := range kept {
		fmt.Fprintf(out, "  ! %s exists and is not SeniorKit's, so it was kept.\n", filepath.Join(dir, k))
	}
	fmt.Fprintln(out, "In Codex, open your project and type $seniorkit-init (restart Codex if it was open).")
	return nil
}

// sandboxHint explains a write refused outside the project, as Codex's
// sandbox does.
func sandboxHint(err error) error {
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("%w (inside Codex the sandbox may block writes outside the project: run `seniorkit setup` in a terminal)", err)
	}
	return err
}
