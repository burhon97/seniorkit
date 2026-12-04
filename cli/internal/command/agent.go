package command

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/burhon97/seniorkit/cli/internal/buildinfo"
	"github.com/burhon97/seniorkit/cli/internal/fsx"
	"github.com/burhon97/seniorkit/cli/internal/generate"
	"github.com/burhon97/seniorkit/cli/internal/host"
	"github.com/burhon97/seniorkit/cli/internal/render"
	"github.com/burhon97/seniorkit/cli/internal/skilladd"
	"github.com/burhon97/seniorkit/cli/internal/state"
)

func newAgentCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "agent",
		Short: "List, install, or remove the project's agents",
	}
	cmd.AddCommand(newAgentListCmd(), newAgentAddCmd(), newAgentRemoveCmd())
	return cmd
}

func newAgentAddCmd() *cobra.Command {
	var (
		dir    string
		custom bool
		o      skilladd.AgentOptions
	)
	cmd := &cobra.Command{
		Use:   "add FILE",
		Short: "Install a reviewed agent FILE as one of the project's team members",
		Long: `Installs the agent in FILE (a Markdown agent with frontmatter, usually a temporary download
that /seniorkit:skills reviewed and found clearly better than the built-in one) as the team
member named by --as: .claude/agents/<member>.md for Claude Code, .codex/agents/<member>.toml
for Codex, whichever the project is set up for. With --custom, --as names a new agent of your
own that is not one of the team members (for example payments-expert, usually one that
/seniorkit:agent wrote with you); it preloads no skills.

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
			root, st, plan, err := loadAgents(dir)
			if err != nil {
				return err
			}
			member := slices.ContainsFunc(plan.Team, func(m render.Member) bool { return m.Name == o.Member })
			switch {
			case custom && member:
				return &ExitError{Code: ExitFailure, Err: fmt.Errorf("%q is a member of this project's team: install it without --custom", o.Member)}
			case !custom && !member:
				return &ExitError{Code: ExitFailure, Err: fmt.Errorf("--as %q: this project's team is %s (--custom adds an agent of your own)", o.Member, strings.Join(teamNames(plan), ", "))}
			}
			for _, h := range plan.Hosts {
				if h == host.Codex {
					o.Codex = render.AgentPath(render.Codex, o.Member)
				} else {
					o.Claude = render.AgentPath(render.Claude, o.Member)
				}
			}
			o.Root, o.From = root, args[0]
			o.ToCodex = render.CodexAgent
			if custom {
				// SeniorKit never wrote it: an existing file is always the user's.
				o.Own = func(string, []byte) bool { return true }
			} else {
				o.Skills = plan.Skills[o.Member].Core
				// An agent whose content is not what SeniorKit last wrote is the user's.
				o.Own = func(rel string, existing []byte) bool {
					return render.Hash(string(existing)) != st.Files[rel].Hash
				}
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
			if custom {
				fmt.Fprintf(out, "It is yours: SeniorKit never changes it. `seniorkit agent remove %s` removes it.\n", o.Member)
			} else {
				fmt.Fprintf(out, "It is yours now: `seniorkit update` leaves it alone. The built-in one comes back with `seniorkit init --reset-block %s`.\n", written[0])
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "C", ".", "project root")
	cmd.Flags().StringVar(&o.Member, "as", "", "the team member it becomes, e.g. backend-dev (required)")
	cmd.Flags().StringVar(&o.Source, "source", "", "where it came from (a URL), noted at the end of the agent file")
	cmd.Flags().StringVar(&o.Commit, "commit", "", "the commit it was reviewed at")
	cmd.Flags().BoolVar(&o.Replace, "replace", false, "overwrite an agent you already made your own")
	cmd.Flags().BoolVar(&custom, "custom", false, "add an agent of your own that is not a team member")
	_ = cmd.MarkFlagRequired("as")
	return cmd
}

// loadAgents loads the project's state and plan; it fails when SeniorKit was
// never set up here.
func loadAgents(dir string) (string, *state.State, *generate.Plan, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return "", nil, nil, &ExitError{Code: ExitFailure, Err: err}
	}
	st, err := state.Load(root)
	if err != nil {
		return "", nil, nil, &ExitError{Code: ExitFailure, Err: err}
	}
	if len(st.Packs) == 0 {
		return "", nil, nil, &ExitError{Code: ExitFailure, Err: fmt.Errorf("no %s in %s: run `seniorkit init` first", state.Path, root)}
	}
	plan, err := generate.Build(root, generate.Options{ToolVersion: buildinfo.Version, Hosts: st.Hosts})
	if err != nil {
		return "", nil, nil, &ExitError{Code: ExitFailure, Err: err}
	}
	return root, st, plan, nil
}

func teamNames(plan *generate.Plan) []string {
	names := make([]string, len(plan.Team))
	for i, m := range plan.Team {
		names[i] = m.Name
	}
	return names
}

// agentInfo is one agent in `seniorkit agent list --json`.
type agentInfo struct {
	Name string `json:"name"`
	// Team is true for a team member (render.Member), false for an agent of
	// the user's own that SeniorKit does not manage.
	Team bool   `json:"team"`
	Kind string `json:"kind,omitempty"` // the member's kind: dev, reviewer, ...
	// Agent is the member's render.Agent* value; "custom" for the user's own.
	Agent string   `json:"agent"`
	Files []string `json:"files"`
	// Additions is the member's additions file (render.AdditionsPath) when
	// it exists: the user's own instructions appended to the built-in agent.
	Additions string `json:"additions,omitempty"`
}

const agentCustom = "custom"

// listAgents returns the team members in team order, then the user's own
// agents found in the hosts' agent folders, by name.
func listAgents(root string, plan *generate.Plan) ([]agentInfo, error) {
	var out []agentInfo
	seen := map[string]bool{}
	for _, m := range plan.Team {
		seen[m.Name] = true
		a := agentInfo{Name: m.Name, Team: true, Kind: m.Kind, Agent: m.Agent, Files: agentFiles(root, m.Name)}
		if info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(render.AdditionsPath(m.Name)))); err == nil && info.Mode().IsRegular() {
			a.Additions = render.AdditionsPath(m.Name)
		}
		out = append(out, a)
	}
	var custom []string
	for _, h := range []render.Host{render.Claude, render.Codex} {
		dir := filepath.Dir(filepath.FromSlash(render.AgentPath(h, "x")))
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, err
		}
		for _, e := range entries {
			name := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
			if e.Type().IsRegular() && render.AgentPath(h, name) == filepath.ToSlash(filepath.Join(dir, e.Name())) &&
				skilladd.ValidAgentName(name) && !seen[name] {
				seen[name] = true
				custom = append(custom, name)
			}
		}
	}
	slices.Sort(custom)
	for _, name := range custom {
		out = append(out, agentInfo{Name: name, Agent: agentCustom, Files: agentFiles(root, name)})
	}
	return out, nil
}

// agentFiles lists the agent files that exist for name, Claude Code first.
func agentFiles(root, name string) []string {
	files := []string{}
	for _, h := range []render.Host{render.Claude, render.Codex} {
		rel := render.AgentPath(h, name)
		if info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel))); err == nil && info.Mode().IsRegular() {
			files = append(files, rel)
		}
	}
	return files
}

func newAgentListCmd() *cobra.Command {
	var (
		dir    string
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the project's agents: the team members and your own",
		Long: `Lists the team members SeniorKit set up for this stack, each with whose agent file it has:
builtin (SeniorKit's, kept current by seniorkit update, with your additions from
.seniorkit/agents/<name>.md when that file exists), own (yours, or one installed from the
web: update leaves it alone), or none (removed), and then the agents of your own in
.claude/agents/ and .codex/agents/ that are not team members (custom).

Exit codes: 0 listed, 1 error.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, _, plan, err := loadAgents(dir)
			if err != nil {
				return err
			}
			agents, err := listAgents(root, plan)
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			out := cmd.OutOrStdout()
			if asJSON {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				return enc.Encode(map[string]any{"agents": agents})
			}
			for _, a := range agents {
				files := strings.Join(a.Files, ", ")
				if files == "" {
					files = "no file"
				}
				if a.Additions != "" {
					files += " (+ " + a.Additions + ")"
				}
				fmt.Fprintf(out, "%-22s %-8s %s\n", a.Name, a.Agent, files)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "C", ".", "project root")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}

func newAgentRemoveCmd() *cobra.Command {
	var (
		dir         string
		dryRun, yes bool
	)
	cmd := &cobra.Command{
		Use:   "remove NAME",
		Short: "Remove an agent: a team member's or one of your own",
		Long: `Deletes the agent NAME: .claude/agents/<name>.md and .codex/agents/<name>.toml, whichever
exist. Nothing else changes: skills stay installed, and CLAUDE.md and AGENTS.md keep their text.

A team member removed this way stays removed: seniorkit update does not write its built-in
agent again, and the other SeniorKit commands work without it. The built-in one comes back with
seniorkit init --reset-block .claude/agents/<name>.md. An agent of your own is simply deleted.

--dry-run shows what would be deleted; --yes deletes it.

Exit codes: 0 removed (or nothing to remove), 1 error, 3 not confirmed (neither --yes nor --dry-run).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if !skilladd.ValidAgentName(name) {
				return &ExitError{Code: ExitFailure, Err: fmt.Errorf("%q is not an agent name (for example backend-dev)", name)}
			}
			root, st, plan, err := loadAgents(dir)
			if err != nil {
				return err
			}
			member := slices.ContainsFunc(plan.Team, func(m render.Member) bool { return m.Name == name })
			files := agentFiles(root, name)
			out := cmd.OutOrStdout()
			if len(files) == 0 {
				if member {
					fmt.Fprintf(out, "The %s agent is already removed.\n", name)
					return nil
				}
				return &ExitError{Code: ExitFailure, Err: fmt.Errorf("no agent named %q in .claude/agents/ or .codex/agents/", name)}
			}
			if !yes {
				fmt.Fprintf(out, "Would delete %s.\n", strings.Join(files, " and "))
				if member {
					fmt.Fprintf(out, "%s is a team member: it stays removed until `seniorkit init --reset-block %s`.\n", name, files[0])
				}
				if dryRun {
					return nil
				}
				return &ExitError{Code: ExitPending, Err: errors.New("nothing deleted: run again with --yes")}
			}
			tracked := false
			for _, rel := range files {
				data, err := fsx.ReadFileIn(root, rel)
				if err != nil {
					return &ExitError{Code: ExitFailure, Err: err}
				}
				if err := fsx.RemoveIn(root, rel); err != nil {
					return &ExitError{Code: ExitFailure, Err: err}
				}
				// A team member's agent is marked removed on purpose, so update
				// and a plain init both keep it removed (an untracked file, the
				// user's own, would otherwise be written again).
				if member {
					if st.Files == nil {
						st.Files = map[string]state.FileInfo{}
					}
					info := st.Files[rel]
					if info.Hash == "" {
						info.Hash = render.Hash(string(data))
					}
					info.Removed = true
					st.Files[rel] = info
					tracked = true
				}
			}
			if tracked {
				if err := st.Save(root); err != nil {
					return &ExitError{Code: ExitFailure, Err: err}
				}
			}
			fmt.Fprintf(out, "Removed the %s agent: deleted %s.\n", name, strings.Join(files, " and "))
			if member {
				fmt.Fprintf(out, "It stays removed: `seniorkit update` does not write it again. The built-in one comes back with `seniorkit init --reset-block %s`.\n", files[0])
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "C", ".", "project root")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show what would be deleted")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "delete without asking")
	cmd.MarkFlagsMutuallyExclusive("dry-run", "yes")
	return cmd
}
