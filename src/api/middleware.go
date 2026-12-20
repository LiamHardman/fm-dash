package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	apperrors "api/errors"

	"github.com/google/uuid"
	"github.com/klauspost/compress/gzip"
	"github.com/klauspost/compress/zstd"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	semconv "go.opentelemetry.io/otel/semconv/v1.21.0"
	"go.opentelemetry.io/otel/trace"
)

// RequestContextMiddleware adds essential request context to the root span
func RequestContextMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		span := trace.SpanFromContext(r.Context())

		// Add standard HTTP attributes
		span.SetAttributes(
			semconv.HTTPRequestMethodKey.String(r.Method),
			semconv.URLFull(r.URL.String()),
			semconv.HTTPRequestBodySize(int(r.ContentLength)),
			attribute.String("http.host", r.Host),
			attribute.String("http.scheme", r.URL.Scheme),
			attribute.String("http.user_agent", r.UserAgent()),
			attribute.String("net.peer.ip", r.RemoteAddr),
		)

		// Add a unique request ID for easier tracking
		requestID := r.Header.Get("X-Request-ID")
		if requestID == "" {
			requestID = uuid.New().String()
		}
		span.SetAttributes(attribute.String("http.request_id", requestID))

		// Add request ID to response headers
		w.Header().Set("X-Request-ID", requestID)

		next.ServeHTTP(w, r)
	})
}

// RequestTimeoutMiddleware wraps handlers with a fixed configurable timeout.
func RequestTimeoutMiddleware(timeout time.Duration) func(http.Handler) http.Handler {
	return RequestTimeoutMiddlewareFunc(func(_ *http.Request) time.Duration { return timeout })
}

// RequestTimeoutMiddlewareFunc wraps handlers with a per-request timeout, decided by
// timeoutFor — e.g. giving a specific route more room than the app-wide default.
func RequestTimeoutMiddlewareFunc(timeoutFor func(*http.Request) time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			timeout := timeoutFor(r)

			// Create a span for timeout middleware
			ctx, span := StartSpan(r.Context(), "http.middleware.timeout",
				trace.WithAttributes(
					attribute.Float64("timeout_seconds", timeout.Seconds()),
				))
			defer span.End()

			// Create context with timeout
			timeoutCtx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()

			// Create a channel to signal when handler is done
			done := make(chan struct{})
			var handlerPanic interface{}

			// Run handler in goroutine. It writes through tw, which stops passing its writes on
			// once the timeout has answered, and its context is cancelled at the deadline, so
			// handlers that check ctx stop working instead of running on unseen.
			tw := &timeoutWriter{w: w, header: w.Header().Clone()}
			go func() {
				defer func() {
					if p := recover(); p != nil {
						handlerPanic = p
					}
					close(done)
				}()
				next.ServeHTTP(tw, r.WithContext(timeoutCtx))
			}()

			// Wait for handler completion or timeout
			select {
			case <-done:
				// Check if handler panicked
				if handlerPanic != nil {
					span.RecordError(apperrors.WrapErrHandlerPanic(handlerPanic))
					span.SetStatus(codes.Error, "Handler panicked")
					panic(handlerPanic) // Re-panic to let other middleware handle it
				}
				span.SetStatus(codes.Ok, "Request completed within timeout")
				return
			case <-timeoutCtx.Done():
				// Request timed out
				if errors.Is(timeoutCtx.Err(), context.DeadlineExceeded) {
					span.SetStatus(codes.Error, "Request timeout")
					span.AddEvent("request.timeout", trace.WithAttributes(
						attribute.Float64("timeout_seconds", timeout.Seconds()),
					))

					if GetMinLogLevel() <= LogLevelWarn {
						slog.WarnContext(ctx, "Request timeout",
							"timeout_seconds", timeout.Seconds(),
							"method", r.Method,
							"path", r.URL.Path,
							"trace_id", GetTraceID(ctx),
						)
					}

					tw.timeout(http.StatusRequestTimeout, fmt.Sprintf("Request timeout after %v", timeout))
				} else {
					// Context was cancelled for other reasons
					span.SetStatus(codes.Error, "Request cancelled")
					span.AddEvent("request.cancelled")
					tw.timeout(http.StatusInternalServerError, "Request cancelled")
				}
				return
			}
		})
	}
}

