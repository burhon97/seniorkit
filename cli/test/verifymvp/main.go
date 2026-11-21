// Command verifymvp checks the MVP success criteria (SPRINT_PLAN.md §1)
// black-box: it runs the built seniorkit binary on a copy of every fixture
// and prints one PASS/FAIL line per criterion. `make verify-mvp` runs it.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

// Thresholds from SPRINT_PLAN.md §1.
const (
	minCleanScore   = 90              // SC2
	minIssueTypes   = 15              // SC3
	maxDocLines     = 150             // SC5
	maxAgents       = 7               // SC5
	maxSkills       = 24              // SC5
	maxAssetLines   = 150             // SC5: agents load only when they run
	maxInitTime     = 2 * time.Second // SC11
	maxAuditTime    = 3 * time.Second // SC11
	maxBinaryBytes  = 25 << 20        // SC11
	largeRepoFiles  = 5000            // SC11
	largeRepoSource = "go-api-clean"  // SC11 base project
	exitNeedsYes    = 3               // SC8
	exitGateFailed  = 4               // SC15
	baselineSource  = "go-api-vuln"   // SC15 base project
	minPythonTypes  = 12              // SC17
	minJavaTypes    = 15              // SC18
	minCTypes       = 15              // SC19
	minCppTypes     = 15              // SC20
	minCsharpTypes  = 15              // SC21
	minRustTypes    = 15              // SC22
	minPhpTypes     = 15              // SC23
	minKotlinTypes  = 15              // SC24
	minSwiftTypes   = 15              // SC25
	minDartTypes    = 15              // SC26
	minShellTypes   = 10              // SC27
	minSQLTypes     = 10              // SC28
	minSolTypes     = 12              // SC29
	minWebTypes     = 8               // SC30
	minGraphQLTypes = 6               // SC31
	minGHATypes     = 8               // SC32
	minRNTypes      = 10              // SC33
	propertyTest    = "TestPropertyUserTextPreserved"
)

var (
	bin      = flag.String("bin", "bin/seniorkit", "seniorkit binary to verify")
	fixtures = flag.String("fixtures", "testdata/fixtures", "fixture directory")
	cliDir   = flag.String("cli", "cli", "CLI module directory (for the SC7 property test)")
	timing   = flag.Bool("timing", true, "check SC11 timings (disable on slow shared runners)")
	sarif    = flag.String("sarif-schema", "internal/audit/testdata/sarif-schema-2.1.0.json", "SARIF 2.1.0 JSON schema (SC14)")
)

type expected struct {
	Facets   map[string][]string `yaml:"facets"`
	Findings []struct {
		Check string `yaml:"check"`
		File  string `yaml:"file"`
		Line  int    `yaml:"line"`
	} `yaml:"findings"`
}

type finding struct {
	CheckID  string `json:"checkId"`
	Severity string `json:"severity"`
	File     string `json:"file"`
	Line     int    `json:"line"`
}

type report struct {
	Score struct {
		Overall int `json:"overall"`
	} `json:"score"`
	Findings []finding `json:"findings"`
}

// result collects the failures of one criterion.
type result struct {
	id, title string
	fails     []string
	notes     []string
}

func (r *result) failf(format string, a ...any) { r.fails = append(r.fails, fmt.Sprintf(format, a...)) }
func (r *result) notef(format string, a ...any) { r.notes = append(r.notes, fmt.Sprintf(format, a...)) }

