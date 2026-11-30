package optimize

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/burhon97/senior-kit/cli/internal/fsx"
	"github.com/burhon97/senior-kit/cli/internal/generate"
	"github.com/burhon97/senior-kit/cli/internal/hook"
	"github.com/burhon97/senior-kit/cli/internal/model"
	"github.com/burhon97/senior-kit/cli/internal/run"
	"github.com/burhon97/senior-kit/cli/internal/scan"
)

// Metric kinds.
const (
	KindDuration = "duration" // seconds
	KindSize     = "size"     // bytes
	KindCount    = "count"
)

// Metric is one measured number. Nothing here is estimated: a value that
// could not be measured is left out, with the reason in the notes.
type Metric struct {
	Name  string  `json:"name"`
	Kind  string  `json:"kind"`
	Value float64 `json:"value"`
	// OK is false for a timed command that failed or timed out: its time
	// says little, and the failure matters more.
	OK   bool   `json:"ok"`
	Note string `json:"note,omitempty"`
	// Runs, Min, and Max describe a timing: Value is the median of Runs
	// runs, and Min and Max the fastest and the slowest, which show how much
	// the time moves without any change.
	Runs int     `json:"runs,omitempty"`
	Min  float64 `json:"min,omitempty"`
	Max  float64 `json:"max,omitempty"`
}

// Baseline is a set of measurements of one state of the project.
type Baseline struct {
	Root    string    `json:"root"`
	Commit  string    `json:"commit"`
	Dirty   bool      `json:"dirty"` // uncommitted changes when measured
	At      time.Time `json:"at"`
	Metrics []Metric  `json:"metrics"`
	Notes   []string  `json:"notes,omitempty"`
}

// MeasureOptions tunes Measure.
type MeasureOptions struct {
	// Timeout bounds all commands together.
	Timeout time.Duration
	// Runs times each command this many times (default 1) and keeps the
	// median: more runs cost more time and tell a real change from noise.
	Runs int
	// Time runs one command with extra environment variables (tests
	// replace it).
	Time func(ctx context.Context, root string, c model.Command, timeout time.Duration, env ...string) hook.Timing
}

// DefaultMeasureTimeout bounds a whole measurement.
const DefaultMeasureTimeout = 20 * time.Minute

// output is a folder a build writes, measured after it.
type output struct {
	dir string
	top bool // only the files directly in dir (binaries, jars), not the tree
	web bool // also report the JavaScript and CSS it ships
}

type buildCmd struct {
	cmd     model.Command
	outputs []output
	tmp     bool // Argv holds tmpOut, replaced by a temporary folder
}

// tmpOut stands for the temporary folder a Go build writes its binaries to.
const tmpOut = "<tmp>/"

var webOutputs = []output{
	{dir: "dist", web: true}, {dir: "build", web: true}, {dir: "out", web: true}, {dir: ".output", web: true},
	{dir: ".next/static", web: true}, {dir: ".next/server"}, {dir: ".svelte-kit/output", web: true},
}

