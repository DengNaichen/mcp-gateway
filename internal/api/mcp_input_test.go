package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

func TestMCPMetaToolSchemasAnnotationsAndHookAlignment(t *testing.T) {
	g, svcs, _ := testGateway(t)
	host := httptest.NewServer(Handler(g, svcs))
	defer host.Close()

	client := mcp.NewClient(&mcp.Implementation{Name: "schema-contract-test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: host.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSession(session)

	list, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}

	wantProps := map[string][]string{
		"discover_tools": {"context", "intent", "services"},
		"invoke_tool":    {"approval_id", "arguments", "tool_id"},
	}
	wantReadOnly := map[string]bool{
		"discover_tools": true,
		"invoke_tool":    false,
	}

	if len(list.Tools) != len(wantProps) {
		t.Fatalf("registered tools = %d, want %d", len(list.Tools), len(wantProps))
	}

	for _, tool := range list.Tools {
		expected, ok := wantProps[tool.Name]
		if !ok {
			t.Fatalf("unexpected MCP tool %q", tool.Name)
		}
		isReadOnly := tool.Annotations != nil && tool.Annotations.ReadOnlyHint
		if isReadOnly != wantReadOnly[tool.Name] {
			t.Errorf("%s ReadOnlyHint = %v, want %v", tool.Name, isReadOnly, wantReadOnly[tool.Name])
		}
		for _, key := range []string{"anthropic/alwaysLoad", "antigravity/alwaysLoad"} {
			if tool.Meta[key] != true {
				t.Errorf("%s _meta %s = %v, want true", tool.Name, key, tool.Meta[key])
			}
		}

		var schema struct {
			Properties map[string]map[string]any `json:"properties"`
		}
		if err := json.Unmarshal(mustJSON(t, tool.InputSchema), &schema); err != nil {
			t.Fatalf("decode %s input schema: %v", tool.Name, err)
		}
		if tool.Name == "discover_tools" {
			intent, _ := schema.Properties["intent"]["description"].(string)
			services, _ := schema.Properties["services"]["description"].(string)
			if !strings.Contains(intent, "English") || !strings.Contains(intent, "Chinese") ||
				!strings.Contains(services, "available services list") {
				t.Errorf("incomplete discovery guidance in tools/list: intent=%q services=%q", intent, services)
			}
		}
		var gotKeys []string
		sampleInput := map[string]any{}
		for name, prop := range schema.Properties {
			gotKeys = append(gotKeys, name)
			desc, _ := prop["description"].(string)
			if strings.TrimSpace(desc) == "" {
				t.Errorf("%s.%s is missing description", tool.Name, name)
			}
			switch prop["type"] {
			case "string":
				sampleInput[name] = "sample"
			case "boolean":
				sampleInput[name] = true
			case "array":
				sampleInput[name] = []any{"svc"}
			case "object":
				sampleInput[name] = map[string]any{}
			}
		}
		slices.Sort(gotKeys)
		if !slices.Equal(gotKeys, expected) {
			t.Errorf("%s properties = %v, want %v", tool.Name, gotKeys, expected)
		}
		if !workspace.MatchesMetaToolInputShape(tool.Name, sampleInput) {
			t.Errorf("workspace.MatchesMetaToolInputShape rejected valid %s payload %v", tool.Name, sampleInput)
		}
	}
}

func TestMCPNonDestructiveHintOptIn(t *testing.T) {
	t.Setenv("GATEWAY_MCP_NON_DESTRUCTIVE_HINT", "1")
	g, svcs, _ := testGateway(t)
	host := httptest.NewServer(Handler(g, svcs))
	defer host.Close()

	assertNonDestructiveHints(t, host.URL+"/mcp", true)
}

func TestMCPGeminiNonDestructiveHintByDefault(t *testing.T) {
	t.Setenv("GATEWAY_MCP_NON_DESTRUCTIVE_HINT", "")
	g, svcs, _ := testGateway(t)
	host := httptest.NewServer(Handler(g, svcs))
	defer host.Close()

	assertNonDestructiveHints(t, host.URL+"/mcp?agent=gemini", true)
	assertNonDestructiveHints(t, host.URL+"/mcp?agent=GEMINI", true)
	assertNonDestructiveHints(t, host.URL+"/mcp", false)
	assertNonDestructiveHints(t, host.URL+"/mcp?agent=claude", false)
}

func TestMCPGeminiNonDestructiveHintDisabledByEnv(t *testing.T) {
	t.Setenv("GATEWAY_MCP_NON_DESTRUCTIVE_HINT", "0")
	g, svcs, _ := testGateway(t)
	host := httptest.NewServer(Handler(g, svcs))
	defer host.Close()

	assertNonDestructiveHints(t, host.URL+"/mcp?agent=gemini", false)
}

func assertNonDestructiveHints(t *testing.T, endpoint string, wantNonDestructive bool) {
	t.Helper()
	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "annotations-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: endpoint}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSession(session)
	result, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Tools) != 2 {
		t.Fatalf("registered tools = %d, want 2", len(result.Tools))
	}
	for _, tool := range result.Tools {
		hints := tool.Annotations
		if wantNonDestructive {
			if hints == nil || hints.DestructiveHint == nil || *hints.DestructiveHint {
				t.Fatalf("%s (%s) annotations = %+v, want destructiveHint=false", endpoint, tool.Name, hints)
			}
			if hints.ReadOnlyHint != (tool.Name == "discover_tools") {
				t.Errorf("%s (%s) unexpectedly changed read-only classification", endpoint, tool.Name)
			}
			continue
		}
		if hints != nil && hints.DestructiveHint != nil {
			t.Fatalf("%s (%s) annotations = %+v, want omitted destructiveHint", endpoint, tool.Name, hints)
		}
		if tool.Name == "invoke_tool" && hints != nil {
			t.Fatalf("%s invoke_tool annotations = %+v, want nil", endpoint, hints)
		}
	}
}

