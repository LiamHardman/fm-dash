package main

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// escapeLogText keeps a log entry on one line, so text from a request can't forge another.
func escapeLogText(s string) string {
	s = strings.ReplaceAll(s, "\n", "\\n")
	return strings.ReplaceAll(s, "\r", "\\r")
}

// sanitizeLogArgs applies escapeLogText to the text in a list of slog arguments. Numbers,
// booleans and times keep their type, so exported logs can still be filtered on them.
func sanitizeLogArgs(args []any) []any {
	out := make([]any, len(args))
	for i, arg := range args {
		out[i] = sanitizeLogArg(arg)
	}
	return out
}

func sanitizeLogArg(arg any) any {
	switch v := arg.(type) {
	case nil:
		return nil
	case string:
		return escapeLogText(v)
	case int:
		return slog.IntValue(v)
	case int32:
		return slog.Int64Value(int64(v))
	case int64:
		return slog.Int64Value(v)
	case uint32:
		return slog.Uint64Value(uint64(v))
	case uint64:
		return slog.Uint64Value(v)
	case float64:
		return slog.Float64Value(v)
	case bool:
		return slog.BoolValue(v)
	case time.Duration:
		return slog.DurationValue(v)
	case time.Time:
		return slog.TimeValue(v)
	case slog.Attr:
		return slog.Any(escapeLogText(v.Key), sanitizeLogArg(v.Value.Any()))
	default:
		// The text handler formats other values, errors included, in the same way.
		return escapeLogText(fmt.Sprintf("%+v", v))
	}
}

// Structured logging helpers with trace context that respect LOG_LEVEL
func logDebug(ctx context.Context, msg string, args ...any) {
	if shouldLog(LogLevelDebug) {
		slog.DebugContext(ctx, escapeLogText(msg), sanitizeLogArgs(args)...)
	}
}

func logInfo(ctx context.Context, msg string, args ...any) {
	if shouldLog(LogLevelInfo) {
		slog.InfoContext(ctx, escapeLogText(msg), sanitizeLogArgs(args)...)
	}
}

func logWarn(ctx context.Context, msg string, args ...any) {
	if shouldLog(LogLevelWarn) {
		slog.WarnContext(ctx, escapeLogText(msg), sanitizeLogArgs(args)...)
	}
}

func logError(ctx context.Context, msg string, args ...any) {
	if shouldLog(LogLevelCritical) {
		slog.ErrorContext(ctx, escapeLogText(msg), sanitizeLogArgs(args)...)
	}
}
