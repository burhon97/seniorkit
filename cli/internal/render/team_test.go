package render

import (
	"strings"
	"testing"
)

func names(team []Member) string {
	out := make([]string, len(team))
	for i, m := range team {
		out[i] = m.Name
	}
	return strings.Join(out, ",")
}

// The team follows the project: a pair per side, a general pair without
// sides, security and tests always, QA only for an app that runs.
func TestTeam(t *testing.T) {
	sides := []Side{{Role: "frontend", Stack: "TypeScript (next)"}, {Role: "backend", Stack: "TypeScript (next)", Dirs: []string{"api"}}}
	team := Team(Side{Stack: "TypeScript (next)"}, sides, true)
	if got, want := names(team), "frontend-dev,frontend-reviewer,backend-dev,backend-reviewer,security-reviewer,test-writer,qa-engineer"; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	if team[2].Side != "backend" || team[2].Dirs[0] != "api" || team[2].Kind != "dev" {
		t.Errorf("backend-dev %+v", team[2])
	}
	if got, want := names(Team(Side{Stack: "Shell"}, nil, false)), "developer,code-reviewer,security-reviewer,test-writer"; got != want {
		t.Fatalf("no sides: got %s, want %s", got, want)
	}
}
