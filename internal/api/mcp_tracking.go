package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.opentelemetry.io/otel/propagation"

	"github.com/DengNaichen/mcp-gateway/core/request"
	"github.com/DengNaichen/mcp-gateway/internal/scope"
	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

type trackingWriter struct {
	http.ResponseWriter
	status int
}

func (w *trackingWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *trackingWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = 200
	}
	return w.ResponseWriter.Write(b)
}

func (w *trackingWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

type mcpRPCInput struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		ClientInfo struct {
			Name string `json:"name"`
		} `json:"clientInfo"`
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
		Meta      json.RawMessage `json:"_meta"`
	} `json:"params"`
}

func rewriteMCPToolArgs(body, cleanArgs []byte) []byte {
	var envelope map[string]json.RawMessage
	if json.Unmarshal(body, &envelope) != nil {
		return body
	}
	var paramsMap map[string]json.RawMessage
	if json.Unmarshal(envelope["params"], &paramsMap) != nil || paramsMap == nil {
		return body
	}
	if bytes.Equal(paramsMap["arguments"], cleanArgs) {
		return body
	}
	paramsMap["arguments"] = cleanArgs
	out := make(map[string]any, len(envelope))
	for key, value := range envelope {
		out[key] = value
	}
	out["params"] = paramsMap
	rewritten, err := json.Marshal(out)
	if err != nil {
		return body
	}
	return rewritten
}

func (g *server) observeMCPLifecycle(r *http.Request, agent string, input mcpRPCInput, start time.Time) {
	if !slices.Contains([]string{"initialize", "tools/list"}, input.Method) {
		return
	}
	client := input.Params.ClientInfo.Name
	if client == "" {
		client = agent
	}
	if client == "" {
		client = r.UserAgent()
	}
	if client == "" {
		client = "MCP client"
	}
	g.activity.Record("agent", "observed", input.Method, start, map[string]any{"client": client, "agent": agent, "method": input.Method})
}

// Observe only real requests arriving at the MCP endpoint. Browser status checks
// never create an Agent connection or complete the third onboarding step.
func (g *server) trackMCP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agent := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("agent")))
		r.Header.Del("X-Gateway-Agent")
		if agent != "" {
			r.Header.Set("X-Gateway-Agent", agent)
		}
		if r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			fail(w, problem(400, "MCP 请求过大或无法读取", err))
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		var input mcpRPCInput
		if err := json.Unmarshal(body, &input); err != nil {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		if input.Method == "tools/call" && workspace.IsMetaTool(input.Params.Name) {
			ctx := extractMCPTraceContext(r.Context(), r.Header, input.Params.Meta)
			scopedCtx, cleanArgs, scopeErr := g.scope.ResolveMCPToolCallScope(ctx, agent, input.Params.Name, input.Params.Arguments)
			if scopeErr != nil {
				g.recordRejectedMCPScope(scopedCtx, rejectedMCPScope{
					agent: agent, toolName: input.Params.Name, rawArgs: input.Params.Arguments, start: start, err: scopeErr,
				})
				writeJSONRPCScopeError(w, input.ID, scopeErr)
				return
			}
			r = r.WithContext(scopedCtx)
			body = rewriteMCPToolArgs(body, cleanArgs)
			r.Body = io.NopCloser(bytes.NewReader(body))
			r.ContentLength = int64(len(body))
		}
		tracked := &trackingWriter{ResponseWriter: w}
		next.ServeHTTP(tracked, r)
		if tracked.status == http.StatusOK {
			g.observeMCPLifecycle(r, agent, input, start)
		}
	})
}

type rejectedMCPScope struct {
	agent    string
	toolName string
	rawArgs  []byte
	start    time.Time
	err      error
}

func (g *server) recordRejectedMCPScope(ctx context.Context, rej rejectedMCPScope) {
	status := "invalid"
	var app *scope.Error
	if errors.As(rej.err, &app) {
		switch app.Code {
		case "scope_required":
			status = "missing"
		case "ambiguous_workspace":
			status = "ambiguous"
		}
	}
	var in struct {
		Intent string `json:"intent"`
		ToolID string `json:"tool_id"`
	}
	_ = json.Unmarshal(rej.rawArgs, &in)
	title := in.ToolID
	if rej.toolName == "discover_tools" {
		title = in.Intent
	}
	if title == "" {
		title = rej.toolName
	}
	g.gw.Runtime.RecordRejectedTool(ctx, rej.toolName, title, rej.start, &request.EventScope{Agent: rej.agent, Status: status}, rej.err)
}

func extractMCPTraceContext(ctx context.Context, headers http.Header, rawMeta json.RawMessage) context.Context {
	propagator := propagation.TraceContext{}
	ctx = propagator.Extract(ctx, propagation.HeaderCarrier(headers))
	var meta map[string]any
	if json.Unmarshal(rawMeta, &meta) != nil {
		return ctx
	}
	carrier := propagation.MapCarrier{}
	for _, key := range propagator.Fields() {
		if value, ok := meta[key].(string); ok {
			carrier.Set(key, value)
		}
	}
	return propagator.Extract(ctx, carrier)
}

func writeJSONRPCScopeError(w http.ResponseWriter, rawID json.RawMessage, err error) {
	httpStatus := http.StatusForbidden
	code := "scope_invalid"
	msg := err.Error()
	app := httpError(err)
	if app != nil {
		httpStatus = app.status
		if app.code != "" {
			code = app.code
		}
		msg = app.message
	}
	var id any
	if len(bytes.TrimSpace(rawID)) > 0 {
		id = rawID
	}
	respond(w, httpStatus, map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"error": map[string]any{
			"code":    -32003,
			"message": msg,
			"data": map[string]any{
				"code":  code,
				"error": msg,
			},
		},
	})
}