func main() {
	flag.Parse()
	abs, err := filepath.Abs(*bin)
	if err != nil {
		fatal(err)
	}
	*bin = abs
	work, err := os.MkdirTemp("", "verify-mvp")
	if err != nil {
		fatal(err)
	}
	defer os.RemoveAll(work)

	names, err := fixtureNames()
	if err != nil {
		fatal(err)
	}
	sc := map[string]*result{}
	for _, c := range [][2]string{
		{"SC1", "stack detection matches EXPECTED.yaml on every fixture"},
		{"SC2", fmt.Sprintf("clean fixtures score >= %d after init", minCleanScore)},
		{"SC3", fmt.Sprintf(">= %d issue types, 100%% recall on planted issues", minIssueTypes)},
		{"SC4", "no medium-or-above finding on clean fixtures"},
		{"SC5", "generated config stays within its size budgets"},
		{"SC6", "a second init changes nothing"},
		{"SC7", "user content outside managed blocks is preserved"},
		{"SC8", "no writes without consent"},
		{"SC11", "speed and binary budgets"},
		{"SC14", "SARIF output validates against the 2.1.0 schema, without code"},
		{"SC15", "baselines gate only new findings, and survive moved lines"},
		{"SC17", fmt.Sprintf("Python fixtures meet SC1-SC4 and SC14 with >= %d Python issue types", minPythonTypes)},
		{"SC18", fmt.Sprintf("Java fixtures meet SC1-SC4 and SC14 with >= %d Java issue types", minJavaTypes)},
		{"SC19", fmt.Sprintf("C fixtures meet SC1-SC4 and SC14 with >= %d C issue types", minCTypes)},
		{"SC20", fmt.Sprintf("C++ fixtures meet SC1-SC4 and SC14 with >= %d C++ issue types", minCppTypes)},
		{"SC21", fmt.Sprintf("C# fixtures meet SC1-SC4 and SC14 with >= %d C# issue types", minCsharpTypes)},
		{"SC22", fmt.Sprintf("Rust fixtures meet SC1-SC4 and SC14 with >= %d Rust issue types", minRustTypes)},
		{"SC23", fmt.Sprintf("PHP fixtures meet SC1-SC4 and SC14 with >= %d PHP issue types", minPhpTypes)},
		{"SC24", fmt.Sprintf("Kotlin fixtures meet SC1-SC4 and SC14 with >= %d Kotlin issue types", minKotlinTypes)},
		{"SC25", fmt.Sprintf("Swift fixtures meet SC1-SC4 and SC14 with >= %d Swift issue types", minSwiftTypes)},
		{"SC26", fmt.Sprintf("Dart fixtures meet SC1-SC4 and SC14 with >= %d Dart issue types", minDartTypes)},
		{"SC27", fmt.Sprintf("Shell fixtures meet SC1-SC4 and SC14 with >= %d Shell issue types", minShellTypes)},
		{"SC28", fmt.Sprintf("SQL fixtures meet SC1-SC4 and SC14 with >= %d SQL issue types", minSQLTypes)},
		{"SC29", fmt.Sprintf("Solidity fixtures meet SC1-SC4 and SC14 with >= %d Solidity issue types", minSolTypes)},
		{"SC30", fmt.Sprintf("Web fixtures meet SC1-SC4 and SC14 with >= %d Web issue types", minWebTypes)},
		{"SC31", fmt.Sprintf("GraphQL fixtures meet SC1-SC4 and SC14 with >= %d GraphQL issue types", minGraphQLTypes)},
		{"SC32", fmt.Sprintf("GitHub Actions checks find >= %d issue types with 100%% recall on the planted fixture", minGHATypes)},
		{"SC33", fmt.Sprintf("React Native fixtures meet SC1-SC4 and SC14 with >= %d React Native issue types", minRNTypes)},
	} {
		sc[c[0]] = &result{id: c[0], title: c[1]}
	}

	sarifSchema, err := compileSARIF(*sarif)
	if err != nil {
		fatal(err)
	}
	issueTypes := map[string]bool{}
	for _, name := range names {
		exp, err := readExpected(name)
		if err != nil {
			fatal(err)
		}
		dir := filepath.Join(work, name)
		if err := copyDir(filepath.Join(*fixtures, name), dir); err != nil {
			fatal(err)
		}
		clean := strings.HasSuffix(name, "-clean")
		vuln := strings.HasSuffix(name, "-vuln")

		checkFacets(sc["SC1"], name, dir, exp)
		checkSARIF(sc["SC14"], sarifSchema, name, dir)
		if vuln {
			rep, err := audit(dir)
			if err != nil {
				sc["SC3"].failf("%s: %v", name, err)
				continue
			}
			checkRecall(sc["SC3"], name, rep, exp)
			for _, f := range rep.Findings {
				issueTypes[f.CheckID] = true
			}
			continue
		}
		if !clean {
			continue
		}
		if r := run(dir, "init"); r.code != exitNeedsYes || exists(dir, "CLAUDE.md") || exists(dir, ".seniorkit") {
			sc["SC8"].failf("%s: non-TTY init without --yes exited %d or wrote files", name, r.code)
		}
		if r := run(dir, "init", "--yes"); r.code != 0 {
			sc["SC6"].failf("%s: init --yes exited %d: %s", name, r.code, r.stderr)
			continue
		}
		checkBudgets(sc["SC5"], name, dir)
		before, err := snapshot(dir)
		if err != nil {
			fatal(err)
		}
		r := run(dir, "init", "--yes")
		after, err := snapshot(dir)
		if err != nil {
			fatal(err)
		}
		if r.code != 0 || !strings.Contains(r.stdout, "No changes.") || before != after {
			sc["SC6"].failf("%s: second init exited %d or changed files", name, r.code)
		}
		rep, err := audit(dir)
		if err != nil {
			sc["SC2"].failf("%s: %v", name, err)
			continue
		}
		sc["SC2"].notef("%s %d", name, rep.Score.Overall)
		if rep.Score.Overall < minCleanScore {
			sc["SC2"].failf("%s scores %d", name, rep.Score.Overall)
		}
		for _, f := range rep.Findings {
			if f.Severity != "low" && f.Severity != "info" {
				sc["SC4"].failf("%s: %s %s at %s:%d", name, f.Severity, f.CheckID, f.File, f.Line)
			}
		}
	}
	sc["SC3"].notef("%d issue types", len(issueTypes))
	checkStack(sc, sc["SC17"], "Python", "python", minPythonTypes, names, issueTypes)
	checkStack(sc, sc["SC18"], "Java", "java", minJavaTypes, names, issueTypes)
	checkStack(sc, sc["SC19"], "C", "c", minCTypes, names, issueTypes)
	checkStack(sc, sc["SC20"], "C++", "cpp", minCppTypes, names, issueTypes)
	checkStack(sc, sc["SC21"], "C#", "csharp", minCsharpTypes, names, issueTypes)
	checkStack(sc, sc["SC22"], "Rust", "rust", minRustTypes, names, issueTypes)
	checkStack(sc, sc["SC23"], "PHP", "php", minPhpTypes, names, issueTypes)
	checkStack(sc, sc["SC24"], "Kotlin", "kotlin", minKotlinTypes, names, issueTypes)
	checkStack(sc, sc["SC25"], "Swift", "swift", minSwiftTypes, names, issueTypes)
	checkStack(sc, sc["SC26"], "Dart", "dart", minDartTypes, names, issueTypes)
	checkStackFacet(sc, sc["SC27"], "Shell", "shell", "bash", "shell", minShellTypes, names, issueTypes)
	checkStackFacet(sc, sc["SC28"], "SQL", "sql_code", "routines", "sql", minSQLTypes, names, issueTypes)
	checkStack(sc, sc["SC29"], "Solidity", "solidity", minSolTypes, names, issueTypes)
	checkStackFacet(sc, sc["SC30"], "Web", "styles", "scss", "web", minWebTypes, names, issueTypes)
	checkStackFacet(sc, sc["SC31"], "GraphQL", "graphql_server", "apollo", "graphql", minGraphQLTypes, names, issueTypes)
	checkPrefix(sc, sc["SC32"], "GitHub Actions", "gha", "gha-workflows-vuln", minGHATypes, issueTypes)
	checkStackFacet(sc, sc["SC33"], "React Native", "framework", "react-native", "typescript.rn-", minRNTypes, names, issueTypes)
	if len(issueTypes) < minIssueTypes {
		sc["SC3"].failf("vulnerable fixtures exercise %d issue types", len(issueTypes))
	}
	checkProperty(sc["SC7"])
	checkPerformance(sc["SC11"], work)
	checkBaseline(sc["SC15"], work)

	failed := 0
	for _, id := range []string{"SC1", "SC2", "SC3", "SC4", "SC5", "SC6", "SC7", "SC8", "SC11", "SC14", "SC15", "SC17", "SC18", "SC19", "SC20", "SC21", "SC22", "SC23", "SC24", "SC25", "SC26", "SC27", "SC28", "SC29", "SC30", "SC31", "SC32", "SC33"} {
		r := sc[id]
		status := "PASS"
		if len(r.fails) > 0 {
			status = "FAIL"
			failed++
		}
		note := ""
		if len(r.notes) > 0 {
			note = " (" + strings.Join(r.notes, ", ") + ")"
		}
		fmt.Printf("%s  %-4s %s%s\n", status, r.id, r.title, note)
		for _, f := range r.fails {
			fmt.Printf("        - %s\n", f)
		}
	}
	fmt.Printf("\n%d fixtures; SC9, SC10, SC12, SC13, SC16, and SC14's code-scanning part are checked elsewhere (manual, API tests, coverage gates, the Action's tests).\n", len(names))
	if failed > 0 {
		fmt.Printf("%d criteria failed.\n", failed)
		os.Exit(1)
	}
}

