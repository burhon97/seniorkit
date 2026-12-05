package fetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoteURL(t *testing.T) {
	for _, ok := range []string{"https://github.com/owner/repo", "https://raw.githubusercontent.com/o/r/main/SKILL.md", "https://8.8.8.8/x"} {
		if _, err := RemoteURL(ok); err != nil {
			t.Errorf("RemoteURL(%q): %v", ok, err)
		}
	}
	for _, bad := range []string{
		"", "-x", "--upload-pack=touch", "http://github.com/o/r", "ssh://github.com/o/r", "file:///etc/passwd", "git@github.com:o/r.git",
		"https://user:pw@github.com/o/r", "https://localhost/x", "https://app.localhost/x", "https://127.0.0.1/x", "https://[::1]/x",
		"https://10.0.0.5/x", "https://192.168.1.1/x", "https://169.254.169.254/latest", "https://0.0.0.0/x", "https://github.com/o/r x",
	} {
		if _, err := RemoteURL(bad); err == nil {
			t.Errorf("RemoteURL(%q) accepted", bad)
		}
	}
}

func TestLocalURL(t *testing.T) {
	for _, ok := range []string{"http://localhost:3000/api", "http://127.0.0.1:8080", "https://[::1]:8443/x", "http://LOCALHOST/"} {
		if _, err := LocalURL(ok); err != nil {
			t.Errorf("LocalURL(%q): %v", ok, err)
		}
	}
	for _, bad := range []string{"https://github.com/", "http://10.0.0.1/", "http://localhost.evil.com/", "ftp://localhost/", "http://user@localhost/"} {
		if _, err := LocalURL(bad); err == nil {
			t.Errorf("LocalURL(%q) accepted", bad)
		}
	}
}

func TestRepoRefusesBadInput(t *testing.T) {
	for _, tc := range []struct{ url, ref, want string }{
		{"http://github.com/o/r", "", "only https"},
		{"https://github.com/o/r", "--upload-pack=touch", "not a branch or tag"},
		{"https://github.com/o/r", "-b", "not a branch or tag"},
		{"https://github.com/o/r", "a/../b", "not a branch or tag"},
	} {
		if _, err := Repo(context.Background(), tc.url, tc.ref); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Repo(%q, %q) = %v, want %q", tc.url, tc.ref, err, tc.want)
		}
	}
}

// allowTestServer lets RemoteURL accept the loopback test server.
func allowTestServer(t *testing.T) {
	t.Helper()
	orig := remoteHostOK
	remoteHostOK = func(string) bool { return true }
	t.Cleanup(func() { remoteHostOK = orig })
}

func TestFile(t *testing.T) {
	allowTestServer(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/skills/SKILL.md", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("# Skill\n")) })
	mux.HandleFunc("/big", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(make([]byte, MaxFile+1)) })
	mux.HandleFunc("/to-http", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/x", http.StatusFound)
	})
	mux.HandleFunc("/missing", http.NotFound)
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)

	res, err := File(context.Background(), srv.Client(), srv.URL+"/skills/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(res.Path); string(got) != "# Skill\n" || filepath.Base(res.Path) != "SKILL.md" || filepath.Dir(res.Path) != res.Dir {
		t.Fatalf("result %+v, content %q", res, got)
	}
	if !strings.HasPrefix(res.Dir, os.TempDir()) && !strings.HasPrefix(res.Dir, filepath.Clean(os.TempDir())) {
		t.Fatalf("not in the temporary folder: %s", res.Dir)
	}
	for path, want := range map[string]string{"/big": "larger than", "/to-http": "only https", "/missing": "HTTP 404"} {
		if _, err := File(context.Background(), srv.Client(), srv.URL+path); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", path, err, want)
		}
	}
}

func TestFileName(t *testing.T) {
	for in, want := range map[string]string{"/o/r/main/SKILL.md": "SKILL.md", "/": "download", "/..": "download", "/a/b c;rm.md": "b_c_rm.md", "": "download"} {
		if got := fileName(in); got != want {
			t.Errorf("fileName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLocal(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		buf := new(strings.Builder)
		_, _ = buf.WriteString(r.Method + " " + r.Header.Get("X-Test") + " ")
		data := make([]byte, 64)
		n, _ := r.Body.Read(data)
		_, _ = buf.Write(data[:n])
		w.Header().Set("X-Seen", "yes")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(buf.String()))
	})
	mux.HandleFunc("/away", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.com/", http.StatusFound)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	resp, err := Local(context.Background(), LocalRequest{Method: "post", URL: srv.URL + "/echo", Headers: []string{"X-Test: 1"}, Body: "@/etc/passwd"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != http.StatusCreated || resp.Body != "POST 1 @/etc/passwd" || resp.Headers["X-Seen"] != "yes" {
		t.Fatalf("response %+v", resp)
	}
	if _, err := Local(context.Background(), LocalRequest{URL: srv.URL + "/away"}); err == nil || !strings.Contains(err.Error(), "only reaches this computer") {
		t.Fatalf("redirect off this computer: %v", err)
	}
	for _, r := range []LocalRequest{{URL: "https://example.com/"}, {URL: srv.URL, Method: "GET X"}, {URL: srv.URL, Headers: []string{"no colon"}}} {
		if _, err := Local(context.Background(), r); err == nil {
			t.Errorf("Local(%+v) accepted", r)
		}
	}
}

// RemoteClient checks the address it connects to, so a public-looking host
// name that resolves to this computer or a private network is refused.
func TestRemoteClientRefusesNonPublicAddresses(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("x")) }))
	t.Cleanup(srv.Close)
	resp, err := RemoteClient().Get(srv.URL)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("connected to a loopback address")
	}
	if !strings.Contains(err.Error(), "not public") {
		t.Fatalf("err = %v", err)
	}
}
