package tooltrace

import (
	"context"
	"crypto/rand"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// Each gateway span records local audit attributes while forwarding telemetry
// to the host provider. The outward span context retains the host sampling flag.
type mirrorProvider struct {
	trace.TracerProvider
	audit trace.TracerProvider
}

func (p *mirrorProvider) Tracer(name string, opts ...trace.TracerOption) trace.Tracer {
	return &mirrorTracer{Tracer: p.TracerProvider.Tracer(name, opts...), audit: p.audit.Tracer(name, opts...), provider: p}
}

type mirrorTracer struct {
	trace.Tracer
	audit    trace.Tracer
	provider *mirrorProvider
}
type auditIDKey struct{}
type auditIDs struct{}

func (auditIDs) NewIDs(ctx context.Context) (trace.TraceID, trace.SpanID) {
	sc, _ := ctx.Value(auditIDKey{}).(trace.SpanContext)
	tid := sc.TraceID()
	if !tid.IsValid() {
		rand.Read(tid[:])
	}
	return tid, (auditIDs{}).NewSpanID(ctx, tid)
}
func (auditIDs) NewSpanID(ctx context.Context, _ trace.TraceID) trace.SpanID {
	sc, _ := ctx.Value(auditIDKey{}).(trace.SpanContext)
	id := sc.SpanID()
	if !id.IsValid() {
		rand.Read(id[:])
	}
	return id
}
func (t *mirrorTracer) Start(ctx context.Context, name string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	hostCtx, host := t.Tracer.Start(ctx, name, opts...)
	auditCtx := ctx
	if parent, ok := trace.SpanFromContext(ctx).(*mirrorSpan); ok {
		auditCtx = trace.ContextWithSpan(ctx, parent.audit)
	}
	id := host.SpanContext()
	// A no-op tracer can return the parent unchanged. Reusing its span ID
	// would merge siblings in the local snapshot.
	if id.SpanID() == trace.SpanContextFromContext(ctx).SpanID() {
		id = id.WithSpanID(trace.SpanID{})
	}
	auditCtx = context.WithValue(auditCtx, auditIDKey{}, id)
	_, audit := t.audit.Start(auditCtx, name, opts...)
	span := &mirrorSpan{Span: host, audit: audit, provider: t.provider}
	return trace.ContextWithSpan(hostCtx, span), span
}

type mirrorSpan struct {
	trace.Span
	audit    trace.Span
	provider *mirrorProvider
}

func (s *mirrorSpan) TracerProvider() trace.TracerProvider { return s.provider }
func (s *mirrorSpan) SetAttributes(attrs ...attribute.KeyValue) {
	s.audit.SetAttributes(attrs...)
	s.Span.SetAttributes(attrs...)
}
func (s *mirrorSpan) SetStatus(code codes.Code, msg string) {
	s.audit.SetStatus(code, msg)
	s.Span.SetStatus(code, msg)
}
func (s *mirrorSpan) End(opts ...trace.SpanEndOption) { s.audit.End(opts...); s.Span.End(opts...) }
