package hook

import (
	"context"
	"testing"
	"time"

	"github.com/burhon97/senior-kit/cli/internal/model"
)

func TestTime(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	if got := Time(ctx, root, model.Command{Argv: []string{"go", "version"}}, time.Minute); !got.OK() || got.Duration <= 0 {
		t.Errorf("go version: %+v", got)
	}
	got := Time(ctx, root, model.Command{Argv: []string{"seniorkit-no-such-tool-xyz"}}, time.Minute)
	if got.OK() || got.Skipped == "" || got.Duration != 0 {
		t.Errorf("missing tool: %+v", got)
	}
	got = Time(ctx, root, model.Command{Argv: []string{"go", "tool", "no-such-tool"}}, time.Minute)
	if got.OK() || got.ExitCode == 0 || got.Tail == "" || got.Skipped != "" {
		t.Errorf("failing command: %+v", got)
	}
	// A linter with no files to check does not run.
	got = Time(ctx, root, model.Command{Argv: []string{"go", "vet"}, Args: []string{"**/*.go"}}, time.Minute)
	if got.Skipped != "no files to check" {
		t.Errorf("no files: %+v", got)
	}
}
