package api

import (
	"context"
	"log/slog"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DengNaichen/mcp-gateway/core/mcpserver"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/scope"
)

func (g *server) ensureMCPCallScope(ctx context.Context, req *mcp.CallToolRequest, toolName string) (context.Context, []byte, error) {
	raw := []byte(req.Params.Arguments)
	if _, ok := scope.RequestScopeFrom(ctx); ok {
		return ctx, raw, nil
	}
	agent := ""
	if req.Extra != nil {
		agent = req.Extra.Header.Get("X-Gateway-Agent")
	}
	return g.scope.ResolveMCPToolCallScope(ctx, agent, toolName, raw)
}

// toolError reports a failed meta-tool call as a tool result with isError set,
// as the MCP spec asks for tool execution errors. The agent gets the same
// machine-readable body as HTTP callers (code, retry_after_seconds) plus the
// HTTP-equivalent status, so it can decide to wait, fix input or change
// approach without parsing prose. The message keeps the full (redacted) cause
// chain, which agents need to correct their arguments.
func (g *server) toolErrorPayload(err error) map[string]any {
	app := httpError(err)
	switch {
	case app == nil:
		slog.Error("gateway tool call failed", "error", err)
		app = &appError{status: 500}
	case app.cause != nil:
		slog.Warn("gateway tool call failed", "status", app.status, "error", err)
	}
	payload := app.payload(g.gw.ErrorDetail(err))
	payload["status"] = app.status
	return payload
}

func (g *server) mcpOptions() mcpserver.Options {
	p := buildinfo.Current()
	return mcpserver.Options{Implementation: mcp.Implementation{Name: p.Slug, Version: p.Version}, PrepareCall: g.ensureMCPCallScope, ErrorPayload: g.toolErrorPayload, Rejected: func(ctx context.Context, name string, start time.Time, err error) {
		g.gw.RecordRejectedTool(ctx, name, name, start, scope.EventForContext(ctx), err)
	}}
}
