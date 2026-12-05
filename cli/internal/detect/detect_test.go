package detect

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/burhon97/seniorkit/cli/internal/pack"
	"github.com/burhon97/seniorkit/cli/internal/scan"
)

func project(t *testing.T, files map[string]string) *scan.FileIndex {
	t.Helper()
	root := t.TempDir()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	idx, err := scan.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	return idx
}

func facetPack(rules ...pack.FacetRule) *pack.Pack {
	return &pack.Pack{
		ID: "t", Version: "1.0.0",
		Detect: pack.Detect{
			Applies: []pack.Condition{{Glob: "**"}},
			Facets:  rules,
		},
	}
}

func TestConditionTypes(t *testing.T) {
	idx := project(t, map[string]string{
		"package.json":         `{"dependencies":{"next":"15"},"scripts":{"test":"vitest","lint":"eslint ."}}`,
		"go.mod":               "module x\n\ngo 1.27\n\nrequire github.com/jackc/pgx/v5 v5.7.0\n",
		"src/server.ts":        "app.listen(3000)",
		"deploy/fly.toml":      "app='x'",
		"pnpm-lock.yaml":       "lockfileVersion: 9",
		"internal/api/main.go": "mux := http.NewServeMux()",
		"pyproject.toml":       "[project]\nname = \"x\"\ndependencies = [\"Django>=5\"]\n",
	})
	tests := []struct {
		name string
		cond pack.Condition
		want []string // facet values for facet "f"; nil = no match
	}{
		{"file_exists hit", pack.Condition{FileExists: "pnpm-lock.yaml"}, []string{"v"}},
		{"file_exists miss", pack.Condition{FileExists: "yarn.lock"}, nil},
		{"glob hit", pack.Condition{Glob: "**/fly.toml"}, []string{"v"}},
		{"glob miss", pack.Condition{Glob: "**/*.py"}, nil},
		{"gomod_require prefix", pack.Condition{GomodRequire: "github.com/jackc/pgx"}, []string{"v"}},
		{"gomod_require no partial segment", pack.Condition{GomodRequire: "github.com/jackc/pg"}, nil},
		{"py_require any spelling", pack.Condition{PyRequire: "django"}, []string{"v"}},
		{"py_require miss", pack.Condition{PyRequire: "flask"}, nil},
		{"json_path hit", pack.Condition{JSONPath: &pack.JSONRef{File: "package.json", Path: "dependencies.next"}}, []string{"v"}},
		{"json_path miss", pack.Condition{JSONPath: &pack.JSONRef{File: "package.json", Path: "dependencies.react"}}, nil},
		{"json_path through scalar", pack.Condition{JSONPath: &pack.JSONRef{File: "package.json", Path: "dependencies.next.x"}}, nil},
		{"json_path missing file", pack.Condition{JSONPath: &pack.JSONRef{File: "tsconfig.json", Path: "a"}}, nil},
		{"content_regex hit", pack.Condition{ContentRegex: &pack.ContentRegex{Files: "**/*.go", Pattern: `http\.NewServeMux`}, Compiled: regexp.MustCompile(`http\.NewServeMux`)}, []string{"v"}},
		{"content_regex miss", pack.Condition{ContentRegex: &pack.ContentRegex{Files: "**/*.ts", Pattern: "gin"}, Compiled: regexp.MustCompile("gin")}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Detect(idx, []*pack.Pack{facetPack(pack.FacetRule{Facet: "f", Value: "v", Any: []pack.Condition{tt.cond}})})
			if err != nil {
				t.Fatal(err)
			}
			if got := res.Facets["f"]; !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}

	t.Run("json_keys emits one value per key", func(t *testing.T) {
		res, err := Detect(idx, []*pack.Pack{facetPack(pack.FacetRule{Facet: "script", Any: []pack.Condition{{JSONKeys: &pack.JSONRef{File: "package.json", Path: "scripts"}}}})})
		if err != nil {
			t.Fatal(err)
		}
		if got := res.Facets["script"]; !reflect.DeepEqual(got, []string{"lint", "test"}) {
			t.Fatalf("got %v", got)
		}
		if got := res.Evidence["script=test"]; !reflect.DeepEqual(got, []string{"package.json"}) {
			t.Fatalf("evidence %v", got)
		}
	})
}

func TestPackAppliesOnlyWhenConditionMatches(t *testing.T) {
	idx := project(t, map[string]string{"go.mod": "module x\n"})
	ts := &pack.Pack{ID: "typescript", Version: "1.0.0", Detect: pack.Detect{
		Applies: []pack.Condition{{FileExists: "package.json"}},
		Facets:  []pack.FacetRule{{Facet: "language", Value: "typescript", Any: []pack.Condition{{Glob: "**"}}}},
	}}
	g := &pack.Pack{ID: "go", Version: "1.0.0", Detect: pack.Detect{
		Applies: []pack.Condition{{FileExists: "go.mod"}},
		Facets:  []pack.FacetRule{{Facet: "language", Value: "go", Any: []pack.Condition{{FileExists: "go.mod"}}}},
	}}
	res, err := Detect(idx, []*pack.Pack{g, ts})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Packs, []PackRef{{ID: "go", Version: "1.0.0"}}) {
		t.Fatalf("packs %v", res.Packs)
	}
	if !reflect.DeepEqual(res.Facets, Facets{"language": {"go"}}) {
		t.Fatalf("facets %v", res.Facets)
	}
}

