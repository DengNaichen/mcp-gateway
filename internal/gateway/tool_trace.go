package gateway

import (
	"context"
	"time"

	"gatewaylab/internal/access"
	"gatewaylab/internal/scope"
	"gatewaylab/internal/tooltrace"
)

func (g *Gateway) startToolTrace(ctx context.Context, name string, started time.Time, actor string) (context.Context, *tooltrace.Request) {
	host := scope.VerifiedTrace(ctx)
	return g.tracer.Start(ctx, name, started, tooltrace.Correlation{
		Actor: actor, Agent: host.Agent, Session: host.Session, Turn: host.Turn, CallID: host.CallID,
	})
}

// RecordRejectedTool adds the activity event for a meta-tool call rejected at
// the transport boundary, before the gateway operation that would record it.
// Invocations keep only the stable audit code, as Invoke does.
func (g *Gateway) RecordRejectedTool(ctx context.Context, name, title string, started time.Time, evScope scope.EventScope, err error) {
	kind := "discover"
	switch name {
	case "get_tool_schema":
		kind = "schema"
	case "invoke_tool":
		kind = "invoke"
	}
	actor := access.RequestActor(ctx, "")
	_, request := g.startToolTrace(ctx, name, started, actor)
	detail := map[string]any{"error": g.ErrorDetail(err), "scope": evScope, "trace": request.Finish("error", time.Now())}
	if kind == "invoke" {
		detail["error"] = invokeAuditError(err)
	}
	if kind != "discover" && title != name {
		detail["tool_id"] = title
	}
	g.activity.Record(kind, actor, "error", title, started, detail)
}
