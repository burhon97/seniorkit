package command

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/burhon97/seniorkit/cli/internal/buildinfo"
	"github.com/burhon97/seniorkit/cli/internal/selfupdate"
)

// fakeUpgrade serves release v0.2.0 for linux/amd64 and points the upgrade
// command at it and at a binary in a temp folder (never the test binary).
func fakeUpgrade(t *testing.T, current string) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	bin := []byte("seniorkit v0.2.0")
	_ = tw.WriteHeader(&tar.Header{Name: "seniorkit", Mode: 0o755, Size: int64(len(bin)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(bin)
	_ = tw.Close()
	_ = gz.Close()
	archive := buf.Bytes()
	h := sha256.Sum256(archive)
	name := "seniorkit_0.2.0_linux_amd64.tar.gz"
	files := map[string][]byte{name: archive, "checksums.txt": []byte(hex.EncodeToString(h[:]) + "  " + name + "\n"), "checksums.txt.sigstore.json": []byte("signed")}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/releases/latest" {
			http.Redirect(w, r, "/releases/tag/v0.2.0", http.StatusFound)
			return
		}
		if data, ok := files[strings.TrimPrefix(r.URL.Path, "/releases/download/v0.2.0/")]; ok {
			_, _ = w.Write(data)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)

	exe := filepath.Join(t.TempDir(), "seniorkit")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	origU, origE, origV := newUpdater, executable, buildinfo.Version
	t.Cleanup(func() { newUpdater, executable, buildinfo.Version = origU, origE, origV })
	newUpdater = func() *selfupdate.Updater {
		return &selfupdate.Updater{Base: srv.URL, Client: srv.Client(), GOOS: "linux", GOARCH: "amd64",
			Verify: func(_ context.Context, _, bundle []byte, version string) error {
				if string(bundle) != "signed" || version != "v0.2.0" {
					return errors.New("bad signature")
				}
				return nil
			}}
	}
	executable = func() (string, error) { return exe, nil }
	buildinfo.Version = current
	return exe
}

func TestUpgrade(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("replacing the binary is tested on Windows in internal/selfupdate")
	}
	exe := fakeUpgrade(t, "0.1.0")
	out, err := runAgent(t, "upgrade", "--check")
	if exitCode(err) != ExitPending || !strings.Contains(out, "seniorkit v0.2.0 is available") {
		t.Fatalf("check: exit %d\n%s", exitCode(err), out)
	}
	if got, _ := os.ReadFile(exe); string(got) != "old" {
		t.Fatal("--check changed the binary")
	}
	out, err = runAgent(t, "upgrade")
	if err != nil || !strings.Contains(out, "Upgraded seniorkit 0.1.0 to v0.2.0") || !strings.Contains(out, "Signature and checksum OK") {
		t.Fatalf("upgrade: %v\n%s", err, out)
	}
	if got, _ := os.ReadFile(exe); string(got) != "seniorkit v0.2.0" {
		t.Fatalf("binary not replaced: %q", got)
	}

	buildinfo.Version = "0.2.0"
	if out, err := runAgent(t, "upgrade"); err != nil || !strings.Contains(out, "up to date") {
		t.Fatalf("up to date: %v\n%s", err, out)
	}
	if out, err := runAgent(t, "upgrade", "--check"); err != nil || !strings.Contains(out, "up to date") {
		t.Fatalf("check up to date: %v\n%s", err, out)
	}
}

func TestUpgradeRefuses(t *testing.T) {
	fakeUpgrade(t, "dev")
	if out, err := runAgent(t, "upgrade"); exitCode(err) != ExitFailure || !strings.Contains(out, "development build") {
		t.Fatalf("dev build: exit %d\n%s", exitCode(err), out)
	}
	if out, err := runAgent(t, "upgrade", "--version", "latest"); exitCode(err) != ExitFailure || !strings.Contains(out, "not a release version") {
		t.Fatalf("bad version: exit %d\n%s", exitCode(err), out)
	}
	executable = func() (string, error) { return "/opt/homebrew/Caskroom/seniorkit/0.1.0/seniorkit", nil }
	if out, err := runAgent(t, "upgrade"); exitCode(err) != ExitFailure || !strings.Contains(out, "brew upgrade seniorkit") {
		t.Fatalf("Homebrew: exit %d\n%s", exitCode(err), out)
	}
}