// RetryConfig defines configuration for retry middleware
type RetryConfig struct {
	MaxRetries int
	BaseDelay  time.Duration
	MaxDelay   time.Duration
}

// DefaultRetryConfig provides sensible defaults for retry behavior
var DefaultRetryConfig = RetryConfig{
	MaxRetries: 3,
	BaseDelay:  100 * time.Millisecond,
	MaxDelay:   5 * time.Second,
}

// ExponentialBackoff calculates the delay for a given attempt
func (c RetryConfig) ExponentialBackoff(attempt int) time.Duration {
	// Prevent integer overflow by limiting the attempt value
	if attempt > 30 { // 2^30 is already very large
		attempt = 30
	}
	delay := c.BaseDelay * time.Duration(1<<attempt) // 2^attempt
	if delay > c.MaxDelay {
		delay = c.MaxDelay
	}
	return delay
}

// ShouldRetry determines if an HTTP status code warrants a retry
func ShouldRetry(statusCode int) bool {
	switch statusCode {
	case http.StatusInternalServerError, // 500
		http.StatusBadGateway,         // 502
		http.StatusServiceUnavailable, // 503
		http.StatusGatewayTimeout:     // 504
		return true
	default:
		return false
	}
}

// LoggingMiddleware logs requests with timing information and OpenTelemetry integration
func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// Create a span for this middleware
		ctx, span := StartSpan(r.Context(), "http.middleware.logging",
			trace.WithAttributes(
				attribute.String("http.method", r.Method),
				attribute.String("http.url", r.URL.String()),
				attribute.String("http.scheme", r.URL.Scheme),
				attribute.String("http.host", r.Host),
				attribute.String("http.user_agent", r.UserAgent()),
				attribute.String("http.remote_addr", r.RemoteAddr),
				attribute.Int64("http.request.content_length", r.ContentLength),
			))
		defer span.End()

		// Add request size if available
		if r.ContentLength > 0 {
			span.SetAttributes(attribute.Int64("http.request.size", r.ContentLength))
		}

		// Wrap the response writer to capture status code and response size
		wrapped := &responseWriter{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
			responseSize:   0,
		}

		// Update request context with the span context
		r = r.WithContext(ctx)

		// Track active requests
		IncrementActiveRequests(ctx, r.URL.Path)
		defer DecrementActiveRequests(ctx, r.URL.Path)

		// Process request
		next.ServeHTTP(wrapped, r)

		// Calculate duration
		duration := time.Since(start)

		// Set span attributes with response details
		span.SetAttributes(
			attribute.Int("http.status_code", wrapped.statusCode),
			attribute.Float64("http.duration_ms", float64(duration.Nanoseconds())/1e6),
			attribute.Int64("http.response.size", int64(wrapped.responseSize)),
		)

		// Set span status based on HTTP status code
		if wrapped.statusCode >= 400 {
			span.SetStatus(codes.Error, fmt.Sprintf("HTTP %d", wrapped.statusCode))
		} else {
			span.SetStatus(codes.Ok, "Request completed successfully")
		}

		// Add span event for request completion
		span.AddEvent("request.completed", trace.WithAttributes(
			attribute.Int("http.status_code", wrapped.statusCode),
			attribute.Float64("duration_ms", float64(duration.Nanoseconds())/1e6),
		))

		// Enhanced structured logging with trace correlation
		// Only log non-200 responses or when explicitly configured to log all requests
		shouldLog := wrapped.statusCode != http.StatusOK || logAllRequests

		if shouldLog && GetMinLogLevel() <= LogLevelDebug {
			slog.DebugContext(ctx, "HTTP request completed",
				"method", r.Method,
				"path", r.URL.Path,
				"status", wrapped.statusCode,
				"duration_ms", float64(duration.Nanoseconds())/1e6,
				"user_agent", r.UserAgent(),
				"remote_addr", r.RemoteAddr,
				"request_size", r.ContentLength,
				"response_size", wrapped.responseSize,
				"trace_id", GetTraceID(ctx),
				"span_id", GetSpanID(ctx),
			)
		}

		// Record API operation metrics
		RecordAPIOperation(ctx, r.Method, r.URL.Path, wrapped.statusCode, duration)

		// Legacy log for backward compatibility (only for error responses)
		if wrapped.statusCode >= 400 {
			logWarn(ctx, "HTTP request completed with error status",
				"method", r.Method,
				"path", sanitizeForLogging(r.URL.Path),
				"status", wrapped.statusCode,
				"duration", duration)
		}
	})
}

