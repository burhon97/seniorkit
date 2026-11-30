package optimize

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/burhon97/senior-kit/cli/internal/hook"
	"github.com/burhon97/senior-kit/cli/internal/model"
	"github.com/burhon97/senior-kit/cli/internal/scan"
)

const fixtures = "../../../testdata/fixtures"

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for p, c := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func index(t *testing.T, files map[string]string) *scan.FileIndex {
	t.Helper()
	root := t.TempDir()
	write(t, root, files)
	idx, err := scan.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	return idx
}

func ids(sig []Signal) []string {
	var out []string
	for _, s := range sig {
		out = append(out, s.ID)
	}
	slices.Sort(out)
	return out
}

func TestParseScope(t *testing.T) {
	for _, tc := range []struct {
		in   []string
		want []Area
		err  bool
	}{
		{in: nil, want: nil},
		{in: []string{"all"}, want: nil},
		{in: []string{"frontend"}, want: []Area{Frontend}},
		{in: []string{"Build,deployment", "build"}, want: []Area{Build, Deployment}},
		{in: []string{"backend database"}, want: []Area{Backend, Database}},
		{in: []string{"frontend", "all"}, want: nil},
		{in: []string{"speed"}, err: true},
	} {
		got, err := ParseScope(tc.in)
		if (err != nil) != tc.err || !slices.Equal(got, tc.want) {
			t.Errorf("ParseScope(%q) = %v, %v; want %v, err %v", tc.in, got, err, tc.want, tc.err)
		}
	}
}

func TestDockerSignals(t *testing.T) {
	bad := index(t, map[string]string{"Dockerfile": "FROM node\nWORKDIR /app\nCOPY . .\nRUN npm ci\nRUN npm run build\nCMD [\"node\", \"dist/index.js\"]\n"})
	want := []string{"docker.copy-before-install", "docker.heavy-runtime-image", "docker.no-dockerignore", "docker.single-stage", "docker.unpinned-base"}
	if got := ids(dockerSignals(bad)); !slices.Equal(got, want) {
		t.Errorf("bad Dockerfile: %v, want %v", got, want)
	}

	good := index(t, map[string]string{
		".dockerignore": "node_modules\n.git\n",
		"api/Dockerfile": "FROM --platform=$BUILDPLATFORM golang:1.24 AS build\nWORKDIR /src\nCOPY go.mod go.sum ./\nRUN go mod download\nCOPY . .\nRUN go build -o /app ./cmd/api\n" +
			"FROM gcr.io/distroless/static-debian12:nonroot\nCOPY --from=build /app /app\nENTRYPOINT [\"/app\"]\n",
	})
	if got := dockerSignals(good); len(got) != 0 {
		t.Errorf("good Dockerfile: %+v", got)
	}

	// A toolchain image that runs in production, pinned by digest.
	tool := index(t, map[string]string{".dockerignore": "x", "Dockerfile": "FROM golang@sha256:abc\nCOPY go.mod ./\nRUN go mod download\nCOPY . .\n"})
	if got := ids(dockerSignals(tool)); !slices.Equal(got, []string{"docker.heavy-runtime-image"}) {
		t.Errorf("toolchain runtime: %v", got)
	}
}

func TestUnpinned(t *testing.T) {
	for img, want := range map[string]bool{
		"node": true, "node:latest": true, "node:22-slim": false, "localhost:5000/app": true,
		"localhost:5000/app:1.2": false, "ghcr.io/org/app@sha256:ff": false,
	} {
		if got := unpinned(img); got != want {
			t.Errorf("unpinned(%q) = %v", img, got)
		}
	}
}