func TestMalformedJSONIsAnError(t *testing.T) {
	idx := project(t, map[string]string{"tsconfig.json": "{nope"})
	_, err := Detect(idx, []*pack.Pack{facetPack(pack.FacetRule{Facet: "f", Value: "v", Any: []pack.Condition{{JSONPath: &pack.JSONRef{File: "tsconfig.json", Path: "a"}}}})})
	if err == nil {
		t.Fatal("expected error for malformed JSON")
	}
}

func TestDetectMonorepo(t *testing.T) {
	goPack := &pack.Pack{ID: "go", Version: "1.0.0", Detect: pack.Detect{
		Applies: []pack.Condition{{FileExists: "go.mod"}},
		Facets: []pack.FacetRule{
			{Facet: "router", Value: "chi", Any: []pack.Condition{{GomodRequire: "github.com/go-chi/chi"}}},
			{Facet: "lint", Value: "golangci-lint", Any: []pack.Condition{{ConfigFile: ".golangci.yml"}}},
		},
	}}
	tsPack := &pack.Pack{ID: "typescript", Version: "1.0.0", Detect: pack.Detect{
		Applies: []pack.Condition{{FileExists: "package.json"}},
		Facets: []pack.FacetRule{
			{Facet: "script", Any: []pack.Condition{{JSONKeys: &pack.JSONRef{File: "package.json", Path: "scripts"}}}},
		},
	}}
	idx := project(t, map[string]string{
		"go.work":           "go 1.27\n\nuse ./api\n",
		".golangci.yml":     "version: 2",
		"api/go.mod":        "module api\n\ngo 1.27\n\nrequire github.com/go-chi/chi/v5 v5.2.0\n",
		"web/package.json":  `{"scripts":{"test":"vitest"}}`,
		"docs/package.json": `{}`,
	})
	res, err := Detect(idx, []*pack.Pack{goPack, tsPack})
	if err != nil {
		t.Fatal(err)
	}
	want := []Workspace{
		{Dir: "api", Packs: []string{"go"}, Facets: Facets{"router": {"chi"}, "lint": {"golangci-lint"}}, GoVersion: "1.27"},
		{Dir: "docs", Packs: []string{"typescript"}, Facets: Facets{}},
		{Dir: "web", Packs: []string{"typescript"}, Facets: Facets{"script": {"test"}}},
	}
	if !reflect.DeepEqual(res.Workspaces, want) {
		t.Fatalf("workspaces = %+v\nwant %+v", res.Workspaces, want)
	}
	if !reflect.DeepEqual(res.Packs, []PackRef{{"go", "1.0.0"}, {"typescript", "1.0.0"}}) {
		t.Fatalf("packs = %+v", res.Packs)
	}
	if !reflect.DeepEqual(res.Facets, Facets{"router": {"chi"}, "lint": {"golangci-lint"}, "script": {"test"}}) {
		t.Fatalf("facets = %+v", res.Facets)
	}
	for k, v := range map[string][]string{
		"router=chi":         {"api/go.mod"},
		"lint=golangci-lint": {".golangci.yml"}, // found at the root, reported from there
		"script=test":        {"web/package.json"},
	} {
		if !reflect.DeepEqual(res.Evidence[k], v) {
			t.Errorf("evidence %s = %q, want %q", k, res.Evidence[k], v)
		}
	}
}

