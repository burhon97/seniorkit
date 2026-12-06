package command

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// seniorkit fetch refuses option mixes that would widen what it does, and
// URLs that are not public https (or, with --local, not on this computer).
func TestFetchRefuses(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"fetch", "--repo", "--local", "http://localhost/"}, "cannot be combined"},
		{[]string{"fetch", "-d", "@.env", "https://example.com/"}, "for --local only"},
		{[]string{"fetch", "-H", "X: 1", "--repo", "https://github.com/o/r"}, "for --local only"},
		{[]string{"fetch", "--ref", "main", "https://example.com/x"}, "--ref is for --repo only"},
		{[]string{"fetch", "--repo", "http://github.com/o/r"}, "only https"},
		{[]string{"fetch", "https://127.0.0.1/x"}, "only public hosts"},
		{[]string{"fetch", "--local", "https://example.com/"}, "only reaches this computer"},
	} {
		out, err := execute(t, "", tc.args...)
		if exitCode(err) != ExitFailure || !strings.Contains(out+errString(err), tc.want) {
			t.Errorf("%v: exit %d, want %q\n%s%v", tc.args, exitCode(err), tc.want, out, err)
		}
	}
}

func TestFetchLocal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte(r.Method + " ok"))
	}))
	t.Cleanup(srv.Close)
	out, err := execute(t, "", "fetch", "--local", "-X", "DELETE", srv.URL+"/x")
	if err != nil || !strings.HasPrefix(out, "HTTP 418\n") || !strings.Contains(out, "DELETE ok") {
		t.Fatalf("%v\n%s", err, out)
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// Options after the URL are not options: a command line approved by its
// start (seniorkit fetch https:…) cannot turn into a --local request.
func TestFetchRefusesOptionsAfterURL(t *testing.T) {
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	t.Cleanup(srv.Close)
	for _, args := range [][]string{
		{"fetch", srv.URL, "--local"},
		{"fetch", srv.URL + "/x", "--local", "-X", "POST", "-d", "x"},
		{"fetch", "--repo", "https://github.com/o/r", "--upload-pack=touch"},
	} {
		if _, err := execute(t, "", args...); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	if hit {
		t.Fatal("a request reached the local server")
	}
}
