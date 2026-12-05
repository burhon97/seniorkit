package command

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/burhon97/seniorkit/cli/internal/host"
	"github.com/burhon97/seniorkit/cli/internal/render"
	"github.com/burhon97/seniorkit/cli/internal/skilladd"
	"github.com/burhon97/seniorkit/cli/internal/state"
)

func newSkillCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "Install an agent skill that was reviewed outside the project",
	}
	cmd.AddCommand(newSkillAddCmd())
	return cmd
}

func newSkillAddCmd() *cobra.Command {
	var (
		dir    string
		asJSON bool
		o      skilladd.Options
	)
	cmd := &cobra.Command{
		Use:   "add FOLDER",
		Short: "Install a reviewed skill from FOLDER and give it to team members",
		Long: `Installs the skill in FOLDER (the folder that holds its SKILL.md, usually a temporary
download that /seniorkit:skills reviewed) into the project: .claude/skills/<name>/ for Claude
Code, .agents/skills/<name>/ for Codex, whichever the project is set up for.

It installs documents only (Markdown, text, JSON, YAML, TOML; not a file that starts with #!
or one without an extension in a scripts/ or bin/ folder) unless --with-scripts is given,
never follows symlinks, leaves out evals/ and .git/, keeps only the descriptive keys of
SKILL.md's frontmatter (name, description, license, metadata, compatibility, version,
author: a skill must not approve tools, pick a model, or register hooks for itself), refuses
a file that holds a real provider key, and never overwrites a skill that is already there
unless --replace is given.

--for names the team members that preload the skill every time they start, --on-demand the
members that load it when a task touches its topic. They are recorded in .seniorkit/team.json;
run seniorkit update afterwards and each built-in agent lists its skills.

Exit codes: 0 installed, 1 error (nothing is written).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := filepath.Abs(dir)
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			st, err := state.Load(root)
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			if len(st.Packs) == 0 {
				return &ExitError{Code: ExitFailure, Err: fmt.Errorf("no %s in %s: run `seniorkit init` first", state.Path, root)}
			}
			hosts := st.Hosts
			if len(hosts) == 0 {
				hosts = []string{host.Claude}
			}
			for _, h := range hosts {
				rh := render.Claude
				if h == host.Codex {
					rh = render.Codex
				}
				o.SkillDirs = append(o.SkillDirs, rh.SkillDir)
			}
			o.Root, o.From = root, args[0]
			res, err := skilladd.Add(o)
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			out := cmd.OutOrStdout()
			if asJSON {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				return enc.Encode(res)
			}
			fmt.Fprintf(out, "Installed the %s skill in %s (%d file(s)).\n", res.Name, strings.Join(res.Dirs, " and "), len(res.Files))
			if res.StrippedTools {
				fmt.Fprintln(out, "Removed the skill's own tool approvals from SKILL.md: the project's normal permission rules apply.")
			}
			for _, t := range res.Trimmed {
				fmt.Fprintf(out, "Trimmed: lines %s\n", t)
			}
			for _, s := range res.Skipped {
				fmt.Fprintf(out, "Left out: %s\n", s)
			}
			if len(res.Core)+len(res.OnDemand) > 0 {
				fmt.Fprintf(out, "Recorded in %s. Run `seniorkit update` so the agents list it.\n", skilladd.TeamPath)
			} else {
				fmt.Fprintln(out, "No team member was named (--for, --on-demand), so no agent lists it yet.")
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "C", ".", "project root")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the result as JSON")
	cmd.Flags().StringVar(&o.Name, "name", "", "the skill's name, which is also its folder (default: the name in SKILL.md)")
	cmd.Flags().StringSliceVar(&o.Core, "for", nil, "team members that preload it, e.g. backend-dev,backend-reviewer")
	cmd.Flags().StringSliceVar(&o.OnDemand, "on-demand", nil, "team members that load it when a task touches its topic")
	cmd.Flags().StringVar(&o.Source, "source", "", "where it came from (a URL), written to SOURCE.txt")
	cmd.Flags().StringVar(&o.Commit, "commit", "", "the commit it was reviewed at, written to SOURCE.txt")
	cmd.Flags().StringSliceVar(&o.Exclude, "exclude", nil, "files to leave out: globs on the path or the file name, or a folder")
	cmd.Flags().StringSliceVar(&o.RemoveLines, "remove-lines", nil, "leave out lines the review advised against: path:from-to, counted in the downloaded file, e.g. SKILL.md:40-52")
	cmd.Flags().BoolVar(&o.WithScripts, "with-scripts", false, "also install files that are not documents (scripts); only after the user approved each one")
	cmd.Flags().BoolVar(&o.Replace, "replace", false, "overwrite a skill of the same name that is already installed")
	return cmd
}
