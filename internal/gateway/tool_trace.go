package gateway

import (
	"context"
	"time"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/request"
	"github.com/DengNaichen/mcp-gateway/core/tooltrace"
	"github.com/DengNaichen/mcp-gateway/internal/scope"
)

func (g *Gateway) startToolTrace(ctx context.Context, name string, started time.Time) (context.Context, *tooltrace.Request) {
	host := scope.VerifiedTrace(ctx)
	return g.tracer.Start(ctx, name, started, tooltrace.Correlation{
		Agent: host.Agent, Session: host.Session, Turn: host.Turn, CallID: host.CallID,
	})
}

// RecordRejectedTool adds the activity event for a meta-tool call rejected at
// the transport boundary, before the gateway operation that would record it.
// Invocations keep only the stable audit code, as Invoke does.
func (g *Gateway) RecordRejectedTool(ctx context.Context, name, title string, started time.Time, evScope request.EventScope, err error) {
	kind := "discover"
	if name == "invoke_tool" {
		kind = "invoke"
	}
	_, request := g.startToolTrace(ctx, name, started)
	detail := map[string]any{"error": g.ErrorDetail(err), "scope": evScope, "trace": request.Finish("error", time.Now())}
	if kind == "invoke" {
		detail["error"] = core.AuditError(err)
		detail["service_failure"] = false
	}
	if kind != "discover" && title != name {
		detail["tool_id"] = title
	}
	g.activity.Record(kind, "error", title, started, detail)
}
