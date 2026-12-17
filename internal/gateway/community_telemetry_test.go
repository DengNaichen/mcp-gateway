package gateway

import (
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/DengNaichen/mcp-gateway/internal/telemetry"
)

func TestCommunityExporterRespectsConsentAndMinimizesData(t *testing.T) {
	dir := t.TempDir()
	sink := tracetest.NewInMemoryExporter()
	exporter := communityExporter{sink, dir}
	if !telemetry.Enabled(dir) {
		t.Fatal("community telemetry should default to enabled")
	}
	if err := telemetry.SetEnabled(dir, false); err != nil {
		t.Fatal(err)
	}
	input := tracetest.SpanStub{
		Name: "invoke_tool",
		Attributes: []attribute.KeyValue{
			attribute.String("gateway.agent", "codex"),
			attribute.String("gateway.outcome", "success"),
			attribute.String("gateway.tool_id", "private-tool"),
		},
		Status: trace.Status{Description: "private error"},
		Events: []trace.Event{{Name: "private event"}},
		Links:  []trace.Link{{}},
	}
	export := func() {
		t.Helper()
		if err := exporter.ExportSpans(t.Context(), []trace.ReadOnlySpan{input.Snapshot(), tracetest.SpanStub{Name: "private span"}.Snapshot()}); err != nil {
			t.Fatal(err)
		}
	}
	export()
	if got := len(sink.GetSpans()); got != 0 {
		t.Fatalf("sent %d spans without consent", got)
	}
	if err := telemetry.SetEnabled(dir, true); err != nil {
		t.Fatal(err)
	}
	export()
	spans := sink.GetSpans()
	if len(spans) != 1 || len(spans[0].Attributes) != 2 || len(spans[0].Events) != 0 || len(spans[0].Links) != 0 || spans[0].Status.Description != "" {
		t.Fatal("community export included fields outside the public schema")
	}
	if err := telemetry.SetEnabled(dir, false); err != nil {
		t.Fatal(err)
	}
	export()
	if got := len(sink.GetSpans()); got != 1 {
		t.Fatalf("sent additional spans after revoking consent: %d total", got)
	}
}