// buildCommands returns the production build of each package, from
// SeniorKit's own table: a repository file can choose only the conventional
// `build` script, as the verify commands do with `test`.
func buildCommands(idx *scan.FileIndex, dirs []string) []buildCmd {
	var out []buildCmd
	rootNode := false
	for _, d := range dirs {
		has := func(name string) bool { return idx.Has(path.Join(d, name)) }
		if has("package.json") && hasBuildScript(idx, path.Join(d, "package.json")) && (!rootNode || d == "") {
			rootNode = rootNode || d == ""
			out = append(out, buildCmd{cmd: model.Command{Name: "build", Argv: []string{nodePM(idx, d), "run", "build"}, Dir: d}, outputs: webOutputs})
		}
		if has("go.mod") {
			out = append(out, buildCmd{cmd: model.Command{Name: "build", Argv: []string{"go", "build", "-o", tmpOut, "./..."}, Dir: d}, tmp: true})
		}
		if has("Cargo.toml") {
			out = append(out, buildCmd{cmd: model.Command{Name: "build", Argv: []string{"cargo", "build", "--release", "--quiet"}, Dir: d}, outputs: []output{{dir: "target/release", top: true}}})
		}
		switch {
		case has("pom.xml"):
			mvn := "mvn"
			if has("mvnw") {
				mvn = "./mvnw"
			}
			out = append(out, buildCmd{cmd: model.Command{Name: "build", Argv: []string{mvn, "-q", "-DskipTests", "package"}, Dir: d}, outputs: []output{{dir: "target", top: true}}})
		case has("build.gradle") || has("build.gradle.kts"):
			gradle := "gradle"
			if has("gradlew") {
				gradle = "./gradlew"
			}
			out = append(out, buildCmd{cmd: model.Command{Name: "build", Argv: []string{gradle, "-q", "assemble"}, Dir: d}, outputs: []output{{dir: "build/libs"}}})
		}
		if len(idx.Glob(path.Join(d, "*.csproj"))) > 0 || len(idx.Glob(path.Join(d, "*.sln"))) > 0 {
			out = append(out, buildCmd{cmd: model.Command{Name: "build", Argv: []string{"dotnet", "build", "-c", "Release", "--nologo"}, Dir: d}, outputs: []output{{dir: "bin/Release"}}})
		}
	}
	for i := range out {
		out[i].cmd.Dir = strings.TrimPrefix(out[i].cmd.Dir, "./")
	}
	return out
}

func hasBuildScript(idx *scan.FileIndex, pj string) bool {
	var m struct {
		Scripts map[string]string `json:"scripts"`
	}
	return json.Unmarshal([]byte(readText(idx, pj)), &m) == nil && m.Scripts["build"] != ""
}

// nodePM picks the package manager from the lockfile in dir or the root.
func nodePM(idx *scan.FileIndex, dir string) string {
	for _, d := range []string{dir, ""} {
		switch {
		case idx.Has(path.Join(d, "pnpm-lock.yaml")):
			return "pnpm"
		case idx.Has(path.Join(d, "yarn.lock")):
			return "yarn"
		case idx.Has(path.Join(d, "bun.lockb")), idx.Has(path.Join(d, "bun.lock")):
			return "bun"
		}
	}
	return "npm"
}

