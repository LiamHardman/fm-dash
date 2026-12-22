package main

import (
	"context"
	"log/slog"
)

// Structured logging helpers with trace context that respect LOG_LEVEL
func logDebug(ctx context.Context, msg string, args ...any) {
	if shouldLog(LogLevelDebug) {
		slog.DebugContext(ctx, msg, args...)
	}
}

func logInfo(ctx context.Context, msg string, args ...any) {
	if shouldLog(LogLevelInfo) {
		slog.InfoContext(ctx, msg, args...)
	}
}

func logWarn(ctx context.Context, msg string, args ...any) {
	if shouldLog(LogLevelWarn) {
		slog.WarnContext(ctx, msg, args...)
	}
}

func logError(ctx context.Context, msg string, args ...any) {
	if shouldLog(LogLevelCritical) {
		slog.ErrorContext(ctx, msg, args...)
	}
}
