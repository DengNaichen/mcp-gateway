package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/internal/httpfault"
	"github.com/DengNaichen/mcp-gateway/internal/input"
	"github.com/DengNaichen/mcp-gateway/internal/mcputil"
)

type mcpDiscoverInput struct {
	Intent   string   `json:"intent"`
	Context  string   `json:"context"`
	Services []string `json:"services"`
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

// alwaysLoadMeta lets Claude Code and Antigravity preload the two gateway
// entry points when they support the client's always-load marker.
func alwaysLoadMeta() mcp.Meta {
	return mcp.Meta{
		"anthropic/alwaysLoad":   true,
		"antigravity/alwaysLoad": true,
	}
}

// New constructs an MCP server with the two gateway tools.
func New(runtime *core.Runtime, opts Options) *mcp.Server {
	s := mcp.NewServer(&opts.Implementation, nil)
	RegisterTools(s, runtime, opts)
	return s
}

// RegisterTools installs discover_tools and invoke_tool on a host server, replacing
// any tools with those names. The host supplies the implementation identity
// when constructing the server.
func RegisterTools(s *mcp.Server, runtime *core.Runtime, opts Options) {
	discoverAnnotations := &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true}
	var invokeAnnotations *mcp.ToolAnnotations
	if opts.NonDestructiveHint {
		discoverAnnotations.DestructiveHint = new(false)
		invokeAnnotations = &mcp.ToolAnnotations{DestructiveHint: new(false)}
	}
	s.AddTool(&mcp.Tool{
		Name:        "discover_tools",
		Meta:        alwaysLoadMeta(),
		Description: "Find authorized tools by action and subject, scoped to known service IDs when available. Request related lookup and action tools together. Returns tool IDs and full input schemas for invoke_tool.",
		Annotations: discoverAnnotations,
		InputSchema: metaToolSchema(map[string]any{
			"intent":   map[string]any{"type": "string", "description": "Use concise English keywords or a short phrase for the action and subject, such as \"list deployment logs\". Use Chinese when the target tools have Chinese descriptions."},
			"context":  map[string]any{"type": "string", "description": "Relevant known facts or previous attempts. Do not include secrets."},
			"services": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "When you know the service, pass its ID from the repository's available services list, for example [\"github\"]. Omit to search all authorized services."},
		}, "intent"),
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		started := time.Now()
		scopedCtx, cleanArgs, scopeErr := opts.prepare(ctx, req, "discover_tools")
		if scopeErr != nil {
			return opts.reject(runtime, ctx, "discover_tools", started, scopeErr)
		}
		var in mcpDiscoverInput
		if err := decodeMCPArgs(cleanArgs, &in); err != nil {
			return opts.reject(runtime, scopedCtx, "discover_tools", started, invalidInput("discover_tools", err))
		}
		out, err := runtime.Discover(scopedCtx, core.DiscoverRequest{
			SkillID: opts.skill(scopedCtx, req), Intent: in.Intent,
			Context:  in.Context,
			Services: in.Services,
		})
		if err != nil {
			return opts.toolError(err)
		}
		return mcputil.Result(mcpDiscoverPresentation(out))
	})
	s.AddTool(&mcp.Tool{
		Name:        "invoke_tool",
		Annotations: invokeAnnotations,
		Meta:        alwaysLoadMeta(),
		Description: "Execute an authorized tool returned by discover_tools with arguments matching its input_schema.",
		InputSchema: metaToolSchema(map[string]any{
			"tool_id":     map[string]any{"type": "string", "description": "Registered tool ID returned by discover_tools."},
			"arguments":   map[string]any{"type": "object", "description": "Arguments conforming to the tool's input_schema."},
			"approval_id": map[string]any{"type": "string", "description": "Approval ID returned by a previous approval_required response; retry with the exact same arguments."},
		}, "tool_id", "arguments"),
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		started := time.Now()
		scopedCtx, cleanArgs, scopeErr := opts.prepare(ctx, req, "invoke_tool")
		if scopeErr != nil {
			return opts.reject(runtime, ctx, "invoke_tool", started, scopeErr)
		}
		var in mcpInvokeInput
		if err := decodeMCPArgs(cleanArgs, &in); err != nil {
			return opts.reject(runtime, scopedCtx, "invoke_tool", started, invalidInput("invoke_tool", err))
		}
		out, err := runtime.Invoke(scopedCtx, core.InvokeRequest{
			ToolID:     in.ToolID,
			Arguments:  in.Arguments,
			ApprovalID: in.ApprovalID,
			SkillID:    opts.skill(scopedCtx, req),
		})
		if err != nil {
			return opts.toolError(err)
		}
		return mcputil.Result(mcpInvokePresentation(out))
	})
}

