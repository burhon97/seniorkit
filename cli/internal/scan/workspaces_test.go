package scan

import (
	"slices"
	"strings"
	"testing"
)

func TestWorkspaces(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			name: "single package",
			files: map[string]string{
				"package.json":     `{"name":"app"}`,
				"web/package.json": `{}`, // nested but not a declared workspace
			},
		},
		{
			name: "go.work",
			files: map[string]string{
				"go.work":        "go 1.27\n\nuse (\n\t./api\n\t./cli\n\t.\n\t../outside\n\t./missing\n)\n",
				"go.mod":         "module root\n", // so only go.work names packages
				"api/go.mod":     "module api\n",
				"cli/go.mod":     "module cli\n",
				"outside/go.mod": "module o\n",
			},
			want: []string{"api", "cli"},
		},
		{
			name: "package.json workspaces with a negation",
			files: map[string]string{
				"package.json":                 `{"workspaces":["packages/*","!packages/legacy","apps/web"]}`,
				"packages/ui/package.json":     `{}`,
				"packages/legacy/package.json": `{}`,
				"apps/web/package.json":        `{}`,
				"apps/docs/package.json":       `{}`,
			},
			want: []string{"apps/web", "packages/ui"},
		},
		{
			name: "yarn workspaces object",
			files: map[string]string{
				"package.json":          `{"workspaces":{"packages":["apps/*"]}}`,
				"apps/a/package.json":   `{}`,
				"apps/a/b/package.json": `{}`, // two levels below the glob
			},
			want: []string{"apps/a"},
		},
		{
			name: "pnpm-workspace.yaml",
			files: map[string]string{
				"package.json":            `{"private":true}`,
				"pnpm-workspace.yaml":     "packages:\n  - 'apps/**'\n",
				"apps/web/package.json":   `{}`,
				"apps/x/api/package.json": `{}`,
			},
			want: []string{"apps/web", "apps/x/api"},
		},
		{
			name: "a JS workspace glob also names packages in other languages",
			files: map[string]string{
				"package.json":             `{"private":true}`,
				"pnpm-workspace.yaml":      "packages:\n  - 'apps/*'\n",
				"apps/web/package.json":    `{}`,
				"apps/api/go.mod":          "module api\n",
				"apps/jobs/pyproject.toml": "[project]\nname = \"jobs\"\n",
				"apps/notes/readme.md":     "x",          // no manifest: not a package
				"services/x/go.mod":        "module x\n", // outside the glob
			},
			want: []string{"apps/api", "apps/jobs", "apps/web"},
		},
		{
			name: "no root manifest: top-level packages",
			files: map[string]string{
				"frontend/package.json": `{}`,
				"backend/go.mod":        "module b\n",
				"docs/readme.md":        "x",
				"tools/gen/go.mod":      "module g\n", // two levels deep
			},
			want: []string{"backend", "frontend"},
		},
		{
			name: "no root manifest: Maven and Gradle packages",
			files: map[string]string{
				"web/package.json":         `{}`,
				"api/pom.xml":              "<project/>",
				"worker/build.gradle":      "plugins { id 'java' }\n",
				"billing/build.gradle.kts": "plugins { java }\n",
			},
			want: []string{"api", "billing", "web", "worker"},
		},
		{
			name: "Maven multi-module root is one build",
			files: map[string]string{
				"pom.xml":          "<project><modules><module>core</module></modules></project>",
				"core/pom.xml":     "<project/>",
				"web/package.json": `{}`,
			},
		},
		{
			name: "no root manifest: CMake and Meson packages",
			files: map[string]string{
				"web/package.json":        `{}`,
				"firmware/CMakeLists.txt": "project(fw C)\n",
				"codec/meson.build":       "project('codec', 'c')\n",
			},
			want: []string{"codec", "firmware", "web"},
		},
		{
			name: "CMake root is one build",
			files: map[string]string{
				"CMakeLists.txt":     "project(app C)\nadd_subdirectory(lib)\n",
				"lib/CMakeLists.txt": "add_library(lib lib.c)\n",
				"web/package.json":   `{}`,
			},
		},
		{
			name: "Gradle multi-project root is one build",
			files: map[string]string{
				"settings.gradle.kts":      "include(\"core\")\n",
				"core/build.gradle.kts":    "plugins { java }\n",
				"service/build.gradle.kts": "plugins { java }\n",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for p, body := range tc.files {
				write(t, root, p, body)
			}
			idx, err := Scan(root)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(idx.Workspaces, tc.want) {
				t.Fatalf("workspaces = %q, want %q", idx.Workspaces, tc.want)
			}
		})
	}
}

func TestWorkspacesRejectMalformedDeclarations(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"go.work":             {"go.work": "use (\n"},
		"pnpm-workspace.yaml": {"package.json": "{}", "pnpm-workspace.yaml": "packages: [\n"},
	} {
		root := t.TempDir()
		for p, body := range files {
			write(t, root, p, body)
		}
		if _, err := Scan(root); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: err = %v, want a parse error naming the file", name, err)
		}
	}
}

func TestSub(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".golangci.yml", "x")
	write(t, root, "api/go.mod", "module api\n\ngo 1.27\n\nrequire github.com/go-chi/chi/v5 v5.2.0\n")
	write(t, root, "api/main.go", "package main")
	write(t, root, "apiary/x.go", "package x") // shares the prefix, not the directory
	idx, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	sub, err := idx.Sub("api")
	if err != nil {
		t.Fatal(err)
	}
	if got := paths(sub); !slices.Equal(got, []string{"go.mod", "main.go"}) {
		t.Fatalf("files = %q", got)
	}
	if sub.Manifests.GoMod == nil || sub.Manifests.GoMod.Module != "api" || sub.Manifests.GoMod.GoVersion != "1.27" {
		t.Fatalf("manifests = %+v", sub.Manifests.GoMod)
	}
	if data, err := sub.Read("main.go", 0); err != nil || string(data) != "package main" {
		t.Fatalf("read = %q, %v", data, err)
	}
	if sub.Parent() != idx || !sub.Parent().Has(".golangci.yml") || idx.Parent() != nil {
		t.Fatal("parent link is wrong")
	}
}
