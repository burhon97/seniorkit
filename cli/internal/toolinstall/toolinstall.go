// Package toolinstall knows the external programs SeniorKit's checks call
// (build tools, test runners, dependency auditors) and, for each one, the
// fixed commands that install it on this computer. Nothing here runs an
// install; `seniorkit doctor --fix` does, and only after the user approves.
package toolinstall

import (
	"context"
	"os/exec"
	"slices"
	"time"
)

// Method is one way to install a tool: a fixed command run without a shell.
type Method struct {
	// OS limits the method to these GOOS values; empty means every OS.
	OS   []string
	Argv []string
}

// Via is the installer the method calls, which must be on PATH.
func (m Method) Via() string { return m.Argv[0] }

// Tool is an external program the checks call.
type Tool struct {
	Name string // the command, as the checks call it
	// Package names what gets installed, for messages ("Maven", "a JDK").
	Package string
	// Needs lists tools this one cannot run without (Maven needs Java).
	Needs []string
	// Methods are tried in order; the first whose installer is on PATH wins.
	Methods []Method
	// Manual is where to read how to install it when no method applies.
	Manual string
	// Probe, when set, is run to confirm the tool works, not only that a
	// file exists: macOS ships a /usr/bin/java stub without a JDK.
	Probe []string
	// Script marks a project script such as ./mvnw: it is committed, not
	// installed, so only its Needs can be installed.
	Script bool
}

var (
	mac     = []string{"darwin"}
	windows = []string{"windows"}
)

func brew(args ...string) Method { return Method{Argv: append([]string{"brew", "install"}, args...)} }
func winget(id string) Method {
	return Method{OS: windows, Argv: []string{"winget", "install", "--id", id, "-e", "--accept-source-agreements", "--accept-package-agreements"}}
}
func goInstall(pkg string) Method { return Method{Argv: []string{"go", "install", pkg}} }
func npmGlobal(pkg string) Method { return Method{Argv: []string{"npm", "install", "--global", pkg}} }
func pipx(pkg string) Method      { return Method{Argv: []string{"pipx", "install", pkg}} }
func uvTool(pkg string) Method    { return Method{Argv: []string{"uv", "tool", "install", pkg}} }

