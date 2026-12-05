package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DengNaichen/mcp-gateway/core/registry"
)

func assertNoKeys(t *testing.T, label string, m map[string]any, forbidden ...string) {
	t.Helper()
	for _, key := range forbidden {
		if _, exists := m[key]; exists {
			t.Errorf("%s leaked forbidden field %q: %v", label, key, m)
		}
	}
}

func TestMCPToolOutputsStayDecoupledFromHTTPAPI(t *testing.T) {
	t.Setenv("GATEWAY_ROUTING", "hierarchical,bm25,refine")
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
	if _, ok := discTool["input_schema"].(map[string]any); !ok {
		t.Fatalf("MCP discover_tools missing input_schema: %v", discTool)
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
	for _, key := range []string{"id", "server_id", "enabled", "http"} {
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
