package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"gatewaylab/internal/access"
	"gatewaylab/internal/buildinfo"
	"gatewaylab/internal/gateway"
	"gatewaylab/internal/mcputil"
	"gatewaylab/internal/scope"
)

func metaToolSchema(properties map[string]any, required ...string) map[string]any {
	if required == nil {
		required = []string{}
	}
	return map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": true}
}

func mcpHeader(req *mcp.CallToolRequest, name string) string {
	if req != nil && req.Extra != nil {
		return req.Extra.Header.Get(name)
	}
	return ""
}

func (g *server) ensureMCPCallScope(ctx context.Context, req *mcp.CallToolRequest, toolName string) (context.Context, []byte, error) {
	raw := []byte(req.Params.Arguments)
	if _, ok := scope.RequestScopeFrom(ctx); ok {
		return ctx, raw, nil
	}
	return g.scope.ResolveMCPToolCallScope(ctx, mcpHeader(req, "X-Gateway-Agent"), toolName, raw)
}

// toolError reports a failed meta-tool call as a tool result with isError set,
// as the MCP spec asks for tool execution errors. The agent gets the same
// machine-readable body as HTTP callers (code, retry_after_seconds) plus the
// HTTP-equivalent status, so it can decide to wait, fix input or change
// approach without parsing prose. The message keeps the full (redacted) cause
// chain, which agents need to correct their arguments.
func (g *server) toolError(err error) (*mcp.CallToolResult, error) {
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
	b, encodeErr := json.Marshal(payload)
	if encodeErr != nil {
		return nil, fmt.Errorf("encode tool error: %w", encodeErr)
	}
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}, StructuredContent: payload}, nil
}