// An add-on pack that only sees files inside the packages (api/migrations/*.sql)
// does not make the root a workspace; root-level files of its own (scripts/) do.
func TestAddonAloneDoesNotMakeRootAWorkspace(t *testing.T) {
	goPack := &pack.Pack{ID: "go", Version: "1.0.0", Detect: pack.Detect{Applies: []pack.Condition{{FileExists: "go.mod"}}}}
	tsPack := &pack.Pack{ID: "typescript", Version: "1.0.0", Detect: pack.Detect{Applies: []pack.Condition{{FileExists: "package.json"}}}}
	sqlPack := &pack.Pack{ID: "sql", Version: "1.0.0", Addon: true, Detect: pack.Detect{Applies: []pack.Condition{{Glob: "**/*.sql"}, {Glob: "**/*.sh"}}}}
	files := map[string]string{
		"go.work":                     "go 1.27\n\nuse ./api\n",
		"api/go.mod":                  "module api\n\ngo 1.27\n",
		"api/migrations/001_init.sql": "CREATE TABLE t (id int);\n",
		"web/package.json":            `{}`,
	}
	dirs := func() []string {
		t.Helper()
		res, err := Detect(project(t, files), []*pack.Pack{goPack, tsPack, sqlPack})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, w := range res.Workspaces {
			got = append(got, w.Dir+":"+strings.Join(w.Packs, ","))
		}
		return got
	}
	if got, want := dirs(), []string{"api:go,sql", "web:typescript"}; !slices.Equal(got, want) {
		t.Errorf("workspaces = %v, want %v", got, want)
	}
	files["scripts/deploy.sh"] = "#!/usr/bin/env bash\n"
	if got, want := dirs(), []string{":sql", "api:go,sql", "web:typescript"}; !slices.Equal(got, want) {
		t.Errorf("with root scripts: workspaces = %v, want %v", got, want)
	}
}

func TestDetectRootOnlyIsNotAMonorepo(t *testing.T) {
	p := &pack.Pack{ID: "go", Version: "1.0.0", Detect: pack.Detect{Applies: []pack.Condition{{FileExists: "go.mod"}}}}
	idx := project(t, map[string]string{
		"go.mod":         "module x\n",
		"go.work":        "go 1.27\n\nuse (\n\t.\n\t./tools\n)\n",
		"tools/README":   "no manifest, so not a package",
		"tools/main.txt": "x",
	})
	res, err := Detect(idx, []*pack.Pack{p})
	if err != nil {
		t.Fatal(err)
	}
	if res.Workspaces != nil || len(res.Packs) != 1 {
		t.Fatalf("got %+v, want a single-package result", res)
	}
}

