package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"
)

// shuttingDown is set once the server has been told to stop. /api/ready then answers 503.
var shuttingDown atomic.Bool

// defaultShutdownTimeout fits in Kubernetes' default 30 s grace period, with room to flush
// telemetry. Raise SHUTDOWN_TIMEOUT_SECONDS together with terminationGracePeriodSeconds.
const defaultShutdownTimeout = 25 * time.Second

func shutdownTimeout() time.Duration {
	if raw := os.Getenv("SHUTDOWN_TIMEOUT_SECONDS"); raw != "" {
		if seconds, err := strconv.Atoi(raw); err == nil && seconds > 0 {
			return time.Duration(seconds) * time.Second
		}
		slog.Warn("Ignoring invalid SHUTDOWN_TIMEOUT_SECONDS", "value", raw)
	}
	return defaultShutdownTimeout
}

// runServer serves until SIGTERM or an interrupt, then lets requests in progress and background
// Dataset saves finish within timeout. A second signal ends the process at once.
func runServer(server *http.Server, timeout time.Duration) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()

	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}
	stop()
	shuttingDown.Store(true)
	slog.Info("Shutting down", "timeout", timeout)

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	// Requests first: an upload registers its save before it finishes answering.
	err = server.Shutdown(ctx)
	if err != nil {
		slog.Warn("Some requests were still running at shutdown", "error", err)
	}
	if left := datasetSaves.wait(ctx); left > 0 {
		slog.Error("Exiting with unsaved datasets", "count", left)
		return errors.Join(err, ErrDatasetsUnsaved)
	}
	slog.Info("Shutdown complete")
	return nil
}

// healthHandler serves GET /api/health for liveness probes: it answers whenever the Go process
// can serve a request. It leaves storage out, because restarting the server cannot fix that and
// would lose unsaved Datasets; /api/ready covers it.
func healthHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}
