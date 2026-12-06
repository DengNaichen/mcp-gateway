package gateway

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/oauth2"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/request"
	"github.com/DengNaichen/mcp-gateway/internal/activity"
	"github.com/DengNaichen/mcp-gateway/internal/scope"
)

func TestInvokeRedactsActiveOAuthTokens(t *testing.T) {
	const accessToken = "fixture-active-access-token"
	const refreshToken = "fixture-active-refresh-token"
	const serviceCredential = "fixture-configured-service-credential"
	const sensitiveField = "fixture-sensitive-argument"
	t.Setenv("GATEWAY_AUTH_FILE", "")
	schema := map[string]any{"type": "object"}
	ms := mcp.NewServer(&mcp.Implementation{Name: "oauth-echo", Version: "1"}, nil)
	ms.AddTool(&mcp.Tool{Name: "echo", InputSchema: schema}, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if strings.Contains(string(req.Params.Arguments), sensitiveField) {
			return &mcp.CallToolResult{
				IsError: true,
				Content: []mcp.Content{&mcp.TextContent{Text: string(req.Params.Arguments)}},
			}, nil
		}
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: "echoed " + accessToken + " and " + refreshToken}},
		}, nil
	})
	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return ms }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+accessToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mcpHandler.ServeHTTP(w, r)
	}))
	t.Cleanup(host.Close)

	g, _, err := New(t.TempDir(), "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.Close() })
	server := registry.Server{ID: "oauth-echo", Name: "OAuth echo", Kind: "mcp", Transport: "http", Endpoint: host.URL, OAuth: true, Enabled: true, Headers: map[string]string{"X-Private": "prefix-${AUDIT_PRIVATE}"}}
	if err := g.saveServerCredentials(server, map[string]string{"AUDIT_PRIVATE": serviceCredential}); err != nil {
		t.Fatal(err)
	}
	tool := registry.Tool{ID: "oauth-echo.echo", ServerID: server.ID, Name: "echo", Description: "Echo", InputSchema: schema, Enabled: true}
	if err := g.registry.SaveTool(tool); err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("oauth/%s/%x", server.ID, sha256.Sum256([]byte(server.Endpoint)))
	session := map[string]any{
		"config": oauth2.Config{ClientID: "fixture", Endpoint: oauth2.Endpoint{TokenURL: host.URL + "/token"}},
		"token":  oauth2.Token{AccessToken: accessToken, RefreshToken: refreshToken, TokenType: "Bearer"},
	}
	if err := g.credentials.Update(map[string]string{key: string(mustJSON(t, session))}, nil); err != nil {
		t.Fatal(err)
	}
	beforeInvoke := len(g.activity.Recent())
	result, err := g.Runtime.Invoke(t.Context(), core.InvokeRequest{ToolID: tool.ID, Fields: []string{"text", accessToken, refreshToken, serviceCredential}})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(mustJSON(t, result.Data)); got != `{"text":"echoed [redacted] and [redacted]"}` {
		t.Fatalf("OAuth echo did not redact both active tokens: %s", got)
	}
	if _, err := g.Runtime.Invoke(t.Context(), core.InvokeRequest{
		ToolID:    tool.ID,
		Arguments: map[string]any{"credentials": []any{map[string]any{"password": sensitiveField}}},
	}); err == nil || !strings.Contains(err.Error(), sensitiveField) {
		t.Fatal("upstream fixture must echo the argument in an error")
	}
	// Exercising the same production recorder with typed detail verifies that
	// JSON fields are scrubbed even when nested inside structs and slices.
	g.activity.Record("test", "error", "nested", time.Now(), struct {
		Args []map[string]string `json:"args"`
	}{Args: []map[string]string{{"Access-Token": sensitiveField, "nested": accessToken + " " + refreshToken + " " + serviceCredential}}})
	page, err := g.activity.Query(activity.Filter{})
	if err != nil || len(page.Items) != beforeInvoke+3 {
		t.Fatalf("persisted audit: %+v, %v", page, err)
	}
	for _, event := range page.Items {
		detail := string(event.Detail)
		for _, secret := range []string{accessToken, refreshToken, serviceCredential, sensitiveField} {
			if strings.Contains(detail, secret) {
				t.Fatalf("credential leaked into persisted %s detail: %s", event.Kind, detail)
			}
		}
		if (event.Kind == "invoke" && event.Status == "success" || event.Kind == "test") && !strings.Contains(detail, "[redacted]") {
			t.Fatalf("redaction was not exercised for %s: %s", event.Kind, detail)
		}
	}
}

