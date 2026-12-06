package fetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoteURL(t *testing.T) {
	for _, ok := range []string{"https://github.com/owner/repo", "https://GitHub.com/o/r", "https://my-host.xn--p1ai/x", "https://[2606:4700::1111]/x", "https://github.com#%22", "https://github.com?q=%41", "https://raw.githubusercontent.com/o/r/main/SKILL.md", "https://8.8.8.8/x"} {
		if _, err := RemoteURL(ok); err != nil {
			t.Errorf("RemoteURL(%q): %v", ok, err)
		}
	}
	for _, bad := range []string{
		"", "-x", "--upload-pack=touch", "http://github.com/o/r", "ssh://github.com/o/r", "file:///etc/passwd", "git@github.com:o/r.git",
		"https://user:pw@github.com/o/r", "https://localhost/x", "https://app.localhost/x", "https://127.0.0.1/x", "https://[::1]/x",
		"https://10.0.0.5/x", "https://192.168.1.1/x", "https://169.254.169.254/latest", "https://0.0.0.0/x", "https://github.com/o/r x",
		"https://100.64.0.1/x", "https://192.0.0.8/x", "https://198.18.0.1/x", "https://224.0.0.1/x", "https://240.0.0.1/x",
		"https://255.255.255.255/x", "https://[fd00::1]/x", "https://[fe80::1]/x", "https://[ff02::1]/x",
		"https://[::ffff:127.0.0.1]/x", "https://[::ffff:10.0.0.1]/x", "https://[64:ff9b::a9fe:a9fe]/x", "https://[::]/x",
		"https://2130706433/x", "https://0x7f.0.0.1/x", "https://127.1/x", "https://0x7f.0.0.0x1/x", "https://017700000001/x",
		"https://github.com./o/r", "https://gith%75b.com/o/r", "https://gíthub.com/o/r", "https://github/o/r", "https://a_b.example.com/x",
		"https://[::7f00:1]/x", "https://[64:ff9b:1::a00:1]/x", "https://[2002:7f00:1::]/x", "https://[2001:0:4136:e378:8000:63bf:3fff:fdd2]/x",
		"https://[100::1]/x", "https://[fe80::1%25en0]/x",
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

func TestRemoteURLLowercasesHost(t *testing.T) {
	u, err := RemoteURL("https://GitHub.COM/Owner/Repo")
	if err != nil || u.String() != "https://github.com/Owner/Repo" {
		t.Fatalf("%v, %v", u, err)
	}
}

func TestPublicAddr(t *testing.T) {
	for _, ok := range []string{"8.8.8.8", "1.1.1.1", "2606:4700::1111", "64:ff9b::808:808", "::ffff:8.8.8.8"} {
		if !publicAddr(netip.MustParseAddr(ok)) {
			t.Errorf("%s refused", ok)
		}
	}
}

func TestGitAtLeast(t *testing.T) {
	for v, want := range map[string]bool{
		"git version 2.54.0 (Apple Git-157)": true, "git version 2.37.0": true, "git version 3.0": true,
		"git version 2.36.6": false, "git version 1.99.9": false, "": false, "git version x.y": false,
	} {
		if got := gitAtLeast(v, 2, 37); got != want {
			t.Errorf("gitAtLeast(%q) = %v", v, got)
		}
	}
}

// fakeLookup makes host names resolve to addrs.
func fakeLookup(t *testing.T, addrs ...string) {
	t.Helper()
	orig := lookupHost
	lookupHost = func(context.Context, string, string) ([]netip.Addr, error) {
		var out []netip.Addr
		for _, a := range addrs {
			out = append(out, netip.MustParseAddr(a))
		}
		return out, nil
	}
	t.Cleanup(func() { lookupHost = orig })
}

func TestPinHost(t *testing.T) {
	u, _ := url.Parse("https://github.com/o/r")
	fakeLookup(t, "140.82.121.4", "2606:50c0::1")
	if pin, err := pinHost(context.Background(), u); err != nil || pin != "github.com:443:140.82.121.4" {
		t.Fatalf("pin = %q, %v", pin, err)
	}
	fakeLookup(t, "2606:50c0::1")
	u2, _ := url.Parse("https://github.com:8443/o/r")
	if pin, err := pinHost(context.Background(), u2); err != nil || pin != "github.com:8443:[2606:50c0::1]" {
		t.Fatalf("pin = %q, %v", pin, err)
	}
	u3, _ := url.Parse("https://8.8.8.8/o/r")
	if pin, err := pinHost(context.Background(), u3); err != nil || pin != "" {
		t.Fatalf("IP literal: pin = %q, %v", pin, err)
	}
}

// A public-looking name that resolves to a private or metadata address,
// even as one of several, is refused before git runs.
func TestRepoRefusesNonPublicResolution(t *testing.T) {
	for _, addrs := range [][]string{{"10.0.0.5"}, {"140.82.121.4", "169.254.169.254"}, {"::1"}} {
		fakeLookup(t, addrs...)
		if _, err := Repo(context.Background(), "https://evil.example/o/r", ""); err == nil || !strings.Contains(err.Error(), "not public") {
			t.Errorf("%v: err = %v", addrs, err)
		}
	}
}