// responseWriter wraps http.ResponseWriter to capture status code and response size
type responseWriter struct {
	http.ResponseWriter
	statusCode   int
	responseSize int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

func (rw *responseWriter) Write(data []byte) (int, error) {
	size, err := rw.ResponseWriter.Write(data)
	rw.responseSize += size
	return size, err
}

// Size returns the current response size
func (rw *responseWriter) Size() int {
	return rw.responseSize
}

// Flush passes through to the underlying ResponseWriter when it supports flushing —
// required for the chatbot's SSE endpoint (chatbot.go) to push staged status events as
// they happen rather than buffering until the handler returns.
func (rw *responseWriter) Flush() {
	if f, ok := rw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Status returns the status code
func (rw *responseWriter) Status() int {
	return rw.statusCode
}

// PanicRecoveryMiddleware recovers from panics and records them in OpenTelemetry
func PanicRecoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, span := StartSpan(r.Context(), "http.middleware.panic_recovery")
		defer span.End()

		defer func() {
			if err := recover(); err != nil {
				panicErr := apperrors.WrapErrPanicRecoveredNonError(err)
				RecordError(ctx, panicErr, "Panic recovered in middleware")
				http.Error(w, "Internal server error", http.StatusInternalServerError)
			}
		}()

		// Update request context
		r = r.WithContext(ctx)
		span.SetStatus(codes.Ok, "Handler executed without panic")
		next.ServeHTTP(w, r)
	})
}

// CORSMiddleware adds CORS headers with tracing
func CORSMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, span := StartSpan(r.Context(), "http.middleware.cors")
		defer span.End()

		origin := r.Header.Get("Origin")
		span.SetAttributes(
			attribute.String("cors.origin", origin),
			attribute.String("cors.method", r.Method),
		)

		// Set CORS headers
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Expose-Headers", "ETag")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With, If-Match, X-Career-History-Token")
		w.Header().Set("Access-Control-Max-Age", "86400")

		// Handle preflight requests
		if r.Method == "OPTIONS" {
			span.AddEvent("preflight.request")
			span.SetAttributes(attribute.Bool("cors.preflight", true))
			w.WriteHeader(http.StatusOK)
			return
		}

		span.SetAttributes(attribute.Bool("cors.preflight", false))
		span.SetStatus(codes.Ok, "CORS headers set")
		r = r.WithContext(ctx)
		next.ServeHTTP(w, r)
	})
}

// compressionWriterPool pools gzip.Writer instances (at BestSpeed) to avoid allocating a new
// writer + its internal buffers on every compressed response. BestSpeed trades a little
// compression ratio for materially less CPU/GC churn under concurrent large-payload requests.
var compressionWriterPool = sync.Pool{
	New: func() interface{} {
		gw, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		return gw
	},
}

// pooledCompressor is what both pools hold: *gzip.Writer and *zstd.Encoder.
type pooledCompressor interface {
	io.WriteCloser
	Reset(io.Writer)
}