// The C and C++ packs split by what the build compiles: a C++-only build gets
// only the C++ pack, a C-only build only the C pack, and a mixed build both.
func TestCAndCppPacksSplitByLanguage(t *testing.T) {
	packs, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"cmake c++", map[string]string{"CMakeLists.txt": "project(fmt CXX)\nset(CMAKE_CXX_STANDARD 20)\n", "src/format.cc": ""}, []string{"cpp"}},
		{"cmake c", map[string]string{"CMakeLists.txt": "project(kv LANGUAGES C)\nadd_library(kv kv.c)\n"}, []string{"c"}},
		{"cmake mixed", map[string]string{"CMakeLists.txt": "project(x LANGUAGES C CXX)\n"}, []string{"c", "cpp"}},
		{"cmake default languages, c++ sources", map[string]string{"CMakeLists.txt": "project(app)\nadd_executable(app main.cpp)\n"}, []string{"cpp"}},
		{"make c++", map[string]string{"Makefile": "CXX ?= c++\napp: main.cc\n\t$(CXX) -o app main.cc\n"}, []string{"cpp"}},
		{"make c", map[string]string{"Makefile": "app: main.c\n\t$(CC) -o app main.c\n"}, []string{"c"}},
		{"meson c++", map[string]string{"meson.build": "project('x', 'cpp')\n"}, []string{"cpp"}},
		{"autotools c++", map[string]string{"configure.ac": "AC_INIT([x], [1])\nAC_PROG_CXX\n"}, []string{"cpp"}},
		{"task-runner makefile", map[string]string{"Makefile": "lint:\n\tnpm run lint\n"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Detect(project(t, tt.files), packs)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, p := range res.Packs {
				if p.ID == "c" || p.ID == "cpp" {
					got = append(got, p.ID)
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("packs = %v, want %v", got, tt.want)
			}
		})
	}
}

// A Flutter app's generated android/ and ios/ hosts (a kotlin-android Gradle
// build, Runner.xcodeproj with an AppDelegate.swift) are not Kotlin or Swift
// projects of their own: detect.unless keeps those packs off.
func TestFlutterHostsAreNotKotlinOrSwift(t *testing.T) {
	packs, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		t.Fatal(err)
	}
	hosts := map[string]string{
		"android/app/build.gradle.kts":                "plugins {\n    id(\"com.android.application\")\n    id(\"kotlin-android\")\n    id(\"dev.flutter.flutter-gradle-plugin\")\n}\n",
		"android/app/src/main/kotlin/MainActivity.kt": "class MainActivity : FlutterActivity()\n",
		"ios/Runner.xcodeproj/project.pbxproj":        "productType = \"com.apple.product-type.application\";\n",
		"ios/Runner/AppDelegate.swift":                "@main\n@objc class AppDelegate: FlutterAppDelegate {}\n",
	}
	ids := func(files map[string]string) []string {
		t.Helper()
		res, err := Detect(project(t, files), packs)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range res.Packs {
			got = append(got, p.ID)
		}
		return got
	}
	flutter := map[string]string{"pubspec.yaml": "name: app\ndependencies:\n  flutter:\n    sdk: flutter\n"}
	for k, v := range hosts {
		flutter[k] = v
	}
	if got := ids(flutter); slices.Contains(got, "kotlin") || slices.Contains(got, "swift") {
		t.Errorf("Flutter app got native packs: %v", got)
	}
	// A host folder detected on its own (a Gradle workspace) is still recognized by Flutter's plugin.
	if got := ids(hosts); slices.Contains(got, "kotlin") || slices.Contains(got, "swift") {
		t.Errorf("Flutter host folders alone got native packs: %v", got)
	}
	// Native projects without Flutter's markers keep their packs.
	native := map[string]string{
		"android/app/build.gradle.kts":                "plugins {\n    id(\"com.android.application\")\n    id(\"kotlin-android\")\n}\n",
		"android/app/src/main/kotlin/MainActivity.kt": "class MainActivity : ComponentActivity()\n",
		"ios/Runner.xcodeproj/project.pbxproj":        "productType = \"com.apple.product-type.application\";\n",
		"ios/Runner/AppDelegate.swift":                "@main\nclass AppDelegate: UIResponder, UIApplicationDelegate {}\n",
	}
	if got := ids(native); !slices.Contains(got, "kotlin") || !slices.Contains(got, "swift") {
		t.Errorf("native projects: packs %v, want kotlin and swift", got)
	}
}

