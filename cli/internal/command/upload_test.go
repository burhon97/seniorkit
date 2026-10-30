package command

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/credentials"
	"github.com/burhon97/senior-kit/cli/internal/state"
)

var testKey = "sk_live_" + strings.Repeat("A1b2", 10) + "xyz"

func withCredentials(t *testing.T, url string) {
	t.Helper()
	dir := t.TempDir()
	orig := credentialStore
	credentialStore = func() (*credentials.Store, error) { return credentials.At(dir), nil }
	t.Cleanup(func() { credentialStore = orig })
	t.Setenv(credentials.EnvKey, "")
	t.Setenv(credentials.EnvURL, "")
	if url != "" {
		if _, err := credentials.At(dir).Save(url, testKey); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLogin(t *testing.T) {
	withCredentials(t, "")
	out, err := execute(t, testKey+"\n", "login", "--api-url", "https://api.example.test")
	if err != nil || !strings.Contains(out, "Saved the API key for https://api.example.test") {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, args := range [][]string{
		{"login", "--api-url", "http://api.example.test"},
		{"login"},
	} {
		if _, err := execute(t, testKey+"\n", args...); exitCode(err) != ExitFailure {
			t.Errorf("%v accepted", args)
		}
	}
	if _, err := execute(t, "ghp_notakey\n", "login", "--api-url", "https://api.example.test"); err == nil || !strings.Contains(err.Error(), "not a SeniorKit API key") {
		t.Fatalf("got %v", err)
	}
	if out, err := execute(t, "", "logout"); err != nil || !strings.Contains(out, "Logged out") {
		t.Fatalf("%v %s", err, out)
	}
}

func TestAuditUpload(t *testing.T) {
	var calls atomic.Int32
	var last map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &last)
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"rep-1","score":44}`)
	}))
	defer srv.Close()
	withCredentials(t, srv.URL)
	dir := t.TempDir()
	copyDir(t, vulnFixture, dir)

	// Without a terminal and without --yes nothing is sent (exit 3).
	out, err := execute(t, "", "audit", "--dir", dir, "--upload")
	if exitCode(err) != ExitPending || calls.Load() != 0 || !strings.Contains(out, "No source code") {
		t.Fatalf("exit %d, calls %d\n%s", exitCode(err), calls.Load(), out)
	}

	out, err = execute(t, "", "audit", "--dir", dir, "--upload", "--yes", "--project-name", "demo")
	if err != nil || calls.Load() != 1 || !strings.Contains(out, "Uploaded report rep-1") {
		t.Fatalf("%v calls %d\n%s", err, calls.Load(), out)
	}
	st, _ := state.Load(dir)
	if st.ProjectID == "" || last["projectId"] != st.ProjectID || last["projectName"] != "demo" {
		t.Fatalf("project id not kept: state %q, sent %v", st.ProjectID, last["projectId"])
	}
	first := st.ProjectID
	if _, err := execute(t, "", "audit", "--dir", dir, "--upload", "--yes", "--format", "json"); err != nil {
		t.Fatal(err)
	}
	if last["projectId"] != first {
		t.Fatal("second upload used another project id")
	}

	out, err = execute(t, "", "audit", "--dir", dir, "--print-payload", "--redact-paths")
	if err != nil || calls.Load() != 2 || !strings.Contains(out, `"redacted/`) || strings.Contains(out, "admin.go") {
		t.Fatalf("print-payload sent or leaked: calls %d\n%s", calls.Load(), out)
	}
}

func TestAuditUploadNeedsLogin(t *testing.T) {
	withCredentials(t, "")
	_, err := execute(t, "", "audit", "--dir", vulnFixture, "--upload", "--yes")
	if exitCode(err) != ExitFailure || !strings.Contains(err.Error(), "seniorkit login") {
		t.Fatalf("got %v", err)
	}
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o750)
		}
		data, err := os.ReadFile(p) //nolint:gosec // test fixture
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), data, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
}
