// Package fetch downloads what an AI command needs to read, and nothing
// more: a git repository or one file from a public https URL into a new
// temporary folder, or one request to a server on this computer. It exists
// so the plugin commands can pre-approve `seniorkit fetch` instead of
// `git clone` and `curl`, whose other options run commands
// (--upload-pack) or send files out (--data-binary @.env).
package fetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// MaxFile bounds a downloaded file.
	MaxFile = 20 << 20
	// MaxLocalBody bounds the response body printed for a local request.
	MaxLocalBody = 1 << 20
	// cloneTimeout bounds a clone.
	cloneTimeout = 5 * time.Minute
	// fileTimeout bounds a file download.
	fileTimeout = 2 * time.Minute
)

// Result is where a download went.
type Result struct {
	// Dir is the new temporary folder that holds the download.
	Dir string `json:"dir"`
	// Path is the clone (Dir/src) or the downloaded file.
	Path string `json:"path"`
	// Commit is the cloned commit; empty for a file.
	Commit string `json:"commit,omitempty"`
}

// RemoteURL checks that raw is a public https URL: no credentials, no
// loopback or private address, nothing that could be read as an option.
func RemoteURL(raw string) (*url.URL, error) {
	u, err := parse(raw)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "https" {
		return nil, fmt.Errorf("%s: only https URLs can be downloaded", raw)
	}
	if !remoteHostOK(u.Hostname()) {
		return nil, fmt.Errorf("%s: only public hosts can be downloaded from (use --local for a server on this computer)", raw)
	}
	// One spelling of the host for every reader: Go's resolver, the pin
	// handed to git, and curl's own parse of the URL must agree.
	u.Host = strings.ToLower(u.Host)
	if _, err := netip.ParseAddr(u.Hostname()); err != nil && !canonicalName(u.Hostname()) {
		return nil, fmt.Errorf("%s: write the host as a plain lowercase name such as github.com", raw)
	}
	rest := raw[strings.Index(raw, "://")+3:]
	if auth := rest[:strings.IndexAny(rest+"/", "/?#")]; strings.Contains(auth, "%") {
		return nil, fmt.Errorf("%s: percent-encoded hosts are refused", raw)
	}
	return u, nil
}

var (
	labelRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	tldRe   = regexp.MustCompile(`^([a-z]{2,63}|xn--[a-z0-9-]{1,59})$`)
)

// canonicalName reports whether host is a DNS name in plain form: ASCII
// labels, no trailing dot, and a top-level label of letters, so no
// resolver can read it as a numeric address (2130706433, 0x7f.1, 127.1).
func canonicalName(host string) bool {
	labels := strings.Split(host, ".")
	if len(host) > 253 || len(labels) < 2 || !tldRe.MatchString(labels[len(labels)-1]) {
		return false
	}
	for _, l := range labels {
		if !labelRe.MatchString(l) {
			return false
		}
	}
	return true
}

// LocalURL checks that raw is an http(s) URL of a server on this computer.
func LocalURL(raw string) (*url.URL, error) {
	u, err := parse(raw)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("%s: want an http:// or https:// URL", raw)
	}
	if !loopbackName(u.Hostname()) {
		return nil, fmt.Errorf("%s: --local only reaches this computer (localhost, 127.0.0.1, or [::1])", raw)
	}
	return u, nil
}

func parse(raw string) (*url.URL, error) {
	if raw == "" || strings.HasPrefix(raw, "-") || strings.ContainsFunc(raw, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
		return nil, fmt.Errorf("%q is not a URL", raw)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("%q is not a URL", raw)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%s: URLs with a user name or password are refused", u.Redacted())
	}
	return u, nil
}

func loopbackName(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// remoteHostOK is public; tests replace it to reach a local test server.
var remoteHostOK = public

// RemoteClient is an http.Client for File whose connections may only reach
// public addresses, whatever a host name resolves to.
func RemoteClient() *http.Client {
	dialer := &net.Dialer{Timeout: 30 * time.Second}
	return &http.Client{Transport: &http.Transport{
		Proxy: nil, // direct, so the address checked is the server's, not a proxy's
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			conn, err := dialer.DialContext(ctx, network, addr)
			if err != nil {
				return nil, err
			}
			if tcp, ok := conn.RemoteAddr().(*net.TCPAddr); !ok || !remoteHostOK(tcp.IP.String()) {
				_ = conn.Close()
				return nil, fmt.Errorf("%s resolves to an address that is not public", addr)
			}
			return conn, nil
		},
		TLSHandshakeTimeout: 30 * time.Second,
	}}
}