func checkFacets(r *result, name, dir string, exp *expected) {
	out := run(dir, "init", "--json", "--dry-run")
	var got struct {
		Facets map[string][]string `json:"facets"`
	}
	if out.code != 0 {
		r.failf("%s: init --json exited %d", name, out.code)
		return
	}
	if err := json.Unmarshal([]byte(out.stdout), &got); err != nil {
		r.failf("%s: %v", name, err)
		return
	}
	for _, k := range union(keys(exp.Facets), keys(got.Facets)) {
		if !slices.Equal(sorted(exp.Facets[k]), sorted(got.Facets[k])) {
			r.failf("%s: facet %s = %v, want %v", name, k, got.Facets[k], exp.Facets[k])
		}
	}
}

func checkRecall(r *result, name string, rep *report, exp *expected) {
	for _, want := range exp.Findings {
		if !slices.ContainsFunc(rep.Findings, func(f finding) bool {
			return f.CheckID == want.Check && f.File == want.File && f.Line == want.Line
		}) {
			r.failf("%s: missed %s at %s:%d", name, want.Check, want.File, want.Line)
		}
	}
}

func checkBudgets(r *result, name, dir string) {
	for _, f := range []string{"CLAUDE.md", "AGENTS.md"} {
		if n := lines(filepath.Join(dir, f)); n > maxDocLines {
			r.failf("%s: %s has %d lines", name, f, n)
		}
	}
	agents, _ := filepath.Glob(filepath.Join(dir, ".claude/agents/*.md"))
	skills, _ := filepath.Glob(filepath.Join(dir, ".claude/skills/*/SKILL.md"))
	if len(agents) > maxAgents || len(skills) > maxSkills {
		r.failf("%s: %d agents, %d skills", name, len(agents), len(skills))
	}
	for _, p := range append(agents, skills...) {
		if n := lines(p); n > maxAssetLines {
			rel, _ := filepath.Rel(dir, p)
			r.failf("%s: %s has %d lines", name, rel, n)
		}
	}
}

