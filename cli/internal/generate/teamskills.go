package generate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/burhon97/senior-kit/cli/internal/fsx"
	"github.com/burhon97/senior-kit/cli/internal/model"
	"github.com/burhon97/senior-kit/cli/internal/pack"
	"github.com/burhon97/senior-kit/cli/internal/render"
	"github.com/burhon97/senior-kit/cli/internal/state"
)

// TeamPath records which installed skills belong to which team member.
// /seniorkit:skills writes it when it installs the skills it found on the
// web; SeniorKit then lists a member's skills in its built-in agent, so the
// agent starts with its core skills loaded and knows the others by name.
// Commit it with the skills.
const TeamPath = ".seniorkit/team.json"

// maxAgentSkills bounds the skills one agent preloads: each one is read into
// the agent's context every time it starts.
const maxAgentSkills = 12

var skillName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

type teamFile struct {
	SchemaVersion int `json:"schemaVersion"`
	// Skills are each member's core skills: preloaded when the agent starts.
	Skills map[string][]string `json:"skills"`
	// OnDemand are the skills a member loads when a task touches their topic.
	OnDemand map[string][]string `json:"onDemand"`
}

// teamSkills returns, per team member, its skills from TeamPath that are
// installed for host h (a folder with a SKILL.md). The file comes from the
// repository, so names are validated and anything not installed is dropped.
func teamSkills(root string, h render.Host) (map[string]render.AgentSkills, error) {
	data, err := fsx.ReadFileIn(root, TeamPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", TeamPath, err)
	}
	var tf teamFile
	if err := json.Unmarshal(data, &tf); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON (%w); fix it or delete it, nothing was written", TeamPath, err)
	}
	installed := func(names, skip []string) []string {
		var kept []string
		for _, n := range names {
			if !skillName.MatchString(n) || slices.Contains(kept, n) || slices.Contains(skip, n) || len(kept) == maxAgentSkills {
				continue
			}
			if regularFile(root, h.SkillDir+"/"+n+"/SKILL.md") {
				kept = append(kept, n)
			}
		}
		return kept
	}
	out := map[string]render.AgentSkills{}
	for member, names := range tf.Skills {
		if core := installed(names, nil); len(core) > 0 {
			out[member] = render.AgentSkills{Core: core}
		}
	}
	for member, names := range tf.OnDemand {
		as := out[member]
		if as.OnDemand = installed(names, as.Core); len(as.Core)+len(as.OnDemand) > 0 {
			out[member] = as
		}
	}
	return out, nil
}

// AllBundled in the selection means every fallback skill that fits the stack.
const AllBundled = "*"

// BundledSkill is one of SeniorKit's fallback skills that fits the project:
// what /seniorkit:skills falls back to when the web has nothing better.
type BundledSkill struct {
	Name string `json:"name"`
	Pack string `json:"pack"`
	// Selected reports that the user chose to install it.
	Selected bool `json:"selected"`
	// Core and OnDemand are the team members that would preload it, or load
	// it when a task touches its topic.
	Core     []string `json:"core"`
	OnDemand []string `json:"onDemand"`
}

// selectBundled applies --bundled-skills (flag: "" keeps the saved choice,
// "all", "none", or a comma-separated list) and returns the selection to save.
func selectBundled(saved []string, flag string, fits []model.Skill) ([]string, error) {
	switch flag {
	case "":
		return saved, nil
	case "none":
		return nil, nil
	case "all":
		return []string{AllBundled}, nil
	}
	var out []string
	for _, n := range strings.Split(flag, ",") {
		n = strings.TrimSpace(n)
		if n == "" || slices.Contains(out, n) {
			continue
		}
		if !slices.ContainsFunc(fits, func(s model.Skill) bool { return s.Name == n }) {
			names := make([]string, len(fits))
			for i, s := range fits {
				names[i] = s.Name
			}
			if len(names) == 0 {
				return nil, fmt.Errorf("--bundled-skills %s: SeniorKit has no fallback skills for this project's stack yet", n)
			}
			return nil, fmt.Errorf("--bundled-skills %s: no such fallback skill for this project; choose from %s, or all, or none", n, strings.Join(names, ", "))
		}
		out = append(out, n)
	}
	return out, nil
}

