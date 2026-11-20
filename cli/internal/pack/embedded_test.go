package pack

import (
	"slices"
	"testing"
	"testing/fstest"
)

func TestIDsEmbedded(t *testing.T) {
	ids, err := IDs(Embedded())
	if err != nil {
		t.Fatalf("IDs: %v", err)
	}
	want := []string{"c", "cpp", "csharp", "dart", "generic", "gha", "go", "graphql", "java", "kotlin", "php", "python", "rust", "shell", "solidity", "sql", "swift", "typescript", "web"}
	if !slices.Equal(ids, want) {
		t.Fatalf("got %v, want %v", ids, want)
	}
}

func TestIDsSkipsDirsWithoutManifest(t *testing.T) {
	fsys := fstest.MapFS{
		"alpha/pack.yaml":     {Data: []byte("id: alpha")},
		"schema/x.json":       {Data: []byte("{}")},
		"beta/templates/a.md": {Data: []byte("x")},
		"README.md":           {Data: []byte("x")},
	}
	ids, err := IDs(fsys)
	if err != nil {
		t.Fatalf("IDs: %v", err)
	}
	if !slices.Equal(ids, []string{"alpha"}) {
		t.Fatalf("got %v", ids)
	}
}