// checkProperty runs the SC7 property test (200 random documents).
func checkProperty(r *result) {
	cmd := exec.CommandContext(context.Background(), "go", "test", "-count=1", "-run", "^"+propertyTest+"$", "./internal/merge")
	cmd.Dir = *cliDir
	if out, err := cmd.CombinedOutput(); err != nil {
		r.failf("%s: %v\n%s", propertyTest, err, out)
	}
}

// checkPerformance builds a 5k-file project and times init and audit on it,
// then checks the binary's size and that it was built without cgo.
func checkPerformance(r *result, work string) {
	dir := filepath.Join(work, "large")
	if err := copyDir(filepath.Join(*fixtures, largeRepoSource), dir); err != nil {
		fatal(err)
	}
	for i := range largeRepoFiles {
		p := filepath.Join(dir, "internal", fmt.Sprintf("gen%03d", i/50), fmt.Sprintf("f%04d.go", i))
		src := fmt.Sprintf("package gen%03d\n\n// F%d returns its input.\nfunc F%d(x int) int { return x }\n", i/50, i, i)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
			fatal(err)
		}
	}
	timeIt := func(args ...string) time.Duration {
		start := time.Now()
		if res := run(dir, args...); res.code != 0 {
			r.failf("%s exited %d: %s", strings.Join(args, " "), res.code, res.stderr)
		}
		return time.Since(start)
	}
	initTime := timeIt("init", "--yes")
	auditTime := timeIt("audit", "--format", "json")
	r.notef("init %s, audit %s on %d files", initTime.Round(time.Millisecond), auditTime.Round(time.Millisecond), largeRepoFiles)
	if *timing && initTime > maxInitTime {
		r.failf("init took %s", initTime)
	}
	if *timing && auditTime > maxAuditTime {
		r.failf("audit took %s", auditTime)
	}

	info, err := os.Stat(*bin)
	if err != nil {
		fatal(err)
	}
	r.notef("binary %.1f MB", float64(info.Size())/(1<<20))
	if info.Size() > maxBinaryBytes {
		r.failf("binary is %d bytes", info.Size())
	}
	out, err := exec.CommandContext(context.Background(), "go", "version", "-m", *bin).Output()
	if err != nil {
		r.failf("go version -m: %v", err)
	} else if !strings.Contains(string(out), "CGO_ENABLED=0") {
		r.failf("binary was not built with CGO_ENABLED=0 (%s/%s)", runtime.GOOS, runtime.GOARCH)
	}
}