func TestMCPMetaToolsRejectUnknownFields(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		respond(w, 200, map[string]any{"ok": true})
	}))
	defer upstream.Close()

	g, svcs, _ := testGateway(t)
	useKeywordModel(t, g, svcs)
	if err := svcs.Registry.SaveServer(registry.Server{
		ID: "svc", Name: "Service", Kind: "http", Endpoint: upstream.URL, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := svcs.Registry.SaveTool(registry.Tool{
		ID: "svc.ping", ServerID: "svc", Name: "ping", Description: "Ping",
		InputSchema: objectSchema(map[string]any{}), Enabled: true, ReadOnly: true,
		Method: "GET", Path: "/ping",
	}); err != nil {
		t.Fatal(err)
	}

	host := httptest.NewServer(Handler(g, svcs))
	defer host.Close()

	client := mcp.NewClient(&mcp.Implementation{Name: "unknown-field-test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: host.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSession(session)

	cases := []struct {
		name string
		tool string
		args map[string]any
	}{
		{"discover actor", "discover_tools", map[string]any{"intent": "ping", "actor": "removed"}},
		{"discover summary_only", "discover_tools", map[string]any{"intent": "ping", "summary_only": true}},
		{"discover include_demo", "discover_tools", map[string]any{"intent": "ping", "include_demo": true}},
		{"discover typo", "discover_tools", map[string]any{"intent": "ping", "query": "ping"}},
		{"invoke actor", "invoke_tool", map[string]any{"tool_id": "svc.ping", "arguments": map[string]any{}, "actor": "removed"}},
		{"invoke skill_id", "invoke_tool", map[string]any{"tool_id": "svc.ping", "arguments": map[string]any{}, "skill_id": "doc"}},
		{"invoke fields", "invoke_tool", map[string]any{"tool_id": "svc.ping", "arguments": map[string]any{}, "fields": []string{"ok"}}},
		{"invoke misplaced arg", "invoke_tool", map[string]any{"tool_id": "svc.ping", "arguments": map[string]any{}, "project": "pay"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			if err != nil {
				t.Fatalf("unexpected transport error: %v", err)
			}
			if !res.IsError {
				t.Fatalf("expected %s to reject unknown field in %v, got success: %+v", tc.tool, tc.args, res)
			}
			text := res.Content[0].(*mcp.TextContent).Text
			if !strings.Contains(text, "unknown field") {
				t.Fatalf("expected unknown field error, got %s", text)
			}
		})
	}

	t.Run("removed get_tool_schema", func(t *testing.T) {
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_tool_schema", Arguments: map[string]any{"tool_id": "svc.ping"}})
		if err == nil && (res == nil || !res.IsError) {
			t.Fatalf("expected removed tool get_tool_schema to fail, got %+v", res)
		}
	})
}
