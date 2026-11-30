package optimize

import (
	"cmp"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/burhon97/senior-kit/cli/internal/scan"
)

// signals collects the deterministic leads for one area. Each check reads
// only small text files through the scanner's index, so .gitignore'd,
// vendored, and generated folders are never looked at.
func signals(a Area, idx *scan.FileIndex) []Signal {
	switch a {
	case Deployment:
		return append(dockerSignals(idx), ciSignals(idx)...)
	case Dependencies:
		return depSignals(idx)
	case Frontend:
		return assetSignals(idx)
	case Database:
		return sqlSignals(idx)
	case Architecture:
		return largeFiles(idx)
	}
	// Performance, Backend, and Build need the code read in context or a
	// measurement (--measure), not a pattern.
	return nil
}

// --- Docker ---------------------------------------------------------------

var (
	fromLine    = regexp.MustCompile(`(?i)^\s*FROM\s+(?:--\S+\s+)*(\S+)(?:\s+AS\s+(\S+))?`)
	buildStep   = regexp.MustCompile(`(?i)^\s*RUN\b.*\b((npm|pnpm|yarn|bun)\s+(run\s+)?build|go\s+build|cargo\s+build|mvn\b|gradle|dotnet\s+publish|next\s+build|vite\s+build|tsc\b)`)
	installStep = regexp.MustCompile(`(?i)^\s*RUN\b.*\b(npm\s+(ci|install)|pnpm\s+install|yarn(\s+install)?\b|bun\s+install|pip3?\s+install|poetry\s+install|uv\s+sync|go\s+mod\s+download|bundle\s+install|composer\s+install|cargo\s+fetch)`)
	copyAll     = regexp.MustCompile(`(?i)^\s*(COPY|ADD)\s+(--\S+\s+)*\.\s+`)
)

// toolchainImages ship compilers and build tools: fine to build in, heavy
// to run in.
var toolchainImages = []string{"golang", "rust", "maven", "gradle", "mcr.microsoft.com/dotnet/sdk", "openjdk", "eclipse-temurin"}

// slimTags mark images that are already small.
var slimTags = []string{"slim", "alpine", "distroless", "chainguard", "scratch", "busybox", "jre", "runtime", "aspnet", "minimal", "micro"}

func dockerfiles(idx *scan.FileIndex) []string {
	var out []string
	for _, f := range idx.Files() {
		b := path.Base(f.Path)
		if b == "Dockerfile" || strings.HasPrefix(b, "Dockerfile.") || strings.HasSuffix(b, ".Dockerfile") {
			out = append(out, f.Path)
		}
	}
	return out
}

type stage struct {
	image, name string
	line        int
	copyAll     int // first COPY . line, 0 if none
	install     int // first dependency install line, 0 if none
	builds      bool
}

func dockerSignals(idx *scan.FileIndex) []Signal {
	var out []Signal
	for _, df := range dockerfiles(idx) {
		var stages []*stage
		for i, ln := range strings.Split(readText(idx, df), "\n") {
			n := i + 1
			if m := fromLine.FindStringSubmatch(ln); m != nil {
				stages = append(stages, &stage{image: strings.ToLower(m[1]), name: strings.ToLower(m[2]), line: n})
				continue
			}
			if len(stages) == 0 {
				continue
			}
			s := stages[len(stages)-1]
			if s.copyAll == 0 && copyAll.MatchString(ln) {
				s.copyAll = n
			}
			if s.install == 0 && installStep.MatchString(ln) {
				s.install = n
			}
			if buildStep.MatchString(ln) {
				s.builds = true
			}
		}
		if len(stages) == 0 {
			continue
		}
		names := map[string]bool{}
		for _, s := range stages {
			if s.image != "scratch" && !names[s.image] && !strings.HasPrefix(s.image, "$") {
				if unpinned(s.image) {
					out = append(out, Signal{ID: "docker.unpinned-base", File: df, Line: s.line,
						Detail: fmt.Sprintf("base image %s has no fixed version: builds are not reproducible and the layer cache breaks when it moves", s.image)})
				}
			}
			if s.copyAll > 0 && s.install > s.copyAll {
				out = append(out, Signal{ID: "docker.copy-before-install", File: df, Line: s.copyAll,
					Detail: "the whole source is copied before dependencies are installed, so any code change reinstalls every dependency; copy the manifests and lockfile first"})
			}
			if s.name != "" {
				names[s.name] = true
			}
		}
		final := stages[len(stages)-1]
		if len(stages) == 1 && final.builds {
			out = append(out, Signal{ID: "docker.single-stage", File: df, Line: final.line,
				Detail: "the image builds the app and ships with the build tools and sources; a multi-stage build copies only the output into a small runtime image"})
		}
		if !names[final.image] && heavyRuntime(final.image) {
			out = append(out, Signal{ID: "docker.heavy-runtime-image", File: df, Line: final.line,
				Detail: fmt.Sprintf("the image that runs in production is %s, a full image; a slim, alpine, or distroless variant is usually several times smaller", final.image)})
		}
		if !idx.Has(path.Join(dirOf(df), ".dockerignore")) && !idx.Has(".dockerignore") {
			out = append(out, Signal{ID: "docker.no-dockerignore", File: df,
				Detail: "no .dockerignore: the build context sends node_modules, .git, and build output to the builder, and `COPY .` can bake them (and local env files) into the image"})
		}
	}
	return out
}