// catalog holds every tool the packs' verify and dep_audit commands call.
var catalog = []Tool{
	{Name: "java", Package: "a Java JDK (Eclipse Temurin 21)", Probe: []string{"-version"},
		Methods: []Method{{OS: mac, Argv: []string{"brew", "install", "--cask", "temurin@21"}}, winget("EclipseAdoptium.Temurin.21.JDK")},
		Manual:  "https://adoptium.net/installation/"},
	{Name: "mvn", Package: "Maven", Needs: []string{"java"}, Methods: []Method{brew("maven")},
		Manual: "https://maven.apache.org/install.html"},
	{Name: "gradle", Package: "Gradle", Needs: []string{"java"}, Methods: []Method{brew("gradle")},
		Manual: "https://gradle.org/install/"},
	{Name: "./mvnw", Package: "the Maven wrapper", Needs: []string{"java"}, Script: true},
	{Name: "./gradlew", Package: "the Gradle wrapper", Needs: []string{"java"}, Script: true},

	{Name: "go", Package: "Go", Methods: []Method{brew("go"), winget("GoLang.Go")}, Manual: "https://go.dev/doc/install"},
	{Name: "govulncheck", Package: "govulncheck", Needs: []string{"go"},
		Methods: []Method{goInstall("golang.org/x/vuln/cmd/govulncheck@latest")}, Manual: "https://go.dev/doc/tutorial/govulncheck"},
	{Name: "golangci-lint", Package: "golangci-lint",
		Methods: []Method{brew("golangci-lint"), goInstall("github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest")},
		Manual:  "https://golangci-lint.run/welcome/install/"},

	{Name: "node", Package: "Node.js", Methods: []Method{brew("node"), winget("OpenJS.NodeJS.LTS")}, Manual: "https://nodejs.org/en/download"},
	{Name: "npm", Package: "Node.js (npm)", Methods: []Method{brew("node"), winget("OpenJS.NodeJS.LTS")}, Manual: "https://nodejs.org/en/download"},
	{Name: "npx", Package: "Node.js (npx)", Methods: []Method{brew("node"), winget("OpenJS.NodeJS.LTS")}, Manual: "https://nodejs.org/en/download"},
	{Name: "pnpm", Package: "pnpm", Methods: []Method{brew("pnpm"), winget("pnpm.pnpm"), npmGlobal("pnpm")}, Manual: "https://pnpm.io/installation"},
	{Name: "yarn", Package: "Yarn", Methods: []Method{brew("yarn"), npmGlobal("yarn")}, Manual: "https://yarnpkg.com/getting-started/install"},
	{Name: "bun", Package: "Bun", Methods: []Method{brew("oven-sh/bun/bun"), winget("Oven-sh.Bun"), npmGlobal("bun")}, Manual: "https://bun.sh/docs/installation"},

	{Name: "python", Package: "Python 3", Methods: []Method{brew("python"), winget("Python.Python.3.13")}, Manual: "https://www.python.org/downloads/"},
	{Name: "python3", Package: "Python 3", Methods: []Method{brew("python"), winget("Python.Python.3.13")}, Manual: "https://www.python.org/downloads/"},
	{Name: "uv", Package: "uv", Methods: []Method{brew("uv"), winget("astral-sh.uv"), pipx("uv")}, Manual: "https://docs.astral.sh/uv/getting-started/installation/"},
	{Name: "poetry", Package: "Poetry", Methods: []Method{brew("poetry"), pipx("poetry")}, Manual: "https://python-poetry.org/docs/#installation"},
	{Name: "pdm", Package: "PDM", Methods: []Method{brew("pdm"), pipx("pdm")}, Manual: "https://pdm-project.org/latest/#installation"},
	{Name: "pipenv", Package: "Pipenv", Methods: []Method{brew("pipenv"), pipx("pipenv")}, Manual: "https://pipenv.pypa.io/en/latest/installation.html"},
	{Name: "pip-audit", Package: "pip-audit", Methods: []Method{brew("pip-audit"), pipx("pip-audit"), uvTool("pip-audit")},
		Manual: "https://pypi.org/project/pip-audit/"},

	{Name: "cmake", Package: "CMake", Methods: []Method{brew("cmake"), winget("Kitware.CMake")}, Manual: "https://cmake.org/download/"},
	{Name: "ctest", Package: "CMake (ctest)", Methods: []Method{brew("cmake"), winget("Kitware.CMake")}, Manual: "https://cmake.org/download/"},
	// Homebrew installs GNU make as gmake, so macOS gets make from the Xcode command line tools.
	{Name: "make", Package: "make", Methods: []Method{winget("GnuWin32.Make")}, Manual: "https://www.gnu.org/software/make/"},
	{Name: "cppcheck", Package: "Cppcheck", Methods: []Method{brew("cppcheck"), winget("Cppcheck.Cppcheck")}, Manual: "https://cppcheck.sourceforge.io/"},

	{Name: "php", Package: "PHP", Probe: []string{"--version"}, Methods: []Method{brew("php"), winget("PHP.PHP.8.4")}, Manual: "https://www.php.net/downloads"},
	{Name: "composer", Package: "Composer", Probe: []string{"--version"}, Needs: []string{"php"},
		Methods: []Method{brew("composer")}, Manual: "https://getcomposer.org/download/"},

	{Name: "shellcheck", Package: "ShellCheck", Methods: []Method{brew("shellcheck"), winget("koalaman.shellcheck")}, Manual: "https://github.com/koalaman/shellcheck#installing"},
	{Name: "shfmt", Package: "shfmt", Methods: []Method{brew("shfmt")}, Manual: "https://github.com/mvdan/sh#shfmt"},
	{Name: "bats", Package: "Bats", Methods: []Method{brew("bats-core")}, Manual: "https://bats-core.readthedocs.io/en/stable/installation.html"},
	{Name: "forge", Package: "Foundry", Probe: []string{"--version"}, Manual: "https://book.getfoundry.sh/getting-started/installation (foundryup)"},
	{Name: "slither", Package: "Slither", Methods: []Method{pipx("slither-analyzer")}, Manual: "https://github.com/crytic/slither#how-to-install"},
	{Name: "actionlint", Package: "actionlint", Methods: []Method{brew("actionlint"), goInstall("github.com/rhysd/actionlint/cmd/actionlint@latest")}, Manual: "https://github.com/rhysd/actionlint/blob/main/docs/install.md"},
	{Name: "zizmor", Package: "zizmor", Methods: []Method{pipx("zizmor"), brew("zizmor")}, Manual: "https://docs.zizmor.sh/installation/"},
	{Name: "sqlfluff", Package: "SQLFluff", Methods: []Method{pipx("sqlfluff"), brew("sqlfluff")}, Manual: "https://docs.sqlfluff.com/en/stable/gettingstarted.html"},
	{Name: "squawk", Package: "Squawk", Methods: []Method{brew("squawk"), npmGlobal("squawk-cli")}, Manual: "https://squawkhq.com/docs/"},
	{Name: "pwsh", Package: "PowerShell", Probe: []string{"-Version"},
		Methods: []Method{brew("--cask", "powershell"), winget("Microsoft.PowerShell")}, Manual: "https://aka.ms/install-powershell"},

	{Name: "flutter", Package: "Flutter", Probe: []string{"--version"},
		Methods: []Method{brew("--cask", "flutter"), winget("Google.Flutter")}, Manual: "https://docs.flutter.dev/get-started/install"},
	{Name: "dart", Package: "Dart SDK", Probe: []string{"--version"},
		Methods: []Method{brew("dart-lang/dart/dart"), winget("Google.DartSDK")}, Manual: "https://dart.dev/get-dart"},

	// swift and xcodebuild come with Xcode or the Command Line Tools (xcode-select --install).
	{Name: "swiftlint", Package: "SwiftLint", Methods: []Method{brew("swiftlint")}, Manual: "https://github.com/realm/SwiftLint#installation"},
	{Name: "swiftformat", Package: "SwiftFormat", Methods: []Method{brew("swiftformat")}, Manual: "https://github.com/nicklockwood/SwiftFormat#how-do-i-install-it"},

	{Name: "dotnet", Package: "the .NET SDK", Probe: []string{"--version"},
		Methods: []Method{{OS: mac, Argv: []string{"brew", "install", "--cask", "dotnet-sdk"}}, winget("Microsoft.DotNet.SDK.10")},
		Manual:  "https://dotnet.microsoft.com/download"},

	// Homebrew's rust formula ships cargo with clippy and rustfmt; rustup-init
	// (winget, rustup.rs) installs the stable toolchain with the same components.
	{Name: "cargo", Package: "Rust (cargo)", Probe: []string{"--version"},
		Methods: []Method{brew("rust"), winget("Rustlang.Rustup")}, Manual: "https://rustup.rs"},
	{Name: "cargo-nextest", Package: "cargo-nextest", Needs: []string{"cargo"},
		Methods: []Method{brew("cargo-nextest"), {Argv: []string{"cargo", "install", "--locked", "cargo-nextest"}}},
		Manual:  "https://nexte.st/docs/installation/"},

	{Name: "git", Package: "git", Methods: []Method{brew("git"), winget("Git.Git")}, Manual: "https://git-scm.com/downloads"},
}