func TestCISignals(t *testing.T) {
	idx := index(t, map[string]string{
		".github/workflows/ci.yml": "on: [push, pull_request]\njobs:\n  test:\n    steps:\n      - uses: actions/setup-node@v4\n        with: {node-version: 22}\n      - run: npm install\n      - run: npm install -g pnpm\n",
		".github/workflows/ok.yml": "on: [pull_request]\nconcurrency: {group: x, cancel-in-progress: true}\njobs:\n  t:\n    steps:\n      - uses: actions/setup-node@v4\n        with: {cache: npm}\n      - run: npm ci\n",
	})
	sig := ciSignals(idx)
	if got := ids(sig); !slices.Equal(got, []string{"ci.no-concurrency", "ci.no-dependency-cache", "ci.npm-install"}) {
		t.Fatalf("%v", got)
	}
	for _, s := range sig {
		if s.File != ".github/workflows/ci.yml" {
			t.Errorf("signal on the good workflow: %+v", s)
		}
		if s.ID == "ci.npm-install" && s.Line != 7 {
			t.Errorf("npm install line %d, want 7", s.Line)
		}
	}
}

func TestDepSignals(t *testing.T) {
	idx := index(t, map[string]string{
		"package.json":      `{"dependencies": {"react": "19", "moment": "2", "typescript": "5", "@types/node": "22", "zod": "3"}, "devDependencies": {"zod": "3", "vitest": "3"}}`,
		"package-lock.json": "{}",
		"yarn.lock":         "",
		"web/package.json":  `{"dependencies": {"react": "19"}, "devDependencies": {"eslint": "9"}}`,
	})
	got := depSignals(idx)
	if g := ids(got); !slices.Equal(g, []string{"deps.declared-twice", "deps.dev-tool-in-dependencies", "deps.heavy-package", "deps.multiple-lockfiles"}) {
		t.Fatalf("%v", g)
	}
	for _, s := range got {
		if s.File != "package.json" {
			t.Errorf("clean web/package.json flagged: %+v", s)
		}
		if s.ID == "deps.dev-tool-in-dependencies" && (!strings.Contains(s.Detail, "typescript") || !strings.Contains(s.Detail, "@types/node")) {
			t.Errorf("detail: %s", s.Detail)
		}
	}
}

func TestAssetSQLAndLargeFiles(t *testing.T) {
	big := strings.Repeat("x", largeAsset+1)
	long := strings.Repeat("let a = 1 + 2 + 3 + 4 + 5;\n", largeFileLines+5)
	idx := index(t, map[string]string{
		"public/hero.png":        big,
		"public/icon.png":        "small",
		"test/fixtures/huge.png": big,
		"db/queries.sql":         "-- list\nselect *\n  from users;\nSELECT id FROM teams;\n",
		"src/repo.ts":            "const q = `SELECT * FROM orders WHERE id = $1`;\n",
		"src/repo.test.ts":       "SELECT * FROM t",
		"src/big.ts":             long,
		"src/api.gen.ts":         long,
		"src/big.test.ts":        long,
	})
	if got := assetSignals(idx); len(got) != 1 || got[0].File != "public/hero.png" {
		t.Errorf("assets: %+v", got)
	}
	var where []string
	for _, s := range sqlSignals(idx) {
		where = append(where, fmt.Sprintf("%s:%d", s.File, s.Line))
	}
	slices.Sort(where)
	// A query that spans lines counts, test files do not.
	if !slices.Equal(where, []string{"db/queries.sql:2", "src/repo.ts:1"}) {
		t.Errorf("select-star: %v", where)
	}
	if n := codeLines(idx); n != largeFileLines+5+1 {
		t.Errorf("codeLines = %d, want the non-test, non-generated code only", n)
	}
	if got := largeFiles(idx); len(got) != 1 || got[0].File != "src/big.ts" {
		t.Errorf("large files: %+v", got)
	}
}

func TestMatchSkills(t *testing.T) {
	installed := []string{"golang-performance", "golang-benchmark", "golang-concurrency", "vercel-react-best-practices", "golang-delivery", "github-ci", "golang-database"}
	for a, want := range map[Area][]string{
		Performance:  {"golang-benchmark", "golang-performance"},
		Deployment:   {"github-ci", "golang-delivery"},
		Frontend:     {"vercel-react-best-practices"},
		Database:     {"golang-database"},
		Dependencies: {},
	} {
		got := matchSkills(a, installed)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", a, got, want)
		}
	}
}

