package render

import (
	"embed"

	"github.com/burhon97/senior-kit/cli/internal/model"
	"github.com/burhon97/senior-kit/cli/internal/pack"
)

// CorePack is the Pack of the universal skills: they come with the CLI, not
// from a stack pack, so every project gets them whatever its language.
const CorePack = "core"

//go:embed skills/*.md
var coreFS embed.FS

// coreSkills lists the universal skills in the order agents list them, with
// the agent kinds that preload each one. They hold no stack-specific advice:
// that lives in the packs, which build on these.
var coreSkills = []struct {
	id     string
	agents []string
}{
	{"senior-engineering", []string{pack.AgentDev, pack.AgentReviewer, pack.AgentTest}},
	{"root-cause-debugging", []string{pack.AgentDev, pack.AgentTest}},
	{"design-decisions", []string{pack.AgentDev, pack.AgentReviewer}},
	{"stack-discovery", []string{pack.AgentDev, pack.AgentTest, pack.AgentQA}},
	{"code-review-standard", []string{pack.AgentReviewer, pack.AgentSecurity}},
}

// CoreSkills returns the universal skills every set-up project gets, before
// its stack packs' skills. They have no role, so every side's agents load them.
func CoreSkills() []model.Skill {
	out := make([]model.Skill, 0, len(coreSkills))
	for _, s := range coreSkills {
		body, err := coreFS.ReadFile("skills/" + s.id + ".md")
		if err != nil {
			panic("render: missing core skill " + s.id) // embedded at build time; a test covers every entry
		}
		out = append(out, model.Skill{Pack: CorePack, ID: s.id, Body: string(body), Agents: s.agents})
	}
	return out
}
