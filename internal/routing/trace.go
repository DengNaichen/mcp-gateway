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
