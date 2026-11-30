package hook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/burhon97/senior-kit/cli/internal/detect"
	"github.com/burhon97/senior-kit/cli/internal/model"
	"github.com/burhon97/senior-kit/cli/internal/pack"
	"github.com/burhon97/senior-kit/cli/internal/scan"
	"github.com/burhon97/senior-kit/cli/internal/state"
)

// DefaultTimeout bounds all verify commands of one pre-commit run together.
const DefaultTimeout = 5 * time.Minute

// Checks are the commands resolved for a project.
type Checks struct {
	Verify []model.Command
	Audits []model.Audit
}

// Resolve builds the checks from the state file's packs and facets and the
// packs embedded in this binary. Commands never come from repository files,
// so a cloned repo cannot make the hook run arbitrary programs. It returns
// nil when the project has no state file yet.
func Resolve(root string) (*Checks, error) {
	st, err := state.Load(root)
	if err != nil {
		return nil, err
	}
	if len(st.Packs) == 0 {
		return nil, nil
	}
	packs, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		return nil, err
	}
	assets, err := model.NewAssets(packs)
	if err != nil {
		return nil, err
	}
	scopes := st.Workspaces
	if len(scopes) == 0 {
		root := detect.Workspace{Facets: st.Facets}
		for _, p := range st.Packs {
			root.Packs = append(root.Packs, p.ID)
		}
		scopes = []detect.Workspace{root}
	}
	checks := &Checks{}
	for _, w := range scopes {
		// The directory comes from a repository file, so it must stay inside root.
		if err := insideRoot(root, w.Dir); err != nil {
			return nil, fmt.Errorf("%s: workspace %q: %w", state.Path, w.Dir, err)
		}
		d := model.Data{Facets: w.Facets}
		verify, err := assets.Verify(w.Packs, d)
		if err != nil {
			return nil, err
		}
		audits, err := assets.Audits(w.Packs, d)
		if err != nil {
			return nil, err
		}
		for _, c := range verify {
			c.Dir = w.Dir
			checks.Verify = append(checks.Verify, c)
		}
		for _, a := range audits {
			a.Dir = w.Dir
			if w.Dir != "" {
				a.Files = slices.Clone(a.Files)
				for i, f := range a.Files {
					a.Files[i] = path.Join(w.Dir, f)
				}
			}
			checks.Audits = append(checks.Audits, a)
		}
	}
	return checks, nil
}