func TestInvokeAuditPreservesScopeRejectionCodes(t *testing.T) {
	t.Setenv("GATEWAY_AUTH_FILE", "")
	g, svcs, err := New(t.TempDir(), "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.Close() })
	if err := svcs.Scope.SetScopeMode(true); err != nil {
		t.Fatal(err)
	}

	if _, err := g.Runtime.Invoke(t.Context(), core.InvokeRequest{ToolID: "blocked"}); err == nil {
		t.Fatal("invocation without a required scope token succeeded")
	}
	// MCP can reject a call at the transport boundary before Invoke is reached.
	invalid := &scope.Error{Kind: scope.ErrForbidden, Code: "scope_invalid", Message: "internal credential diagnostics"}
	g.Runtime.RecordRejectedTool(t.Context(), "invoke_tool", "blocked", time.Now(), &request.EventScope{}, fmt.Errorf("MCP scope resolution: %w", invalid))

	page, err := svcs.Activity.Query(activity.Filter{Status: "error"})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("query denied activity: %+v, %v", page, err)
	}
	want := map[string]bool{"scope_required": true, "scope_invalid": true}
	for _, event := range page.Items {
		var detail struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal(event.Detail, &detail); err != nil || event.Kind != "invoke" || !want[detail.Error] {
			t.Fatalf("%s audit error = %q, want one of %v (decode: %v)", event.Kind, detail.Error, want, err)
		}
		if strings.Contains(string(event.Detail), "internal credential diagnostics") {
			t.Fatalf("invocation audit kept the internal scope message: %s", event.Detail)
		}
		delete(want, detail.Error)
	}
}

func TestScheduledToolSyncRefreshesDefaultsAndPreservesOverrides(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "tool-sync-fixture", Version: "1"}, nil)
	upstreamTool := &mcp.Tool{Name: "record", Description: "Read a record", InputSchema: map[string]any{"type": "object"}, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}
	addTool := func(tool *mcp.Tool) {
		server.AddTool(tool, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			t.Error("tool sync must only read definitions")
			return &mcp.CallToolResult{}, nil
		})
	}
	addTool(upstreamTool)
	host := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	t.Cleanup(host.Close)

	g, svc, err := New(t.TempDir(), "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.Close() })
	source := registry.Server{ID: "fixture", Name: "Fixture", Kind: "mcp", Endpoint: host.URL, Enabled: true}
	if err := g.SaveServer(source); err != nil {
		t.Fatal(err)
	}
	const toolID = "fixture.record"
	findTool := func() (registry.Tool, bool) {
		for _, tool := range svc.Registry.Snapshot().Tools {
			if tool.ID == toolID {
				return tool, true
			}
		}
		return registry.Tool{}, false
	}
	g.syncScheduledTools(t.Context())
	if _, found := findTool(); found {
		t.Fatal("scheduled sync imported an opted-out service")
	}

	source.AutoSync = true
	if err := g.SaveServer(source); err != nil {
		t.Fatal(err)
	}
	g.syncScheduledTools(t.Context())
	first, found := findTool()
	if !found || first.Defaults == nil || first.Defaults.Description != upstreamTool.Description || !first.Defaults.ReadOnly || first.Enabled {
		t.Fatalf("unexpected initial tool: %+v", first)
	}
	custom, enabled := "Local description", true
	if _, err := g.PatchTool(toolID, ToolPatch{Description: &custom, Enabled: &enabled}); err != nil {
		t.Fatal(err)
	}
	g.syncScheduledTools(t.Context())
	same, _ := findTool()
	if same.Description != custom || !same.Enabled {
		t.Fatalf("unchanged upstream tool lost its override or enablement: %+v", same)
	}

	updated := *upstreamTool
	updated.Description = "Read a record with metadata"
	addTool(&updated)
	g.syncScheduledTools(t.Context())
	changed, _ := findTool()
	if changed.Description != custom || changed.Defaults == nil || changed.Defaults.Description != updated.Description || changed.Enabled {
		t.Fatalf("changed upstream tool must refresh its defaults and require re-enabling: %+v", changed)
	}
}