// Find returns the catalog entry for a command, as the checks call it.
func Find(name string) (Tool, bool) {
	i := slices.IndexFunc(catalog, func(t Tool) bool { return t.Name == name })
	if i < 0 {
		return Tool{}, false
	}
	return catalog[i], true
}

// Pick returns the first method that runs on goos with an installer that
// onPath finds.
func (t Tool) Pick(goos string, onPath func(string) bool) (Method, bool) {
	for _, m := range t.Methods {
		if (len(m.OS) == 0 || slices.Contains(m.OS, goos)) && onPath(m.Via()) {
			return m, true
		}
	}
	return Method{}, false
}

// LookPath and Probe are replaced in tests.
var (
	LookPath = exec.LookPath
	Probe    = func(ctx context.Context, bin string, args []string) error {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		return exec.CommandContext(ctx, bin, args...).Run() //nolint:gosec // G204: a catalog tool with fixed arguments
	}
)

// Works reports whether a tool is on PATH and, when it has a probe, runs.
// It returns the resolved path.
func Works(ctx context.Context, name string) (string, bool) {
	p, err := LookPath(name)
	if err != nil {
		return "", false
	}
	if t, ok := Find(name); ok && len(t.Probe) > 0 {
		if Probe(ctx, p, t.Probe) != nil {
			return p, false
		}
	}
	return p, true
}

// MissingNeed returns the first tool that name needs and that does not
// work, or "" when everything it needs is there.
func MissingNeed(ctx context.Context, name string) string {
	t, ok := Find(name)
	if !ok {
		return ""
	}
	for _, n := range t.Needs {
		if _, ok := Works(ctx, n); !ok {
			return n
		}
	}
	return ""
}