func selected(selection []string, name string) bool {
	return slices.Contains(selection, AllBundled) || slices.Contains(selection, name)
}

// uses reports whether member m loads skill s, and whether it preloads it.
// A side's skill is for that side's dev and reviewer, and for the
// whole-project agents (security, tests, QA) of a project that has the side.
func uses(m render.Member, s model.Skill, team []render.Member) (core, ok bool) {
	if s.Side != "" && s.Side != m.Side {
		whole := m.Side == "" && m.Kind != pack.AgentDev && m.Kind != pack.AgentReviewer
		if !whole || !slices.ContainsFunc(team, func(o render.Member) bool { return o.Side == s.Side }) {
			return false, false
		}
	}
	if slices.Contains(s.Core, m.Kind) {
		return true, true
	}
	return false, slices.Contains(s.OnDemand, m.Kind)
}

// bundledFor lists the fallback skills a team member uses, with the members
// that would load each.
func bundledFor(team []render.Member, fits []model.Skill, selection []string) []BundledSkill {
	out := []BundledSkill{}
	for _, s := range fits {
		b := BundledSkill{Name: s.Name, Pack: s.Pack, Selected: selected(selection, s.Name), Core: []string{}, OnDemand: []string{}}
		for _, m := range team {
			switch core, ok := uses(m, s, team); {
			case !ok:
			case core:
				b.Core = append(b.Core, m.Name)
			default:
				b.OnDemand = append(b.OnDemand, m.Name)
			}
		}
		if len(b.Core)+len(b.OnDemand) > 0 {
			out = append(out, b)
		}
	}
	return out
}

// planSkills plans the files of every selected fallback skill, for host h,
// and returns the ones that are in the project afterwards. Like a built-in
// agent, a skill file the user edited or replaced is theirs, and one they
// deleted stays deleted.
func (plan *Plan) planSkills(root string, h render.Host, wanted map[string]bool, st *state.State, opts Options) (map[string]bool, error) {
	installed := map[string]bool{}
	for _, b := range plan.Bundled {
		if !b.Selected {
			continue
		}
		files, err := pack.SkillFiles(pack.Embedded(), b.Pack, b.Name)
		if err != nil {
			return nil, fmt.Errorf("skill %s: %w", b.Name, err)
		}
		for _, f := range files {
			rel := h.SkillDir + "/" + b.Name + "/" + f.Path
			wanted[rel] = true
			fp, _, err := plan.planAgent(root, rel, f.Content, st, opts)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", rel, err)
			}
			fp.Skill = b.Name
			plan.Files = append(plan.Files, fp)
			if f.Path == "SKILL.md" && (fp.After != nil || fp.Before != nil) {
				installed[b.Name] = true
			}
		}
	}
	return installed, nil
}

// memberSkills gives each team member its skills: the ones recorded in
// TeamPath (own, found on the web) first, then the installed fallback ones.
func memberSkills(team []render.Member, bundled []BundledSkill, installed map[string]bool, own map[string]render.AgentSkills) map[string]render.AgentSkills {
	out := map[string]render.AgentSkills{}
	for _, m := range team {
		as := render.AgentSkills{Core: slices.Clone(own[m.Name].Core), OnDemand: slices.Clone(own[m.Name].OnDemand)}
		has := func(n string) bool { return slices.Contains(as.Core, n) || slices.Contains(as.OnDemand, n) }
		for _, b := range bundled {
			switch {
			case !installed[b.Name] || has(b.Name):
			case slices.Contains(b.Core, m.Name) && len(as.Core) < maxAgentSkills:
				as.Core = append(as.Core, b.Name)
			case slices.Contains(b.Core, m.Name) || slices.Contains(b.OnDemand, m.Name):
				as.OnDemand = append(as.OnDemand, b.Name)
			}
		}
		if len(as.Core)+len(as.OnDemand) > 0 {
			out[m.Name] = as
		}
	}
	return out
}