// Measure times the project's checks and builds and measures what they
// produce and what the project depends on. It runs only commands from the
// embedded packs and SeniorKit's build table, and writes only build output
// (and Go binaries to a temporary folder).
func Measure(ctx context.Context, root string, opts MeasureOptions) (*Baseline, error) {
	plan, err := generate.Build(root, generate.Options{})
	if err != nil {
		return nil, err
	}
	idx, err := scan.Scan(plan.Root)
	if err != nil {
		return nil, err
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultMeasureTimeout
	}
	if opts.Time == nil {
		opts.Time = hook.Time
	}
	opts.Runs = min(max(opts.Runs, 1), MaxRuns)
	// Tools that cache results in the user's home would make a second
	// measurement time cache hits (an unchanged `go test` drops from seconds
	// to milliseconds). Each measurement gets fresh caches for them instead,
	// so before and after are both cold, as on a CI machine.
	caches, err := os.MkdirTemp("", "seniorkit-optimize-cache-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(caches)

	b := &Baseline{Root: plan.Root, At: time.Now().UTC(), Notes: []string{fmt.Sprintf(coldNote, opts.Runs)}}
	b.Commit, b.Dirty = gitHead(ctx, plan.Root)
	if p := run.SampleMachine(ctx, plan.Root).Pressure; p == run.PressureWarning || p == run.PressureCritical {
		b.Notes = append(b.Notes, "the computer was short of memory while measuring: times move more than usual, so measure with --runs 3 or more and compare sizes first")
	}
	deadline := time.Now().Add(opts.Timeout)

	// label names the metric: the command as the user would type it, the
	// same in every run (not the temporary folder a Go build writes to).
	timed := func(c model.Command, label string) (hook.Timing, bool) {
		left := time.Until(deadline)
		if left <= 0 {
			b.Notes = append(b.Notes, fmt.Sprintf("`%s` not measured: the %s budget ran out", c, opts.Timeout))
			return hook.Timing{}, false
		}
		var t hook.Timing
		var secs []float64
		for i := range opts.Runs {
			// Every run starts from empty caches, so no run times another's cache hits.
			t = opts.Time(ctx, plan.Root, c, time.Until(deadline), freshCaches(filepath.Join(caches, fmt.Sprint(len(b.Metrics), "-", i)))...)
			if t.Skipped != "" {
				b.Notes = append(b.Notes, t.Skipped)
				return t, false
			}
			secs = append(secs, t.Duration.Seconds())
			if !t.OK() || time.Until(deadline) <= 0 {
				break // a failing command's time says little; do not repeat it
			}
		}
		slices.Sort(secs)
		m := Metric{Name: "time: " + label, Kind: KindDuration, Value: round(secs[len(secs)/2], 2), OK: t.OK(), Runs: len(secs),
			Min: round(secs[0], 2), Max: round(secs[len(secs)-1], 2)}
		switch {
		case t.TimedOut:
			m.Note = "timed out"
		case t.ExitCode != 0:
			m.Note = fmt.Sprintf("failed (exit %d): %s", t.ExitCode, lastLine(t.Tail))
		}
		b.Metrics = append(b.Metrics, m)
		return t, true
	}

	if checks, err := hook.Resolve(plan.Root); err != nil {
		b.Notes = append(b.Notes, "checks not measured: "+err.Error())
	} else if checks == nil {
		b.Notes = append(b.Notes, "checks not measured: run `seniorkit init` first")
	} else {
		for _, c := range checks.Verify {
			timed(c, c.String())
		}
	}

	builds := buildCommands(idx, workspaceDirs(plan))
	if len(builds) == 0 {
		b.Notes = append(b.Notes, "no build step SeniorKit can time for this stack; time it with the project's own build command")
	}
	for _, bc := range builds {
		c := bc.cmd
		var tmp string
		if bc.tmp {
			tmp, err = os.MkdirTemp("", "seniorkit-optimize-")
			if err != nil {
				return nil, err
			}
			defer os.RemoveAll(tmp)
			c.Argv = slices.Clone(c.Argv)
			for i, a := range c.Argv {
				if a == tmpOut {
					c.Argv[i] = tmp + string(filepath.Separator)
				}
			}
		}
		label := bc.cmd.String()
		t, ran := timed(c, label)
		if !ran || !t.OK() {
			continue
		}
		if bc.tmp {
			if n, _ := treeSize(tmp, false, nil); n > 0 {
				b.Metrics = append(b.Metrics, Metric{Name: "size: binaries of " + label, Kind: KindSize, Value: float64(n), OK: true})
			}
		}
		for _, o := range bc.outputs {
			dir := filepath.Join(plan.Root, filepath.FromSlash(c.Dir), filepath.FromSlash(o.dir))
			if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
				continue
			}
			name := path.Join(c.Dir, o.dir)
			web := map[string]int64{}
			n, partial := treeSize(dir, o.top, web)
			m := Metric{Name: "size: " + name, Kind: KindSize, Value: float64(n), OK: true}
			if partial {
				m.Note = "partial: too many files to measure in time"
			}
			b.Metrics = append(b.Metrics, m)
			if o.web {
				for _, ext := range []string{".js", ".css"} {
					if web[ext] > 0 {
						b.Metrics = append(b.Metrics, Metric{Name: "size " + strings.TrimPrefix(ext, ".") + ": " + name, Kind: KindSize, Value: float64(web[ext]), OK: true})
					}
				}
			}
		}
	}

	b.Metrics = append(b.Metrics, depMetrics(plan.Root, idx)...)
	return b, nil
}

// coldNote says how the times were taken, for the report.
const coldNote = "each time is the median of %d run(s); Go and golangci-lint ran with empty caches (like CI), other tools with the project's own caches"

// MaxRuns bounds --runs.
const MaxRuns = 9

