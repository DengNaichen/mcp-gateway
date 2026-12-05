package routing

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func startRoutingCall(ctx context.Context, name string, candidates int) (context.Context, func(Usage, int, error)) {
	next, span := trace.SpanFromContext(ctx).TracerProvider().Tracer("mcp-gateway/routing").Start(ctx, name,
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(attribute.Int("gateway.candidates", candidates)),
	)
	return next, func(usage Usage, selected int, err error) {
		span.SetAttributes(
			attribute.Int("gen_ai.usage.input_tokens", usage.PromptTokens),
			attribute.Int("gen_ai.usage.output_tokens", usage.CompletionTokens),
		)
		if err != nil {
			span.SetStatus(codes.Error, "")
		} else {
			span.SetAttributes(attribute.Int("gateway.selected", selected))
		}
		span.End()
	}
}

func startBM25Stage(ctx context.Context, candidates, topK int) func(int, bool) {
	_, span := trace.SpanFromContext(ctx).TracerProvider().Tracer("mcp-gateway/routing").Start(ctx, "routing.bm25",
		trace.WithAttributes(attribute.Int("gateway.candidates", candidates), attribute.Int("gateway.bm25_top_k", topK)),
	)
	return func(selected int, fallback bool) {
		span.SetAttributes(attribute.Int("gateway.selected", selected), attribute.Bool("gateway.bm25_fallback", fallback))
		span.End()
	}
}
