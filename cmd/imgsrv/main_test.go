package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func healthGet(t *testing.T, h http.HandlerFunc, path string) int {
	t.Helper()
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Code
}

func TestHealthHandlerHealthyWhenMainResponds(t *testing.T) {
	// Any HTTP response from the probe target means the serving path is
	// dispatching — the upstream's own status is irrelevant.
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer upstream.Close()

	h := healthHandler(upstream.URL+"/livez", 2*time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if code := healthGet(t, h, "/healthz"); code != http.StatusOK {
		t.Errorf("status = %d, want 200", code)
	}
}

func TestHealthHandlerUnhealthyWhenMainDown(t *testing.T) {
	// Nothing is listening on this address, so the probe's dial fails: the
	// wedged/dead-main case that a bare 200 health check would have missed.
	h := healthHandler("http://127.0.0.1:1/livez", 500*time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if code := healthGet(t, h, "/healthz"); code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", code)
	}
}

func TestHealthHandlerUnhealthyWhenMainWedged(t *testing.T) {
	// A main server that accepts the connection but never responds must trip
	// the probe timeout, not hang the health check.
	block := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-block
	}))
	// LIFO: close(block) releases the stuck handler before Close() waits on it.
	defer upstream.Close()
	defer close(block)

	h := healthHandler(upstream.URL+"/livez", 200*time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if code := healthGet(t, h, "/healthz"); code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", code)
	}
}

func TestHealthHandlerNotFound(t *testing.T) {
	h := healthHandler("http://127.0.0.1:1/livez", time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if code := healthGet(t, h, "/other"); code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", code)
	}
}
