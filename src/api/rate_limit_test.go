package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClientAddress(t *testing.T) {
	for _, tc := range []struct{ name, remote, forwarded, want string }{
		{"direct", "203.0.113.9:1234", "", "203.0.113.9"},
		{"direct client cannot choose its address", "203.0.113.9:1234", "198.51.100.1", "203.0.113.9"},
		{"through nginx and the ingress", "127.0.0.1:1", "203.0.113.9, 10.244.1.5", "203.0.113.9"},
		{"through Cloudflare", "127.0.0.1:1", "203.0.113.9, 172.68.1.1, 10.244.1.5", "203.0.113.9"},
		{"a spoofed hop is ignored", "127.0.0.1:1", "198.51.100.1, 203.0.113.9, 172.68.1.1, 10.244.1.5", "203.0.113.9"},
		{"local network", "127.0.0.1:1", "192.168.1.20, 10.244.1.5", "192.168.1.20"},
		{"IPv6 clients share a /64", "127.0.0.1:1", "2001:db8:1:2:3:4:5:6, 10.244.1.5", "2001:db8:1:2::/64"},
		{"malformed header", "127.0.0.1:1", "nonsense", "127.0.0.1"},
	} {
		r := httptest.NewRequest(http.MethodPost, "/", nil)
		r.RemoteAddr = tc.remote
		if tc.forwarded != "" {
			r.Header.Set("X-Forwarded-For", tc.forwarded)
		}
		if got := clientAddress(r); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestRateLimiterRefills(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := newRateLimiter(3)
	l.now = func() time.Time { return now }
	for i := range 3 {
		if _, ok := l.allow("a"); !ok {
			t.Fatalf("request %d refused", i)
		}
	}
	wait, ok := l.allow("a")
	if ok || wait <= 19*time.Second || wait > 20*time.Second {
		t.Fatalf("a fourth request: allowed %v, wait %v; want refused for 20s", ok, wait)
	}
	if _, ok := l.allow("b"); !ok {
		t.Error("one client's requests limited another")
	}
	now = now.Add(20 * time.Second)
	if _, ok := l.allow("a"); !ok {
		t.Error("no token after 20s")
	}
	now = now.Add(2 * time.Minute)
	l.allow("c")
	if len(l.buckets) != 1 {
		t.Errorf("%d clients remembered, want only the current one", len(l.buckets))
	}
	if _, ok := newRateLimiter(0).allow("a"); !ok {
		t.Error("a limit of 0 must turn limiting off")
	}
}

func TestPublicRoutes(t *testing.T) {
	t.Setenv("LLM_RATE_LIMIT_PER_MINUTE", "2")
	t.Setenv("OPENAI_API_KEY", "")
	mux := http.NewServeMux()
	registerRoutes(mux)
	request := func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader("{}")))
		return rec
	}

	debug := http.NewServeMux()
	registerDebugRoutes(debug)
	for _, path := range []string{"/api/debug/player", "/api/debug/memory/analysis", "/api/debug/memory/snapshot", "/api/debug/memory/gc", "/api/debug/memory/optimize", "/api/memory-optimization", "/debug/pprof/heap"} {
		if code := request(http.MethodGet, path).Code; code != http.StatusNotFound {
			t.Errorf("%s is public: %d", path, code)
		}
		if _, pattern := debug.Handler(httptest.NewRequest(http.MethodGet, path, nil)); pattern == "" {
			t.Errorf("%s is missing from the debug server", path)
		}
	}

	// The limit is shared by the LLM endpoints, and applies only to requests that call an LLM.
	for i, path := range []string{"/api/chatbot/x", "/api/who-to-sign/x"} {
		if code := request(http.MethodPost, path).Code; code == http.StatusTooManyRequests {
			t.Errorf("request %d was limited", i)
		}
	}
	for _, path := range []string{"/api/chatbot/x", "/api/who-to-sign/x", "/api/scout-report/x", "/api/llm/models"} {
		rec := request(http.MethodPost, path)
		if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
			t.Errorf("%s over the limit: %d, Retry-After %q", path, rec.Code, rec.Header().Get("Retry-After"))
		}
	}
	if code := request(http.MethodGet, "/api/scout-report/x").Code; code == http.StatusTooManyRequests {
		t.Error("reading a stored report was limited")
	}
}