// playerListZstdPool pools the zstd encoders of the two player-list bodies (see
// playerListBody). A browser stores a response in its HTTP cache only below a per-entry
// limit: Chrome's default is 40 MB (measured: a 39 MB body revalidates, a 40 MB one is
// refetched in full). The real 112,613-player save lists at 296 MB raw, 51 MB at gzip
// BestSpeed, so the ETag never reached a browser and every revisit re-downloaded it; at
// SpeedBetterCompression it is 27.8 MB, in about the time BestSpeed takes (0.98 s against
// 0.70 s single-threaded). The window is 8 MB, the most a browser's zstd decoder accepts
// (RFC 9659). Each encoder holds about 12.5 MB against gzip's 0.8 MB, which is why only
// these two routes use it.
var playerListZstdPool = sync.Pool{
	New: func() interface{} {
		enc, _ := zstd.NewWriter(io.Discard,
			zstd.WithEncoderLevel(zstd.SpeedBetterCompression),
			zstd.WithEncoderConcurrency(1),
			zstd.WithWindowSize(8<<20),
			zstd.WithLowerEncoderMem(true))
		return enc
	},
}

// playerListBody reports whether r answers with a whole player list: GET /api/players/{id}
// or the upload echo.
func playerListBody(r *http.Request) bool {
	if r.URL.Path == "/api/upload" {
		return r.Method == http.MethodPost
	}
	rest, ok := strings.CutPrefix(r.URL.Path, "/api/players/")
	return ok && rest != "" && !strings.Contains(rest, "/")
}

// acceptsEncoding reports whether an Accept-Encoding value lists coding without q=0.
func acceptsEncoding(header, coding string) bool {
	for part := range strings.SplitSeq(header, ",") {
		name, params, _ := strings.Cut(part, ";")
		if !strings.EqualFold(strings.TrimSpace(name), coding) {
			continue
		}
		for param := range strings.SplitSeq(params, ";") {
			key, value, _ := strings.Cut(strings.TrimSpace(param), "=")
			if q, err := strconv.ParseFloat(strings.TrimSpace(value), 64); strings.EqualFold(key, "q") && err == nil && q == 0 {
				return false
			}
		}
		return true
	}
	return false
}

// CompressionMiddleware compresses responses: zstd for the player-list bodies when the client
// accepts it, otherwise gzip.
func CompressionMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The same URL answers in protobuf or JSON depending on Accept (ContentNegotiator), and
		// many responses are cacheable: without Accept here, a browser can serve its cached
		// protobuf body to a JSON request.
		w.Header().Set("Vary", "Accept, Accept-Encoding")

		encoding, pool := "gzip", &compressionWriterPool
		accept := r.Header.Get("Accept-Encoding")
		if playerListBody(r) && acceptsEncoding(accept, "zstd") {
			encoding, pool = "zstd", &playerListZstdPool
		} else if !acceptsEncoding(accept, "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		// The chatbot endpoint streams Server-Sent Events and needs each status/done
		// event flushed to the client as it's written. gzip.Writer buffers internally
		// and gzipResponseWriter below doesn't implement http.Flusher, so compressing
		// this route would silently defeat the staged-status streaming entirely.
		if strings.HasPrefix(r.URL.Path, "/api/chatbot/") {
			next.ServeHTTP(w, r)
			return
		}

		// Create a span for compression middleware
		ctx, span := StartSpan(r.Context(), "http.middleware.compression")
		defer span.End()

		// Wrap the response writer with a pooled compressor
		cw := pool.Get().(pooledCompressor)
		cw.Reset(w)
		var gzipWriter *gzipResponseWriter
		defer func() {
			if gzipWriter.bodyless {
				cw.Reset(io.Discard) // a 304 or 204 has no body, not even a trailer
			}
			if err := cw.Close(); err != nil {
				span.RecordError(err)
				if GetMinLogLevel() <= LogLevelWarn {
					slog.WarnContext(ctx, "Failed to close compressed writer", "encoding", encoding, "error", err)
				}
			}
			cw.Reset(io.Discard) // release w before pooling
			pool.Put(cw)
		}()

		// Set compression headers
		w.Header().Set("Content-Encoding", encoding)

		// Create a custom response writer that writes to gzip writer
		gzipWriter = &gzipResponseWriter{
			ResponseWriter: w,
			Writer:         cw,
		}

		// Add compression metrics
		span.SetAttributes(
			attribute.String("compression.algorithm", encoding),
			attribute.Bool("compression.enabled", true),
		)

		next.ServeHTTP(gzipWriter, r.WithContext(ctx))
	})
}

