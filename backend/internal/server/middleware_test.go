package server

import (
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

var ok = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })

func TestRequestID(t *testing.T) {
	var seen string
	h := WithRequestID()(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = RequestID(r.Context()) }))
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Request-ID", "abc-123")
	if w := serve(h, r); seen != "abc-123" || w.Header().Get("X-Request-ID") != "abc-123" {
		t.Fatalf("kept %q", seen)
	}
	r.Header.Set("X-Request-ID", "bad id\nInjected: 1")
	serve(h, r)
	if seen == "" || strings.ContainsAny(seen, " \n") {
		t.Fatalf("malformed id accepted: %q", seen)
	}
}

func TestRecover(t *testing.T) {
	var logs bytes.Buffer
	h := WithRequestID()(Recover(slog.New(slog.NewTextHandler(&logs, nil)))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") })))
	w := serve(h, httptest.NewRequest("GET", "/", nil))
	if w.Code != 500 || !strings.Contains(w.Body.String(), `"status":500`) || strings.Contains(w.Body.String(), "boom") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if !strings.Contains(logs.String(), "boom") {
		t.Fatal("panic not logged")
	}
}

func TestAccessLogOmitsSecrets(t *testing.T) {
	var logs bytes.Buffer
	h := AccessLog(slog.New(slog.NewJSONHandler(&logs, nil)))(ok)
	r := httptest.NewRequest("GET", "/v1/auth/github/callback?code=SECRETCODE&state=STATE", nil)
	r.Header.Set("Authorization", "Bearer sk_live_SECRETKEY")
	r.Header.Set("Cookie", "seniorkit_refresh=SECRETREFRESH")
	serve(h, r)
	out := logs.String()
	for _, s := range []string{"SECRETCODE", "SECRETKEY", "SECRETREFRESH", "STATE"} {
		if strings.Contains(out, s) {
			t.Errorf("%s leaked into %s", s, out)
		}
	}
	if !strings.Contains(out, `"path":"/v1/auth/github/callback"`) || !strings.Contains(out, `"status":200`) {
		t.Fatalf("log line %s", out)
	}
}

func TestSecurityHeaders(t *testing.T) {
	w := serve(SecurityHeaders()(ok), httptest.NewRequest("GET", "/v1/me", nil))
	for h, want := range map[string]string{
		"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Referrer-Policy": "no-referrer",
		"Cache-Control": "no-store", "Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
	} {
		if got := w.Header().Get(h); got != want {
			t.Errorf("%s = %q, want %q", h, got, want)
		}
	}
}

func TestCORS(t *testing.T) {
	h := CORS([]string{"https://app.test"})(ok)
	pre := func(origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("OPTIONS", "/v1/me", nil)
		r.Header.Set("Origin", origin)
		r.Header.Set("Access-Control-Request-Method", "POST")
		return serve(h, r)
	}
	if w := pre("https://app.test"); w.Code != 204 || w.Header().Get("Access-Control-Allow-Origin") != "https://app.test" || w.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("allowed: %d %v", w.Code, w.Header())
	}
	if w := pre("https://evil.test"); w.Code != 403 || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("denied: %d %v", w.Code, w.Header())
	}
	r := httptest.NewRequest("GET", "/v1/me", nil)
	r.Header.Set("Origin", "https://evil.test")
	if w := serve(h, r); w.Code != 200 || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("simple request from an unlisted origin got CORS headers")
	}
}

func TestMaxBody(t *testing.T) {
	h := MaxBody(10)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.ReadAll(r.Body); err != nil {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
		}
	}))
	if w := serve(h, httptest.NewRequest("POST", "/", strings.NewReader(strings.Repeat("x", 11)))); w.Code != 413 {
		t.Fatalf("declared length: %d", w.Code)
	}
	r := httptest.NewRequest("POST", "/", io.NopCloser(strings.NewReader(strings.Repeat("x", 11))))
	r.ContentLength = -1 // chunked: only the reader limit catches it
	if w := serve(h, r); w.Code != 413 {
		t.Fatalf("chunked: %d", w.Code)
	}
}

func TestRateLimit(t *testing.T) {
	l := NewLimiter(60) // 1/s, burst 15
	now := time.Unix(1_000_000, 0)
	l.now = func() time.Time { return now }
	h := RateLimitIP(l)(ok)
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "203.0.113.7:5000"
	for i := range 15 {
		if w := serve(h, r); w.Code != 200 {
			t.Fatalf("request %d: %d", i, w.Code)
		}
	}
	w := serve(h, r)
	if w.Code != 429 || w.Header().Get("Retry-After") != "1" {
		t.Fatalf("over limit: %d Retry-After=%q", w.Code, w.Header().Get("Retry-After"))
	}
	other := httptest.NewRequest("GET", "/", nil)
	other.RemoteAddr = "203.0.113.8:5000"
	if w := serve(h, other); w.Code != 200 {
		t.Fatal("limit is not per client")
	}
	r.Header.Set("X-Forwarded-For", "198.51.100.1") // spoofing does not reset the bucket
	if w := serve(h, r); w.Code != 429 {
		t.Fatal("X-Forwarded-For bypassed the limit")
	}
	now = now.Add(2 * time.Second)
	if w := serve(h, r); w.Code != 200 {
		t.Fatal("tokens did not refill")
	}
}