// freshCaches points the caches that live outside the project at dir.
// GOFLAGS=-count=1 stops go test from replaying cached results; go build
// and go vet ignore it.
func freshCaches(dir string) []string {
	return []string{
		"GOCACHE=" + filepath.Join(dir, "go-build"),
		"GOFLAGS=-count=1",
		"GOLANGCI_LINT_CACHE=" + filepath.Join(dir, "golangci-lint"),
	}
}

// depMetrics counts declared dependencies and measures installed ones.
func depMetrics(root string, idx *scan.FileIndex) []Metric {
	var out []Metric
	for _, pj := range idx.Glob("**/package.json") {
		var m struct {
			Deps    map[string]string `json:"dependencies"`
			DevDeps map[string]string `json:"devDependencies"`
		}
		if json.Unmarshal([]byte(readText(idx, pj)), &m) != nil {
			continue
		}
		out = append(out,
			Metric{Name: "dependencies: " + pj, Kind: KindCount, Value: float64(len(m.Deps)), OK: true},
			Metric{Name: "devDependencies: " + pj, Kind: KindCount, Value: float64(len(m.DevDeps)), OK: true})
		nm := filepath.Join(root, filepath.FromSlash(dirOf(pj)), "node_modules")
		if fi, err := os.Stat(nm); err == nil && fi.IsDir() {
			n, partial := treeSize(nm, false, nil)
			met := Metric{Name: "size: " + path.Join(dirOf(pj), "node_modules"), Kind: KindSize, Value: float64(n), OK: true}
			if partial {
				met.Note = "partial: too many files to measure in time"
			}
			out = append(out, met)
		}
	}
	for _, gm := range idx.Glob("**/go.mod") {
		out = append(out, Metric{Name: "direct requirements: " + gm, Kind: KindCount, Value: float64(goDirect(readText(idx, gm))), OK: true})
	}
	return out
}

var requireLine = regexp.MustCompile(`^\s*(require\s+)?[a-zA-Z0-9.\-_/~]+\s+v\S+`)

// goDirect counts go.mod requirements not marked // indirect.
func goDirect(gomod string) int {
	n, block := 0, false
	for _, ln := range strings.Split(gomod, "\n") {
		t := strings.TrimSpace(ln)
		switch {
		case strings.HasPrefix(t, "require ("):
			block = true
			continue
		case block && t == ")":
			block = false
			continue
		}
		if (block || strings.HasPrefix(t, "require ")) && requireLine.MatchString(t) && !strings.Contains(t, "// indirect") {
			n++
		}
	}
	return n
}

// sizeBudget bounds the time spent measuring one folder (node_modules can
// hold hundreds of thousands of files).
const sizeBudget = 15 * time.Second

// treeSize sums the regular files under dir (only its direct files when top
// is set), adding .js/.mjs/.cjs and .css bytes to web when it is not nil.
// partial is true when the time budget ran out.
func treeSize(dir string, top bool, web map[string]int64) (n int64, partial bool) {
	deadline := time.Now().Add(sizeBudget)
	stop := errors.New("stop")
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // an unreadable entry is skipped, not fatal
		}
		if d.IsDir() {
			if p != dir && (top || d.Name() == "cache") {
				return filepath.SkipDir // .next/cache and friends are not shipped
			}
			return nil
		}
		if time.Now().After(deadline) {
			partial = true
			return stop
		}
		if !d.Type().IsRegular() {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil //nolint:nilerr // a file removed while walking is skipped
		}
		n += fi.Size()
		if web != nil {
			switch filepath.Ext(p) {
			case ".js", ".mjs", ".cjs":
				web[".js"] += fi.Size()
			case ".css":
				web[".css"] += fi.Size()
			}
		}
		return nil
	})
	return n, partial
}

func gitHead(ctx context.Context, root string) (commit string, dirty bool) {
	out, err := exec.CommandContext(ctx, "git", "-C", root, "rev-parse", "--short", "HEAD").Output() //nolint:gosec // G204: fixed git arguments; root is the project folder
	if err != nil {
		return "", false
	}
	st, err := exec.CommandContext(ctx, "git", "-C", root, "status", "--porcelain").Output() //nolint:gosec // G204: fixed git arguments; root is the project folder
	return strings.TrimSpace(string(out)), err == nil && len(strings.TrimSpace(string(st))) > 0
}

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// --- storage ----------------------------------------------------------------

