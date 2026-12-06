package fetch

import (
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

// FuzzRemoteURL feeds arbitrary strings to the URL check. Whatever it
// accepts is https without user info, names its host in one form (a plain
// lowercase DNS name or a public IP address) that reads back the same from
// the URL git and the HTTP client are given, and cannot be read as an
// option.
func FuzzRemoteURL(f *testing.F) {
	for _, s := range []string{
		"https://github.com/o/r", "https://raw.githubusercontent.com/o/r/main/SKILL.md", "https://8.8.8.8/x",
		"https://[2606:4700::1111]/x", "https://GitHub.com/o/r", "https://github.com./o/r", "https://127.1/x",
		"https://2130706433/x", "https://[::ffff:127.0.0.1]/x", "https://[64:ff9b::a9fe:a9fe]/x", "https://user@github.com/",
		"https://gith%75b.com/", "https://xn--p1ai.xn--p1ai/", "-https://x.com", "https://a.b:443/x?y#z",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		u, err := RemoteURL(raw)
		if err != nil {
			return
		}
		if strings.HasPrefix(raw, "-") || u.Scheme != "https" || u.User != nil {
			t.Fatalf("accepted %q: %+v", raw, u)
		}
		host := u.Hostname()
		if addr, err := netip.ParseAddr(host); err == nil {
			if !publicAddr(addr) || addr.Zone() != "" {
				t.Fatalf("accepted non-public address %q from %q", host, raw)
			}
		} else if !canonicalName(host) {
			t.Fatalf("accepted host %q from %q", host, raw)
		}
		again, err := url.Parse(u.String())
		if err != nil || again.Host != u.Host || again.Hostname() != host {
			t.Fatalf("%q: %q reads back as host %q (%v)", raw, u.String(), again.Host, err)
		}
		if _, err := RemoteURL(u.String()); err != nil {
			t.Fatalf("%q accepted, but its own form %q is not: %v", raw, u.String(), err)
		}
	})
}
