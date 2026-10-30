package command

import (
	"flag"
	"os"
	"testing"
)

var updateDocs = flag.Bool("update", false, "rewrite docs/commands.md")

func TestReferenceDocIsCurrent(t *testing.T) {
	const path = "../../../docs/commands.md"
	doc := ReferenceDoc(NewRoot())
	if *updateDocs {
		if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != doc {
		t.Fatalf("docs/commands.md is stale; run: go test ./internal/command -update (%v)", err)
	}
}