func area(r *Report, a Area) AreaReport {
	for _, x := range r.Areas {
		if x.Area == a {
			return x
		}
	}
	return AreaReport{}
}

func TestAnalyzeFixtures(t *testing.T) {
	ctx := context.Background()
	r, err := Analyze(ctx, filepath.Join(fixtures, "go-api-clean"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(r.Stack, "go") {
		t.Fatalf("stack %v", r.Stack)
	}
	if a := area(r, Backend); !a.Selected || !slices.Equal(a.Owners, []string{"backend-dev"}) {
		t.Errorf("backend: %+v", a)
	}
	if a := area(r, Frontend); a.Relevant || a.Selected || len(a.Signals) != 0 {
		t.Errorf("frontend in a Go API: %+v", a)
	}
	if !r.Small || r.CodeLines == 0 || r.CodeLines >= SmallProject {
		t.Errorf("go-api-clean is small: %d lines, small %v", r.CodeLines, r.Small)
	}
	if r.ParallelAgents < 1 || r.ParallelAgents > maxParallel {
		t.Errorf("parallel agents %d", r.ParallelAgents)
	}
	if !slices.ContainsFunc(r.Builds, func(b string) bool { return strings.HasPrefix(b, "go build") }) {
		t.Errorf("builds %v", r.Builds)
	}

	// A scope that does not apply is reported, not silently dropped.
	r, err = Analyze(ctx, filepath.Join(fixtures, "go-api-clean"), []Area{Frontend, Backend})
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Selected(); !slices.Equal(got, []Area{Backend}) {
		t.Errorf("selected %v", got)
	}
	if !slices.ContainsFunc(r.Notes, func(n string) bool { return strings.HasPrefix(n, "frontend was asked for") }) {
		t.Errorf("notes %v", r.Notes)
	}
	if a := area(r, Architecture); a.Selected || len(a.Signals) != 0 {
		t.Errorf("architecture outside the scope: %+v", a)
	}

	r, err = Analyze(ctx, filepath.Join(fixtures, "next-app-clean"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if a := area(r, Frontend); !a.Selected || !slices.Contains(a.Owners, "frontend-dev") {
		t.Errorf("next frontend: %+v", a)
	}
	if a := area(r, Dependencies); !slices.Contains(a.Reviewers, "security-reviewer") {
		t.Errorf("dependency changes need the security reviewer: %+v", a)
	}
}

func TestAnalyzeWritesNothing(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"go.mod": "module x\n\ngo 1.24\n", "main.go": "package main\n\nfunc main() {}\n"})
	if _, err := Analyze(context.Background(), root, nil); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 2 {
		t.Errorf("Analyze wrote files: %v", entries)
	}
}

func TestBuildCommands(t *testing.T) {
	idx := index(t, map[string]string{
		"package.json":          `{"scripts": {"build": "turbo build"}}`,
		"pnpm-lock.yaml":        "",
		"apps/web/package.json": `{"scripts": {"build": "vite build"}}`,
		"services/api/go.mod":   "module api\n",
		"lib/package.json":      `{"scripts": {"test": "vitest"}}`,
		"jvm/pom.xml":           "<project/>",
		"jvm/mvnw":              "#!/bin/sh",
	})
	var got []string
	for _, b := range buildCommands(idx, []string{"", "apps/web", "services/api", "lib", "jvm"}) {
		got = append(got, b.cmd.String())
	}
	want := []string{"pnpm run build", "cd services/api && go build -o <tmp>/ ./...", "cd jvm && ./mvnw -q -DskipTests package"}
	if !slices.Equal(got, want) {
		t.Errorf("%q\nwant %q", got, want)
	}
}

func TestGoDirect(t *testing.T) {
	gomod := "module x\n\ngo 1.24\n\nrequire github.com/a/b v1.0.0\n\nrequire (\n\tgithub.com/c/d v1.2.0\n\tgithub.com/e/f v0.1.0 // indirect\n\tgolang.org/x/mod v0.20.0\n)\n"
	if n := goDirect(gomod); n != 3 {
		t.Errorf("goDirect = %d, want 3", n)
	}
}

func TestMeasureSaveCompare(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not installed")
	}
	cache := t.TempDir()
	old := cacheDir
	cacheDir = func() (string, error) { return cache, nil }
	t.Cleanup(func() { cacheDir = old })

	root := t.TempDir()
	write(t, root, map[string]string{
		"go.mod":  "module example.com/x\n\ngo 1.24\n\nrequire example.com/y v1.0.0\n",
		"main.go": "package main\n\nfunc main() {}\n",
	})
	// The build runs for real, the timing is faked so the comparison is exact.
	var calls []string
	fake := func(d time.Duration) func(context.Context, string, model.Command, time.Duration, ...string) hook.Timing {
		return func(ctx context.Context, _ string, c model.Command, _ time.Duration, env ...string) hook.Timing {
			if !slices.Contains(env, "GOFLAGS=-count=1") || !slices.ContainsFunc(env, func(e string) bool { return strings.HasPrefix(e, "GOCACHE=") }) {
				t.Errorf("no fresh caches: %q", env)
			}
			calls = append(calls, strings.Join(c.Argv, " "))
			if err := exec.CommandContext(ctx, c.Argv[0], c.Argv[1:]...).Run(); err != nil { //nolint:gosec // test
				return hook.Timing{Command: c.String(), ExitCode: 1, Tail: err.Error()}
			}
			return hook.Timing{Command: c.String(), Duration: d}
		}
	}
	// Run go in the project directory.
	t.Chdir(root)
	before, err := Measure(context.Background(), root, MeasureOptions{Time: fake(10 * time.Second)})
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "go build -o ") || strings.Contains(calls[0], tmpOut) {
		t.Fatalf("calls %q", calls)
	}
	names := map[string]Metric{}
	for _, m := range before.Metrics {
		names[m.Name] = m
	}
	build := names["time: go build -o <tmp>/ ./..."]
	if build.Value != 10 || !build.OK {
		t.Errorf("build metric %+v in %+v", build, before.Metrics)
	}
	if bin := names["size: binaries of go build -o <tmp>/ ./..."]; bin.Value <= 0 {
		t.Errorf("no binary size in %+v", before.Metrics)
	}
	if req := names["direct requirements: go.mod"]; req.Value != 1 {
		t.Errorf("requirements %+v", req)
	}
	if !slices.ContainsFunc(before.Notes, func(n string) bool { return strings.Contains(n, "seniorkit init") }) {
		t.Errorf("missing note about checks: %v", before.Notes)
	}

	if got, _ := LoadBaseline(root); got != nil {
		t.Fatal("baseline before saving")
	}
	if err := SaveBaseline(before); err != nil {
		t.Fatal(err)
	}
	saved, err := LoadBaseline(root)
	if err != nil || saved == nil || len(saved.Metrics) != len(before.Metrics) {
		t.Fatalf("load: %v %+v", err, saved)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 2 {
		t.Errorf("measuring wrote into the project: %v", entries)
	}

	calls = nil
	after, err := Measure(context.Background(), root, MeasureOptions{Time: fake(7 * time.Second), Runs: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 3 {
		t.Errorf("--runs 3 ran the build %d times", len(calls))
	}
	for _, d := range Compare(saved, after) {
		if d.Name == "time: go build -o <tmp>/ ./..." && (d.Verdict != "better" || d.Change != -0.3) {
			t.Errorf("build delta %+v", d)
		}
	}
}

func TestCompare(t *testing.T) {
	before := &Baseline{Metrics: []Metric{
		{Name: "time: test", Kind: KindDuration, Value: 10, OK: true},
		{Name: "time: tiny", Kind: KindDuration, Value: 0.1, OK: true},
		{Name: "time: lint", Kind: KindDuration, Value: 10, OK: true},
		{Name: "time: build", Kind: KindDuration, Value: 10, OK: true},
		{Name: "time: e2e", Kind: KindDuration, Value: 10, OK: false},
		{Name: "size: dist", Kind: KindSize, Value: 1000, OK: true},
		{Name: "time: jumpy", Kind: KindDuration, Value: 20, OK: true, Runs: 3, Min: 16, Max: 22},
		{Name: "time: steady", Kind: KindDuration, Value: 20, OK: true, Runs: 3, Min: 19.5, Max: 20.5},
		{Name: "size: gone", Kind: KindSize, Value: 5, OK: true},
	}}
	after := &Baseline{Metrics: []Metric{
		{Name: "time: test", Kind: KindDuration, Value: 10.3, OK: true},
		{Name: "time: tiny", Kind: KindDuration, Value: 0.25, OK: true},
		{Name: "time: lint", Kind: KindDuration, Value: 12, OK: false},
		{Name: "time: build", Kind: KindDuration, Value: 6, OK: true},
		{Name: "time: e2e", Kind: KindDuration, Value: 9, OK: true},
		{Name: "size: dist", Kind: KindSize, Value: 1200, OK: true},
		{Name: "time: jumpy", Kind: KindDuration, Value: 15, OK: true, Runs: 3, Min: 14, Max: 17},
		{Name: "time: steady", Kind: KindDuration, Value: 15, OK: true, Runs: 3, Min: 14.8, Max: 15.4},
		{Name: "size: new", Kind: KindSize, Value: 1, OK: true},
	}}
	got := map[string]string{}
	for _, d := range Compare(before, after) {
		got[d.Name] = d.Verdict
	}
	want := map[string]string{
		"time: test": "within-noise", "time: tiny": "within-noise", "time: lint": "now-failing", "time: build": "better", "time: e2e": "fixed",
		"size: dist": "worse", "time: jumpy": "within-noise", "time: steady": "better", "size: new": "new", "size: gone": "removed",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %s, want %s", k, got[k], v)
		}
	}
}

func TestSuggest(t *testing.T) {
	if s := Suggest(&Report{Areas: []AreaReport{{Area: Build, Signals: []Signal{}}}}); s != nil {
		t.Fatalf("no leads: want nil, got %+v", s)
	}
	sig := func(id string) Signal { return Signal{ID: id, File: "f", Detail: id} }
	r := &Report{Areas: []AreaReport{
		{Area: Frontend, Signals: []Signal{sig("a1")}},
		{Area: Build, Signals: []Signal{sig("b1"), sig("b2")}, More: 2},
		{Area: Database},
	}}
	s := Suggest(r)
	if s == nil || s.Leads != 5 || s.Scope != "build,frontend" || s.Command != "/seniorkit:optimize build,frontend" || s.Codex != "$seniorkit-optimize build,frontend" {
		t.Fatalf("suggestion: %+v", s)
	}
	var top []string
	for _, l := range s.Top {
		top = append(top, l.ID)
	}
	if strings.Join(top, ",") != "b1,a1,b2" {
		t.Errorf("top: one per area first, busiest first; got %v", top)
	}
	var b strings.Builder
	s.Write(&b)
	if !strings.Contains(b.String(), "5 leads worth a look in build (4), frontend (1)") || !strings.Contains(b.String(), "/seniorkit:optimize build,frontend") {
		t.Errorf("text:\n%s", b.String())
	}

	// Leads in four areas or more: the whole project, no scope.
	var many []AreaReport
	for _, a := range Areas[:4] {
		many = append(many, AreaReport{Area: a, Signals: []Signal{sig(string(a))}})
	}
	if s := Suggest(&Report{Areas: many}); s.Scope != "" || s.Command != "/seniorkit:optimize" || len(s.Top) != maxTop {
		t.Errorf("many areas: %+v", s)
	}
}