// gzipResponseWriter wraps http.ResponseWriter with the pooled compressor (gzip or zstd)
type gzipResponseWriter struct {
	http.ResponseWriter
	Writer   io.Writer
	bodyless bool // the status allows no body: nothing is compressed
}

func (gzw *gzipResponseWriter) Write(data []byte) (int, error) {
	return gzw.Writer.Write(data)
}

func (gzw *gzipResponseWriter) WriteHeader(statusCode int) {
	// Remove Content-Length header as it will be incorrect after compression
	gzw.ResponseWriter.Header().Del("Content-Length")
	if statusCode == http.StatusNotModified || statusCode == http.StatusNoContent {
		gzw.bodyless = true
		gzw.ResponseWriter.Header().Del("Content-Encoding")
	}
	gzw.ResponseWriter.WriteHeader(statusCode)
}

// timeoutWriter passes a handler's response straight through to w (nothing is buffered, so a
// large response streams) until the timeout answers. After that, the handler's writes are
// dropped with http.ErrHandlerTimeout. The handler gets its own header map, copied to w on its
// first write, so the handler and the timeout never touch the same headers. The map starts as a
// copy of w's: handlers read what outer middleware set, such as the Content-Encoding that tells
// them the body is already being compressed (shouldGzipResponse).
type timeoutWriter struct {
	mu          sync.Mutex
	w           http.ResponseWriter
	header      http.Header
	wroteHeader bool
	timedOut    bool
}

func (tw *timeoutWriter) Header() http.Header { return tw.header }

func (tw *timeoutWriter) writeHeaderLocked(code int) {
	if tw.wroteHeader {
		return
	}
	tw.wroteHeader = true
	dst := tw.w.Header()
	for k, v := range tw.header {
		dst[k] = v
	}
	tw.w.WriteHeader(code)
}

func (tw *timeoutWriter) WriteHeader(code int) {
	tw.mu.Lock()
	defer tw.mu.Unlock()
	if tw.timedOut {
		return
	}
	tw.writeHeaderLocked(code)
}

func (tw *timeoutWriter) Write(p []byte) (int, error) {
	tw.mu.Lock()
	defer tw.mu.Unlock()
	if tw.timedOut {
		return 0, http.ErrHandlerTimeout
	}
	tw.writeHeaderLocked(http.StatusOK)
	return tw.w.Write(p)
}

// Flush lets a streaming handler push what it has written so far.
func (tw *timeoutWriter) Flush() {
	tw.mu.Lock()
	defer tw.mu.Unlock()
	if tw.timedOut {
		return
	}
	if f, ok := tw.w.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap exposes the underlying writer to http.ResponseController.
func (tw *timeoutWriter) Unwrap() http.ResponseWriter { return tw.w }

// timeout answers with code and message unless the handler has already started its response
// (then the partial response stands and the connection ends with it), and stops all further
// handler writes.
func (tw *timeoutWriter) timeout(code int, message string) {
	tw.mu.Lock()
	defer tw.mu.Unlock()
	if tw.timedOut {
		return
	}
	tw.timedOut = true
	if !tw.wroteHeader {
		tw.wroteHeader = true
		http.Error(tw.w, message, code)
	}
}
