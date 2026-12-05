package selfupdate

import (
	"archive/tar"
	"archive/zip"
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
)

// release serves a fake GitHub: /releases/latest redirects to tag, and
// /releases/download/<tag>/ serves files.
func release(t *testing.T, tag string, files map[string][]byte) *Updater {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/releases/latest" {
			if tag == "" {
				http.Redirect(w, r, "/releases", http.StatusFound) // no release yet
				return
			}
			http.Redirect(w, r, "/releases/tag/"+tag, http.StatusFound)
			return
		}
		name, ok := strings.CutPrefix(r.URL.Path, "/releases/download/"+tag+"/")
		data, found := files[name]
		if name == "checksums.txt.sigstore.json" && !found && files != nil {
			if _, unsigned := files["unsigned"]; !unsigned {
				data, found = []byte("signed"), true
			}
		}
		if !ok || !found {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return &Updater{Base: srv.URL, Client: srv.Client(), GOOS: "linux", GOARCH: "amd64", Verify: acceptSigned}
}

// acceptSigned stands in for VerifySigstore: it accepts the bundle "signed".
func acceptSigned(_ context.Context, _, bundle []byte, _ string) error {
	if string(bundle) != "signed" {
		return errors.New("bad signature")
	}
	return nil
}

func tarGz(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range []struct {
		name string
		data []byte
	}{{"LICENSE", []byte("license")}, {name, content}} {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.data)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write(f.data)
	}
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

func sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func oldBinary(t *testing.T) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "seniorkit")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	return exe
}

func TestLatest(t *testing.T) {
	u := release(t, "v0.2.0", nil)
	if v, err := u.Latest(context.Background()); err != nil || v != "v0.2.0" {
		t.Fatalf("Latest = %q, %v", v, err)
	}
	u = release(t, "", nil)
	if _, err := u.Latest(context.Background()); err == nil || !strings.Contains(err.Error(), "no seniorkit release") {
		t.Fatalf("no release: %v", err)
	}
}

func TestInstall(t *testing.T) {
	archive := tarGz(t, "seniorkit", []byte("new binary"))
	name := "seniorkit_0.2.0_linux_amd64.tar.gz"
	u := release(t, "v0.2.0", map[string][]byte{
		name:            archive,
		"checksums.txt": []byte(sum([]byte("other")) + "  seniorkit_0.2.0_darwin_arm64.tar.gz\n" + sum(archive) + "  " + name + "\n"),
	})
	exe := oldBinary(t)
	res, err := u.Install(context.Background(), "v0.2.0", exe)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "new binary" || res.Archive != name {
		t.Fatalf("binary %q, result %+v", got, res)
	}
	// Windows has no executable bit: os.Stat reports 0666 for any file.
	if info, _ := os.Stat(exe); runtime.GOOS != "windows" && info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("not executable: %v", info.Mode())
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), ".seniorkit-new-*")); len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}
}

func TestInstallRefusesBadDownloads(t *testing.T) {
	archive := tarGz(t, "seniorkit", []byte("new binary"))
	other := tarGz(t, "other", nil)
	name := "seniorkit_0.2.0_linux_amd64.tar.gz"
	for _, tc := range []struct {
		name  string
		files map[string][]byte
		want  string
	}{
		{"tampered", map[string][]byte{name: archive, "checksums.txt": []byte(sum([]byte("x")) + "  " + name + "\n")}, "checksum mismatch"},
		{"not listed", map[string][]byte{name: archive, "checksums.txt": []byte(sum(archive) + "  other.tar.gz\n")}, "not listed"},
		{"no checksums", map[string][]byte{name: archive}, "HTTP 404"},
		{"bad signature", map[string][]byte{name: archive, "checksums.txt": []byte(sum(archive) + "  " + name + "\n"), "checksums.txt.sigstore.json": []byte("forged")}, "signature could not be verified"},
		{"unsigned", map[string][]byte{name: archive, "checksums.txt": []byte(sum(archive) + "  " + name + "\n"), "unsigned": nil}, "HTTP 404"},
		{"no binary", map[string][]byte{name: other, "checksums.txt": []byte(sum(other) + "  " + name + "\n")}, "no seniorkit binary"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := release(t, "v0.2.0", tc.files)
			exe := oldBinary(t)
			if _, err := u.Install(context.Background(), "v0.2.0", exe); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if got, _ := os.ReadFile(exe); string(got) != "old" {
				t.Fatalf("binary replaced after a failed check: %q", got)
			}
		})
	}
}

func TestInstallWindows(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("seniorkit.exe")
	_, _ = w.Write([]byte("new exe"))
	_ = zw.Close()
	name := "seniorkit_0.2.0_windows_amd64.zip"
	u := release(t, "v0.2.0", map[string][]byte{name: buf.Bytes(), "checksums.txt": []byte(sum(buf.Bytes()) + "  " + name + "\n")})
	u.GOOS = "windows"
	exe := oldBinary(t)
	if _, err := u.Install(context.Background(), "v0.2.0", exe); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "new exe" {
		t.Fatalf("binary %q", got)
	}
	if old, _ := os.ReadFile(exe + ".old"); string(old) != "old" {
		t.Fatalf("old binary not kept aside: %q", old)
	}
}

func TestInstallNeedsVerifier(t *testing.T) {
	archive := tarGz(t, "seniorkit", []byte("new binary"))
	name := "seniorkit_0.2.0_linux_amd64.tar.gz"
	u := release(t, "v0.2.0", map[string][]byte{name: archive, "checksums.txt": []byte(sum(archive) + "  " + name + "\n")})
	u.Verify = nil
	exe := oldBinary(t)
	if _, err := u.Install(context.Background(), "v0.2.0", exe); err == nil || !strings.Contains(err.Error(), "no signature verifier") {
		t.Fatalf("err = %v", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "old" {
		t.Fatal("installed without a verifier")
	}
}

func TestVerifySigstoreRejectsJunk(t *testing.T) {
	if err := VerifySigstore(context.Background(), []byte("sums"), []byte("not a bundle"), "v0.1.0"); err == nil {
		t.Fatal("junk bundle accepted")
	}
}

func TestInstallUnsupportedSystem(t *testing.T) {
	u := &Updater{GOOS: "freebsd", GOARCH: "amd64"}
	if _, err := u.Install(context.Background(), "v0.2.0", oldBinary(t)); err == nil || !strings.Contains(err.Error(), "go install") {
		t.Fatalf("err = %v", err)
	}
}

func TestVersions(t *testing.T) {
	for in, want := range map[string]string{"0.1.0": "v0.1.0", "v1.2.3": "v1.2.3", "v1.0.0-rc.1": "v1.0.0-rc.1"} {
		if got, err := Normalize(in); err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "latest", "v1", "../v1.0.0", "v1.0.0/x"} {
		if _, err := Normalize(bad); err == nil {
			t.Errorf("Normalize(%q) accepted", bad)
		}
	}
	if !Newer("0.1.0", "v0.2.0") || Newer("0.2.0", "v0.2.0") || Newer("v0.3.0", "v0.2.0") || !Newer("dev", "v0.1.0") {
		t.Fatal("Newer")
	}
}

func TestManaged(t *testing.T) {
	if Managed("/opt/homebrew/Caskroom/seniorkit/0.1.0/seniorkit") == "" || Managed("/home/linuxbrew/.linuxbrew/bin/seniorkit") == "" {
		t.Fatal("Homebrew install not detected")
	}
	if got := Managed(filepath.Join(t.TempDir(), "seniorkit")); got != "" {
		t.Fatalf("plain install reported as managed: %q", got)
	}
}
