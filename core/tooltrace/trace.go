// Package tooltrace collects gateway spans for activity logs and optional OTLP export.
package tooltrace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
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

type Recorder struct {
	provider     *mirrorProvider
	owned, audit *sdktrace.TracerProvider
}

func New(options ...sdktrace.TracerProviderOption) *Recorder {
	host := sdktrace.NewTracerProvider(options...)
	r := NewWithProvider(host)
	r.owned = host
	return r
}

// NewWithProvider records every gateway audit span and exports through the host provider.
// Its caller retains ownership of the host provider.
func NewWithProvider(host trace.TracerProvider) *Recorder {
	audit := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.AlwaysSample()), sdktrace.WithIDGenerator(auditIDs{}), sdktrace.WithSpanProcessor(&localSpans{}))
	return &Recorder{provider: &mirrorProvider{TracerProvider: host, audit: audit}, audit: audit}
}

// Close shuts down the trace provider and its processors. The host calls Close
// after requests using this recorder have finished.
func (r *Recorder) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err := r.audit.Shutdown(ctx)
	if r.owned != nil {
		return errors.Join(err, r.owned.Shutdown(ctx))
	}
	return err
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
	Agent   string // host client, e.g. "claude"
	Session string // host session or conversation
	Turn    string // host user turn (one user message)
	CallID  string // host tool call
}

// TurnGroup derives the group key shared by live and recovered host turns.
func TurnGroup(agent, session, turn string) string {
	return groupDigest(strings.Join([]string{"turn", agent, session, turn}, "\x00"))
}

func (c Correlation) group(parent trace.SpanContext) string {
	switch {
	case c.Turn != "":
		return TurnGroup(c.Agent, c.Session, c.Turn)
	case parent.IsValid():
		return groupDigest("trace\x00" + parent.TraceID().String())
	default:
		return ""
	}
}

func groupDigest(key string) string {
	digest := sha256.Sum256([]byte(key))
	return hex.EncodeToString(digest[:])
}

func (r *Recorder) Start(ctx context.Context, name string, started time.Time, c Correlation) (context.Context, *Request) {
	request := &Request{group: c.group(trace.SpanContextFromContext(ctx))}
	attributes := []attribute.KeyValue{attribute.String("gen_ai.tool.name", name)}
	if request.group != "" {
		source := "traceparent"
		if c.Turn != "" {
			source = "host_turn"
		}
		attributes = append(attributes, attribute.String("gateway.group", request.group), attribute.String("gateway.group_source", source))
	}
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
	auditContext := r.span.(*mirrorSpan).audit.SpanContext()
	rootID := auditContext.SpanID().String()
	snapshot := Snapshot{TraceID: auditContext.TraceID().String(), Group: r.group}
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
		case "gateway.attempts", "gateway.retries", "gateway.retry_wait_ms", "gateway.retry_outcome", "gateway.outcome", "gateway.candidates", "gateway.selected", "gateway.service", "gateway.protocol", "gateway.agent",
			"gateway.bm25_top_k", "gateway.bm25_fallback", "gateway.group_source", "gateway.phase", "gateway.dispatched",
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