// public reports whether host may be downloaded from: a name (its
// addresses are checked when connecting), or an IP address outside every
// special-use range in nonPublic.
func public(host string) bool {
	if host == "" || loopbackName(host) || strings.HasSuffix(strings.ToLower(host), ".localhost") {
		return false
	}
	addr, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(host, "["), "]"))
	if err != nil {
		return !strings.ContainsAny(host, ":%") // a name; not a malformed address
	}
	return addr.Zone() == "" && publicAddr(addr)
}

// nonPublic lists the address ranges a download may not reach: this
// computer, private and shared (carrier NAT) networks, link-local (cloud
// metadata), IETF special use, benchmarking, documentation, multicast, and
// reserved.
var nonPublic = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
		"192.0.0.0/24", "192.0.2.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24",
		"224.0.0.0/4", "240.0.0.0/4",
		// IPv6: unspecified, loopback and IPv4-compatible (::/96), local-use
		// NAT64, discard-only, IETF protocol assignments (Teredo included),
		// documentation, 6to4, link-local, site-local, unique local, multicast.
		"::/96", "64:ff9b:1::/48", "100::/64", "2001::/23", "2001:db8::/32", "2002::/16",
		"fe80::/10", "fec0::/10", "fc00::/7", "ff00::/8",
	} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// nat64 is the well-known NAT64 prefix; the IPv4 address in its last 32
// bits is what a connection reaches.
var nat64 = netip.MustParsePrefix("64:ff9b::/96")

func publicAddr(addr netip.Addr) bool {
	addr = addr.WithZone("").Unmap()
	if nat64.Contains(addr) {
		b := addr.As16()
		addr = netip.AddrFrom4([4]byte(b[12:]))
	}
	if !addr.IsValid() {
		return false
	}
	for _, p := range nonPublic {
		if p.Contains(addr) {
			return false
		}
	}
	return true
}

var refRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)

// Repo clones the repository at raw (one commit, ref or the default
// branch) into a new temporary folder, as Dir/src. The clone runs no hooks
// and no templates, makes no symlinks, fetches no submodules or LFS files,
// and speaks https only.
func Repo(ctx context.Context, raw, ref string) (Result, error) {
	u, err := RemoteURL(raw)
	if err != nil {
		return Result{}, err
	}
	if ref != "" && (!refRe.MatchString(ref) || strings.Contains(ref, "..")) {
		return Result{}, fmt.Errorf("%q is not a branch or tag name", ref)
	}
	if err := gitSupportsPinning(ctx); err != nil {
		return Result{}, err
	}
	dir, err := os.MkdirTemp("", "seniorkit-fetch-")
	if err != nil {
		return Result{}, err
	}
	noHooks := filepath.Join(dir, "no-hooks")
	if err := os.Mkdir(noHooks, 0o700); err != nil {
		return Result{}, err
	}
	src := filepath.Join(dir, "src")
	ctx, cancel := context.WithTimeout(ctx, cloneTimeout)
	defer cancel()
	pin, err := pinHost(ctx, u)
	if err != nil {
		_ = os.RemoveAll(dir)
		return Result{}, err
	}
	// Connect only to the address checked above (git would resolve the name
	// again), follow no redirects, and use no proxy, as RemoteClient does.
	args := []string{"-c", "http.followRedirects=false", "-c", "http.proxy="}
	if pin != "" {
		args = append(args, "-c", "http.curloptResolve="+pin)
	}
	args = append(args, "clone", "--depth", "1", "--no-tags", "--single-branch", "--template=", "--quiet")
	if ref != "" {
		args = append(args, "--branch="+ref)
	}
	if pin != "" && !strings.HasPrefix(u.String(), "https://"+u.Host+"/") && u.String() != "https://"+u.Host {
		_ = os.RemoveAll(dir)
		return Result{}, fmt.Errorf("%s: cannot pin the host", raw)
	}
	args = append(args, "--", u.String(), src)
	if _, err := gitSafe(ctx, noHooks, "", args...); err != nil {
		_ = os.RemoveAll(dir)
		return Result{}, err
	}
	commit, err := gitSafe(ctx, noHooks, src, "rev-parse", "HEAD")
	if err != nil {
		return Result{}, err
	}
	return Result{Dir: dir, Path: src, Commit: commit}, nil
}