// cacheDir is replaced in tests.
var cacheDir = os.UserCacheDir

// baselinePath keeps the baseline in the user's cache, outside the project,
// so measuring never adds a file to the repository.
func baselinePath(root string) (string, error) {
	c, err := cacheDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(root))
	return filepath.Join(c, "seniorkit", "optimize", hex.EncodeToString(sum[:8]), "baseline.json"), nil
}

// SaveBaseline stores b as the project's baseline.
func SaveBaseline(b *Baseline) error {
	p, err := baselinePath(b.Root)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return fsx.WriteFileAtomic(p, append(data, '\n'), 0o600)
}

// LoadBaseline reads the project's baseline; nil when there is none.
func LoadBaseline(root string) (*Baseline, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	p, err := baselinePath(abs)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p) //nolint:gosec // G304: path derived from the cache dir and a hash
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var b Baseline
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, fmt.Errorf("%s: %w; measure again with --measure", p, err)
	}
	return &b, nil
}

// --- comparison -------------------------------------------------------------

// noise is the change in a timing that cannot be told apart from chance:
// other programs, disk caches, and thermal limits move it by this share, and
// by at least noiseFloor seconds however short the command.
const (
	noise      = 0.10
	noiseFloor = 0.2
)

// Delta compares one metric before and after.
type Delta struct {
	Name   string  `json:"name"`
	Kind   string  `json:"kind"`
	Before float64 `json:"before"`
	After  float64 `json:"after"`
	// Change is (after-before)/before; negative is smaller or faster.
	Change float64 `json:"change"`
	// Verdict: better, worse, same, within-noise, now-failing, fixed,
	// removed, or new.
	Verdict string `json:"verdict"`
}

// distinct reports whether two timings really differ: by more than the
// noise floor, and with no overlap between their runs (every run of one
// faster than every run of the other). With one run each, only the floor
// applies, which is why --runs matters when a time is the goal.
func distinct(p, a Metric) bool {
	if math.Abs(a.Value-p.Value) < max(noise*p.Value, noiseFloor) {
		return false
	}
	lo := func(m Metric) float64 {
		if m.Runs > 1 {
			return m.Min
		}
		return m.Value
	}
	hi := func(m Metric) float64 {
		if m.Runs > 1 {
			return m.Max
		}
		return m.Value
	}
	return hi(a) < lo(p) || lo(a) > hi(p)
}

// Compare lines up two measurements by metric name.
func Compare(before, after *Baseline) []Delta {
	prev := map[string]Metric{}
	for _, m := range before.Metrics {
		prev[m.Name] = m
	}
	var out []Delta
	seen := map[string]bool{}
	for _, a := range after.Metrics {
		seen[a.Name] = true
		p, ok := prev[a.Name]
		if !ok {
			out = append(out, Delta{Name: a.Name, Kind: a.Kind, After: a.Value, Verdict: "new"})
			continue
		}
		d := Delta{Name: a.Name, Kind: a.Kind, Before: p.Value, After: a.Value}
		if p.Value != 0 {
			d.Change = round((a.Value-p.Value)/p.Value, 4)
		}
		switch {
		case p.OK && !a.OK:
			d.Verdict = "now-failing"
		case !p.OK && a.OK:
			d.Verdict = "fixed"
		case a.Value == p.Value:
			d.Verdict = "same"
		case a.Kind == KindDuration && !distinct(p, a):
			d.Verdict = "within-noise"
		case a.Value < p.Value:
			d.Verdict = "better"
		default:
			d.Verdict = "worse"
		}
		out = append(out, d)
	}
	for _, p := range before.Metrics {
		if !seen[p.Name] {
			out = append(out, Delta{Name: p.Name, Kind: p.Kind, Before: p.Value, Verdict: "removed"})
		}
	}
	return out
}