func TestLimiterEvictsIdleClients(t *testing.T) {
	l := NewLimiter(60)
	now := time.Unix(0, 0)
	l.now = func() time.Time { return now }
	for i := range 10_001 {
		l.Allow(string(rune(i)))
	}
	now = now.Add(time.Hour)
	l.Allow("fresh")
	if len(l.buckets) > 2 {
		t.Fatalf("%d buckets kept", len(l.buckets))
	}
}

func TestLimiterBoundsMemory(t *testing.T) {
	l := NewLimiter(60)
	now := time.Unix(0, 0)
	l.now = func() time.Time { return now }
	for i := range maxBuckets + 500 {
		l.Allow(fmt.Sprint("k", i))
	}
	if n := len(l.buckets); n != maxBuckets+1 {
		t.Fatalf("%d buckets, want the cap plus one shared overflow bucket", n)
	}
	// Active clients keep their own bucket; newcomers share the overflow one.
	if _, ok := l.buckets[overflowKey]; !ok {
		t.Fatal("no overflow bucket")
	}
	// The sweep runs at most once per minute, then frees idle buckets.
	now = now.Add(idleAfter + time.Second)
	l.Allow("fresh")
	if n := len(l.buckets); n > 2 {
		t.Fatalf("%d buckets after the sweep", n)
	}
}

func TestRateLimitGroupsIPv6By64(t *testing.T) {
	l := NewLimiter(60)
	h := RateLimitIP(l)(ok)
	for i := range 16 {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = fmt.Sprintf("[2001:db8:1:2::%x]:5000", i+1)
		w := serve(h, r)
		if i < 15 && w.Code != 200 || i == 15 && w.Code != 429 {
			t.Fatalf("request %d from the same /64: %d", i, w.Code)
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "[2001:db8:1:3::1]:5000"
	if w := serve(h, r); w.Code != 200 {
		t.Fatal("another /64 shares the bucket")
	}
}

func TestRealIPWithoutTrustedProxies(t *testing.T) {
	var got string
	h := RealIP(nil)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = clientIP(r) }))
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.2:1"
	r.Header.Set("X-Forwarded-For", "198.51.100.1")
	serve(h, r)
	if got != "10.0.0.2" {
		t.Fatalf("client IP %q", got)
	}
}

func TestRealIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	tests := []struct {
		name, peer string
		xff        []string
		want       string
	}{
		{"untrusted peer: header ignored", "203.0.113.7:1", []string{"198.51.100.1"}, "203.0.113.7"},
		{"trusted proxy", "10.0.0.2:1", []string{"198.51.100.1"}, "198.51.100.1"},
		{"client-supplied entries are skipped", "10.0.0.2:1", []string{"6.6.6.6, 198.51.100.1"}, "198.51.100.1"},
		{"chained trusted proxies", "10.0.0.2:1", []string{"198.51.100.1, 10.0.0.9"}, "198.51.100.1"},
		{"multiple header lines", "10.0.0.2:1", []string{"6.6.6.6", "198.51.100.1"}, "198.51.100.1"},
		{"garbage stops the walk", "10.0.0.2:1", []string{"198.51.100.1, nonsense"}, "10.0.0.2"},
		{"no header", "10.0.0.2:1", nil, "10.0.0.2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			h := RealIP(trusted)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = clientIP(r) }))
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tt.peer
			for _, v := range tt.xff {
				r.Header.Add("X-Forwarded-For", v)
			}
			serve(h, r)
			if got != tt.want {
				t.Fatalf("client IP %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRateLimitRoutes(t *testing.T) {
	h := RateLimitRoutes(NewLimiter(1), "POST /v1/auth/login")(ok) // burst 5
	for i := range 6 {
		w := serve(h, httptest.NewRequest("POST", "/v1/auth/login", nil))
		if i < 5 && w.Code != 200 || i == 5 && w.Code != 429 {
			t.Fatalf("login %d: %d", i, w.Code)
		}
	}
	if w := serve(h, httptest.NewRequest("GET", "/v1/me", nil)); w.Code != 200 {
		t.Fatal("other routes are limited too")
	}
}