// lookupHost resolves a host name; tests replace it.
var lookupHost = net.DefaultResolver.LookupNetIP

// pinHost resolves u's host, requires every address to be public, and
// returns the host:port:address entry that makes git connect to the first
// one. It returns "" for an IP address, which RemoteURL has checked.
func pinHost(ctx context.Context, u *url.URL) (string, error) {
	host := u.Hostname()
	if _, err := netip.ParseAddr(host); err == nil {
		return "", nil
	}
	addrs, err := lookupHost(ctx, "ip", host)
	if err != nil {
		return "", fmt.Errorf("%s: %w", host, err)
	}
	if len(addrs) == 0 {
		return "", fmt.Errorf("%s: no address found", host)
	}
	for _, a := range addrs {
		if !remoteHostOK(a.Unmap().String()) {
			return "", fmt.Errorf("%s resolves to %s, an address that is not public", host, a)
		}
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	ip := addrs[0].Unmap()
	if ip.Is6() {
		return host + ":" + port + ":[" + ip.String() + "]", nil
	}
	return host + ":" + port + ":" + ip.String(), nil
}

// gitSupportsPinning requires git 2.37 or later, the first with
// http.curloptResolve; older versions would ignore it and resolve the host
// name again.
func gitSupportsPinning(ctx context.Context) error {
	out, err := exec.CommandContext(ctx, "git", "version").Output()
	if err != nil {
		return fmt.Errorf("git: %w", err)
	}
	if !gitAtLeast(string(out), 2, 37) {
		return fmt.Errorf("seniorkit fetch --repo needs git 2.37 or later; found %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// gitAtLeast reports whether the output of git version names major.minor
// or later.
func gitAtLeast(version string, major, minor int) bool {
	f := strings.Fields(version)
	if len(f) < 3 {
		return false
	}
	parts := strings.SplitN(f[2], ".", 3)
	if len(parts) < 2 {
		return false
	}
	ma, err1 := strconv.Atoi(parts[0])
	mi, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return false
	}
	return ma > major || ma == major && mi >= minor
}

// gitSafe runs git with the settings that keep a download inert.
func gitSafe(ctx context.Context, noHooks, dir string, args ...string) (string, error) {
	base := []string{
		"-c", "protocol.allow=never", "-c", "protocol.https.allow=always",
		"-c", "core.hooksPath=" + noHooks, "-c", "core.fsmonitor=false", "-c", "core.symlinks=false",
		"-c", "submodule.recurse=false", "-c", "credential.helper=",
	}
	cmd := exec.CommandContext(ctx, "git", append(base, args...)...) //nolint:gosec // G204: git with fixed options and a checked URL
	cmd.Dir = dir
	cmd.Env = append(withoutProxy(os.Environ()), "GIT_TERMINAL_PROMPT=0", "GIT_LFS_SKIP_SMUDGE=1", "GIT_ASKPASS=", "SSH_ASKPASS=")
	out, err := cmd.CombinedOutput()
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("git %s: timed out", args[0])
		}
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// File downloads the file at raw into a new temporary folder. Redirects
// must stay on public https URLs, and a file over MaxFile is refused.
func File(ctx context.Context, client *http.Client, raw string) (Result, error) {
	u, err := RemoteURL(raw)
	if err != nil {
		return Result{}, err
	}
	c := *client
	if c.Timeout == 0 {
		c.Timeout = fileTimeout
	}
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		_, err := RemoteURL(req.URL.String())
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Result{}, err
	}
	resp, err := c.Do(req) //nolint:gosec // G704: a checked public https URL, the purpose of this command
	if err != nil {
		return Result{}, fmt.Errorf("download %s: %w", u.Redacted(), err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return Result{}, fmt.Errorf("download %s: HTTP %d", u.Redacted(), resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxFile+1))
	if err != nil {
		return Result{}, fmt.Errorf("download %s: %w", u.Redacted(), err)
	}
	if len(data) > MaxFile {
		return Result{}, fmt.Errorf("download %s: larger than %d MB", u.Redacted(), MaxFile>>20)
	}
	dir, err := os.MkdirTemp("", "seniorkit-fetch-")
	if err != nil {
		return Result{}, err
	}
	p := filepath.Join(dir, fileName(u.Path))
	if err := os.WriteFile(p, data, 0o600); err != nil {
		return Result{}, err
	}
	return Result{Dir: dir, Path: p}, nil
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// fileName names a download after the URL's last path element, with only
// safe characters.
func fileName(urlPath string) string {
	name := unsafeName.ReplaceAllString(path.Base(urlPath), "_")
	if strings.Trim(name, "._") == "" {
		return "download"
	}
	return name
}

// LocalRequest is one request to a server on this computer.
type LocalRequest struct {
	Method  string
	URL     string
	Headers []string // "Name: value"
	Body    string   // sent as is: there is no @file form
	Timeout time.Duration
}

// LocalResponse is what the server answered.
type LocalResponse struct {
	Status    int               `json:"status"`
	Headers   map[string]string `json:"headers"`
	Body      string            `json:"body"`
	Truncated bool              `json:"truncated,omitempty"`
}

var methodRe = regexp.MustCompile(`^[A-Z]+$`)

// Local sends r to a loopback server. The connection may only reach a
// loopback address, whatever a host name resolves to, and redirects must
// stay on this computer.
func Local(ctx context.Context, r LocalRequest) (LocalResponse, error) {
	u, err := LocalURL(r.URL)
	if err != nil {
		return LocalResponse{}, err
	}
	method := strings.ToUpper(r.Method)
	if method == "" {
		method = http.MethodGet
	}
	if !methodRe.MatchString(method) {
		return LocalResponse{}, fmt.Errorf("%q is not an HTTP method", r.Method)
	}
	var body io.Reader
	if r.Body != "" {
		body = strings.NewReader(r.Body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return LocalResponse{}, err
	}
	for _, h := range r.Headers {
		name, value, ok := strings.Cut(h, ":")
		if !ok || strings.TrimSpace(name) == "" {
			return LocalResponse{}, fmt.Errorf("header %q: want \"Name: value\"", h)
		}
		req.Header.Add(strings.TrimSpace(name), strings.TrimSpace(value))
	}
	timeout := r.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	dialer := &net.Dialer{Timeout: timeout}
	client := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy: nil, // never through a proxy: the request stays on this computer
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				conn, err := dialer.DialContext(ctx, network, addr)
				if err != nil {
					return nil, err
				}
				if ip, ok := conn.RemoteAddr().(*net.TCPAddr); !ok || !ip.IP.IsLoopback() {
					_ = conn.Close()
					return nil, fmt.Errorf("%s is not on this computer", addr)
				}
				return conn, nil
			},
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			_, err := LocalURL(req.URL.String())
			return err
		},
	}
	resp, err := client.Do(req) //nolint:gosec // G704: a loopback URL, checked again when connecting
	if err != nil {
		return LocalResponse{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxLocalBody+1))
	if err != nil {
		return LocalResponse{}, err
	}
	out := LocalResponse{Status: resp.StatusCode, Headers: map[string]string{}}
	for k, v := range resp.Header {
		out.Headers[k] = strings.Join(v, ", ")
	}
	if len(data) > MaxLocalBody {
		data, out.Truncated = data[:MaxLocalBody], true
	}
	out.Body = string(data)
	return out, nil
}

// withoutProxy drops the proxy variables curl reads, so git connects to
// the pinned address itself rather than asking a proxy to.
func withoutProxy(env []string) []string {
	out := env[:0:0]
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		switch strings.ToLower(name) {
		case "http_proxy", "https_proxy", "all_proxy", "no_proxy":
			continue
		}
		out = append(out, kv)
	}
	return out
}
