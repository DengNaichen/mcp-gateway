package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"gatewaylab/internal/gateway"
	"gatewaylab/internal/registry"
	"gatewaylab/internal/scope"
)

func decodeJSONMap(t *testing.T, v any) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(mustJSON(t, v), &out); err != nil {
		t.Fatalf("decode map: %v", err)
	}
	return out
}

func assertNoKeys(t *testing.T, label string, m map[string]any, forbidden ...string) {
	t.Helper()
	for _, key := range forbidden {
		if _, exists := m[key]; exists {
			t.Errorf("%s leaked forbidden field %q: %v", label, key, m)
		}
	}
}

func TestMCPPresentationStripsControlPlaneFields(t *testing.T) {
	tool := registry.Tool{
		ID:          "sentry-prod.list_issues",
		ServerID:    "sentry-prod",
		Name:        "list_issues",
		Description: "List recent issues for a project",
		Tags:        []string{"sentry", "errors"},
		InputSchema: objectSchema(map[string]any{"project": map[string]any{"type": "string"}}, "project"),
		OutputSchema: objectSchema(map[string]any{
			"issues": map[string]any{"type": "array"},
		}),
		Enabled:  true,
		ReadOnly: true,
		Actors:   []string{"developer", "observer"},
		Method:   "GET",
		Path:     "/api/0/projects/{project}/issues/",
		Adapter:  "custom-adapter",
		Revision: "rev_123",
		Example:  map[string]any{"project": "pay-core"},
		HTTP: &registry.HTTPMapping{
			Parameters: []registry.HTTPParameter{{Name: "project", In: "path", Style: "simple"}},
			Responses:  map[string]registry.HTTPResponse{"200": {MediaType: "application/json"}},
		},
	}

	discoverRes := gateway.DiscoverResult{
		ID:           "disc-1",
		Status:       "selected",
		Model:        "gemini-decision-1",
		Summary:      "Decisions 精选出 1 个工具",
		Tools:        []gateway.Selection{{Tool: tool, Reason: "Decisions 相关性概率 97.2%，精选占比 100.0%", NeedsApproval: true}},
		Servers:      []string{"sentry-prod"},
		Eligible:     42,
		DurationMS:   850,
		PromptTokens: 12000,
		OutputTokens: 96,
		Scope:        &scope.EventScope{Status: "verified", Agent: "codex", RepoID: "repo-1"},
	}

	full := decodeJSONMap(t, mcpDiscoverPresentation(discoverRes, false))
	assertNoKeys(t, "discover_tools(full)", full, "id", "model", "summary", "message", "question", "servers", "eligible", "duration_ms", "prompt_tokens", "output_tokens", "scope")
	if full["status"] != "selected" {
		t.Fatalf("unexpected status: %v", full["status"])
	}
	tools := full["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(tools))
	}
	item := tools[0].(map[string]any)
	assertNoKeys(t, "discover_tools.tools[0]", item, "id", "server_id", "name", "tags", "enabled", "actors", "method", "path", "adapter", "revision", "http", "output_schema", "reason")
	if item["tool_id"] != "sentry-prod.list_issues" || item["service"] != "sentry-prod" || item["read_only"] != true || item["needs_approval"] != true {
		t.Fatalf("unexpected tool fields: %v", item)
	}
	if _, ok := item["input_schema"].(map[string]any); !ok {
		t.Fatalf("missing input_schema: %v", item)
	}
	if _, ok := item["example"].(map[string]any); !ok {
		t.Fatalf("missing example: %v", item)
	}

	summary := decodeJSONMap(t, mcpDiscoverPresentation(discoverRes, true))
	summaryItem := summary["tools"].([]any)[0].(map[string]any)
	assertNoKeys(t, "discover_tools(summary_only).tools[0]", summaryItem, "input_schema", "example", "output_schema", "http", "actors", "reason")
	if summaryItem["tool_id"] != "sentry-prod.list_issues" || summaryItem["service"] != "sentry-prod" {
		t.Fatalf("unexpected summary tool: %v", summaryItem)
	}

	needsCtx := decodeJSONMap(t, mcpDiscoverPresentation(gateway.DiscoverResult{
		Status:   "needs_context",
		Summary:  "Decisions 判断任务同时适用于多个服务",
		Question: "请指定服务",
		Tools:    []gateway.Selection{},
	}, false))
	if needsCtx["status"] != "needs_context" || needsCtx["message"] != "Decisions 判断任务同时适用于多个服务" || needsCtx["question"] != "请指定服务" {
		t.Fatalf("unexpected needs_context payload: %v", needsCtx)
	}
	if _, ok := needsCtx["tools"].([]any); !ok {
		t.Fatalf("tools must encode as JSON array, got %T", needsCtx["tools"])
	}

	schema := decodeJSONMap(t, mcpToolSchemaPresentation(gateway.ToolSchema{Tool: tool, NeedsApproval: false}))
	assertNoKeys(t, "get_tool_schema", schema, "id", "server_id", "name", "tags", "enabled", "actors", "method", "path", "adapter", "revision", "http", "output_schema", "needs_approval")
	if schema["tool_id"] != "sentry-prod.list_issues" || schema["service"] != "sentry-prod" || schema["read_only"] != true {
		t.Fatalf("unexpected schema view: %v", schema)
	}
	if _, ok := schema["input_schema"].(map[string]any); !ok {
		t.Fatalf("missing input_schema in get_tool_schema: %v", schema)
	}

	invoked := decodeJSONMap(t, mcpInvokePresentation(gateway.InvokeResult{
		ID:         "inv-1",
		ToolID:     "sentry-prod.list_issues",
		Protocol:   "http",
		Data:       map[string]any{"ok": true},
		DurationMS: 45,
	}))
	assertNoKeys(t, "invoke_tool(success)", invoked, "id", "tool_id", "protocol", "duration_ms", "status", "approval")
	if invoked["data"].(map[string]any)["ok"] != true {
		t.Fatalf("unexpected invoke data: %v", invoked)
	}

	approval := decodeJSONMap(t, mcpInvokePresentation(gateway.InvokeResult{
		Status:   "approval_required",
		ToolID:   "github.comment",
		Protocol: "mcp",
		Approval: &gateway.ApprovalChallenge{
			ApprovalID: "apv_123",
			ExpiresIn:  1800,
			Message:    "请在桌面端审批",
			Summary:    "github.comment {\"body\":\"hi\"}",
		},
	}))
	assertNoKeys(t, "invoke_tool(approval)", approval, "id", "tool_id", "protocol", "data", "duration_ms")
	if approval["status"] != "approval_required" {
		t.Fatalf("unexpected approval status: %v", approval)
	}
	challenge := approval["approval"].(map[string]any)
	assertNoKeys(t, "invoke_tool(approval.approval)", challenge, "summary")
	if challenge["approval_id"] != "apv_123" || challenge["expires_in"] != float64(1800) || challenge["message"] != "请在桌面端审批" {
		t.Fatalf("unexpected challenge: %v", challenge)
	}
}