func unpinned(image string) bool {
	if strings.Contains(image, "@sha256:") {
		return false
	}
	// The tag follows the last path segment's colon; a registry's port does not count.
	_, tag, ok := strings.Cut(image[strings.LastIndex(image, "/")+1:], ":")
	return !ok || tag == "latest"
}

func heavyRuntime(image string) bool {
	if slices.ContainsFunc(slimTags, func(t string) bool { return strings.Contains(image, t) }) {
		return false
	}
	base, _, _ := strings.Cut(image, "@") // a digest pins the image, it does not change it
	if i := strings.LastIndex(base, ":"); i > strings.LastIndex(base, "/") {
		base = base[:i]
	}
	if slices.Contains(toolchainImages, base) || strings.HasPrefix(base, "mcr.microsoft.com/dotnet/sdk") {
		return true
	}
	// Language runtimes whose default tag is the full Debian image.
	for _, full := range []string{"node", "python", "ruby", "php", "openjdk"} {
		if base == full || base == "library/"+full {
			return true
		}
	}
	return false
}

// --- CI -------------------------------------------------------------------

var (
	setupWithCache = regexp.MustCompile(`uses:\s*actions/setup-(node|python|java)@`)
	npmInstall     = regexp.MustCompile(`\bnpm\s+(install|i)\b`)
)

func ciSignals(idx *scan.FileIndex) []Signal {
	var out []Signal
	for _, wf := range globAny(idx, []string{".github/workflows/*.yml", ".github/workflows/*.yaml"}) {
		text := readText(idx, wf)
		if setupWithCache.MatchString(text) && !strings.Contains(text, "cache:") && !strings.Contains(text, "actions/cache@") {
			out = append(out, Signal{ID: "ci.no-dependency-cache", File: wf,
				Detail: "dependencies are downloaded from scratch on every run; setup-node, setup-python, and setup-java cache them with `cache:`"})
		}
		if strings.Contains(text, "pull_request") && !strings.Contains(text, "concurrency:") {
			out = append(out, Signal{ID: "ci.no-concurrency", File: wf,
				Detail: "a new push does not cancel the run for the previous one, so outdated runs keep spending CI minutes; add a `concurrency:` group with cancel-in-progress"})
		}
		for i, ln := range strings.Split(text, "\n") {
			if npmInstall.MatchString(ln) && !strings.Contains(ln, " -g") && !strings.Contains(ln, "--global") {
				out = append(out, Signal{ID: "ci.npm-install", File: wf, Line: i + 1,
					Detail: "`npm install` in CI can change the lockfile and is slower than `npm ci`, which installs exactly what the lockfile says"})
				break
			}
		}
	}
	return out
}

// --- Dependencies ---------------------------------------------------------

