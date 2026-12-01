package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"gatewaylab/internal/buildinfo"
	"gatewaylab/internal/gateway"
	"gatewaylab/internal/input"
	"gatewaylab/internal/mcputil"
	"gatewaylab/internal/scope"
)

type mcpDiscoverInput struct {
	Intent      string   `json:"intent"`
	Context     string   `json:"context"`
	Services    []string `json:"services"`
	SummaryOnly bool     `json:"summary_only"`
}

type mcpGetToolSchemaInput struct {
	ToolID string `json:"tool_id"`
}

type mcpInvokeInput struct {
	ToolID     string         `json:"tool_id"`
	Arguments  map[string]any `json:"arguments"`
	ApprovalID string         `json:"approval_id"`
}

func decodeMCPArgs(cleanArgs []byte, dst any) error {
	trimmed := bytes.TrimSpace(cleanArgs)
	if len(trimmed) == 0 {
		trimmed = []byte("{}")
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return input.EnsureJSONEnd(dec, func(msg string) error { return fmt.Errorf("%s", msg) })
}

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

func (g *server) rejectMCPTool(ctx context.Context, name string, started time.Time, err error) (*mcp.CallToolResult, error) {
	g.gw.RecordRejectedTool(ctx, name, name, started, scope.EventForContext(ctx), err)
	return g.toolError(err)
}

func (g *server) mcpServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: buildinfo.Current().Slug, Version: buildinfo.Current().Version}, nil)
	s.AddTool(&mcp.Tool{
		Name:        "discover_tools",
		Description: "Find authorized tools by action and subject, scoped to known service IDs when available. Returns tool IDs and input schemas for invoke_tool. Set summary_only=true for short summaries.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
		InputSchema: metaToolSchema(map[string]any{
			"intent":       map[string]any{"type": "string", "description": "Use concise English keywords or a short phrase for the action and subject, such as \"list deployment logs\". Use Chinese when the target tools have Chinese descriptions."},
			"context":      map[string]any{"type": "string", "description": "Relevant known facts or previous attempts. Do not include secrets."},
			"services":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "When you know the service, pass its ID from the repository's available services list, for example [\"github\"]. Omit to search all authorized services."},
			"summary_only": map[string]any{"type": "boolean", "description": "If true, omit input_schema and return short summaries; fetch schemas via get_tool_schema."},
		}, "intent"),
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		started := time.Now()
		scopedCtx, cleanArgs, scopeErr := g.ensureMCPCallScope(ctx, req, "discover_tools")
		if scopeErr != nil {
			return g.rejectMCPTool(ctx, "discover_tools", started, scopeErr)
		}
		var in mcpDiscoverInput
		if err := decodeMCPArgs(cleanArgs, &in); err != nil {
			return g.rejectMCPTool(scopedCtx, "discover_tools", started, invalid(fmt.Sprintf("discover_tools 参数无效: %v", err)))
		}
		out, err := g.gw.Discover(scopedCtx, gateway.DiscoverRequest{
			Intent:      in.Intent,
			Context:     in.Context,
			Services:    in.Services,
			Actor:       mcpHeader(req, "X-Gateway-Actor"),
			SummaryOnly: in.SummaryOnly,
		})
		if err != nil {
			return g.toolError(err)
		}
		return mcputil.Result(mcpDiscoverPresentation(out, in.SummaryOnly))
	})
	s.AddTool(&mcp.Tool{
		Name:        "get_tool_schema",
		Description: "Fetch the full input_schema of an authorized tool returned by discover_tools.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true},
		InputSchema: metaToolSchema(map[string]any{
			"tool_id": map[string]any{"type": "string", "description": "Registered tool ID returned by discover_tools."},
		}, "tool_id"),
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		started := time.Now()
		scopedCtx, cleanArgs, scopeErr := g.ensureMCPCallScope(ctx, req, "get_tool_schema")
		if scopeErr != nil {
			return g.rejectMCPTool(ctx, "get_tool_schema", started, scopeErr)
		}
		var in mcpGetToolSchemaInput
		if err := decodeMCPArgs(cleanArgs, &in); err != nil {
			return g.rejectMCPTool(scopedCtx, "get_tool_schema", started, invalid(fmt.Sprintf("get_tool_schema 参数无效: %v", err)))
		}
		tool, err := g.gw.ToolSchema(scopedCtx, in.ToolID, mcpHeader(req, "X-Gateway-Actor"))
		if err != nil {
			return g.toolError(err)
		}
		return mcputil.Result(mcpToolSchemaPresentation(tool))
	})
	s.AddTool(&mcp.Tool{
		Name:        "invoke_tool",
		Description: "Execute an authorized tool returned by discover_tools with arguments matching its input_schema.",
		InputSchema: metaToolSchema(map[string]any{
			"tool_id":     map[string]any{"type": "string", "description": "Registered tool ID returned by discover_tools."},
			"arguments":   map[string]any{"type": "object", "description": "Arguments conforming to the tool's input_schema."},
			"approval_id": map[string]any{"type": "string", "description": "Approval ID returned by a previous approval_required response; retry with the exact same arguments."},
		}, "tool_id", "arguments"),
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		started := time.Now()
		scopedCtx, cleanArgs, scopeErr := g.ensureMCPCallScope(ctx, req, "invoke_tool")
		if scopeErr != nil {
			return g.rejectMCPTool(ctx, "invoke_tool", started, scopeErr)
		}
		var in mcpInvokeInput
		if err := decodeMCPArgs(cleanArgs, &in); err != nil {
			return g.rejectMCPTool(scopedCtx, "invoke_tool", started, invalid(fmt.Sprintf("invoke_tool 参数无效: %v", err)))
		}
		out, err := g.gw.Invoke(scopedCtx, gateway.InvokeRequest{
			ToolID:     in.ToolID,
			Arguments:  in.Arguments,
			ApprovalID: in.ApprovalID,
			Actor:      mcpHeader(req, "X-Gateway-Actor"),
			SkillID:    mcpHeader(req, "X-Gateway-Skill"),
		})
		if err != nil {
			return g.toolError(err)
		}
		return mcputil.Result(mcpInvokePresentation(out))
	})
	return s
}
