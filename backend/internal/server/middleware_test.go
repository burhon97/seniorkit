package server

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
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
