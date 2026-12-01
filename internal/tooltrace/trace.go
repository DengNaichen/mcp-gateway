// Package tooltrace collects gateway spans for activity logs and optional OTLP export.
package tooltrace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

type Span struct {
	ID         string         `json:"span_id"`
	ParentID   string         `json:"parent_span_id,omitempty"`
	Name       string         `json:"name"`
	Start      time.Time      `json:"start"`
	End        time.Time      `json:"end"`
	Error      bool           `json:"error,omitempty"`
	Attributes map[string]any `json:"attributes,omitempty"`
}

type Snapshot struct {
	TraceID string `json:"trace_id"`
	Group   string `json:"group,omitempty"`
	Root    Span   `json:"root"`
	Steps   []Span `json:"steps,omitempty"`
}

type Recorder struct{ provider *sdktrace.TracerProvider }

func New(instanceID string) *Recorder {
	options := []sdktrace.TracerProviderOption{
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
		sdktrace.WithSpanProcessor(&localSpans{}),
		sdktrace.WithResource(resource.NewSchemaless(
			attribute.String("service.name", "mcp-gateway"),
			attribute.String("service.instance.id", instanceID),
		)),
	}
	if os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") != "" || os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" {
		exporter, err := otlptracehttp.New(context.Background())
		if err != nil {
			slog.Warn("set up OTLP trace exporter", "error", err)
		} else {
			options = append(options, sdktrace.WithBatcher(exporter))
		}
	}
	return &Recorder{provider: sdktrace.NewTracerProvider(options...)}
}

func (r *Recorder) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return r.provider.Shutdown(ctx)
}

type Request struct {
	span  trace.Span
	group string
	mu    sync.Mutex
	spans []Span
}

type requestKey struct{}

// Correlation carries the host identifiers that tie a gateway request to the
// agent turn that made it. Every field is optional.
type Correlation struct {
	Actor   string // authenticated gateway identity
	Agent   string // host client, e.g. "claude"
	Session string // host session or conversation
	Turn    string // host user turn (one user message)
	CallID  string // host tool call
}

// group keys requests of one turn. Host turn IDs come first; a remote W3C
// trace context is the fallback. Keys are namespaced by identity, client and
// session so IDs from different hosts or sessions never collide.
func (c Correlation) group(parent trace.SpanContext) string {
	var key string
	switch {
	case c.Turn != "":
		key = strings.Join([]string{"turn", c.Actor, c.Agent, c.Session, c.Turn}, "\x00")
	case parent.IsRemote():
		key = strings.Join([]string{"trace", c.Actor, parent.TraceID().String()}, "\x00")
	default:
		return ""
	}
	digest := sha256.Sum256([]byte(key))
	return hex.EncodeToString(digest[:])
}

func (r *Recorder) Start(ctx context.Context, name string, started time.Time, c Correlation) (context.Context, *Request) {
	request := &Request{group: c.group(trace.SpanContextFromContext(ctx))}
	attributes := []attribute.KeyValue{attribute.String("gen_ai.tool.name", name)}
	if c.Agent != "" {
		attributes = append(attributes, attribute.String("gateway.agent", c.Agent))
	}
	if c.CallID != "" {
		attributes = append(attributes, attribute.String("gen_ai.tool.call.id", c.CallID))
	}
	ctx = context.WithValue(ctx, requestKey{}, request)
	ctx, request.span = r.provider.Tracer("mcp-gateway").Start(ctx, name,
		trace.WithTimestamp(started),
		trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(attributes...),
	)
	return ctx, request
}

func (r *Request) Finish(outcome string, ended time.Time) Snapshot {
	r.span.SetAttributes(attribute.String("gateway.outcome", outcome))
	if outcome == "error" {
		r.span.SetStatus(codes.Error, "")
	}
	r.span.End(trace.WithTimestamp(ended))
	rootID := r.span.SpanContext().SpanID().String()
	snapshot := Snapshot{TraceID: r.span.SpanContext().TraceID().String(), Group: r.group}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, span := range r.spans {
		if span.ID == rootID {
			snapshot.Root = span
		} else {
			snapshot.Steps = append(snapshot.Steps, span)
		}
	}
	slices.SortStableFunc(snapshot.Steps, func(a, b Span) int { return a.Start.Compare(b.Start) })
	return snapshot
}

// localSpans receives exactly the SDK spans created in a gateway request.
// OnEnd is synchronous, so once Finish returns the local snapshot is ready.
type localSpans struct{ requests sync.Map }

func (processor *localSpans) OnStart(ctx context.Context, span sdktrace.ReadWriteSpan) {
	if request, _ := ctx.Value(requestKey{}).(*Request); request != nil {
		processor.requests.Store(span.SpanContext().SpanID(), request)
	}
}

func (processor *localSpans) OnEnd(span sdktrace.ReadOnlySpan) {
	value, ok := processor.requests.LoadAndDelete(span.SpanContext().SpanID())
	if !ok {
		return
	}
	step := Span{
		ID: span.SpanContext().SpanID().String(), Name: span.Name(),
		Start: span.StartTime(), End: span.EndTime(), Error: span.Status().Code == codes.Error,
	}
	if parent := span.Parent(); parent.IsValid() {
		step.ParentID = parent.SpanID().String()
	}
	for _, field := range span.Attributes() {
		switch string(field.Key) {
		case "gateway.outcome", "gateway.candidates", "gateway.selected", "gateway.service", "gateway.protocol", "gateway.agent",
			"gateway.bm25_top_k", "gateway.bm25_fallback",
			"gen_ai.tool.name", "gen_ai.tool.call.id", "gen_ai.request.model", "gen_ai.usage.input_tokens", "gen_ai.usage.output_tokens":
			if step.Attributes == nil {
				step.Attributes = make(map[string]any)
			}
			step.Attributes[string(field.Key)] = field.Value.AsInterface()
		}
	}
	request := value.(*Request)
	request.mu.Lock()
	request.spans = append(request.spans, step)
	request.mu.Unlock()
}

func (*localSpans) Shutdown(context.Context) error   { return nil }
func (*localSpans) ForceFlush(context.Context) error { return nil }
