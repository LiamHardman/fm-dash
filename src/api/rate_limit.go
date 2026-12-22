package main

import (
	"encoding/json"
	"math"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The LLM endpoints are public and each call holds the server for up to two minutes, and may
// spend the operator's API credit, so each client gets a limited number per minute.

const defaultLLMRequestsPerMinute = 20

func llmRequestsPerMinute() int {
	if raw := os.Getenv("LLM_RATE_LIMIT_PER_MINUTE"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			return n
		}
		LogWarn("Ignoring invalid LLM_RATE_LIMIT_PER_MINUTE")
	}
	return defaultLLMRequestsPerMinute
}

// rateLimiter is a token bucket per client: perMinute requests at once, refilled evenly.
type rateLimiter struct {
	perMinute int
	now       func() time.Time
	mu        sync.Mutex
	buckets   map[string]*rateBucket
	swept     time.Time
}

type rateBucket struct {
	tokens float64
	last   time.Time
}

// newRateLimiter allows each client perMinute requests a minute; 0 means no limit.
func newRateLimiter(perMinute int) *rateLimiter {
	return &rateLimiter{perMinute: perMinute, now: time.Now, buckets: map[string]*rateBucket{}}
}

// allow takes a token for client. When none is left it returns how long until there is one.
func (l *rateLimiter) allow(client string) (wait time.Duration, ok bool) {
	if l.perMinute <= 0 {
		return 0, true
	}
	capacity := float64(l.perMinute)
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.swept) >= time.Minute {
		// A bucket untouched for a minute is full again, so it need not be kept.
		for key, b := range l.buckets {
			if now.Sub(b.last) >= time.Minute {
				delete(l.buckets, key)
			}
		}
		l.swept = now
	}
	b := l.buckets[client]
	if b == nil {
		b = &rateBucket{tokens: capacity, last: now}
		l.buckets[client] = b
	}
	b.tokens = min(capacity, b.tokens+now.Sub(b.last).Minutes()*capacity)
	b.last = now
	if b.tokens < 1 {
		return time.Duration((1 - b.tokens) / capacity * float64(time.Minute)), false
	}
	b.tokens--
	return 0, true
}

// limit applies l to the POST requests of next. Other methods only read stored reports.
func (l *rateLimiter) limit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if wait, ok := l.allow(clientAddress(r)); !ok {
				setCORSHeaders(w, r)
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(wait.Seconds())))))
				w.WriteHeader(http.StatusTooManyRequests)
				_ = json.NewEncoder(w).Encode(map[string]string{
					"error_code": "rate_limited",
					"error":      "Too many AI requests. Please wait a moment and try again.",
				})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// cloudflareRanges are Cloudflare's proxies (https://www.cloudflare.com/ips/). A request through
// them carries their address in X-Forwarded-For after the client's.
var cloudflareRanges = mustPrefixes(
	"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22", "141.101.64.0/18",
	"108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20", "197.234.240.0/22", "198.41.128.0/17",
	"162.158.0.0/15", "104.16.0.0/13", "104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
	"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32", "2405:8100::/32",
	"2a06:98c0::/29", "2c0f:f248::/32",
)

func mustPrefixes(cidrs ...string) []netip.Prefix {
	prefixes := make([]netip.Prefix, len(cidrs))
	for i, cidr := range cidrs {
		prefixes[i] = netip.MustParsePrefix(cidr)
	}
	return prefixes
}

// isProxyAddress reports whether ip is one of the hops in front of this server: nginx, the
// ingress, or Cloudflare.
func isProxyAddress(ip netip.Addr) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return true
	}
	for _, prefix := range cloudflareRanges {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

// clientAddress identifies the client of r. Each proxy appends the address it was called from to
// X-Forwarded-For, so the client is the last address that is not one of our proxies; anything
// before it was supplied by the client and cannot be trusted. IPv6 clients are told apart by
// their /64, since one client can use every address in it.
func clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	client, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	client = client.Unmap()
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0 && isProxyAddress(client); i-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		client = hop.Unmap()
	}
	if client.Is6() {
		if prefix, err := client.Prefix(64); err == nil {
			return prefix.String()
		}
	}
	return client.String()
}
