package main

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"runtime/debug"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

var tracer = otel.Tracer("v2fmdash-api")

// StartSpan creates a new span with the given operation name
//
//nolint:ireturn // OpenTelemetry API requires interface return
func StartSpan(ctx context.Context, operationName string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	if !otelEnabled {
		return ctx, trace.SpanFromContext(ctx)
	}

	// Add caller information
	pc, file, line, ok := runtime.Caller(1)
	if ok {
		fn := runtime.FuncForPC(pc)
		opts = append(opts, trace.WithAttributes(
			attribute.String("code.function", fn.Name()),
			attribute.String("code.filepath", file),
			attribute.Int("code.lineno", line),
		))
	}

	return tracer.Start(ctx, operationName, opts...)
}

// StartSpanWithAttributes creates a new span with the given operation name and attributes
//
//nolint:ireturn // OpenTelemetry API requires interface return
func StartSpanWithAttributes(ctx context.Context, operationName string, attrs []attribute.KeyValue, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	if !otelEnabled {
		return ctx, trace.SpanFromContext(ctx)
	}

	opts = append(opts, trace.WithAttributes(attrs...))
	return StartSpan(ctx, operationName, opts...)
}

// AddSpanEvent adds an event to the current span
func AddSpanEvent(ctx context.Context, eventName string, attrs ...attribute.KeyValue) {
	if !otelEnabled {
		return
	}

	span := trace.SpanFromContext(ctx)
	span.AddEvent(eventName, trace.WithAttributes(attrs...))
}

// SetSpanAttributes adds attributes to the current span
func SetSpanAttributes(ctx context.Context, attrs ...attribute.KeyValue) {
	if !otelEnabled {
		return
	}

	span := trace.SpanFromContext(ctx)
	span.SetAttributes(attrs...)
}

// RecordError records an error on the current span and sets status with enhanced context
func RecordError(ctx context.Context, err error, description string, opts ...ErrorOption) {
	if !otelEnabled || err == nil {
		return
	}

	span := trace.SpanFromContext(ctx)
	span.RecordError(err)
	span.SetStatus(codes.Error, description)

	// Apply error options for enhanced context
	errorInfo := &ErrorInfo{
		ErrorType:    fmt.Sprintf("%T", err),
		ErrorMessage: err.Error(),
		Description:  description,
	}

	for _, opt := range opts {
		opt(errorInfo)
	}

	// Enhanced error attributes -- span-only; error.message/error.stacktrace are unbounded
	// free text and must never reach a metric attribute (see metricAttrs below).
	attrs := []attribute.KeyValue{
		attribute.String("error.type", errorInfo.ErrorType),
		attribute.String("error.message", errorInfo.ErrorMessage),
		attribute.String("error.description", errorInfo.Description),
		attribute.String("error.stacktrace", string(debug.Stack())),
	}

	if errorInfo.ErrorCode != "" {
		attrs = append(attrs, attribute.String("error.code", errorInfo.ErrorCode))
	}
	if errorInfo.ErrorCategory != "" {
		attrs = append(attrs, attribute.String("error.category", errorInfo.ErrorCategory))
	}
	if errorInfo.UserID != "" {
		attrs = append(attrs, attribute.String("error.user_id", errorInfo.UserID))
	}
	if errorInfo.RequestID != "" {
		attrs = append(attrs, attribute.String("error.request_id", errorInfo.RequestID))
	}
	if errorInfo.Severity != "" {
		attrs = append(attrs, attribute.String("error.severity", errorInfo.Severity))
	}
	if errorInfo.Feature != "" {
		attrs = append(attrs, attribute.String("fm24.llm.feature", errorInfo.Feature))
	}
	if errorInfo.Route != "" {
		attrs = append(attrs, attribute.String("http.route", errorInfo.Route))
	}

	span.SetAttributes(attrs...)

	// Record error metric with only bounded attributes. error.message/error.stacktrace are
	// free text (unique per call, often per-request) and must never become Prometheus label
	// values -- found live while wiring WriteErrorResponse's 93 call sites through this path
	// (app-observability map, ticket 02); fixed here since every caller of RecordError shares
	// this one function, including the three already-shipped LLM features.
	if errorEventsTotal != nil {
		metricAttrs := []attribute.KeyValue{
			attribute.String("error.type", errorInfo.ErrorType),
		}
		if errorInfo.ErrorCode != "" {
			metricAttrs = append(metricAttrs, attribute.String("error.code", errorInfo.ErrorCode))
		}
		if errorInfo.ErrorCategory != "" {
			metricAttrs = append(metricAttrs, attribute.String("error.category", errorInfo.ErrorCategory))
		}
		if errorInfo.Severity != "" {
			metricAttrs = append(metricAttrs, attribute.String("error.severity", errorInfo.Severity))
		}
		if errorInfo.Route != "" {
			metricAttrs = append(metricAttrs, attribute.String("http.route", errorInfo.Route))
		}
		if errorInfo.Feature != "" {
			metricAttrs = append(metricAttrs, attribute.String("fm24.llm.feature", errorInfo.Feature))
		}
		errorEventsTotal.Add(ctx, 1, metric.WithAttributes(metricAttrs...))
	}

	// Log error with trace correlation and enhanced context
	logAttrs := []any{
		"error", err.Error(),
		"description", description,
		"error_type", errorInfo.ErrorType,
	}

	if errorInfo.ErrorCode != "" {
		logAttrs = append(logAttrs, "error_code", errorInfo.ErrorCode)
	}
	if errorInfo.ErrorCategory != "" {
		logAttrs = append(logAttrs, "error_category", errorInfo.ErrorCategory)
	}
	if errorInfo.Severity != "" {
		logAttrs = append(logAttrs, "error_severity", errorInfo.Severity)
	}
	if errorInfo.Feature != "" {
		logAttrs = append(logAttrs, "llm_feature", errorInfo.Feature)
	}

	if GetMinLogLevel() <= LogLevelCritical {
		slog.ErrorContext(ctx, "Operation failed", sanitizeLogArgs(logAttrs)...)
	}
}