// devOnly are packages that are build, test, or lint tools: in
// `dependencies` they ship to production installs and server images.
var devOnly = []string{"typescript", "eslint", "prettier", "jest", "vitest", "webpack", "webpack-cli", "vite", "nodemon", "ts-node", "husky", "lint-staged", "cypress", "playwright", "@playwright/test", "storybook", "tsx", "rimraf"}

var devOnlyPrefix = []string{"@types/", "eslint-", "@typescript-eslint/", "@testing-library/", "@vitest/", "@storybook/", "prettier-plugin-"}

// heavyLibs have well-known lighter replacements; whether the switch pays
// off depends on how they are used, which the agent checks.
var heavyLibs = map[string]string{
	"moment":     "moment is large and in maintenance mode; date-fns, Day.js, or the built-in Intl APIs cover most uses",
	"lodash":     "the full lodash bundle is pulled in unless every import is per-method; lodash-es or native methods are lighter",
	"underscore": "most underscore helpers have native equivalents",
	"request":    "request is deprecated; the built-in fetch or undici replace it",
	"node-fetch": "Node 18+ has fetch built in",
}

var lockfiles = []string{"package-lock.json", "yarn.lock", "pnpm-lock.yaml", "bun.lockb", "bun.lock"}

func depSignals(idx *scan.FileIndex) []Signal {
	var out []Signal
	for _, pj := range idx.Glob("**/package.json") {
		var m struct {
			Private bool              `json:"private"`
			Deps    map[string]string `json:"dependencies"`
			DevDeps map[string]string `json:"devDependencies"`
		}
		if json.Unmarshal([]byte(readText(idx, pj)), &m) != nil {
			continue
		}
		var tools, both []string
		for _, name := range sortedKeys(m.Deps) {
			if _, ok := m.DevDeps[name]; ok {
				both = append(both, name)
			}
			if slices.Contains(devOnly, name) || slices.ContainsFunc(devOnlyPrefix, func(p string) bool { return strings.HasPrefix(name, p) }) {
				tools = append(tools, name)
			}
			if why, ok := heavyLibs[name]; ok {
				out = append(out, Signal{ID: "deps.heavy-package", File: pj, Detail: why})
			}
		}
		if len(tools) > 0 {
			out = append(out, Signal{ID: "deps.dev-tool-in-dependencies", File: pj,
				Detail: "build, test, or lint tools in `dependencies` are installed in production: " + firstFew(tools)})
		}
		if len(both) > 0 {
			out = append(out, Signal{ID: "deps.declared-twice", File: pj,
				Detail: "in both dependencies and devDependencies: " + firstFew(both)})
		}
		var locks []string
		for _, l := range lockfiles {
			if p := path.Join(dirOf(pj), l); idx.Has(p) {
				locks = append(locks, l)
			}
		}
		if len(locks) > 1 {
			out = append(out, Signal{ID: "deps.multiple-lockfiles", File: pj,
				Detail: "more than one package manager's lockfile (" + strings.Join(locks, ", ") + "): installs differ between machines and CI"})
		}
	}
	return out
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// --- Frontend assets ------------------------------------------------------

// largeAsset is the size from which a shipped image, video, or font is worth
// a look (compression, a modern format, responsive sizes, lazy loading).
const largeAsset = 250 << 10

var assetExt = []string{".png", ".jpg", ".jpeg", ".gif", ".bmp", ".tif", ".tiff", ".webp", ".avif", ".svg", ".mp4", ".webm", ".mov", ".ttf", ".otf", ".woff", ".woff2", ".eot"}

func assetSignals(idx *scan.FileIndex) []Signal {
	var big []scan.File
	for _, f := range idx.Files() {
		if f.Size >= largeAsset && slices.Contains(assetExt, strings.ToLower(path.Ext(f.Path))) && !testPath(f.Path) {
			big = append(big, f)
		}
	}
	slices.SortFunc(big, func(a, b scan.File) int { return cmp.Compare(b.Size, a.Size) })
	out := make([]Signal, 0, len(big))
	for _, f := range big {
		out = append(out, Signal{ID: "assets.large-file", File: f.Path,
			Detail: fmt.Sprintf("%s asset: check its compression, format (WebP/AVIF, WOFF2), dimensions, and whether it loads lazily", humanBytes(f.Size))})
	}
	return out
}

// --- Database -------------------------------------------------------------

var (
	selectStar = regexp.MustCompile(`(?i)\bselect\s+\*\s+from\b`)
	sourceExt  = []string{".sql", ".go", ".ts", ".tsx", ".js", ".mjs", ".py", ".java", ".kt", ".php", ".rb", ".cs", ".rs", ".dart", ".swift", ".ex", ".scala"}
)

func sqlSignals(idx *scan.FileIndex) []Signal {
	var out []Signal
	for _, f := range idx.Files() {
		if !slices.Contains(sourceExt, path.Ext(f.Path)) || testPath(f.Path) || f.Size > 256<<10 {
			continue
		}
		text := readText(idx, f.Path)
		// One per file keeps the report short; the query may span lines.
		if loc := selectStar.FindStringIndex(text); loc != nil {
			out = append(out, Signal{ID: "db.select-star", File: f.Path, Line: strings.Count(text[:loc[0]], "\n") + 1,
				Detail: "SELECT * reads every column (over-fetching) and breaks covering indexes; name the columns the code uses"})
		}
	}
	return out
}

// --- Architecture ---------------------------------------------------------

// largeFileLines marks a source file that has likely grown several
// responsibilities: a place to look for duplication and dead code.
const largeFileLines = 800

var codeExt = []string{".go", ".ts", ".tsx", ".js", ".jsx", ".vue", ".svelte", ".py", ".java", ".kt", ".php", ".rb", ".cs", ".rs", ".dart", ".swift", ".c", ".cc", ".cpp", ".h", ".hpp", ".sol", ".ex", ".scala"}

// codeLines counts the lines of the project's own source files.
func codeLines(idx *scan.FileIndex) int {
	n := 0
	for _, f := range idx.Files() {
		if f.Size > 1<<20 || !slices.Contains(codeExt, path.Ext(f.Path)) || testPath(f.Path) || generated(f.Path) {
			continue
		}
		n += strings.Count(readText(idx, f.Path), "\n")
	}
	return n
}

func largeFiles(idx *scan.FileIndex) []Signal {
	type sized struct {
		path  string
		lines int
	}
	var big []sized
	for _, f := range idx.Files() {
		// 25 bytes a line is short for code: anything smaller cannot reach the limit.
		if f.Size < largeFileLines*25 || f.Size > 1<<20 || !slices.Contains(codeExt, path.Ext(f.Path)) || testPath(f.Path) || generated(f.Path) {
			continue
		}
		if n := strings.Count(readText(idx, f.Path), "\n"); n >= largeFileLines {
			big = append(big, sized{f.Path, n})
		}
	}
	slices.SortFunc(big, func(a, b sized) int { return cmp.Compare(b.lines, a.lines) })
	out := make([]Signal, 0, len(big))
	for _, b := range big {
		out = append(out, Signal{ID: "code.large-file", File: b.path,
			Detail: fmt.Sprintf("%d lines: look for duplicated logic, dead code, and responsibilities to split", b.lines)})
	}
	return out
}

func testPath(p string) bool {
	l := strings.ToLower(p)
	return strings.Contains(l, "_test.") || strings.Contains(l, ".test.") || strings.Contains(l, ".spec.") ||
		strings.Contains(l, "testdata/") || strings.Contains(l, "fixtures/") || strings.Contains(l, "__tests__/") ||
		strings.HasPrefix(l, "test/") || strings.HasPrefix(l, "tests/") || strings.Contains(l, "/test/") || strings.Contains(l, "/tests/")
}

// generated matches common generated-code file names, which are not worth
// refactoring by hand.
func generated(p string) bool {
	b := strings.ToLower(path.Base(p))
	return strings.Contains(b, ".gen.") || strings.HasSuffix(b, ".pb.go") || strings.HasSuffix(b, "_gen.go") ||
		strings.Contains(b, "generated") || strings.HasSuffix(b, ".min.js") || strings.HasSuffix(b, ".d.ts")
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d B", n)
}