func TestReactNativeHostsAreNotNativePacks(t *testing.T) {
	packs, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		t.Fatal(err)
	}
	ids := func(files map[string]string) []string {
		t.Helper()
		res, err := Detect(project(t, files), packs)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range res.Packs {
			got = append(got, p.ID)
		}
		return got
	}
	hosts := map[string]string{
		"android/settings.gradle":                     "pluginManagement { includeBuild(\"../node_modules/@react-native/gradle-plugin\") }\nplugins { id(\"com.facebook.react.settings\") }\n",
		"android/app/build.gradle":                    "apply plugin: \"com.android.application\"\napply plugin: \"org.jetbrains.kotlin.android\"\napply plugin: \"com.facebook.react\"\n",
		"android/app/src/main/java/MainActivity.java": "public class MainActivity extends ReactActivity {}\n",
		"ios/Podfile":                                 "target 'App' do\n  use_react_native!(:path => config[:reactNativePath])\nend\n",
		"ios/App.xcodeproj/project.pbxproj":           "productType = \"com.apple.product-type.application\";\n",
	}
	app := map[string]string{"package.json": `{"dependencies": {"react": "19.3.0", "react-native": "0.88.1"}}`}
	for k, v := range hosts {
		app[k] = v
	}
	native := []string{"kotlin", "swift", "java"}
	if got := ids(app); slices.ContainsFunc(got, func(id string) bool { return slices.Contains(native, id) }) {
		t.Errorf("React Native app got native packs: %v", got)
	}
	// A monorepo root whose app lives in a package is recognized by the hosts' markers.
	if got := ids(hosts); slices.ContainsFunc(got, func(id string) bool { return slices.Contains(native, id) }) {
		t.Errorf("React Native host folders alone got native packs: %v", got)
	}
	// A library lists react-native as a peer: its Kotlin and Swift code is the product.
	lib := map[string]string{
		"package.json":                      `{"peerDependencies": {"react-native": "*"}}`,
		"android/build.gradle":              "apply plugin: \"com.android.library\"\napply plugin: \"org.jetbrains.kotlin.android\"\n",
		"ios/Lib.xcodeproj/project.pbxproj": "productType = \"com.apple.product-type.framework\";\n",
		"Package.swift":                     "// swift-tools-version:5.9\n",
	}
	if got := ids(lib); !slices.Contains(got, "kotlin") || !slices.Contains(got, "swift") {
		t.Errorf("React Native library: packs %v, want kotlin and swift", got)
	}
}

func TestCppFacets(t *testing.T) {
	packs, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		t.Fatal(err)
	}
	res, err := Detect(project(t, map[string]string{
		"CMakeLists.txt":     "project(app CXX)\ntarget_compile_features(app PUBLIC cxx_std_23)\nfind_package(Qt6 REQUIRED)\nfind_package(GTest)\ngtest_discover_tests(t)\n",
		"src/net.cpp":        "#include <boost/beast/http.hpp>\n#include <pqxx/pqxx>\n#include <mutex>\n",
		"tests/net_test.cpp": "#include <catch2/catch_test_macros.hpp>\n",
		"conanfile.txt":      "[requires]\n",
		".clang-format":      "BasedOnStyle: LLVM\n",
	}), packs)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"language": {"cpp"}, "build": {"cmake"}, "cxx_standard": {"cxx23"}, "framework": {"qt"},
		"test": {"catch2", "ctest", "gtest"}, "http": {"boost-beast"}, "database": {"postgres"},
		"threads": {"std-thread"}, "package_manager": {"conan"}, "format": {"clang-format"},
	}
	for f, vs := range want {
		if got := res.Facets[f]; !reflect.DeepEqual(got, vs) {
			t.Errorf("%s = %v, want %v", f, got, vs)
		}
	}
}