func compileSARIF(path string) (*jsonschema.Schema, error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: a flag naming the vendored schema
	if err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("sarif.json", doc); err != nil {
		return nil, err
	}
	return c.Compile("sarif.json")
}

// checkSARIF is SC14's automated part.
func checkSARIF(r *result, schema *jsonschema.Schema, name, dir string) {
	out := run(dir, "audit", "--format", "sarif")
	if out.code != 0 {
		r.failf("%s: audit --format sarif exited %d: %s", name, out.code, out.stderr)
		return
	}
	inst, err := jsonschema.UnmarshalJSON(strings.NewReader(out.stdout))
	if err != nil {
		r.failf("%s: SARIF is not JSON: %v", name, err)
		return
	}
	if err := schema.Validate(inst); err != nil {
		r.failf("%s: SARIF violates the schema: %v", name, err)
	}
	for _, banned := range []string{`"snippet"`, `"contextRegion"`} {
		if strings.Contains(out.stdout, banned) {
			r.failf("%s: SARIF contains %s", name, banned)
		}
	}
}

// checkStack is SC17 (Python), SC18 (Java), SC19 (C), SC20 (C++), SC21 (C#), SC22 (Rust), SC23 (PHP), SC24 (Kotlin), SC25 (Swift), and SC26 (Dart): the stack's fixtures pass the
// per-fixture criteria (their failures carry the fixture name) and exercise
// at least minTypes of the pack's checks. lang is the language facet value
// and the pack id that prefixes its check ids.
func checkStack(sc map[string]*result, r *result, name, lang string, minTypes int, names []string, issueTypes map[string]bool) {
	checkStackFacet(sc, r, name, "language", lang, lang, minTypes, names, issueTypes)
}

// checkStackFacet is checkStack for fixtures selected by any facet (the shell
// add-on has no language facet of its own); prefix is the pack's id, or a check
// id prefix ending in "-" for part of a pack (typescript.rn- for React Native).
func checkStackFacet(sc map[string]*result, r *result, name, facet, value, prefix string, minTypes int, names []string, issueTypes map[string]bool) {
	lang := prefix
	var fixtures []string
	for _, n := range names {
		exp, err := readExpected(n)
		if err != nil {
			fatal(err)
		}
		if slices.Contains(exp.Facets[facet], value) {
			fixtures = append(fixtures, n)
		}
	}
	if len(fixtures) == 0 {
		r.failf("no %s fixtures", name)
	}
	for _, id := range []string{"SC1", "SC2", "SC3", "SC4", "SC14"} {
		for _, f := range sc[id].fails {
			if slices.ContainsFunc(fixtures, func(n string) bool { return strings.HasPrefix(f, n+":") || strings.HasPrefix(f, n+" ") }) {
				r.failf("%s: %s", id, f)
			}
		}
	}
	n := 0
	for id := range issueTypes {
		if strings.HasPrefix(id, idPrefix(lang)) {
			n++
		}
	}
	r.notef("%d fixtures, %d %s issue types", len(fixtures), n, name)
	if n < minTypes {
		r.failf("vulnerable fixtures exercise %d %s issue types", n, name)
	}
}

// checkPrefix covers an add-on that applies to every stack (its fixture has
// no facets of its own): the named fixture passes SC1-SC4 and SC14, and the
// vulnerable fixtures exercise at least minTypes of the prefix's issue types.
func checkPrefix(sc map[string]*result, r *result, name, prefix, fixture string, minTypes int, issueTypes map[string]bool) {
	for _, id := range []string{"SC1", "SC2", "SC3", "SC4", "SC14"} {
		for _, f := range sc[id].fails {
			if strings.HasPrefix(f, fixture+":") || strings.HasPrefix(f, fixture+" ") {
				r.failf("%s: %s", id, f)
			}
		}
	}
	n := 0
	for id := range issueTypes {
		if strings.HasPrefix(id, idPrefix(prefix)) {
			n++
		}
	}
	r.notef("%d %s issue types", n, name)
	if n < minTypes {
		r.failf("vulnerable fixtures exercise %d %s issue types", n, name)
	}
}

