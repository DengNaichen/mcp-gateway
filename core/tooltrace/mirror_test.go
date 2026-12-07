package tooltrace

import (
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

func TestAuditWithUnsampledHostTrace(t *testing.T) {
	r := New(sdktrace.WithSampler(sdktrace.NeverSample()))
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	ctx, req := r.Start(t.Context(), "invoke", time.Now(), Correlation{})
	if trace.SpanContextFromContext(ctx).IsSampled() {
		t.Fatal("changed host sampling decision")
	}
	_, child := trace.SpanFromContext(ctx).TracerProvider().Tracer("upstream").Start(ctx, "call")
	child.End()
	got := req.Finish("success", time.Now())
	if got.Root.Name != "invoke" || len(got.Steps) != 1 || got.Steps[0].ParentID != got.Root.ID {
		t.Fatalf("snapshot: %+v", got)
	}
}