// ErrorInfo holds enhanced error context
type ErrorInfo struct {
	ErrorType     string
	ErrorMessage  string
	Description   string
	ErrorCode     string
	ErrorCategory string
	UserID        string
	RequestID     string
	Severity      string
	Feature       string
	Route         string
}

// ErrorOption allows customizing error recording
type ErrorOption func(*ErrorInfo)

// WithErrorCode adds an error code
func WithErrorCode(code string) ErrorOption {
	return func(info *ErrorInfo) {
		info.ErrorCode = code
	}
}

// WithRoute tags the bounded route pattern (e.g. r.Pattern from ServeMux -- "/api/players/",
// never a raw path containing a dataset ID or other per-request identifier) an error belongs
// to, so fm24_error_events_total can be broken down by route without cardinality risk
// (app-observability map ticket 02, added while fixing WriteErrorResponse).
func WithRoute(route string) ErrorOption {
	return func(info *ErrorInfo) {
		info.Route = route
	}
}

// WithErrorCategory categorizes the error (e.g., "validation", "network", "database")
func WithErrorCategory(category string) ErrorOption {
	return func(info *ErrorInfo) {
		info.ErrorCategory = category
	}
}

// WithSeverity sets error severity (e.g., "low", "medium", "high", "critical")
func WithSeverity(severity string) ErrorOption {
	return func(info *ErrorInfo) {
		info.Severity = severity
	}
}

// WithFeature tags which LLM feature ("who_to_sign" | "chatbot" | "scout_report") an
// error belongs to, so errorEventsTotal can be filtered per feature for a failure-rate
// breakdown (tracing map ticket 01/02).
func WithFeature(feature string) ErrorOption {
	return func(info *ErrorInfo) {
		info.Feature = feature
	}
}

// GetTraceID returns the trace ID from the current context
func GetTraceID(ctx context.Context) string {
	if !otelEnabled {
		return ""
	}

	span := trace.SpanFromContext(ctx)
	if !span.SpanContext().IsValid() {
		return ""
	}

	return span.SpanContext().TraceID().String()
}

// GetSpanID returns the span ID from the current context
func GetSpanID(ctx context.Context) string {
	if !otelEnabled {
		return ""
	}

	span := trace.SpanFromContext(ctx)
	if !span.SpanContext().IsValid() {
		return ""
	}

	return span.SpanContext().SpanID().String()
}

// RecordToolCall records a short span for one in-process tool execution within an LLM
// tool-calling loop (find_players/search_players/find_comparable_players, etc.) — shared
// by all three LLM features (tracing map ticket 01). argsJSON is captured verbatim (the
// map's locked no-redaction decision — this is a self-hosted BYOK tool, no PII concern).
func RecordToolCall(ctx context.Context, toolName string, argsJSON string, resultCount int) {
	if !otelEnabled {
		return
	}

	_, span := StartSpan(ctx, "gen_ai.tool.execute")
	defer span.End()

	span.SetAttributes(
		attribute.String("gen_ai.tool.name", toolName),
		attribute.String("fm24.llm.tool.arguments", argsJSON),
		attribute.Int("fm24.llm.tool.result_count", resultCount),
	)
	span.SetStatus(codes.Ok, "Tool call executed")
}
