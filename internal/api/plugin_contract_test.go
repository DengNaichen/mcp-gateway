package api

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DengNaichen/mcp-gateway/core/mcpserver"
	"github.com/DengNaichen/mcp-gateway/internal/argbind"
	"github.com/DengNaichen/mcp-gateway/internal/pluginapitest"
	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

// TestPluginContractMCPTools snapshots the MCP meta tools plugins call: their
// names, input schemas, annotations and the result shapes they return.
func TestPluginContractMCPTools(t *testing.T) {
	ctx := context.Background()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := mcpserver.New(nil, (&server{}).mcpOptions()).Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = serverSession.Close() }()
	client := mcp.NewClient(&mcp.Implementation{Name: "plugin-contract", Version: "1"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	list, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	tools := map[string]any{}
	for _, tool := range list.Tools {
		tools[tool.Name] = map[string]any{
			"input_schema":  pluginapitest.StripDescriptions(pluginapitest.JSONValue(t, tool.InputSchema)),
			"output_schema": pluginapitest.StripDescriptions(pluginapitest.JSONValue(t, tool.OutputSchema)),
			"annotations":   pluginapitest.JSONValue(t, tool.Annotations),
		}
	}
	pluginapitest.Check(t, "mcp-tools", map[string]any{
		"tools": tools,
		"results": map[string]any{
			"discover_tools":       pluginapitest.Shape(reflect.TypeFor[mcpserver.DiscoverResult]()),
			"invoke_tool":          pluginapitest.Shape(reflect.TypeFor[mcpserver.InvokeResult]()),
			"invoke_tool_approval": pluginapitest.Shape(reflect.TypeFor[mcpserver.InvokeApprovalResult]()),
		},
	})
}

// pluginHTTPOperations are the /api operations that plugin code reaches: the
// Hook reads the service catalog, and the skills drive mgw's agent
// commands (list, search, schema, call), which print these responses.
var pluginHTTPOperations = []string{
	"GET /api/catalog/services",
	"GET /api/catalog",
	"POST /api/discover",
	"GET /api/tools/{id}/schema",
	"POST /api/invoke",
}

// TestPluginContractHTTP snapshots the plugin-facing operations of the
// checked-in OpenAPI document, which TestOpenAPIDocumentIsCurrent keeps in
// sync with the routes.
func TestPluginContractHTTP(t *testing.T) {
	raw, err := os.ReadFile(openAPIDocPath)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths      map[string]map[string]map[string]any `json:"paths"`
		Components struct {
			Schemas map[string]any `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	operations := map[string]any{}
	schemas := map[string]any{}
	var collect func(v any)
	collect = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if ref, ok := v["$ref"].(string); ok {
				name := strings.TrimPrefix(ref, "#/components/schemas/")
				if _, done := schemas[name]; !done {
					schema, ok := doc.Components.Schemas[name]
					if !ok {
						t.Fatalf("unresolved schema reference %s", ref)
					}
					schemas[name] = nil
					collect(schema)
					schemas[name] = pluginapitest.StripDescriptions(schema)
				}
			}
			for _, item := range v {
				collect(item)
			}
		case []any:
			for _, item := range v {
				collect(item)
			}
		}
	}
	for _, key := range pluginHTTPOperations {
		method, path, _ := strings.Cut(key, " ")
		op, ok := doc.Paths[path][strings.ToLower(method)]
		if !ok {
			t.Fatalf("plugin-facing operation %s is missing from %s", key, openAPIDocPath)
		}
		op = without(op, "summary", "tags", "operationId")
		collect(op)
		operations[key] = pluginapitest.StripDescriptions(op)
	}
	pluginapitest.Check(t, "http", map[string]any{"operations": operations, "schemas": schemas})
}

// without returns m without the given keys.
func without(m map[string]any, drop ...string) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	for _, k := range drop {
		delete(out, k)
	}
	return out
}

// TestPluginContractScopeToken snapshots the scope token the plugin's Hook
// signs and this app verifies: the token format, the argument hash, the
// reserved context fields and the shared key file. The Hook ships in the
// plugin release, so it can be older or newer than the verifier.
func TestPluginContractScopeToken(t *testing.T) {
	key := []byte(strings.Repeat("k", workspace.ScopeKeyLength))
	args := map[string]any{"intent": "list deployments", "services": []any{"vercel"}, "n": 1.5, "_gw_ctx": "ignored"}
	hash, err := argbind.CanonicalArgsHash(args, workspace.ContextFieldForSlug("mcp-gateway"))
	if err != nil {
		t.Fatal(err)
	}
	claims := workspace.Claims{
		InstallationID: "installation", Channel: "stable", Agent: "claude", Cwd: "/repo", Op: "discover_tools",
		ArgsHash: hash, SID: "session", Turn: "turn", CallID: "call", IAT: 1700000000, EXP: 1700000060, JTI: "jti",
	}
	token, err := workspace.SignToken(key, claims)
	if err != nil {
		t.Fatal(err)
	}
	// Keep the published Unix token vector byte-for-byte stable. Verify a
	// native absolute cwd separately where /repo is not an absolute path.
	nativeToken := token
	if !filepath.IsAbs(claims.Cwd) {
		claims.Cwd = t.TempDir()
		nativeToken, err = workspace.SignToken(key, claims)
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := workspace.VerifyToken(key, nativeToken, workspace.VerifyParams{
		Channel: "stable", URLAgent: "claude", AllowedOps: []string{"discover_tools"}, ArgsHash: hash,
	}, time.Unix(1700000030, 0)); err != nil {
		t.Fatalf("contract vector does not verify: %v", err)
	}
	// The Hook signs only meta-tool calls whose top-level fields match.
	shapes := map[string]bool{}
	for name, input := range map[string]map[string]any{
		"discover_tools":                 {"intent": "x", "context": "x", "services": []any{"x"}},
		"discover_tools without intent":  {"context": "x"},
		"discover_tools with extra":      {"intent": "x", "extra": "x"},
		"invoke_tool":                    {"tool_id": "x", "arguments": map[string]any{}, "approval_id": "x"},
		"invoke_tool without arguments":  {"tool_id": "x"},
		"invoke_tool with extra":         {"tool_id": "x", "arguments": map[string]any{}, "extra": "x"},
		"invoke_tool with context field": {"tool_id": "x", "arguments": map[string]any{}, "_gw_ctx": "x"},
	} {
		op, _, _ := strings.Cut(name, " ")
		shapes[name] = workspace.MatchesMetaToolInputShape(op, input)
	}
	pluginapitest.Check(t, "scope-token", map[string]any{
		"token_version":           workspace.TokenVersion,
		"token_ttl":               workspace.TokenTTL.String(),
		"scope_key_file":          workspace.ScopeKeyFile,
		"scope_header":            "X-Gateway-Scope",
		"known_agents":            workspace.KnownAgents,
		"hook_agents":             workspace.HookAgents,
		"meta_tools":              workspace.MetaToolNames,
		"context_fields":          map[string]string{"stable": workspace.ContextFieldForSlug("mcp-gateway"), "dev": workspace.ContextFieldForSlug("mcp-gateway-dev")},
		"claims":                  pluginapitest.Shape(reflect.TypeFor[workspace.Claims]()),
		"args_hash":               hash,
		"signed_token":            token,
		"meta_tool_inputs_signed": shapes,
	})
}
