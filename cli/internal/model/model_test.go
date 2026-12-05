package model

import (
	"strings"
	"testing"

	"github.com/burhon97/seniorkit/cli/internal/pack"
)

func testPack(id string, facets []string, rules ...pack.Rule) *pack.Pack {
	p := &pack.Pack{ID: id, Version: "1.0.0", Rules: rules}
	for _, f := range facets {
		p.Detect.Facets = append(p.Detect.Facets, pack.FacetRule{Facet: f})
	}
	return p
}

func ids(rules []*Rule) string {
	var s []string
	for _, r := range rules {
		s = append(s, r.ID)
	}
	return strings.Join(s, ",")
}

func TestSelectFiltersAndOrders(t *testing.T) {
	ts := testPack("ts", []string{"framework", "orm"},
		pack.Rule{ID: "ts.testing.b", Section: "testing", Level: "must", Text: "b"},
		pack.Rule{ID: "ts.security.z", Section: "security", Level: "must", Text: "z"},
		pack.Rule{ID: "ts.security.a", Section: "security", Level: "must", Text: "a", When: `orm == "prisma"`},
		pack.Rule{ID: "ts.stack.next", Section: "stack", Level: "info", Text: "n", When: `framework == "next"`},
		pack.Rule{ID: "ts.security.claude", Section: "security", Level: "must", Text: "c", Targets: "claude"},
		pack.Rule{ID: "ts.security.drizzle", Section: "security", Level: "must", Text: "d", When: `orm == "drizzle"`},
	)
	goPack := testPack("go", []string{"router"},
		pack.Rule{ID: "go.security.x", Section: "security", Level: "must", Text: "x"},
	)
	m, err := New([]*pack.Pack{ts, goPack})
	if err != nil {
		t.Fatal(err)
	}
	facets := map[string][]string{"framework": {"next"}, "orm": {"prisma"}}

	got := ids(m.Select([]string{"ts"}, facets, TargetAgents))
	want := "ts.stack.next,ts.security.z,ts.security.a,ts.testing.b"
	if got != want {
		t.Fatalf("agents:\n got %s\nwant %s", got, want)
	}
	got = ids(m.Select([]string{"ts"}, facets, TargetClaude))
	want = "ts.stack.next,ts.security.z,ts.security.a,ts.security.claude,ts.testing.b"
	if got != want {
		t.Fatalf("claude:\n got %s\nwant %s", got, want)
	}
	// Deterministic across runs.
	for range 20 {
		if again := ids(m.Select([]string{"ts"}, facets, TargetClaude)); again != got {
			t.Fatalf("nondeterministic order: %s vs %s", again, got)
		}
	}
}

// A pack's "run the commands above" rule is left out when the pack lists no
// command, so the commands block never points at commands that are not there.
// Another pack's commands do not count, and a verify rule that names its
// commands itself (no "above") stays.
func TestVerifyRuleNeedsCommandsAbove(t *testing.T) {
	ts := testPack("ts", []string{"script"},
		pack.Rule{ID: "ts.commands.test", Section: "commands", Level: "info", Text: "Test: npm test", When: `script == "test"`},
		pack.Rule{ID: "ts.commands.verify", Section: "commands", Level: "must", Text: "Run the lint and test commands above."},
		pack.Rule{ID: "ts.security.a", Section: "security", Level: "must", Text: "a"},
	)
	rs := testPack("rs", nil,
		pack.Rule{ID: "rs.commands.verify", Section: "commands", Level: "must", Text: "Run Clippy and the tests."},
	)
	gp := testPack("go", nil,
		pack.Rule{ID: "go.commands.test", Section: "commands", Level: "info", Text: "Test: go test ./..."},
	)
	m, err := New([]*pack.Pack{ts, rs, gp})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		packs  []string
		facets map[string][]string
		want   string
	}{
		{[]string{"ts"}, nil, "ts.security.a"},
		{[]string{"ts"}, map[string][]string{"script": {"test"}}, "ts.commands.test,ts.commands.verify,ts.security.a"},
		{[]string{"ts", "go"}, nil, "go.commands.test,ts.security.a"},
		{[]string{"rs"}, nil, "rs.commands.verify"},
	} {
		if got := ids(m.Select(tc.packs, tc.facets, TargetClaude)); got != tc.want {
			t.Errorf("%v %v:\n got %s\nwant %s", tc.packs, tc.facets, got, tc.want)
		}
	}
}