func (o Options) skill(ctx context.Context, r *mcp.CallToolRequest) string {
	if o.ResolveSkill != nil {
		return o.ResolveSkill(ctx, r)
	}
	return mcpHeader(r, "X-Gateway-Skill")
}

type Options struct {
	// ResolveSkill supplies the skill for both discovery and invocation. By default callers declare it with X-Gateway-Skill.
	ResolveSkill          func(context.Context, *mcp.CallToolRequest) string
	NonDestructiveHint    bool
	NonDestructiveHintFor func(*http.Request) bool
	Implementation        mcp.Implementation
	PrepareCall           func(context.Context, *mcp.CallToolRequest, string) (context.Context, []byte, error)

	// HTTP configures the streamable handler. Handler always serves stateless JSON responses.
	HTTP *mcp.StreamableHTTPOptions

	ErrorPayload func(error) map[string]any
}

// Handler serves the stateless MCP transport. Mount it behind the host's HTTP
// authentication and access middleware, which supplies identity in the context.
func Handler(runtime *core.Runtime, opts Options) http.Handler {
	defaultServer := New(runtime, opts)
	var nonDestructiveServer *mcp.Server
	if !opts.NonDestructiveHint && opts.NonDestructiveHintFor != nil {
		ndOpts := opts
		ndOpts.NonDestructiveHint = true
		nonDestructiveServer = New(runtime, ndOpts)
	}
	getServer := func(r *http.Request) *mcp.Server {
		if nonDestructiveServer != nil && opts.NonDestructiveHintFor(r) {
			return nonDestructiveServer
		}
		return defaultServer
	}
	var options mcp.StreamableHTTPOptions
	if opts.HTTP != nil {
		options = *opts.HTTP
	}
	options.Stateless = true
	options.JSONResponse = true
	return httpHandler(getServer, &options)
}

// HTTPHandler serves a configured MCP server with W3C trace-context propagation.
// Nil opts selects the gateway defaults of stateless sessions and JSON responses.
// Mount the handler behind the host's authentication middleware.
func HTTPHandler(server *mcp.Server, opts *mcp.StreamableHTTPOptions) http.Handler {
	return httpHandler(func(*http.Request) *mcp.Server { return server }, opts)
}

func httpHandler(getServer func(*http.Request) *mcp.Server, opts *mcp.StreamableHTTPOptions) http.Handler {
	if opts == nil {
		opts = &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}
	}
	handler := mcp.NewStreamableHTTPHandler(getServer, opts)
	propagator := propagation.TraceContext{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if !trace.SpanContextFromContext(ctx).IsValid() {
			ctx = propagator.Extract(ctx, propagation.HeaderCarrier(r.Header))
		}
		handler.ServeHTTP(w, r.WithContext(ctx))
	})
}
func (o Options) prepare(ctx context.Context, r *mcp.CallToolRequest, name string) (context.Context, []byte, error) {
	if o.PrepareCall != nil {
		return o.PrepareCall(ctx, r, name)
	}
	return ctx, r.Params.Arguments, nil
}
func invalidInput(name string, err error) error {
	message := "Invalid " + name + " input. Use only fields declared in its input schema."
	if e, ok := errors.AsType[*json.UnmarshalTypeError](err); ok && e.Field != "" {
		message = fmt.Sprintf("Field %q must match its declared type (%s).", e.Field, e.Type)
	}
	return &fault.Error{Kind: fault.Invalid, Code: "invalid_tool_input", Message: name + " 参数无效", Cause: err, PublicMessage: message}
}
func (o Options) reject(runtime *core.Runtime, ctx context.Context, name string, start time.Time, err error) (*mcp.CallToolResult, error) {
	runtime.RecordRejectedTool(ctx, name, name, start, nil, err)
	return o.toolError(err)
}
func (o Options) toolError(err error) (*mcp.CallToolResult, error) {
	var body map[string]any
	if o.ErrorPayload != nil {
		body = o.ErrorPayload(err)
	} else {
		var publicMessage string
		status := http.StatusInternalServerError
		body = map[string]any{}
		if e, ok := errors.AsType[*fault.Error](err); ok {
			status = HTTPStatus(e.Kind)
			publicMessage = e.RecoveryMessage()
			if publicMessage == "" {
				publicMessage = e.PublicMessage
			}
			if e.Code != "" {
				body["code"] = e.Code
			}
			if e.RetryAfter > 0 {
				body["retry_after_seconds"] = int(math.Ceil(e.RetryAfter.Seconds()))
			}
		}
		if publicMessage == "" {
			publicMessage = http.StatusText(status)
		}
		body["status"], body["error"] = status, publicMessage
	}
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}, StructuredContent: body}, nil
}

// HTTPStatus maps a domain fault to its transport status for custom MCP error payloads.
func HTTPStatus(kind fault.Kind) int { return httpfault.Status(kind) }
