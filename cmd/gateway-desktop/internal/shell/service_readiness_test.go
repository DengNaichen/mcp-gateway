package shell

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/instance"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/telemetry"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"

	"github.com/egoist/mygo/ui"
)

func TestIssue63MissingCredentialLifecycleAndRecovery(t *testing.T) {
	historicalCheckAt := time.Date(2026, 11, 14, 17, 34, 16, 0, time.Local)
	invokeFailAt := time.Date(2026, 11, 17, 19, 10, 0, 0, time.Local)
	recoveredCheckAt := time.Date(2026, 11, 18, 15, 5, 0, 0, time.Local)

	const secretToken = "ghp_super_secret_dogfood_token_value"

	var (
		mu          sync.Mutex
		savedToken  string
		probeCalled int
	)

	makeBootstrap := func() apitypes.Bootstrap {
		mu.Lock()
		defer mu.Unlock()
		hasToken := savedToken != ""
		chk := apitypes.ConnectionCheck{
			Status:    "success",
			Message:   "MCP 已连接，读取到 1 个工具。",
			CheckedAt: historicalCheckAt,
			ToolCount: 1,
			Stale:     !hasToken,
		}
		if probeCalled > 0 && hasToken {
			chk.CheckedAt = recoveredCheckAt
			chk.Stale = false
		}
		readiness := apitypes.ServiceReadiness{
			Status: apitypes.ReadinessReady, Action: apitypes.ReadinessNoAction,
			Credentials: apitypes.ServerCredentials{
				Persistent:  true,
				Credentials: []apitypes.CredentialStatus{{Name: "GITHUB_TOKEN", Configured: hasToken, Saved: hasToken}},
			},
			ToolCount: 1, EnabledTools: 1,
		}
		if !hasToken {
			readiness.Status, readiness.Action = apitypes.ReadinessMissingCredentials, apitypes.ReadinessFillCredentials
			readiness.MissingVars = []string{"GITHUB_TOKEN"}
			readiness.InvokeFailure = &apitypes.ServiceInvokeFailure{Time: invokeFailAt, ToolID: "github.list_pull_requests"}
		}

		return apitypes.Bootstrap{
			MCPURL:                "http://127.0.0.1:8789/mcp",
			KeyConfigured:         true,
			CredentialsPersistent: true,
			Registry: apitypes.Registry{
				Servers: []apitypes.Server{
					{
						ID:        "github",
						Name:      "GitHub",
						Kind:      "mcp",
						Transport: "http",
						Endpoint:  "https://api.githubcopilot.com/mcp/",
						Headers:   map[string]string{"Authorization": "Bearer ${GITHUB_TOKEN}"},
						Enabled:   true,
					},
				},
				Tools: []apitypes.Tool{
					{
						ID:          "github.list_pull_requests",
						ServerID:    "github",
						Name:        "list_pull_requests",
						Description: "List pull requests in a repository.",
						Enabled:     true,
						ReadOnly:    true,
						InputSchema: map[string]any{"type": "object"},
					},
				},
			},
			Setup: apitypes.SetupStatus{
				Sources:         1,
				EnabledTools:    1,
				ToolsReady:      true,
				ModelConfigured: true,
				ModelReady:      true,
				SourceChecks:    map[string]apitypes.ConnectionCheck{"github": chk},
				SourceReadiness: map[string]apitypes.ServiceReadiness{"github": readiness},
			},
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/bootstrap":
			_ = json.NewEncoder(w).Encode(makeBootstrap())
		case r.Method == http.MethodGet && r.URL.Path == "/api/servers/github/credentials":
			mu.Lock()
			configured := savedToken != ""
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(apitypes.ServerCredentials{
				Persistent: true,
				Credentials: []apitypes.CredentialStatus{
					{Name: "GITHUB_TOKEN", Configured: configured, Saved: configured, Environment: false},
				},
			})
		case r.Method == http.MethodPut && r.URL.Path == "/api/servers/github/credentials":
			var req apitypes.SaveCredentialsRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatalf("decode credentials request: %v", err)
			}
			mu.Lock()
			savedToken = req.Values["GITHUB_TOKEN"]
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(apitypes.Saved{Saved: true})
		case r.Method == http.MethodPost && r.URL.Path == "/api/setup/source":
			mu.Lock()
			probeCalled++
			ok := savedToken != ""
			mu.Unlock()
			if !ok {
				w.WriteHeader(http.StatusBadGateway)
				_ = json.NewEncoder(w).Encode(apitypes.Error{
					Error: "missing credential",
					Code:  "source_saved_unverified",
				})
				return
			}
			_ = json.NewEncoder(w).Encode(apitypes.ConnectionCheck{
				Status:    "success",
				Message:   "MCP 已连接，读取到 1 个工具。",
				CheckedAt: recoveredCheckAt,
				ToolCount: 1,
				Stale:     false,
			})
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	app := NewDesktopUI(appstate.NewCore(&instance.Connection{UIURL: srv.URL, MCPURL: "http://127.0.0.1:8789/mcp", Mode: instance.ModeAttached}))
	if err := app.RefreshSync(); err != nil {
		t.Fatalf("initial RefreshSync: %v", err)
	}

	tester := ui.NewTester(app.View, 1360, 860)
	waitAsyncIdle(t, tester, app)

	// 1. Overview KPI & service list must NOT claim GitHub is ready/green.
	if !tester.HasText("1 异常") || !tester.HasText("缺少凭据") {
		t.Fatal("expected Overview to surface missing credential status instead of healthy online")
	}

	// 2. Navigate to Services -> GitHub Detail (Subtab 0 by default).
	app.OpenServiceDetail("github")
	tester.Advance(20 * time.Millisecond)
	waitAsyncIdle(t, tester, app)

	if !tester.HasText("当前缺少凭据：GITHUB_TOKEN") {
		t.Fatal("expected Service Detail first screen to highlight missing GITHUB_TOKEN")
	}
	if tester.HasText("历史通过 · " + telemetry.FormatTime(historicalCheckAt)) {
		t.Fatal("compact detail should only show current readiness")
	}
	if tester.HasText("就绪") {
		t.Fatal("must not display 就绪 while GITHUB_TOKEN is missing")
	}

	// 3. Click "填写服务凭据" on the first-screen alert banner -> switches to Subtab 1.
	if err := tester.Click("填写服务凭据"); err != nil {
		t.Fatalf("click 填写服务凭据: %v", err)
	}
	waitAsyncIdle(t, tester, app)
	if app.services.ServicesState().DetailSubtab != 1 {
		t.Fatalf("expected detailSubtab=1 (配置), got %d", app.services.ServicesState().DetailSubtab)
	}

	// Stage secret value in credential input; verify plaintext secret is never exposed in UI text.
	app.services.ServicesState().CredentialValues["GITHUB_TOKEN"] = secretToken
	tester.Advance(20 * time.Millisecond)
	if tester.HasText(secretToken) {
		t.Fatal("secret token leaked into rendered UI text")
	}

	// 4. Click "保存凭据并测试连接" -> saves to credential store, runs TestSource, and restores healthy Ready state.
	if err := tester.Click("保存凭据并测试连接"); err != nil {
		t.Fatalf("click 保存凭据并测试连接: %v", err)
	}
	waitAsyncIdle(t, tester, app)

	mu.Lock()
	if savedToken != secretToken || probeCalled == 0 {
		mu.Unlock()
		t.Fatalf("expected credential saved and TestSource called, got saved=%v probeCalled=%d", savedToken != "", probeCalled)
	}
	mu.Unlock()

	if tester.HasText(secretToken) {
		t.Fatal("secret token leaked after save")
	}
	if !tester.HasText("就绪") || tester.HasText("缺少凭据") {
		t.Fatal("expected service status to recover to 就绪 after credential save and connection test")
	}
	if got := app.ReadinessForServer(app.State.Registry.Servers[0]).CheckLabel; got != telemetry.FormatTime(recoveredCheckAt) {
		t.Fatalf("expected connection check to update after recovery, got %q", got)
	}
}

func TestNotionStdioOneClickSwitchToRemoteOAuth(t *testing.T) {
	var (
		mu            sync.Mutex
		currentServer = apitypes.Server{
			ID:        "notion",
			Name:      "Notion",
			Kind:      "mcp",
			Transport: "stdio",
			Command:   "npx",
			Args:      []string{"-y", "@notionhq/notion-mcp-server"},
			Env:       map[string]string{"NOTION_TOKEN": "${NOTION_TOKEN}"},
			Enabled:   true,
		}
		oauthAuthorized bool
		switchedPayload *apitypes.Server
		clearCalled     int
	)
	now := time.Date(2026, 11, 18, 16, 0, 0, 0, time.Local)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/bootstrap":
			mu.Lock()
			s := currentServer
			auth := oauthAuthorized
			mu.Unlock()
			checks := map[string]apitypes.ConnectionCheck{}
			if auth {
				checks["notion"] = apitypes.ConnectionCheck{Status: "success", Message: "MCP 已连接，读取到 1 个工具。", CheckedAt: now, ToolCount: 1}
			}
			readiness := apitypes.ServiceReadiness{
				Status: apitypes.ReadinessOAuthRequired, Action: apitypes.ReadinessSignIn,
				Credentials: apitypes.ServerCredentials{Persistent: true, OAuth: &apitypes.OAuthStatus{Enabled: true, Authorized: auth}},
				ToolCount:   1, EnabledTools: 1,
			}
			if auth {
				readiness.Status, readiness.Action = apitypes.ReadinessReady, apitypes.ReadinessNoAction
			}
			if s.Transport == "stdio" {
				readiness.Status, readiness.Action = apitypes.ReadinessMissingCredentials, apitypes.ReadinessFillCredentials
				readiness.MissingVars = []string{"NOTION_TOKEN"}
				readiness.Credentials = apitypes.ServerCredentials{
					Persistent: true, Credentials: []apitypes.CredentialStatus{{Name: "NOTION_TOKEN"}},
					OAuthUpgrade: &apitypes.OAuthUpgradeInfo{Title: "Notion", Endpoint: "https://mcp.notion.com/mcp"},
				}
			}
			_ = json.NewEncoder(w).Encode(apitypes.Bootstrap{
				MCPURL:                "http://127.0.0.1:8789/mcp",
				KeyConfigured:         true,
				CredentialsPersistent: true,
				Registry: apitypes.Registry{
					Servers: []apitypes.Server{s},
					Tools: []apitypes.Tool{
						{ID: "notion.search", ServerID: "notion", Name: "search", Enabled: true, ReadOnly: true, InputSchema: map[string]any{"type": "object"}},
					},
				},
				Setup: apitypes.SetupStatus{Sources: 1, EnabledTools: 1, ToolsReady: true, ModelConfigured: true, ModelReady: true, SourceChecks: checks, SourceReadiness: map[string]apitypes.ServiceReadiness{"notion": readiness}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/servers/notion/credentials":
			mu.Lock()
			s := currentServer
			auth := oauthAuthorized
			mu.Unlock()
			if s.Transport == "stdio" {
				_ = json.NewEncoder(w).Encode(apitypes.ServerCredentials{
					Persistent:   true,
					Credentials:  []apitypes.CredentialStatus{{Name: "NOTION_TOKEN", Configured: false}},
					OAuthUpgrade: &apitypes.OAuthUpgradeInfo{Title: "Notion", Endpoint: "https://mcp.notion.com/mcp"},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(apitypes.ServerCredentials{
				Persistent: true,
				OAuth:      &apitypes.OAuthStatus{Enabled: true, Authorized: auth},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/setup/source":
			var req apitypes.Server
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatalf("decode setup source: %v", err)
			}
			mu.Lock()
			cp := req
			switchedPayload = &cp
			currentServer = req
			oauthAuthorized = true
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(apitypes.ConnectionCheck{Status: "success", Message: "MCP 已连接，读取到 1 个工具。", CheckedAt: now, ToolCount: 1})
		case r.Method == http.MethodDelete && r.URL.Path == "/api/servers/notion/oauth":
			mu.Lock()
			clearCalled++
			oauthAuthorized = false
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(apitypes.Deleted{Deleted: true})
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	app := NewDesktopUI(appstate.NewCore(&instance.Connection{UIURL: srv.URL, MCPURL: "http://127.0.0.1:8789/mcp", Mode: instance.ModeAttached}))
	if err := app.RefreshSync(); err != nil {
		t.Fatalf("RefreshSync: %v", err)
	}
	app.OpenServiceDetail("notion")
	tester := ui.NewTester(app.View, 1360, 860)
	waitAsyncIdle(t, tester, app)

	if !tester.HasText("改用 OAuth 登录") {
		t.Fatal("expected one-click OAuth switch button on stdio Notion detail banner")
	}
	if err := tester.Click("改用 OAuth 登录"); err != nil {
		t.Fatalf("click 改用 OAuth 登录: %v", err)
	}
	waitAsyncIdle(t, tester, app)

	mu.Lock()
	got := switchedPayload
	mu.Unlock()
	if got == nil || got.Transport != "http" || got.Endpoint != "https://mcp.notion.com/mcp" || !got.OAuth || got.Command != "" {
		t.Fatalf("expected switched payload to be remote OAuth Notion, got %+v", got)
	}
	if !tester.HasText("OAuth 已授权") || !tester.HasText("就绪") {
		t.Fatal("expected Notion detail to update to OAuth 已授权 and 就绪")
	}

	// Switch to Connection & Auth tab and clear OAuth session.
	if err := tester.Click("配置"); err != nil {
		t.Fatalf("click 配置: %v", err)
	}
	waitAsyncIdle(t, tester, app)
	if !tester.HasText("已通过浏览器授权") {
		t.Fatal("expected OAuth authorized status in Connection & Auth tab")
	}
	if err := tester.Click("清除授权"); err != nil {
		t.Fatalf("click 清除授权: %v", err)
	}
	waitAsyncIdle(t, tester, app)

	mu.Lock()
	cleared := clearCalled
	mu.Unlock()
	if cleared != 1 {
		t.Fatalf("expected DELETE /oauth to be called once, got %d", cleared)
	}
	if !tester.HasText("未授权") || !tester.HasText("浏览器 OAuth 登录") {
		t.Fatal("expected UI to revert to 未授权 and show 浏览器 OAuth 登录 after clearing OAuth")
	}
}
