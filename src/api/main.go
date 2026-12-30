package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

var (
	otelEnabled = strings.ToLower(getEnvWithDefault("OTEL_ENABLED", "false")) == "true"
)

func getEnvWithDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// configureRuntimeMemory optimizes Go runtime settings for better memory management
func configureRuntimeMemory() {
	// Statically set GOGC to 150 for consistent performance
	debug.SetGCPercent(150)
	slog.Debug("Statically set GOGC to 150")

	// Set memory limit if specified
	if memLimit := os.Getenv("GOMEMLIMIT"); memLimit != "" {
		debug.SetMemoryLimit(parseMemoryLimit(memLimit))
		slog.Debug("Set memory limit", "limit", memLimit)
	}

	// GOMAXPROCS is left to the runtime, which follows the container's CPU limit. Setting it to
	// NumCPU, the node's cores, gets the process throttled.
	slog.Debug("Runtime configured",
		"GOMAXPROCS", runtime.GOMAXPROCS(0),
		"NumCPU", runtime.NumCPU())
}

// parseMemoryLimit parses memory limit strings like "1GB", "512MB"
func parseMemoryLimit(limit string) int64 {
	if limit == "" {
		return -1
	}

	// Simple parser for common formats
	var multiplier int64 = 1

	if len(limit) >= 2 {
		suffix := limit[len(limit)-2:]
		switch suffix {
		case "KB", "kb":
			multiplier = 1024
			limit = limit[:len(limit)-2]
		case "MB", "mb":
			multiplier = 1024 * 1024
			limit = limit[:len(limit)-2]
		case "GB", "gb":
			multiplier = 1024 * 1024 * 1024
			limit = limit[:len(limit)-2]
		}
	}

	if val, err := strconv.ParseInt(limit, 10, 64); err == nil {
		return val * multiplier
	}

	return -1 // Invalid format
}

func validateEnvironmentVariables() error {
	// Validate OTEL_EXPORTER_OTLP_ENDPOINT if set
	if endpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"); endpoint != "" {
		if !strings.Contains(endpoint, ":") {
			return WrapErrorf(ErrInvalidOTELEndpoint, "endpoint: %s (must include port)", endpoint)
		}
	}

	// Validate S3_ENDPOINT format if set
	if endpoint := os.Getenv("S3_ENDPOINT"); endpoint != "" {
		if !strings.Contains(endpoint, ":") && !strings.HasPrefix(endpoint, "http") {
			return WrapErrorf(ErrInvalidS3Endpoint, "endpoint: %s (should include port or be full URL): invalid S3_ENDPOINT format", endpoint)
		}
	}

	// Validate SERVICE_NAME doesn't contain dangerous characters
	if serviceName := os.Getenv("SERVICE_NAME"); serviceName != "" {
		if strings.ContainsAny(serviceName, " \t\n\r;|&$`") {
			return ErrInvalidServiceName
		}
	}

	return nil
}

