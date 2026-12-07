package core

import (
	"context"
	"errors"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/registry"

	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/request"
	"github.com/DengNaichen/mcp-gateway/internal/remote"
)

// RecordRejectedTool adds the activity event for a meta-tool call rejected at
// the transport boundary, before the gateway operation that would record it.
// Invocations keep only the stable audit code, as Invoke does.
func (g *Runtime) RecordRejectedTool(ctx context.Context, name, title string, started time.Time, observed *request.EventScope, err error) {
	kind := "discover"
	if name == "discover_tools" && title != name {
		title = g.opts.DiscoverAuditTitle(title)
	}
	if name == "invoke_tool" {
		kind = "invoke"
	}
	id, _ := g.opts.ResolveIdentity(ctx)
	if observed != nil {
		id.Scope = *observed
	}
	ctx, span := g.opts.Tracer.Start(ctx, name, started, id.Trace)
	t := span.Finish("error", time.Now())
	detail := map[string]any{"error": g.opts.ErrorDetail(err), "scope": id.Scope, "trace": t}
	if kind == "invoke" {
		detail["error"] = auditError(err)
		detail["service_failure"] = false
	}
	if kind != "discover" && title != name {
		detail["tool_id"] = title
	}
	g.opts.Audit(ctx, Event{ID: newID(), TraceID: t.TraceID, Duration: time.Since(started), ErrorCode: auditFaultCode(err), Subject: id.Principal.Subject, Kind: kind, Status: "error", Title: title, Started: started, Detail: detail})
}

// Invocation errors may contain raw downstream payloads or schema values.
// The ledger only persists a stable error description.
func auditError(err error) string {
	if errors.Is(err, remote.ErrInvalid) {
		return "Tool call failed"
	}
	var fe *fault.Error
	if errors.As(err, &fe) {
		if fe.RecoveryMessage() != "" {
			return "Upstream tool call failed"
		}
		if fe.Code != "" {
			return fe.Code
		}
		switch fe.Kind {
		case fault.Invalid:
			return "Invalid tool arguments"
		case fault.NotFound:
			return "Tool not found"
		case fault.Upstream:
			return "Upstream tool call failed"
		}
	}
	var se interface{ AuditCode() string }
	if errors.As(err, &se) && se.AuditCode() != "" {
		return se.AuditCode()
	}
	return "Tool call failed"
}

// NewAuditRedactor resolves secret references before an audit receiver persists events.
func NewAuditRedactor(servers []registry.Server, lookup func(registry.Server) func(string) string, extra []string) AuditRedactor {
	return remote.NewAuditRedactor(servers, lookup, extra)
}

type AuditRedactor = remote.AuditRedactor

func auditFaultCode(err error) string {
	if e, ok := errors.AsType[*fault.Error](err); ok {
		return e.Code
	}
	return ""
}
