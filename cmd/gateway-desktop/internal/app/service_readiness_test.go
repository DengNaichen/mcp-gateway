package app

import (
	"encoding/json"
	"testing"
	"time"

	"gatewaylab/internal/apitypes"
)

func TestEvaluateServiceReadinessStates(t *testing.T) {
	baseTime := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	srv := apitypes.Server{
		ID:      "linear",
		Name:    "Linear",
		Kind:    "mcp",
		Enabled: true,
	}
	openTools := []apitypes.Tool{
		{ID: "linear.list_issues", ServerID: "linear", Name: "list_issues", Enabled: true, ReadOnly: true},
	}
	closedTools := []apitypes.Tool{
		{ID: "linear.list_issues", ServerID: "linear", Name: "list_issues", Enabled: false, ReadOnly: true},
	}

	// 1. Never checked -> readinessUnverified ("待验证"), never green.
	r := EvaluateServiceReadiness(srv, openTools, apitypes.ConnectionCheck{}, false, nil, nil)
	if r.Kind != ReadinessUnverified || r.BadgeLabel != "待验证" {
		t.Fatalf("expected unverified when no check exists, got kind=%v badge=%q", r.Kind, r.BadgeLabel)
	}

	// 2. Stale check -> readinessUnverified ("待复测 · ...").
	staleCheck := apitypes.ConnectionCheck{Status: "success", CheckedAt: baseTime, Stale: true}
	r = EvaluateServiceReadiness(srv, openTools, staleCheck, true, nil, nil)
	if r.Kind != ReadinessUnverified || r.CheckDisplay != CheckDisplayWarn {
		t.Fatalf("expected stale check to be unverified warning, got kind=%v disp=%v", r.Kind, r.CheckDisplay)
	}

	// 3. Verified check, but 0 tools enabled -> readinessNoOpenTools ("未开放工具").
	freshCheck := apitypes.ConnectionCheck{Status: "success", CheckedAt: baseTime, Stale: false}
	r = EvaluateServiceReadiness(srv, closedTools, freshCheck, true, nil, nil)
	if r.Kind != ReadinessNoOpenTools || r.BadgeLabel != "未开放工具" {
		t.Fatalf("expected no-open-tools warning, got kind=%v badge=%q", r.Kind, r.BadgeLabel)
	}

	// 4. Caller-side schema error after fresh check must NOT mark upstream service unhealthy.
	schemaErrDetail, _ := json.Marshal(map[string]any{"error": "参数不符合工具 schema: missing required field"})
	callerEvents := []apitypes.Event{
		{Kind: "invoke", Status: "error", Title: "linear.list_issues", Time: baseTime.Add(time.Minute), Detail: schemaErrDetail},
	}
	r = EvaluateServiceReadiness(srv, openTools, freshCheck, true, nil, callerEvents)
	if !r.IsHealthyReady() {
		t.Fatalf("expected caller schema validation error to keep service Ready, got kind=%v", r.Kind)
	}

	// 5. Upstream invoke 502 after fresh check -> readinessInvokeError while preserving historical CheckedAt.
	upErrDetail, _ := json.Marshal(map[string]any{"error": "下游工具调用失败: HTTP 401 unauthorized"})
	failEvents := []apitypes.Event{
		{Kind: "invoke", Status: "error", Title: "linear.list_issues", Time: baseTime.Add(2 * time.Minute), Detail: upErrDetail},
	}
	r = EvaluateServiceReadiness(srv, openTools, freshCheck, true, nil, failEvents)
	if r.Kind != ReadinessInvokeError || r.BadgeLabel != "调用失败" || r.CheckDisplay == CheckDisplaySuccess {
		t.Fatalf("expected post-check upstream invoke error to mark 调用失败 without green check, got %+v", r)
	}

	// 6. Newer successful invoke clears the previous invoke failure -> Ready again!
	recoveredEvents := append(failEvents, apitypes.Event{
		Kind: "invoke", Status: "success", Title: "linear.list_issues", Time: baseTime.Add(3 * time.Minute),
	})
	r = EvaluateServiceReadiness(srv, openTools, freshCheck, true, nil, recoveredEvents)
	if !r.IsHealthyReady() {
		t.Fatalf("expected subsequent successful invoke to restore Ready, got kind=%v", r.Kind)
	}

	// 7. Remote HTTP OAuth service without active session -> readinessOAuthRequired.
	oauthSrv := apitypes.Server{
		ID:        "notion",
		Name:      "Notion",
		Kind:      "mcp",
		Transport: "http",
		Endpoint:  "https://mcp.notion.com/mcp",
		OAuth:     true,
		Enabled:   true,
	}
	unauthCreds := &apitypes.ServerCredentials{
		Persistent: true,
		OAuth:      &apitypes.OAuthStatus{Enabled: true, Authorized: false},
	}
	r = EvaluateServiceReadiness(oauthSrv, openTools, apitypes.ConnectionCheck{}, false, unauthCreds, nil)
	if r.Kind != ReadinessOAuthRequired || r.BadgeLabel != "未授权" || r.AlertActionLabel != "浏览器 OAuth 登录" {
		t.Fatalf("expected readinessOAuthRequired for unauthorized OAuth service, got %+v", r)
	}
	if r.Probeable() {
		t.Fatal("unauthorized OAuth service must not be auto-probed in bulk")
	}

	// Authorized OAuth service with passing check and open tools -> Ready.
	authCreds := &apitypes.ServerCredentials{
		Persistent: true,
		OAuth:      &apitypes.OAuthStatus{Enabled: true, Authorized: true},
	}
	r = EvaluateServiceReadiness(oauthSrv, openTools, freshCheck, true, authCreds, nil)
	if !r.IsHealthyReady() || r.CredSummary != "OAuth 已授权" {
		t.Fatalf("expected authorized OAuth service to be Ready, got %+v", r)
	}
}
