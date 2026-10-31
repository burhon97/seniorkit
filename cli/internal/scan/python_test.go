package scan

import (
	"slices"
	"strings"
	"testing"
)

func scanPy(t *testing.T, files map[string]string) *FileIndex {
	t.Helper()
	root := t.TempDir()
	for p, body := range files {
		write(t, root, p, body)
	}
	idx, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	return idx
}

func TestPythonManifests(t *testing.T) {
	for _, tc := range []struct {
		name          string
		files         map[string]string
		deps, devDeps []string
		tools         []string
		pinned        bool
		requires      string
	}{
		{
			name: "PEP 621 with groups and uv",
			files: map[string]string{"pyproject.toml": `
[project]
name = "api"
requires-python = ">=3.11"
dependencies = [
  "FastAPI[standard]>=0.115",
  "SQLAlchemy ~= 2.0",
  "python_jose; python_version >= '3.10'",
]
[project.optional-dependencies]
docs = ["mkdocs"]
[dependency-groups]
dev = ["pytest>=8", {include-group = "lint"}]
lint = ["ruff"]
[tool.uv]
dev-dependencies = ["mypy"]
[tool.ruff]
line-length = 100
`},
			deps:     []string{"fastapi", "python-jose", "sqlalchemy"},
			devDeps:  []string{"mkdocs", "mypy", "pytest", "ruff"},
			tools:    []string{"ruff", "uv"},
			requires: ">=3.11",
		},
		{
			name: "Poetry",
			files: map[string]string{"pyproject.toml": `
[tool.poetry]
name = "web"
[tool.poetry.dependencies]
python = "^3.12"
Django = "^5.1"
[tool.poetry.group.dev.dependencies]
pytest-django = "*"
`},
			deps:     []string{"django"},
			devDeps:  []string{"pytest-django"},
			tools:    []string{"poetry"},
			requires: "^3.12",
		},
		{
			name: "pinned requirements",
			files: map[string]string{
				"requirements.txt":     "# compiled\nflask==3.0.3 \\\n    --hash=sha256:abc\n-r base.txt\n--index-url https://pypi.org/simple\nmypkg @ https://example.com/mypkg.whl\n\n",
				"requirements-dev.txt": "pytest==8.3.3  # tests\n",
			},
			deps:    []string{"flask", "mypkg"},
			devDeps: []string{"pytest"},
			pinned:  true,
		},
		{
			name:  "unpinned requirements and a Pipfile",
			files: map[string]string{"requirements.txt": "flask>=3\n", "Pipfile": "[packages]\nrequests = \"*\"\n[dev-packages]\nblack = \"*\"\n"},
			deps:  []string{"flask", "requests"}, devDeps: []string{"black"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			py := scanPy(t, tc.files).Manifests.Python
			if py == nil {
				t.Fatal("no Python manifest")
			}
			if !slices.Equal(py.Deps, tc.deps) || !slices.Equal(py.DevDeps, tc.devDeps) {
				t.Fatalf("deps %q dev %q", py.Deps, py.DevDeps)
			}
			if tc.tools != nil && !slices.Equal(py.Tools, tc.tools) {
				t.Errorf("tools %q", py.Tools)
			}
			if py.Pinned != tc.pinned || py.RequiresPython != tc.requires {
				t.Errorf("pinned %v requires %q", py.Pinned, py.RequiresPython)
			}
		})
	}
	if py := scanPy(t, map[string]string{"main.py": "x"}).Manifests.Python; py != nil {
		t.Fatal("a .py file alone is not a manifest")
	}
}

func TestPythonManifestErrorsNameTheFile(t *testing.T) {
	root := t.TempDir()
	write(t, root, "pyproject.toml", "[project\nname=")
	if _, err := Scan(root); err == nil || !strings.Contains(err.Error(), "pyproject.toml") {
		t.Fatalf("err = %v", err)
	}
}

func TestPythonDepLine(t *testing.T) {
	idx := scanPy(t, map[string]string{
		"pyproject.toml":   "[project]\nname = \"x\"\ndependencies = [\n  \"PyYAML>=5\",\n  \"jwt\", \"rsa\"\n]\n",
		"requirements.txt": "pycrypto==2.6\n",
	})
	py := idx.Manifests.Python
	for _, tc := range []struct {
		name, file string
		line       int
	}{{"pyyaml", "pyproject.toml", 4}, {"py_yaml", "", 0}, {"pycrypto", "requirements.txt", 1}, {"rsa", "pyproject.toml", 0}} {
		f, l := py.DepLine(idx, tc.name)
		if tc.file != "" && (f != tc.file || l != tc.line) {
			t.Errorf("%s: %s:%d, want %s:%d", tc.name, f, l, tc.file, tc.line)
		}
	}
	if !py.HasDep("PyYAML") || !py.HasDep("pyyaml") || py.HasDep("yaml") || !py.HasDep("PyCrypto") {
		t.Error("HasDep must normalize names")
	}
}

func TestUVWorkspace(t *testing.T) {
	idx := scanPy(t, map[string]string{
		"pyproject.toml":              "[project]\nname = \"root\"\n[tool.uv.workspace]\nmembers = [\"packages/*\"]\nexclude = [\"packages/old\"]\n",
		"packages/api/pyproject.toml": "[project]\nname = \"api\"\n",
		"packages/old/pyproject.toml": "[project]\nname = \"old\"\n",
		"packages/notes/readme.md":    "x",
		"frontend/package.json":       "{}",
	})
	if !slices.Equal(idx.Workspaces, []string{"packages/api"}) {
		t.Fatalf("workspaces %q", idx.Workspaces)
	}
	idx = scanPy(t, map[string]string{"backend/pyproject.toml": "[project]\nname = \"b\"\n", "web/package.json": "{}"})
	if !slices.Equal(idx.Workspaces, []string{"backend", "web"}) {
		t.Fatalf("top-level fallback: %q", idx.Workspaces)
	}
}
