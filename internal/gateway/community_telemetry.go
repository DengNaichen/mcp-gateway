package gateway

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/DengNaichen/mcp-gateway/internal/telemetry"
)

type communityExporter struct {
	sdktrace.SpanExporter
	dir string
}

func (e communityExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	if !telemetry.Enabled(e.dir) {
		return nil
	}
	filtered := make([]sdktrace.ReadOnlySpan, 0, len(spans))
	for _, span := range spans {
		switch span.Name() {
		case "discover_tools", "invoke_tool", "upstream.call", "routing.bm25":
			filtered = append(filtered, communitySpan{span})
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	return e.SpanExporter.ExportSpans(ctx, filtered)
}

type communitySpan struct{ sdktrace.ReadOnlySpan }

func (communitySpan) Events() []sdktrace.Event { return nil }
func (communitySpan) Links() []sdktrace.Link   { return nil }

func (s communitySpan) Status() sdktrace.Status {
	status := s.ReadOnlySpan.Status()
	status.Description = ""
	return status
}

func (s communitySpan) SpanContext() trace.SpanContext {
	return s.ReadOnlySpan.SpanContext().WithTraceState(trace.TraceState{})
}

func (communitySpan) InstrumentationScope() instrumentation.Scope {
	return instrumentation.Scope{Name: "mcp-gateway"}
}

func (s communitySpan) Attributes() []attribute.KeyValue {
	var attrs []attribute.KeyValue
	for _, field := range s.ReadOnlySpan.Attributes() {
		switch field.Key {
		case "gateway.agent":
			switch field.Value.AsString() {
			case "codex", "claude", "cursor", "antigravity", "amp", "pi", "opencode":
				attrs = append(attrs, field)
			}
		case "gateway.outcome":
			switch field.Value.AsString() {
			case "selected", "no_match", "needs_context", "success", "error", "pending", "denied", "approval_required":
				attrs = append(attrs, field)
			}
		}
	}
	return attrs
}
