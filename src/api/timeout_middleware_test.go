package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestRequestTimeoutCancelsHandlerAndDropsLateWrites checks that a timed-out handler sees its
// context cancelled, that the client gets the 408, and that the handler's late writes are
// refused instead of racing the timeout response.
func TestRequestTimeoutCancelsHandlerAndDropsLateWrites(t *testing.T) {
	cancelled := make(chan struct{})
	lateWrite := make(chan error, 1)
	slow := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		close(cancelled)
		time.Sleep(10 * time.Millisecond) // the middleware answers meanwhile
		w.Header().Set("X-Late", "1")
		_, err := w.Write([]byte("late"))
		lateWrite <- err
	})
	h := RequestTimeoutMiddlewareFunc(func(*http.Request) time.Duration { return 20 * time.Millisecond })(slow)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/players/x", nil))

	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("the handler's context was not cancelled at the deadline")
	}
	if err := <-lateWrite; !errors.Is(err, http.ErrHandlerTimeout) {
		t.Fatalf("late write returned %v, want http.ErrHandlerTimeout", err)
	}
	if rec.Code != http.StatusRequestTimeout {
		t.Fatalf("status %d, want 408", rec.Code)
	}
	if rec.Header().Get("X-Late") != "" {
		t.Fatal("a header set after the timeout reached the client")
	}
}

// TestRequestTimeoutPassesFastResponsesThrough checks a handler that finishes in time is
// streamed unchanged, headers and status included.
func TestRequestTimeoutPassesFastResponsesThrough(t *testing.T) {
	fast := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ok":true}`))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	})
	h := RequestTimeoutMiddlewareFunc(func(*http.Request) time.Duration { return time.Second })(fast)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusCreated || rec.Body.String() != `{"ok":true}` || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("got %d %q %v", rec.Code, rec.Body.String(), rec.Header())
	}
	if !rec.Flushed {
		t.Fatal("Flush did not reach the underlying writer")
	}
}