// checkBaseline is SC15: a baseline written from a fixture passes on the
// same code and after lines are inserted above its findings, and a new
// planted issue fails the gate.
func checkBaseline(r *result, work string) {
	dir := filepath.Join(work, "baseline")
	if err := copyDir(filepath.Join(*fixtures, baselineSource), dir); err != nil {
		fatal(err)
	}
	base := filepath.Join(work, "baseline.json")
	gate := func(step string, want int) {
		if out := run(dir, "audit", "--baseline", base, "--fail-on-new", "low"); out.code != want {
			r.failf("%s: exit %d, want %d: %s", step, out.code, want, strings.TrimSpace(out.stderr))
		}
	}
	if out := run(dir, "audit", "--write-baseline", base); out.code != 0 {
		r.failf("--write-baseline exited %d: %s", out.code, out.stderr)
		return
	}
	gate("unchanged code", 0)

	store := filepath.Join(dir, "internal", "store", "store.go")
	src, err := os.ReadFile(store) //nolint:gosec // G304: the fixture copy
	if err != nil {
		fatal(err)
	}
	moved := strings.Replace(string(src), "\nimport", "\n// Moved down.\n\n// Further down.\n\nimport", 1)
	if err := os.WriteFile(store, []byte(moved), 0o600); err != nil { //nolint:gosec // G703: the fixture copy under the temp dir
		fatal(err)
	}
	gate("lines inserted above findings", 0)

	planted := moved + "\nfunc (s *Store) Count(table string) {\n\t_, _ = s.db.Query(\"SELECT count(*) FROM \" + table)\n}\n"
	if err := os.WriteFile(store, []byte(planted), 0o600); err != nil { //nolint:gosec // G703: the fixture copy under the temp dir
		fatal(err)
	}
	gate("a planted issue", exitGateFailed)
}

type output struct {
	code           int
	stdout, stderr string
}

// run executes the binary in dir without a terminal, as CI and agents do.
func run(dir string, args ...string) output {
	cmd := exec.CommandContext(context.Background(), *bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "NO_COLOR=1")
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		fatal(err)
	}
	return output{code, out.String(), errOut.String()}
}

func audit(dir string) (*report, error) {
	out := run(dir, "audit", "--format", "json")
	if out.code != 0 {
		return nil, fmt.Errorf("audit exited %d: %s", out.code, out.stderr)
	}
	var rep report
	if err := json.Unmarshal([]byte(out.stdout), &rep); err != nil {
		return nil, fmt.Errorf("audit output: %w", err)
	}
	return &rep, nil
}

func fixtureNames() ([]string, error) {
	entries, err := os.ReadDir(*fixtures)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

func readExpected(name string) (*expected, error) {
	data, err := os.ReadFile(filepath.Join(*fixtures, name, "EXPECTED.yaml"))
	if err != nil {
		return nil, err
	}
	var e expected
	if err := yaml.Unmarshal(data, &e); err != nil {
		return nil, fmt.Errorf("%s/EXPECTED.yaml: %w", name, err)
	}
	return &e, nil
}

// snapshot concatenates every file under dir, for change detection.
func snapshot(dir string) (string, error) {
	var b strings.Builder
	fsys := os.DirFS(dir)
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, p)
		b.WriteString(p + "\x00" + string(data) + "\x00")
		return err
	})
	return b.String(), err
}

func copyDir(src, dst string) error {
	return os.CopyFS(dst, os.DirFS(src))
}

func exists(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

func lines(p string) int {
	data, err := os.ReadFile(p)
	if err != nil {
		return 0
	}
	return bytes.Count(data, []byte("\n"))
}

func keys(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func union(a, b []string) []string {
	out := slices.Concat(a, b)
	slices.Sort(out)
	return slices.Compact(out)
}

func sorted(s []string) []string {
	out := slices.Clone(s)
	slices.Sort(out)
	return out
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "verify-mvp:", err)
	os.Exit(2)
}

// idPrefix is the check id prefix for a pack id (gha -> "gha.") or, when p
// already ends in "-", p itself (typescript.rn-).
func idPrefix(p string) string {
	if strings.HasSuffix(p, "-") {
		return p
	}
	return p + "."
}
