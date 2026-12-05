package mcpserver

import (
	"encoding/json"
	"testing"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/approval"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/request"
)

func objectSchema(properties map[string]any, required ...string) map[string]any {
	if required == nil {
		required = []string{}
	}
	return map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
}
func decodeJSONMap(t *testing.T, v any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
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

	discoverRes := core.DiscoverResult{
		ID:           "disc-1",
		Status:       "selected",
		Model:        "gemini-decision-1",
		Summary:      "Decisions 精选出 1 个工具",
		Tools:        []core.Selection{{Tool: tool, Reason: "Decisions 相关性概率 97.2%，精选占比 100.0%", NeedsApproval: true}},
		Servers:      []string{"sentry-prod"},
		Eligible:     42,
		DurationMS:   850,
		PromptTokens: 12000,
		OutputTokens: 96,
		Scope:        &request.EventScope{Status: "verified", Agent: "codex", RepoID: "repo-1"},
	}

	full := decodeJSONMap(t, mcpDiscoverPresentation(discoverRes))
	assertNoKeys(t, "discover_tools", full, "id", "model", "summary", "message", "question", "servers", "eligible", "duration_ms", "prompt_tokens", "output_tokens", "scope")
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

	needsCtx := decodeJSONMap(t, mcpDiscoverPresentation(core.DiscoverResult{
		Status:   "needs_context",
		Summary:  "Decisions 判断任务同时适用于多个服务",
		Question: "请指定服务",
		Tools:    []core.Selection{},
	}))
	if needsCtx["status"] != "needs_context" || needsCtx["message"] != "Decisions 判断任务同时适用于多个服务" || needsCtx["question"] != "请指定服务" {
		t.Fatalf("unexpected needs_context payload: %v", needsCtx)
	}
	if _, ok := needsCtx["tools"].([]any); !ok {
		t.Fatalf("tools must encode as JSON array, got %T", needsCtx["tools"])
	}

	invoked := decodeJSONMap(t, mcpInvokePresentation(core.InvokeResult{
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

	approval := decodeJSONMap(t, mcpInvokePresentation(core.InvokeResult{
		Status:   "approval_required",
		ToolID:   "github.comment",
		Protocol: "mcp",
		Approval: &approval.Challenge{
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
