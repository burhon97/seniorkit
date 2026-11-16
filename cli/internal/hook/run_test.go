//go:build !windows

package hook

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A package script such as ./mvnw resolves against the package directory, not
// the hook's working directory (a monorepo package's wrapper).
func TestRunResolvesPackageScriptInDir(t *testing.T) {
	pkg := filepath.Join(t.TempDir(), "backend")
	if err := os.MkdirAll(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "mvnw"), []byte("#!/bin/sh\necho \"wrapper $1\"\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir()) // the hook runs elsewhere, e.g. at the repository root

	res := run(context.Background(), pkg, []string{"./mvnw", "verify"}, time.Minute)
	if res.NotFound || res.Err != nil {
		t.Fatalf("run: not found %v, err %v", res.NotFound, res.Err)
	}
	if res.ExitCode != 3 || res.Output != "wrapper verify\n" {
		t.Fatalf("exit %d, output %q; want 3, %q", res.ExitCode, res.Output, "wrapper verify\n")
	}

	if res := run(context.Background(), pkg, []string{"./gradlew", "check"}, time.Minute); !res.NotFound {
		t.Fatalf("missing ./gradlew: got %+v, want NotFound", res)
	}
}
