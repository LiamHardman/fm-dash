package main

import (
	"compress/gzip"
	"encoding/json"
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

// TestResponsesAreCompressedOnce checks that handlers behind the timeout see that
// CompressionMiddleware already compresses the body. Compressing it again leaves a browser,
// which decodes one layer, with gzip bytes instead of JSON.
func TestResponsesAreCompressedOnce(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"response": func(w http.ResponseWriter, r *http.Request) {
			if err := WriteResponse(w, r, map[string]string{"name": "Norway"}); err != nil {
				t.Error(err)
			}
		},
		"error": func(w http.ResponseWriter, r *http.Request) {
			WriteErrorResponse(w, r, "dataset_not_found", "Dataset not found", nil, http.StatusNotFound)
		},
	} {
		t.Run(name, func(t *testing.T) {
			timeout := RequestTimeoutMiddlewareFunc(func(*http.Request) time.Duration { return time.Second })
			req := httptest.NewRequest(http.MethodGet, "/api/leagues/x", nil)
			req.Header.Set("Accept", "application/json")
			req.Header.Set("Accept-Encoding", "gzip")
			rec := httptest.NewRecorder()
			CompressionMiddleware(timeout(handler)).ServeHTTP(rec, req)

			if got := rec.Header().Values("Content-Encoding"); len(got) != 1 || got[0] != "gzip" {
				t.Fatalf("Content-Encoding %v, want one gzip", got)
			}
			body, err := gzip.NewReader(rec.Body)
			if err != nil {
				t.Fatal(err)
			}
			var decoded map[string]any
			if err := json.NewDecoder(body).Decode(&decoded); err != nil {
				t.Fatalf("body is not JSON after decoding one gzip layer: %v", err)
			}
		})
	}
}

// TestVaryCoversContentNegotiation checks caches are told that a response depends on Accept:
// the same URL serves protobuf or JSON.
func TestVaryCoversContentNegotiation(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) })
	for _, encoding := range []string{"gzip", ""} {
		req := httptest.NewRequest(http.MethodGet, "/api/top-teams/x", nil)
		req.Header.Set("Accept-Encoding", encoding)
		rec := httptest.NewRecorder()
		CompressionMiddleware(ok).ServeHTTP(rec, req)
		if got := rec.Header().Get("Vary"); got != "Accept, Accept-Encoding" {
			t.Errorf("Accept-Encoding %q: Vary %q, want both Accept and Accept-Encoding", encoding, got)
		}
	}
}