func TestNewRejects(t *testing.T) {
	tests := []struct {
		name  string
		packs []*pack.Pack
		want  string
	}{
		{
			"duplicate id across packs",
			[]*pack.Pack{
				testPack("a", nil, pack.Rule{ID: "x.security.one", Section: "security", Text: "1"}),
				testPack("b", nil, pack.Rule{ID: "x.security.one", Section: "security", Text: "2"}),
			},
			"defined in packs a and b",
		},
		{
			"unknown facet",
			[]*pack.Pack{testPack("a", []string{"framework"}, pack.Rule{ID: "a.security.one", Section: "security", Text: "1", When: `framwork == "next"`})},
			`unknown facet "framwork"`,
		},
		{
			"bad expression",
			[]*pack.Pack{testPack("a", []string{"orm"}, pack.Rule{ID: "a.security.one", Section: "security", Text: "1", When: `orm ==`})},
			"rule a.security.one: when",
		},
		{
			"bad template",
			[]*pack.Pack{testPack("a", nil, pack.Rule{ID: "a.commands.one", Section: "commands", Text: "{{run }"})},
			"rule a.commands.one: text",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New(tt.packs)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want error containing %q", err, tt.want)
			}
		})
	}
}

func TestRenderRunHelper(t *testing.T) {
	m, err := New([]*pack.Pack{testPack("a", []string{"package_manager"},
		pack.Rule{ID: "a.commands.test", Section: "commands", Text: "Test: `{{run \"test\"}}`, lint: `{{run \"lint\"}}`"},
	)})
	if err != nil {
		t.Fatal(err)
	}
	r := m.Select([]string{"a"}, nil, TargetClaude)[0]
	for pm, want := range map[string]string{
		"pnpm": "Test: `pnpm test`, lint: `pnpm lint`",
		"npm":  "Test: `npm test`, lint: `npm run lint`",
		"bun":  "Test: `bun run test`, lint: `bun run lint`",
		"":     "Test: `npm test`, lint: `npm run lint`",
	} {
		facets := map[string][]string{}
		if pm != "" {
			facets["package_manager"] = []string{pm}
		}
		got, err := r.Render(Data{Facets: facets})
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("pm %q: got %q, want %q", pm, got, want)
		}
	}
}

func TestRenderPyHelper(t *testing.T) {
	m, err := New([]*pack.Pack{testPack("a", []string{"package_manager"},
		pack.Rule{ID: "a.commands.test", Section: "commands", Text: "Test: `{{py \"pytest\"}}`; JS: `{{run \"test\"}}`"},
	)})
	if err != nil {
		t.Fatal(err)
	}
	r := m.Select([]string{"a"}, nil, TargetClaude)[0]
	for pms, want := range map[string]string{
		"uv":       "Test: `uv run pytest`; JS: `npm test`",
		"pip":      "Test: `python -m pytest`; JS: `npm test`",
		"pip,uv":   "Test: `uv run pytest`; JS: `npm test`",
		"pip,pnpm": "Test: `python -m pytest`; JS: `pnpm test`", // a monorepo: each helper picks its own manager
		"poetry":   "Test: `poetry run pytest`; JS: `npm test`",
		"":         "Test: `python -m pytest`; JS: `npm test`",
	} {
		got, err := r.Render(Data{Facets: map[string][]string{"package_manager": strings.Split(pms, ",")}})
		if err != nil || got != want {
			t.Errorf("%s: got %q, want %q (%v)", pms, got, want, err)
		}
	}
}

func TestRenderJvmHelper(t *testing.T) {
	m, err := New([]*pack.Pack{testPack("a", []string{"build", "wrapper"},
		pack.Rule{ID: "a.commands.build", Section: "commands", Text: "Build: `{{jvm \"verify\" \"check\"}}`"},
	)})
	if err != nil {
		t.Fatal(err)
	}
	r := m.Select([]string{"a"}, nil, TargetClaude)[0]
	for _, tc := range []struct{ build, wrapper, want string }{
		{"maven", "mvnw", "Build: `./mvnw verify`"},
		{"maven", "", "Build: `mvn verify`"},
		{"gradle", "gradlew", "Build: `./gradlew check`"},
		{"gradle", "", "Build: `gradle check`"},
		{"gradle,maven", "", "Build: `mvn verify`"},             // both builds: Maven unless only Gradle has a wrapper
		{"gradle,maven", "gradlew", "Build: `./gradlew check`"}, // the committed wrapper decides
		{"gradle,maven", "gradlew,mvnw", "Build: `./mvnw verify`"},
		{"", "", "Build: `mvn verify`"},
	} {
		facets := map[string][]string{}
		if tc.build != "" {
			facets["build"] = strings.Split(tc.build, ",")
		}
		if tc.wrapper != "" {
			facets["wrapper"] = strings.Split(tc.wrapper, ",")
		}
		got, err := r.Render(Data{Facets: facets})
		if err != nil || got != tc.want {
			t.Errorf("build %q wrapper %q: got %q, want %q (%v)", tc.build, tc.wrapper, got, tc.want, err)
		}
	}
}