func TestMCPToolOutputsStayDecoupledFromHTTPAPI(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		respond(w, 200, map[string]any{"items": []string{"PAY-41"}})
	}))
	defer upstream.Close()

	g, svcs, _ := testGateway(t)
	useKeywordModel(t, g, svcs)
	if err := svcs.Registry.SaveServer(registry.Server{
		ID: "sentry", Name: "Sentry", Description: "Error tracking", Kind: "http", Endpoint: upstream.URL, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := svcs.Registry.SaveTool(registry.Tool{
		ID:           "sentry.list_issues",
		ServerID:     "sentry",
		Name:         "list_issues",
		Description:  "List Sentry issues",
		Tags:         []string{"sentry"},
		InputSchema:  objectSchema(map[string]any{}),
		OutputSchema: objectSchema(map[string]any{"items": map[string]any{"type": "array"}}),
		Enabled:      true,
		ReadOnly:     true,
		Actors:       []string{"developer"},
		Method:       "GET",
		Path:         "/issues",
		Revision:     "rev_1",
		HTTP: &registry.HTTPMapping{
			Parameters: []registry.HTTPParameter{},
			Responses:  map[string]registry.HTTPResponse{"200": {MediaType: "application/json"}},
		},
	}); err != nil {
		t.Fatal(err)
	}

	handler := Handler(g, svcs)
	host := httptest.NewServer(handler)
	defer host.Close()

	client := mcp.NewClient(&mcp.Implementation{Name: "mcp-output-test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: host.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSession(session)

	callMCP := func(name string, args map[string]any) map[string]any {
		t.Helper()
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("%s failed: err=%v res=%+v", name, err, res)
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &out); err != nil {
			t.Fatalf("%s decode: %v", name, err)
		}
		return out
	}

	disc := callMCP("discover_tools", map[string]any{"intent": "list sentry issues"})
	assertNoKeys(t, "MCP discover_tools", disc, "id", "model", "prompt_tokens", "output_tokens", "duration_ms", "eligible", "scope", "summary")
	discTool := disc["tools"].([]any)[0].(map[string]any)
	assertNoKeys(t, "MCP discover_tools tool", discTool, "actors", "enabled", "http", "output_schema", "method", "path", "revision", "reason")
	if discTool["tool_id"] != "sentry.list_issues" || discTool["service"] != "sentry" {
		t.Fatalf("unexpected MCP discover tool: %v", discTool)
	}

	discSummary := callMCP("discover_tools", map[string]any{"intent": "list sentry issues", "summary_only": true})
	assertNoKeys(t, "MCP discover_tools(summary_only)", discSummary, "id", "model", "prompt_tokens", "output_tokens", "duration_ms", "eligible", "scope", "summary")
	discSummaryTool := discSummary["tools"].([]any)[0].(map[string]any)
	assertNoKeys(t, "MCP discover_tools(summary_only) tool", discSummaryTool, "input_schema", "example", "actors", "enabled", "http", "output_schema", "reason")
	if discSummaryTool["tool_id"] != "sentry.list_issues" || discSummaryTool["service"] != "sentry" {
		t.Fatalf("unexpected MCP summary tool: %v", discSummaryTool)
	}

	schema := callMCP("get_tool_schema", map[string]any{"tool_id": "sentry.list_issues"})
	assertNoKeys(t, "MCP get_tool_schema", schema, "actors", "enabled", "http", "output_schema", "method", "path", "revision")
	if schema["tool_id"] != "sentry.list_issues" {
		t.Fatalf("unexpected MCP schema: %v", schema)
	}

	inv := callMCP("invoke_tool", map[string]any{"tool_id": "sentry.list_issues", "arguments": map[string]any{}})
	assertNoKeys(t, "MCP invoke_tool", inv, "id", "tool_id", "protocol", "duration_ms")
	if items := inv["data"].(map[string]any)["items"].([]any); len(items) != 1 || items[0] != "PAY-41" {
		t.Fatalf("unexpected MCP invoke data: %v", inv)
	}

	// Control-plane HTTP endpoints keep their full apitypes DTOs.
	req := httptest.NewRequest("POST", "http://127.0.0.1/api/discover", strings.NewReader(`{"intent":"list sentry issues"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("HTTP /api/discover status %d: %s", rec.Code, rec.Body.String())
	}
	var httpDisc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &httpDisc); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"id", "model", "eligible", "duration_ms", "prompt_tokens"} {
		if _, ok := httpDisc[key]; !ok {
			t.Errorf("HTTP /api/discover missing control-plane field %q: %v", key, httpDisc)
		}
	}

	schemaReq := httptest.NewRequest("GET", "http://127.0.0.1/api/tools/sentry.list_issues/schema", nil)
	schemaRec := httptest.NewRecorder()
	handler.ServeHTTP(schemaRec, schemaReq)
	if schemaRec.Code != 200 {
		t.Fatalf("HTTP /api/tools/.../schema status %d: %s", schemaRec.Code, schemaRec.Body.String())
	}
	var httpSchema map[string]any
	if err := json.Unmarshal(schemaRec.Body.Bytes(), &httpSchema); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"id", "server_id", "enabled", "actors", "http"} {
		if _, ok := httpSchema[key]; !ok {
			t.Errorf("HTTP /api/tools/.../schema missing control-plane field %q: %v", key, httpSchema)
		}
	}

	invReq := httptest.NewRequest("POST", "http://127.0.0.1/api/invoke", strings.NewReader(`{"tool_id":"sentry.list_issues","arguments":{}}`))
	invReq.Header.Set("Content-Type", "application/json")
	invRec := httptest.NewRecorder()
	handler.ServeHTTP(invRec, invReq)
	if invRec.Code != 200 {
		t.Fatalf("HTTP /api/invoke status %d: %s", invRec.Code, invRec.Body.String())
	}
	var httpInv map[string]any
	if err := json.Unmarshal(invRec.Body.Bytes(), &httpInv); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"id", "tool_id", "protocol", "duration_ms", "data"} {
		if _, ok := httpInv[key]; !ok {
			t.Errorf("HTTP /api/invoke missing control-plane field %q: %v", key, httpInv)
		}
	}
}
