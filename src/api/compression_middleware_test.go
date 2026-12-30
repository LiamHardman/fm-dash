package main

import (
	"bufio"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestCompressedEventsArriveAsTheyAreFlushed reads a Server-Sent Event while its handler is still
// running. The handler sits behind the same middleware as Who to Sign and scout reports.
func TestCompressedEventsArriveAsTheyAreFlushed(t *testing.T) {
	received := make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: status\n"))
		w.(http.Flusher).Flush()
		select {
		case <-received:
		case <-time.After(3 * time.Second):
			t.Error("the first event did not arrive while the handler was running")
		}
	})
	timeout := RequestTimeoutMiddlewareFunc(func(*http.Request) time.Duration { return 10 * time.Second })
	server := httptest.NewServer(CompressionMiddleware(LoggingMiddleware(timeout(handler))))
	defer server.Close()

	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/scout-report/x", http.NoBody)
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if got := resp.Header.Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding %q, want gzip", got)
	}
	body, err := gzip.NewReader(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(body).ReadString('\n'); err != nil || line != "event: status\n" {
		t.Fatalf("got %q, %v", line, err)
	}
	close(received)
}

func TestImagesAreNotCompressed(t *testing.T) {
	for contentType, want := range map[string]string{"image/png": "", "image/svg+xml": "gzip", "application/json": "gzip"} {
		handler := CompressionMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", contentType)
			_, _ = w.Write([]byte("body")) // without WriteHeader, as when copying from S3
		}))
		req := httptest.NewRequest(http.MethodGet, "/api/faces", http.NoBody)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if got := rec.Header().Get("Content-Encoding"); got != want {
			t.Errorf("%s: Content-Encoding %q, want %q", contentType, got, want)
		}
		if want == "" && rec.Body.String() != "body" {
			t.Errorf("%s: body %q", contentType, rec.Body.String())
		}
	}
}
