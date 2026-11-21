package command

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/burhon97/senior-kit/cli/internal/buildinfo"
	"github.com/burhon97/senior-kit/cli/internal/generate"
	"github.com/burhon97/senior-kit/cli/internal/host"
	"github.com/burhon97/senior-kit/cli/internal/render"
	"github.com/burhon97/senior-kit/cli/internal/skilladd"
	"github.com/burhon97/senior-kit/cli/internal/state"
)

func newAgentCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "agent",
		Short: "Install an agent that was reviewed outside the project",
	}
	cmd.AddCommand(newAgentAddCmd())
	return cmd
}

func newAgentAddCmd() *cobra.Command {
	var (
		dir string
		o   skilladd.AgentOptions
	)
	cmd := &cobra.Command{
		Use:   "add FILE",
		Short: "Install a reviewed agent FILE as one of the project's team members",
		Long: `Installs the agent in FILE (a Markdown agent with frontmatter, usually a temporary download
that /seniorkit:skills reviewed and found clearly better than the built-in one) as the team
member named by --as: .claude/agents/<member>.md for Claude Code, .codex/agents/<member>.toml
for Codex, whichever the project is set up for.

It keeps the agent's prompt and its description, tools, and color, names it after the member so
the SeniorKit commands find it by role, sets model: inherit so it runs on the session's or the
task's model, and lists the member's installed core skills so it starts with them loaded.
Hooks, permission modes, MCP servers, and every other key are dropped. It refuses a file that
holds a real provider key, and an agent you already made your own unless --replace is given.

From then on the agent is yours: seniorkit update leaves it alone. To go back to the built-in
one: seniorkit init --reset-block .claude/agents/<member>.md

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
			plan, err := generate.Build(root, generate.Options{ToolVersion: buildinfo.Version, Hosts: st.Hosts})
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			if !slices.ContainsFunc(plan.Team, func(m render.Member) bool { return m.Name == o.Member }) {
				names := make([]string, len(plan.Team))
				for i, m := range plan.Team {
					names[i] = m.Name
				}
				return &ExitError{Code: ExitFailure, Err: fmt.Errorf("--as %q: this project's team is %s", o.Member, strings.Join(names, ", "))}
			}
			for _, h := range plan.Hosts {
				if h == host.Codex {
					o.Codex = render.AgentPath(render.Codex, o.Member)
				} else {
					o.Claude = render.AgentPath(render.Claude, o.Member)
				}
			}
			o.Root, o.From = root, args[0]
			o.Skills = plan.Skills[o.Member].Core
			o.ToCodex = render.CodexAgent
			// An agent whose content is not what SeniorKit last wrote is the user's.
			o.Own = func(rel string, existing []byte) bool {
				return render.Hash(string(existing)) != st.Files[rel].Hash
			}
			written, err := skilladd.AddAgent(o)
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Installed %s as the %s agent: %s.\n", filepath.Base(args[0]), o.Member, strings.Join(written, " and "))
			fmt.Fprintln(out, "It runs on the session's model (model: inherit); hooks and other settings in its frontmatter were dropped.")
			if len(o.Skills) > 0 {
				fmt.Fprintf(out, "It preloads the member's skills: %s.\n", strings.Join(o.Skills, ", "))
			}
			fmt.Fprintf(out, "It is yours now: `seniorkit update` leaves it alone. The built-in one comes back with `seniorkit init --reset-block %s`.\n", written[0])
			return nil
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "C", ".", "project root")
	cmd.Flags().StringVar(&o.Member, "as", "", "the team member it becomes, e.g. backend-dev (required)")
	cmd.Flags().StringVar(&o.Source, "source", "", "where it came from (a URL), noted at the end of the agent file")
	cmd.Flags().StringVar(&o.Commit, "commit", "", "the commit it was reviewed at")
	cmd.Flags().BoolVar(&o.Replace, "replace", false, "overwrite an agent you already made your own")
	_ = cmd.MarkFlagRequired("as")
	return cmd
}