func (g *server) mcpServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "gateway-lab", Version: buildinfo.Current().Version}, &mcp.ServerOptions{
		Instructions: "Use read_reference when task-relevant guidance or reference material may be available. List visible packs by omitting pack, then open an entry and follow relevant paths or next_offset as needed.",
	})
	s.AddTool(&mcp.Tool{Name: "discover_tools", Description: "Describe your current task to discover a small set of authorized tools. Returns real tool IDs, schemas and usage reasons. Use invoke_tool to execute them. Rediscover as the task changes.", InputSchema: metaToolSchema(map[string]any{
		"summary_only": map[string]any{"type": "boolean", "description": "Return capability summaries; use get_tool_schema for the selected tool"},
		"intent":       map[string]any{"type": "string", "description": "The capability needed now, in natural language"}, "context": map[string]any{"type": "string", "description": "Relevant known facts and previous attempts"}, "actor": map[string]any{"type": "string", "enum": []string{"developer", "observer"}, "description": "Simulated identity only"},
		"services": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Service IDs to search within when the task names a service (for example [\"github\"]); omit to search every service"},
	}, "intent")}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		started := time.Now()
		scopedCtx, cleanArgs, scopeErr := g.ensureMCPCallScope(ctx, req, "discover_tools")
		if scopeErr != nil {
			g.gw.RecordAgentTool("discover_tools", access.RequestActor(ctx, mcpHeader(req, "X-Gateway-Actor")), started, scopeErr)
			return g.toolError(scopeErr)
		}
		var in gateway.DiscoverRequest
		if err := json.Unmarshal(cleanArgs, &in); err != nil {
			return g.toolError(invalid(fmt.Sprintf("discover_tools 参数无效: %v", err)))
		}
		if hdrActor := mcpHeader(req, "X-Gateway-Actor"); hdrActor != "" {
			in.Actor = hdrActor
		}
		out, err := g.gw.Discover(scopedCtx, in)
		g.gw.RecordAgentTool("discover_tools", access.RequestActor(scopedCtx, in.Actor), started, err)
		if err != nil {
			return g.toolError(err)
		}
		return mcputil.Result(discoveryPresentation(out, in.SummaryOnly))
	})
	s.AddTool(&mcp.Tool{Name: "get_tool_schema", Description: "Read the current schema of an enabled authorized tool after summary discovery.", InputSchema: metaToolSchema(map[string]any{"tool_id": map[string]any{"type": "string"}, "actor": map[string]any{"type": "string"}}, "tool_id")}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		scopedCtx, cleanArgs, scopeErr := g.ensureMCPCallScope(ctx, req, "get_tool_schema")
		if scopeErr != nil {
			return g.toolError(scopeErr)
		}
		var in struct {
			ToolID string `json:"tool_id"`
			Actor  string `json:"actor"`
		}
		if err := json.Unmarshal(cleanArgs, &in); err != nil {
			return g.toolError(invalid("schema 请求参数无效"))
		}
		if hdrActor := mcpHeader(req, "X-Gateway-Actor"); hdrActor != "" {
			in.Actor = hdrActor
		}
		tool, err := g.gw.ToolSchema(scopedCtx, in.ToolID, in.Actor)
		if err != nil {
			return g.toolError(err)
		}
		return mcputil.Result(tool)
	})
	s.AddTool(&mcp.Tool{Name: "invoke_tool", Description: "Execute a registered tool ID returned by discover_tools using arguments matching its input_schema. Authorization, enablement and schema are checked again. Optional fields projects nested response paths.", InputSchema: metaToolSchema(map[string]any{
		"tool_id":     map[string]any{"type": "string"},
		"arguments":   map[string]any{"type": "object"},
		"skill_id":    map[string]any{"type": "string", "description": "Optional caller declaration checked against the skill allowlist"},
		"approval_id": map[string]any{"type": "string", "description": "Approval ID returned by a previous invocation with the same arguments"},
		"fields":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		"actor":       map[string]any{"type": "string", "enum": []string{"developer", "observer"}},
	}, "tool_id", "arguments")}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		started := time.Now()
		scopedCtx, cleanArgs, scopeErr := g.ensureMCPCallScope(ctx, req, "invoke_tool")
		if scopeErr != nil {
			g.gw.RecordAgentTool("invoke_tool", access.RequestActor(ctx, mcpHeader(req, "X-Gateway-Actor")), started, scopeErr)
			return g.toolError(scopeErr)
		}
		var in gateway.InvokeRequest
		if err := json.Unmarshal(cleanArgs, &in); err != nil {
			return g.toolError(invalid(fmt.Sprintf("invoke_tool 参数无效: %v", err)))
		}
		if hdrActor := mcpHeader(req, "X-Gateway-Actor"); hdrActor != "" {
			in.Actor = hdrActor
		}
		out, err := g.gw.Invoke(scopedCtx, in)
		g.gw.RecordAgentTool("invoke_tool", access.RequestActor(scopedCtx, in.Actor), started, err)
		if err != nil {
			return g.toolError(err)
		}
		return mcputil.Result(out)
	})
	s.AddTool(&mcp.Tool{Name: "read_reference", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}, Description: "Read authorized Markdown reference material. Omit pack to list available packs, then open a pack entry or follow a relative Markdown path. Continue with next_offset when present.", InputSchema: metaToolSchema(map[string]any{
		"pack":   map[string]any{"type": "string", "description": "Pack ID; omit to list visible packs"},
		"path":   map[string]any{"type": "string", "description": "Pack-relative Markdown path; omit to open the entry"},
		"offset": map[string]any{"type": "integer", "description": "First line to read, starting at 1"},
		"limit":  map[string]any{"type": "integer", "description": "Requested page length in lines"},
	})}, g.callReadReference)
	return s
}

func (g *server) callReadReference(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	started := time.Now()
	scopedCtx, cleanArgs, scopeErr := g.ensureMCPCallScope(ctx, req, "read_reference")
	agent := mcpHeader(req, "X-Gateway-Agent")
	var in gateway.ReadReferenceRequest
	decodeErr := json.Unmarshal(cleanArgs, &in)
	if scopeErr != nil {
		g.gw.RecordReferenceRejection(ctx, started, in, rejectedScopeEvent(agent, scopeErr), scopeErr)
		return g.toolError(scopeErr)
	}
	if decodeErr != nil {
		err := invalid("read_reference 参数无效")
		g.gw.RecordReferenceRejection(scopedCtx, started, in, scope.EventForContext(scopedCtx), err)
		return g.toolError(err)
	}
	out, err := g.gw.ReadReference(scopedCtx, in)
	if err != nil {
		return g.toolError(err)
	}
	text := referenceMarkdown(out)
	out.Markdown = ""
	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: text}},
		StructuredContent: wireReadReferenceResult(out),
	}, nil
}