// insideRoot checks that dir names a directory within root, through any
// symlinks.
func insideRoot(root, dir string) error {
	if dir == "" {
		return nil
	}
	if !filepath.IsLocal(filepath.FromSlash(dir)) {
		return errors.New("not a relative path inside the project")
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	full, err := filepath.EvalSymlinks(filepath.Join(base, filepath.FromSlash(dir)))
	if err != nil {
		return err
	}
	if rel, err := filepath.Rel(base, full); err != nil || !filepath.IsLocal(rel) {
		return errors.New("resolves outside the project")
	}
	return nil
}

// Options tunes the command-running hooks.
type Options struct {
	Timeout time.Duration
	// Checks overrides Resolve (tests).
	Checks *Checks
}

func (o Options) checks(root string) (*Checks, error) {
	if o.Checks != nil {
		return o.Checks, nil
	}
	return Resolve(root)
}

// PreCommit runs the verify commands before a `git commit` and blocks the
// commit when one fails or times out. Other Bash commands pass through.
func PreCommit(ctx context.Context, in *Input, opts Options) Result {
	if in.ToolName != "Bash" {
		return Result{}
	}
	if _, ok := ParseCommit(in.ToolInput.Command); !ok {
		return Result{}
	}
	return verify(ctx, in.Root(), opts)
}

// Verify runs the project's verify commands with the pre-commit hook's
// failure policy, for callers outside a hook (seniorkit run, after a merge).
func Verify(ctx context.Context, root string, opts Options) Result { return verify(ctx, root, opts) }

func verify(ctx context.Context, root string, opts Options) Result {
	var res Result
	checks, err := opts.checks(root)
	if err != nil {
		res.warn("pre-commit checks skipped: %v", err)
		return res
	}
	if checks == nil {
		res.warn("pre-commit checks skipped: no %s; run `seniorkit init`", state.Path)
		return res
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	deadline := time.Now().Add(timeout)

	var failed []string
	for _, c := range checks.Verify {
		left := time.Until(deadline)
		if left <= 0 {
			failed = append(failed, fmt.Sprintf("`%s` did not run: the %s budget for all checks ran out.", c, timeout))
			continue
		}
		argv, skip, nothing := prepare(ctx, root, c)
		if nothing {
			continue // nothing for this linter to check
		}
		if skip != "" {
			res.warn("%s", skip)
			continue
		}
		c.Argv = argv
		r := run(ctx, filepath.Join(root, filepath.FromSlash(c.Dir)), c.Argv, left)
		switch {
		case r.NotFound:
			res.warn("`%s` skipped: %s is not installed; run `seniorkit doctor --fix` to install it", c, c.Argv[0])
		case r.TimedOut:
			failed = append(failed, fmt.Sprintf("`%s` timed out after %s. Fix the hang or raise the limit with `seniorkit hook pre-commit --timeout`.\n%s",
				c, timeout, indent(lastLines(r.Output, 20))))
		case r.Err != nil:
			res.warn("`%s` could not run: %v", c, r.Err)
		case r.ExitCode == exitNotFound:
			res.warn("`%s` skipped: a tool it calls is not installed (exit 127); install the project's dependencies:\n%s", c, indent(lastLines(r.Output, 5)))
		case r.ExitCode != 0:
			failed = append(failed, fmt.Sprintf("`%s` failed (exit %d):\n%s", c, r.ExitCode, indent(lastLines(r.Output, 40))))
		}
	}
	if len(failed) > 0 {
		res.block("SeniorKit blocked this commit: the project checks failed. Fix the failures, then commit again.\n\n" +
			strings.Join(failed, "\n\n"))
	}
	return res
}

// DepAudit runs the dependency audits for a commit that changes a manifest
// or lockfile, and blocks on high or critical vulnerabilities.
func DepAudit(ctx context.Context, in *Input, opts Options) Result {
	if in.ToolName != "Bash" {
		return Result{}
	}
	c, ok := ParseCommit(in.ToolInput.Command)
	if !ok {
		return Result{}
	}
	return depAudit(ctx, in.Root(), c, opts)
}

func depAudit(ctx context.Context, root string, c Commit, opts Options) Result {
	var res Result
	checks, err := opts.checks(root)
	if err != nil || checks == nil {
		return res // PreCommit already warns about a missing state file
	}
	var due []model.Audit
	files, err := changedFiles(ctx, root, c)
	if err != nil {
		res.warn("dependency audit skipped: %v", err)
		return res
	}
	for _, a := range checks.Audits {
		if touches(files, a.Files) {
			due = append(due, a)
		}
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	for _, a := range due {
		cmd := a.String()
		r := run(ctx, filepath.Join(root, filepath.FromSlash(a.Dir)), a.Argv, timeout)
		switch {
		case r.NotFound:
			res.warn("dependency audit skipped: %s is not installed (`%s`)", a.Argv[0], cmd)
			continue
		case r.TimedOut || r.Err != nil:
			res.warn("dependency audit `%s` did not finish; commit allowed", cmd)
			continue
		}
		vulns, ok := auditFindings(a.Format, r)
		if !ok {
			res.warn("dependency audit `%s` failed (exit %d); commit allowed:\n%s", cmd, r.ExitCode, indent(lastLines(r.Output, 10)))
			continue
		}
		if vulns != "" {
			res.block(fmt.Sprintf("SeniorKit blocked this commit: `%s` found vulnerable dependencies.\n%s\n"+
				"Upgrade the affected packages to a fixed version, run the audit again, then commit.", cmd, indent(vulns)))
		}
	}
	return res
}

// auditFindings interprets an audit run. ok is false when the tool failed
// rather than reported; vulns is empty when nothing high or critical was found.
func auditFindings(format string, r runResult) (vulns string, ok bool) {
	switch format {
	case "govulncheck":
		switch r.ExitCode {
		case 0:
			return "", true
		case 3: // govulncheck: vulnerabilities found
			return lastLines(r.Output, 40), true
		}
		return "", false
	case "npm-audit":
		var doc struct {
			Metadata struct {
				Vulnerabilities map[string]int `json:"vulnerabilities"`
			} `json:"metadata"`
		}
		if err := json.Unmarshal([]byte(jsonPart(r.Output)), &doc); err != nil || doc.Metadata.Vulnerabilities == nil {
			return "", false
		}
		v := doc.Metadata.Vulnerabilities
		if v["high"]+v["critical"] == 0 {
			return "", true
		}
		return fmt.Sprintf("%d critical, %d high (run the audit without --json for details)", v["critical"], v["high"]), true
	case "pip-audit":
		// pip-audit reports known vulnerabilities without a severity, so any
		// is a block. It exits 1 when it found some, and also on errors, so
		// the JSON decides.
		var doc struct {
			Dependencies []pipAuditDep `json:"dependencies"`
		}
		if err := json.Unmarshal([]byte(jsonPart(r.Output)), &doc); err != nil || doc.Dependencies == nil {
			return "", false
		}
		var lines []string
		for _, d := range doc.Dependencies {
			for _, v := range d.Vulns {
				fix := "no fixed version yet"
				if len(v.FixVersions) > 0 {
					fix = "fixed in " + strings.Join(v.FixVersions, ", ")
				}
				lines = append(lines, fmt.Sprintf("%s %s: %s (%s)", d.Name, d.Version, v.ID, fix))
			}
		}
		return strings.Join(lines, "\n"), true
	case "composer-audit":
		return composerAuditFindings(r.Output)
	}
	return "", false
}

// composerAuditFindings reads `composer audit --format=json`. Composer prints
// "advisories": [] when there are none and an object keyed by package
// otherwise. Advisories rated low or medium do not block; unrated ones do,
// like pip-audit's.
func composerAuditFindings(out string) (vulns string, ok bool) {
	var doc struct {
		Advisories json.RawMessage `json:"advisories"`
	}
	if err := json.Unmarshal([]byte(jsonPart(out)), &doc); err != nil || len(doc.Advisories) == 0 {
		return "", false
	}
	if strings.HasPrefix(strings.TrimSpace(string(doc.Advisories)), "[") {
		return "", true
	}
	var byPkg map[string][]struct {
		PackageName      string `json:"packageName"`
		AffectedVersions string `json:"affectedVersions"`
		Title            string `json:"title"`
		CVE              string `json:"cve"`
		Severity         string `json:"severity"`
	}
	if err := json.Unmarshal(doc.Advisories, &byPkg); err != nil {
		return "", false
	}
	var lines []string
	for _, pkg := range slices.Sorted(maps.Keys(byPkg)) {
		for _, a := range byPkg[pkg] {
			if sev := strings.ToLower(a.Severity); sev == "low" || sev == "medium" {
				continue
			}
			id := a.CVE
			if id == "" {
				id = a.Title
			}
			lines = append(lines, fmt.Sprintf("%s %s: %s", pkg, a.AffectedVersions, id))
		}
	}
	return strings.Join(lines, "\n"), true
}

type pipAuditDep struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Vulns   []struct {
		ID          string   `json:"id"`
		FixVersions []string `json:"fix_versions"`
	} `json:"vulns"`
}

// jsonPart trims anything a package manager printed around its JSON output.
func jsonPart(s string) string {
	start, end := strings.IndexByte(s, '{'), strings.LastIndexByte(s, '}')
	if start < 0 || end < start {
		return ""
	}
	return s[start : end+1]
}

// prepare readies a verify command to run in root: it appends the files of a
// linter that takes them (Args), and checks that its tools are installed.
// nothing is true when a linter has no files to check; skip, when set, is
// why the command cannot run (a missing tool), worded for the user.
func prepare(ctx context.Context, root string, c model.Command) (argv []string, skip string, nothing bool) {
	argv = c.Argv
	if len(c.Args) > 0 {
		files, err := argFiles(filepath.Join(root, filepath.FromSlash(c.Dir)), c.Args)
		if err != nil {
			return nil, fmt.Sprintf("`%s` skipped: could not list its files: %v", c, err), false
		}
		if len(files) == 0 {
			return nil, "", true
		}
		argv = append(slices.Clip(argv), files...)
	}
	// A wrapper such as ./mvnw exists but fails without a JDK; that is a
	// missing tool, not a failed check.
	if need := missingNeed(ctx, argv[0]); need != "" {
		return nil, fmt.Sprintf("`%s` skipped: it needs %s, which is not installed; run `seniorkit doctor --fix` to install it", c, need), false
	}
	if tool := npxTool(argv); tool != "" && !nodeBinExists(root, c.Dir, tool) {
		return nil, fmt.Sprintf("`%s` skipped: %s is not installed in node_modules; install the project's dependencies (`npm install`)", c, tool), false
	}
	return argv, "", false
}

// maxArgFiles bounds the files appended to one command, well under the
// operating systems' argument limits.
const maxArgFiles = 2000

// argFiles lists the project files under dir that match one of globs, as the
// scanner sees them (.gitignore and vendored directories excluded), sorted.
func argFiles(dir string, globs []string) ([]string, error) {
	idx, err := scan.Scan(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range idx.Files() {
		if slices.ContainsFunc(globs, func(g string) bool { return scan.MatchGlob(g, f.Path) }) {
			out = append(out, f.Path)
			if len(out) == maxArgFiles {
				break
			}
		}
	}
	return out, nil
}

// GitPreCommit is the git hook: secrets in the staged changes, then the
// verify commands, then the dependency audits.
func GitPreCommit(ctx context.Context, root string, opts Options) Result {
	res := ScanStaged(ctx, root)
	if res.Blocked {
		return res // report the secret before spending minutes on tests
	}
	res.merge(verify(ctx, root, opts))
	res.merge(depAudit(ctx, root, Commit{}, opts))
	return res
}

func indent(s string) string {
	if s == "" {
		return ""
	}
	return "    " + strings.ReplaceAll(s, "\n", "\n    ")
}

// npxTool returns the package a `npx --no-install <tool>` command runs, or "".
// Such a command fails, rather than reporting a missing tool, when the
// project's dependencies are not installed.
func npxTool(argv []string) string {
	if len(argv) < 2 || argv[0] != "npx" || !slices.Contains(argv, "--no-install") {
		return ""
	}
	for _, a := range argv[1:] {
		if !strings.HasPrefix(a, "-") {
			return a
		}
	}
	return ""
}

// nodeBinExists reports whether node_modules/.bin/<tool> exists in dir or a
// parent directory up to the repository root (workspaces hoist packages).
func nodeBinExists(root, dir, tool string) bool {
	d := filepath.Join(root, filepath.FromSlash(dir))
	for {
		for _, name := range []string{tool, tool + ".cmd"} {
			if _, err := os.Stat(filepath.Join(d, "node_modules", ".bin", name)); err == nil {
				return true
			}
		}
		if d == root || filepath.Dir(d) == d || !strings.HasPrefix(d, root) {
			return false
		}
		d = filepath.Dir(d)
	}
}
