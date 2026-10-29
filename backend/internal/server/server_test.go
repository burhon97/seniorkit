package server

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRunDrainsInFlightRequests(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	health := &Health{}

	started := make(chan struct{})
	release := make(chan struct{})
	mux := http.NewServeMux()
	health.Routes(mux)
	mux.HandleFunc("GET /slow", func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		_, _ = io.WriteString(w, "done")
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	base := "http://" + ln.Addr().String()
	srv := New(ln.Addr().String(), mux, logger)

	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- Run(ctx, srv, ln, health, 5*time.Second, logger) }()

	type result struct {
		body string
		err  error
	}
	slow := make(chan result, 1)
	go func() {
		resp, err := http.Get(base + "/slow")
		if err != nil {
			slow <- result{err: err}
			return
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		slow <- result{string(b), err}
	}()

	<-started
	cancel() // simulates SIGTERM: main wires the signal to ctx.

	deadline := time.Now().Add(2 * time.Second)
	for !health.draining.Load() {
		if time.Now().After(deadline) {
			t.Fatal("server never started draining")
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(release)

	r := <-slow
	if r.err != nil || r.body != "done" {
		t.Fatalf("in-flight request: body=%q err=%v", r.body, r.err)
	}
	if err := <-runErr; err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestReadyzReportsDraining(t *testing.T) {
	health := &Health{}
	mux := http.NewServeMux()
	health.Routes(mux)

	for _, tc := range []struct {
		draining bool
		want     int
	}{{false, http.StatusOK}, {true, http.StatusServiceUnavailable}} {
		health.draining.Store(tc.draining)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if rec.Code != tc.want {
			t.Errorf("draining=%v: got %d, want %d", tc.draining, rec.Code, tc.want)
		}
	}
}