// The C# pack applies to a solution or a project at the root, one level
// down, or under src/, and not to a repository with only stray .cs files.
func TestCsharpPackApplies(t *testing.T) {
	packs, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{"slnx at the root", map[string]string{"App.slnx": "<Solution />\n"}, true},
		{"project at the root", map[string]string{"App.csproj": "<Project Sdk=\"Microsoft.NET.Sdk\" />\n", "Program.cs": ""}, true},
		{"projects under src", map[string]string{"src/App.Api/App.Api.csproj": "<Project Sdk=\"Microsoft.NET.Sdk.Web\" />\n"}, true},
		{"one level down", map[string]string{"tool/Tool.csproj": "<Project Sdk=\"Microsoft.NET.Sdk\" />\n"}, true},
		{"stray sources only", map[string]string{"scripts/build/Gen.cs": "", "package.json": "{}"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Detect(project(t, tt.files), packs)
			if err != nil {
				t.Fatal(err)
			}
			got := slices.ContainsFunc(res.Packs, func(p PackRef) bool { return p.ID == "csharp" })
			if got != tt.want {
				t.Errorf("csharp applies = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCsharpFacets(t *testing.T) {
	packs, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		t.Fatal(err)
	}
	res, err := Detect(project(t, map[string]string{
		"Shop.sln": "",
		"Directory.Build.props": "<Project><PropertyGroup><TargetFrameworks>net8.0;net10.0</TargetFrameworks>" +
			"<Nullable>enable</Nullable><TreatWarningsAsErrors>true</TreatWarningsAsErrors></PropertyGroup></Project>\n",
		"Directory.Packages.props": "<Project><ItemGroup><PackageVersion Include=\"Npgsql.EntityFrameworkCore.PostgreSQL\" Version=\"10.0.0\" />" +
			"<PackageVersion Include=\"Dapper\" Version=\"2.1.66\" /></ItemGroup></Project>\n",
		"global.json": "{\"test\": {\"runner\": \"Microsoft.Testing.Platform\"}}\n",
		"src/Shop.Api/Shop.Api.csproj": "<Project Sdk=\"Microsoft.NET.Sdk.Web\"><ItemGroup>" +
			"<PackageReference Include=\"Npgsql.EntityFrameworkCore.PostgreSQL\" />" +
			"<PackageReference Include=\"Microsoft.AspNetCore.Authentication.JwtBearer\" />" +
			"<PackageReference Include=\"FluentValidation.AspNetCore\" />" +
			"<PackageReference Include=\"Roslynator.Analyzers\" /></ItemGroup></Project>\n",
		"src/Shop.Api/Program.cs":                        "app.MapGroup(\"/orders\").MapGet(\"/\", List);\n",
		"src/Shop.Api/Migrations/ShopDbModelSnapshot.cs": "",
		"src/Shop.Web/Components/App.razor":              "<h1>Shop</h1>\n",
		"tests/Shop.Tests/Shop.Tests.csproj":             "<Project><ItemGroup><PackageReference Include=\"xunit.v3\" /><PackageReference Include=\"NSubstitute\" /></ItemGroup></Project>\n",
		".editorconfig":                                  "[*.cs]\ndotnet_sort_system_directives_first = true\n",
	}), packs)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"language": {"csharp"}, "entry": {"sln"}, "target_framework": {"net10", "net8"},
		"framework": {"aspnetcore", "blazor"}, "api": {"minimal"}, "orm": {"dapper", "efcore"},
		"database": {"postgres"}, "migrations": {"efcore"}, "auth": {"jwt"}, "validation": {"fluentvalidation"},
		"test": {"xunit"}, "test_runner": {"mtp"}, "mock": {"nsubstitute"}, "lint": {"roslynator"},
		"format": {"dotnet-format"}, "compiler": {"nullable", "warnings-as-errors"}, "packages": {"central"},
	}
	for f, vs := range want {
		if got := res.Facets[f]; !reflect.DeepEqual(got, vs) {
			t.Errorf("%s = %v, want %v", f, got, vs)
		}
	}
}

func TestRustPackApplies(t *testing.T) {
	packs, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{"package at the root", map[string]string{"Cargo.toml": "[package]\nname = \"app\"\n", "src/main.rs": "fn main() {}\n"}, true},
		{"virtual workspace", map[string]string{"Cargo.toml": "[workspace]\nmembers = [\"crates/*\"]\n"}, true},
		{"stray sources only", map[string]string{"scripts/gen.rs": "fn main() {}\n", "package.json": "{}"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Detect(project(t, tt.files), packs)
			if err != nil {
				t.Fatal(err)
			}
			got := slices.ContainsFunc(res.Packs, func(p PackRef) bool { return p.ID == "rust" })
			if got != tt.want {
				t.Errorf("rust applies = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRustFacets(t *testing.T) {
	packs, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		t.Fatal(err)
	}
	res, err := Detect(project(t, map[string]string{
		"Cargo.toml": "[workspace]\nmembers = [\"crates/*\"]\n\n[workspace.package]\nedition = \"2024\"\nrust-version = \"1.85\"\n\n" +
			"[workspace.dependencies]\ntokio = { version = \"1\", features = [\"full\"] }\n" +
			"sqlx = { version = \"0.8\", features = [\n  \"runtime-tokio\",\n  \"postgres\",\n] }\n\n" +
			"[workspace.lints.rust]\nunsafe_code = \"forbid\"\n\n[workspace.lints.clippy]\nunwrap_used = \"warn\"\n",
		"crates/api/Cargo.toml": "[package]\nname = \"api\"\nedition.workspace = true\n\n[dependencies]\n" +
			"actix-web = \"4\"\ntokio.workspace = true\nsqlx.workspace = true\nanyhow = \"1\"\ntracing = \"0.1\"\n" +
			"jsonwebtoken = \"10\"\nargon2 = \"0.5\"\n\n[dev-dependencies]\ninsta = \"1\"\n",
		"crates/api/src/main.rs": "fn main() {}\n",
		"crates/core/Cargo.toml": "[package]\nname = \"core\"\n\n[dependencies]\nthiserror = \"2\"\n",
		"crates/core/src/lib.rs": "pub fn f() {}\n",
		"crates/api/src/db.rs":   "pub async fn migrate(p: &sqlx::PgPool) { sqlx::migrate!().run(p).await.ok(); }\n",
		".config/nextest.toml":   "[profile.default]\n",
		"deny.toml":              "[advisories]\n",
		"rust-toolchain.toml":    "[toolchain]\nchannel = \"stable\"\n",
		"Cargo.lock":             "version = 4\n",
	}), packs)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"language": {"rust"}, "layout": {"workspace"}, "crate": {"bin", "lib"}, "edition": {"e2024"},
		"runtime": {"tokio"}, "framework": {"actix-web"}, "app": {"web"}, "db_access": {"sqlx"},
		"database": {"postgres"}, "migrations": {"sqlx"}, "auth": {"jwt"}, "password_hash": {"argon2"},
		"errors": {"anyhow", "thiserror"}, "logging": {"tracing"}, "test": {"insta", "nextest"},
		"lint": {"clippy-config"}, "audit": {"cargo-deny"}, "toolchain": {"pinned"},
		"compiler": {"forbid-unsafe", "msrv"}, "packages": {"lockfile"},
	}
	for f, vs := range want {
		if got := res.Facets[f]; !reflect.DeepEqual(got, vs) {
			t.Errorf("%s = %v, want %v", f, got, vs)
		}
	}
}

// The root of a monorepo gets only the stacks of its own files. A pack
// pattern that reaches into subfolders (*/src/main/java/**) must not give
// the root backend/'s Java, or its commands would run mvn where no pom.xml is.
func TestMonorepoRootGetsOnlyItsOwnStack(t *testing.T) {
	javaPack := &pack.Pack{ID: "java", Version: "1.0.0", Detect: pack.Detect{Applies: []pack.Condition{{FileExists: "pom.xml"}, {Glob: "*/src/main/java/**"}}}}
	tsPack := &pack.Pack{ID: "typescript", Version: "1.0.0", Detect: pack.Detect{Applies: []pack.Condition{{FileExists: "package.json"}}}}
	res, err := Detect(project(t, map[string]string{
		"package.json":                   `{"private": true, "workspaces": ["web", "backend"]}`,
		"backend/pom.xml":                "<project/>",
		"backend/src/main/java/a/A.java": "package a; class A {}\n",
		"web/package.json":               `{}`,
	}), []*pack.Pack{javaPack, tsPack})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, w := range res.Workspaces {
		got = append(got, w.Dir+":"+strings.Join(w.Packs, ","))
	}
	if want := []string{":typescript", "backend:java", "web:typescript"}; !slices.Equal(got, want) {
		t.Fatalf("workspaces = %v, want %v", got, want)
	}
	if ids := []string{res.Packs[0].ID, res.Packs[1].ID}; !slices.Equal(ids, []string{"java", "typescript"}) {
		t.Fatalf("project packs = %v", res.Packs)
	}
}