func main() {
	if len(os.Args) > 1 && os.Args[1] != "serve" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		code := RunCLI(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
		stop()
		os.Exit(code)
	}
	if len(os.Args) > 2 {
		slog.Error("serve does not accept positional arguments")
		os.Exit(2)
	}
	// Validate environment variables first
	if err := validateEnvironmentVariables(); err != nil {
		slog.Error("Environment validation failed", "error", err)
		os.Exit(1)
	}

	// Configure Go runtime for better memory management
	configureRuntimeMemory()

	// Determine port for HTTP server with validation
	port := os.Getenv("PORT")
	if port == "" {
		port = "8091" // Default port for the Go API
	} else {
		// Validate port is a valid number and in reasonable range
		if portNum, err := strconv.Atoi(port); err != nil || portNum <= 0 || portNum > 65535 {
			slog.Error("Invalid PORT environment variable. Must be a number between 1-65535", "port", port)
			os.Exit(1)
		}
	}

	// Initialize OpenTelemetry (tracing and metrics) if enabled
	var cleanup func(context.Context) error
	if otelEnabled {
		cleanup = initOTel()
		if cleanup == nil {
			slog.Error("Failed to initialize OpenTelemetry: initOTel returned nil cleanup function")
			os.Exit(1)
		}
		slog.Debug("OpenTelemetry initialized", "logs_streaming", true)

	} else {
		slog.Info("OpenTelemetry disabled", "logs_streaming", false)
	}

	// Initialize storage system
	InitStore()

	// Initialize in-memory cache
	InitInMemoryCache()

	// Initialize memory optimizations
	InitializeMemoryOptimizations()

	// Initialize advanced memory optimizer (starts periodic profiler snapshots
	// consumed by the /api/memory-profile debug endpoints)
	InitializeMemoryProfiler()

	// Start automatic cleanup scheduler for old datasets
	StartCleanupScheduler()

	// Start async configuration loading in background
	go func() {
		configInitOnce.Do(initializeConfigAsync)
	}()

	// Initialize regen fallback face cache
	initRegenCache()

	// Start performance monitoring (log metrics every 30 seconds)
	StartPerformanceMonitoring(30 * time.Second)
	// Create HTTP server with timeouts and middleware
	mux := http.NewServeMux()

	// 1. Panic Recovery (outermost - catches all panics)
	// 2. Request Context (adds request ID and other context)
	// 3. CORS (early for preflight requests)
	// 4. Compression (before logging to compress logs too)
	// 5. Logging (captures all request/response data)
	// 6. Timeout (inner control)
	var handler http.Handler = mux
	handler = RequestTimeoutMiddlewareFunc(func(r *http.Request) time.Duration {
		// Who to Sign drives a multi-round LLM tool-calling loop against OpenAI, which
		// legitimately takes longer than the app-wide default.
		if strings.HasPrefix(r.URL.Path, "/api/who-to-sign/") {
			return 120 * time.Second
		}
		// Scout Report drives the same shape of multi-round LLM tool-calling loop.
		if strings.HasPrefix(r.URL.Path, "/api/scout-report/") {
			return 120 * time.Second
		}
		// Chatbot drives the same shape of loop per turn, streamed via SSE.
		if strings.HasPrefix(r.URL.Path, "/api/chatbot/") {
			return 120 * time.Second
		}
		// Generating a card image is one call that may take up to two minutes.
		if strings.HasPrefix(r.URL.Path, "/api/player-images/") {
			return 120 * time.Second
		}
		return 30 * time.Second
	})(handler) // request timeout, per-route
	handler = LoggingMiddleware(handler)
	handler = CompressionMiddleware(handler) // Add compression middleware
	handler = CORSMiddleware(handler)
	handler = RequestContextMiddleware(handler)
	handler = PanicRecoveryMiddleware(handler)

	registerRoutes(mux)
	startDebugServer()

	// Create server with proper timeouts.
	//
	// WriteTimeout is a raw connection-level deadline enforced by net/http itself — it
	// starts when request headers finish being read and covers the entire handler
	// execution plus response write, independent of any per-request context.Context
	// deadline set by RequestTimeoutMiddlewareFunc above. It must therefore be at least
	// as large as the longest per-route budget that middleware hands out (currently 120s
	// for /api/who-to-sign/), or net/http will kill the connection out from under a
	// still-running handler well before its context deadline fires — which surfaced as
	// intermittent 502s on who-to-sign requests that legitimately ran past 30s.
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadTimeout:       15 * time.Second,  // Time to read request
		WriteTimeout:      130 * time.Second, // Time to write response — must exceed the largest per-route timeout above
		IdleTimeout:       60 * time.Second,  // Time to keep connection open
		ReadHeaderTimeout: 5 * time.Second,   // Time to read request headers
	}

	slog.Debug("Server starting",
		"port", port,
		"url", "http://localhost:"+port,
		"read_timeout", "15s",
		"write_timeout", "130s",
		"idle_timeout", "60s")

	exitCode := 0
	if err := runServer(server, shutdownTimeout()); err != nil {
		slog.Error("Server stopped", "error", err)
		exitCode = 1
	}
	if cleanup != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		if err := cleanup(ctx); err != nil {
			LogWarn("Warning: Error during OpenTelemetry cleanup: %v", err)
		}
		cancel()
	}
	os.Exit(exitCode)
}
