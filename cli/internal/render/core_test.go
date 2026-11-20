package render

import (
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/model"
	"github.com/burhon97/senior-kit/cli/internal/pack"
)

// The core skills are the universal layer: valid frontmatter, within the
// asset budget, and free of stack-specific commands (those belong in packs).
func TestCoreSkills(t *testing.T) {
	skills := CoreSkills()
	files, err := fs.Glob(coreFS, "skills/*.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(skills) != len(files) {
		t.Fatalf("%d core skills listed, %d embedded: list every file in coreSkills", len(skills), len(files))
	}
	// Commands that would tie a universal skill to one ecosystem (manifest
	// names in a list of evidence to look for are fine).
	stackSpecific := regexp.MustCompile("`(npm|pnpm|yarn|npx|pip|pytest|go|cargo|mvn|gradle|dotnet|bundle|composer|mix) ")
	kinds := []string{pack.AgentDev, pack.AgentReviewer, pack.AgentSecurity, pack.AgentTest, pack.AgentQA}
	for _, s := range skills {
		name, desc := skillMeta(s)
		if name != s.ID {
			t.Errorf("%s: frontmatter name %q", s.ID, name)
		}
		if !strings.Contains(desc, "Use when") && !strings.Contains(desc, "Use before") {
			t.Errorf("%s: description must say when to use it: %q", s.ID, desc)
		}
		if n := strings.Count(s.Body, "\n"); n > 80 {
			t.Errorf("%s: %d lines, budget 80", s.ID, n)
		}
		if m := stackSpecific.FindString(s.Body); m != "" {
			t.Errorf("%s: stack-specific command %q in a universal skill", s.ID, m)
		}
		if s.Role != "" || s.Pack != CorePack || len(s.Agents) == 0 {
			t.Errorf("%s: role %q pack %q agents %v", s.ID, s.Role, s.Pack, s.Agents)
		}
		for _, k := range s.Agents {
			if !slices.Contains(kinds, k) {
				t.Errorf("%s: unknown agent kind %q", s.ID, k)
			}
		}
	}
}

// Every side's agents load the core skills meant for their kind, next to
// the side's own skills, and the skills each agent names exist.
func TestCoreSkillsReachEveryAgent(t *testing.T) {
	skills := append(CoreSkills(), model.Skill{Pack: "go", ID: "go-testing", Role: "backend", Agents: []string{pack.AgentDev}})
	set := AgentSet{Whole: Side{Stack: "Go"}, Sides: []Side{{Role: "backend", Stack: "Go"}, {Role: "frontend", Stack: "TypeScript"}}, Skills: skills}
	files, err := Agents(set, Claude)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"backend-dev":       {"senior-engineering", "root-cause-debugging", "design-decisions", "stack-discovery", "go-testing"},
		"frontend-dev":      {"senior-engineering", "root-cause-debugging", "design-decisions", "stack-discovery"},
		"backend-reviewer":  {"senior-engineering", "design-decisions", "code-review-standard"},
		"security-reviewer": {"code-review-standard"},
		"test-writer":       {"senior-engineering", "root-cause-debugging", "stack-discovery"},
		"qa-engineer":       {"stack-discovery"},
	}
	for _, f := range files {
		name := strings.TrimSuffix(strings.TrimPrefix(f.Path, ".claude/agents/"), ".md")
		skills, ok := want[name]
		if !ok {
			continue
		}
		body := string(f.Content)
		for _, s := range skills {
			if !strings.Contains(body, "`"+s+"`") {
				t.Errorf("%s does not load %s", name, s)
			}
		}
		if name == "frontend-dev" && strings.Contains(body, "go-testing") {
			t.Errorf("frontend-dev loads a backend skill")
		}
	}
}
