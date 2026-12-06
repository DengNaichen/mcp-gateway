package shell

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/backend"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/instance"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/telemetry"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"

	"github.com/egoist/mygo/ui"
)

func TestStartAttachAndPortConflict(t *testing.T) {
	t.Setenv("GATEWAY_AUTH_FILE", "")
	t.Setenv("GATEWAY_CREDENTIAL_STORE", "memory")
	ctx := context.Background()
	owned, conflict, err := backend.StartOrAttachGateway(ctx, "127.0.0.1:0", t.TempDir())
	if err != nil || conflict != nil {
		t.Fatalf("start owned gateway failed: conflict=%v err=%v", conflict, err)
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = owned.Shutdown(stopCtx)
	}()

	if owned.Mode != instance.ModeOwned {
		t.Fatalf("expected modeOwned, got %s", owned.Mode)
	}

	// An unrelated data directory must not silently attach to this backend.
	foreign, foreignConflict, foreignErr := backend.StartOrAttachGateway(ctx, owned.ListenAddr, t.TempDir())
	if foreign != nil || foreignConflict == nil || foreignErr != nil {
		t.Fatalf("foreign data dir attached: %v %v", foreignConflict, foreignErr)
	}
	// Starting the same identity and data directory should detect /api/health and attach.
	attached, conflict, err := backend.StartOrAttachGateway(ctx, owned.ListenAddr, owned.DataDir)
	if err != nil || conflict != nil {
		t.Fatalf("attach gateway failed: conflict=%v err=%v", conflict, err)
	}
	if attached.Mode != instance.ModeAttached || attached.UIURL != owned.UIURL {
		t.Fatalf("unexpected attached runtime: %+v", attached)
	}

	// Shutting down attached instance must leave the owned instance alive.
	stopCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	if err := attached.Shutdown(stopCtx); err != nil {
		t.Fatalf("attached shutdown error: %v", err)
	}
	cancel()
	if !backend.ProbeGatewayHealth(ctx, owned.UIURL, owned.DataDir) {
		t.Fatal("owned gateway should remain healthy after attached client shuts down")
	}

	// Verify the DesktopUI client against the live owned gateway.
	uiApp := NewDesktopUI(appstate.NewCore(&owned.Connection))
	boot, err := uiApp.Client.Bootstrap(ctx)
	if err != nil {
		t.Fatalf("client.Bootstrap failed: %v", err)
	}
	if boot.MCPURL == "" {
		t.Fatal("expected non-empty mcp_url from apitypes.Bootstrap")
	}

	// Verify headless mygo/ui rendering across all navigation tabs.
	uiApp.State = &boot
	uiApp.Telemetry = telemetry.ComputeGatewayTelemetry(boot)
	uiApp.Loading = false

	tester := ui.NewTester(uiApp.View, 1280, 820)
	if !tester.HasText(buildinfo.Current().Name) {
		t.Fatal("expected native UI sidebar to render MCP Gateway")
	}
	for _, navLabel := range []string{"服务", "仓库绑定", "连接客户端", "审计日志", "路由沙盒", "概览"} {
		if err := tester.Click(navLabel); err != nil {
			t.Fatalf("click nav %q: %v", navLabel, err)
		}
	}

	// Shutting down owned instance must release the port.
	stopOwnedCtx, cancelOwned := context.WithTimeout(context.Background(), 5*time.Second)
	if err := owned.Shutdown(stopOwnedCtx); err != nil {
		t.Fatalf("owned shutdown error: %v", err)
	}
	cancelOwned()
	if backend.ProbeGatewayHealth(ctx, owned.UIURL, owned.DataDir) {
		t.Fatal("owned gateway should stop responding after shutdown")
	}

	// Port occupied by an unrelated HTTP server must return *portConflictError.
	otherLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen dummy server: %v", err)
	}
	otherSrv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"hello":"world"}`))
	})}
	go func() { _ = otherSrv.Serve(otherLn) }()
	defer func() { _ = otherSrv.Close() }()

	rt, conflict, err := backend.StartOrAttachGateway(ctx, otherLn.Addr().String(), t.TempDir())
	if err != nil || rt != nil || conflict == nil {
		t.Fatalf("expected portConflictError, got rt=%v conflict=%v err=%v", rt, conflict, err)
	}
}

func TestNativeUIRealisticDataAllPagesAndModals(t *testing.T) {
	now := time.Now()
	schemaJSON := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"repo":  map[string]any{"type": "string", "description": "owner/name"},
			"state": map[string]any{"type": "string", "enum": []string{"open", "closed"}},
		},
		"required": []string{"repo"},
	}
	detailSelected, _ := json.Marshal(map[string]any{
		"eligible":      12,
		"prompt_tokens": 240,
		"output_tokens": 45,
		"summary":       "Selected GitHub PR query tools.",
		"tools": []map[string]any{
			{"id": "github.list_prs", "reason": "Direct match for open pull requests"},
		},
	})
	detailNoMatch, _ := json.Marshal(map[string]any{
		"eligible": 12,
		"reason":   "No billing delete tool enabled.",
	})
	detailErr, _ := json.Marshal(map[string]any{
		"error": "upstream HTTP 502: bad gateway",
	})

	boot := apitypes.Bootstrap{
		MCPURL:        "http://127.0.0.1:8788/mcp",
		KeyConfigured: true,
		Registry: apitypes.Registry{
			Servers: []apitypes.Server{
				{
					ID:          "github",
					Name:        "GitHub MCP",
					Description: "Repository & PR automation via stdio",
					Kind:        "mcp",
					Transport:   "stdio",
					Command:     "npx",
					Args:        []string{"-y", "@modelcontextprotocol/server-github"},
					Enabled:     true,
				},
				{
					ID:          "billing",
					Name:        "Billing REST API",
					Description: "Internal invoice & refund endpoints",
					Kind:        "http",
					Endpoint:    "https://billing.internal.example/v1",
					Enabled:     true,
				},
				{
					ID:          "demo",
					Name:        "Demo Showcase",
					Description: "Built-in demo server",
					Kind:        "mcp",
					Transport:   "http",
					Endpoint:    "http://127.0.0.1:8788/demo/mcp",
					Enabled:     true,
					Demo:        true,
				},
			},
			Tools: []apitypes.Tool{
				{
					ID:          "github.list_prs",
					ServerID:    "github",
					Name:        "list_prs",
					Description: "List open pull requests for a repository.",
					Enabled:     true,
					ReadOnly:    true,
					Tags:        []string{"git", "pr"},
					InputSchema: schemaJSON,
					Adapter:     "mcp",
					Revision:    "rev-1",
				},
				{
					ID:          "billing.refund_charge",
					ServerID:    "billing",
					Name:        "refund_charge",
					Description: "Issue a partial or full refund for a charge ID.",
					Enabled:     true,
					ReadOnly:    false,
					Tags:        []string{"finance", "write"},
					Method:      "POST",
					Path:        "/charges/{id}/refund",
					InputSchema: schemaJSON,
					Adapter:     "http",
					Revision:    "rev-2",
				},
				{
					ID:          "billing.get_invoice",
					ServerID:    "billing",
					Name:        "get_invoice",
					Description: "Fetch invoice details by ID.",
					Enabled:     false,
					ReadOnly:    true,
					Method:      "GET",
					Path:        "/invoices/{id}",
					InputSchema: schemaJSON,
					Adapter:     "http",
				},
			},
		},
		Settings: apitypes.Settings{
			BaseURL:        "https://api.openai.com/v1",
			Model:          "gpt-6-luna",
			MaxTools:       4,
			TimeoutSeconds: 30,
		},
		Setup: apitypes.SetupStatus{
			Sources:         2,
			EnabledTools:    2,
			ToolsReady:      true,
			ModelConfigured: true,
			ModelReady:      true,
			SourceReadiness: map[string]apitypes.ServiceReadiness{
				"github":  {Status: apitypes.ReadinessReady, Action: apitypes.ReadinessNoAction, ToolCount: 1, EnabledTools: 1},
				"billing": {Status: apitypes.ReadinessConnectionFailed, Action: apitypes.ReadinessTestConnection, ToolCount: 1},
			},
			SourceChecks: map[string]apitypes.ConnectionCheck{
				"github": {
					Status:    "ok",
					Message:   "Connected cleanly",
					CheckedAt: now,
					ToolCount: 1,
				},
				"billing": {
					Status:    "error",
					Message:   "TLS handshake timeout",
					Detail:    "context deadline exceeded",
					CheckedAt: now.Add(-time.Minute),
					ToolCount: 2,
				},
			},
		},
		Events: []apitypes.Event{
			{
				ID:         "ev-1",
				Time:       now,
				Kind:       "discover",
				Status:     "selected",
				Title:      "list open pull requests",
				DurationMS: 38,
				Detail:     detailSelected,
			},
			{
				ID:         "ev-2",
				Time:       now.Add(-5 * time.Second),
				Kind:       "discover",
				Status:     "no_match",
				Title:      "refund customer invoice",
				DurationMS: 64,
				Detail:     detailNoMatch,
			},
			{
				ID:         "ev-3",
				Time:       now.Add(-10 * time.Second),
				Kind:       "invoke",
				Status:     "error",
				Title:      "billing.refund_charge",
				DurationMS: 145,
				Detail:     detailErr,
			},
		},
	}

	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/bootstrap":
			_ = json.NewEncoder(w).Encode(boot)
		case r.URL.Path == "/api/auth/me":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
		case r.URL.Path == "/api/market":
			_ = json.NewEncoder(w).Encode(apitypes.MarketSearchResult{
				Items: []apitypes.MarketServer{
					{
						ID:          "context7",
						ServerID:    "context7",
						Title:       "Context7",
						Publisher:   "Upstash",
						Transport:   "http",
						Runs:        "远程",
						Endpoint:    "https://mcp.context7.com/mcp",
						Description: "任意库的最新文档与代码示例。",
						Featured:    true,
						Inputs:      []apitypes.MarketInput{},
					},
					{
						ID:          "brave-search",
						ServerID:    "brave-search",
						Title:       "Brave Search",
						Publisher:   "Brave",
						Transport:   "stdio",
						Runs:        "npx",
						Command:     "npx",
						Args:        []string{"-y", "@brave/brave-search-mcp-server"},
						Description: "基于 Brave 独立索引的网页搜索。",
						Featured:    true,
						Inputs: []apitypes.MarketInput{
							{Key: "BRAVE_API_KEY", Where: "env", Label: "Brave Search API Key", Secret: true, Required: true},
						},
					},
				},
			})
		case r.URL.Path == "/api/market/icon":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"></svg>`))
		case r.URL.Path == "/api/maintenance" || strings.HasSuffix(r.URL.Path, "/maintenance"):
			_ = json.NewEncoder(w).Encode(apitypes.MaintenanceStatus{
				Runtime: map[string]any{"status": "ok"},
			})
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer mockSrv.Close()

	rt := &instance.Connection{
		UIURL:  mockSrv.URL,
		MCPURL: boot.MCPURL,
		Mode:   instance.ModeAttached,
	}
	uiApp := NewDesktopUI(appstate.NewCore(rt))
	uiApp.State = &boot
	uiApp.Telemetry = telemetry.ComputeGatewayTelemetry(boot)
	uiApp.Loading = false

	tester := ui.NewTester(uiApp.View, 1360, 860)

	// 1. Overview (KPIs, 12h Pulse, Recent Requests / Upstream Switcher, Slide Drawer).
	if !tester.HasText("概览") || !tester.HasText("请求脉冲") {
		t.Fatal("expected overview heading and 12h pulse card")
	}
	if !tester.HasText("GitHub MCP") || !tester.HasText("refund customer invoice") {
		t.Fatal("expected overview to render realistic service and recent request item")
	}
	if err := tester.Click("refund customer invoice"); err != nil {
		t.Fatalf("open overview slide drawer: %v", err)
	}
	if !tester.HasText("请求详情") || !tester.HasText("按 Esc 关闭") {
		t.Fatal("expected overview slide-over drawer to open")
	}
	if err := tester.Click("关闭"); err != nil {
		t.Fatalf("close overview slide drawer: %v", err)
	}
	if err := tester.Click("高频工具"); err != nil {
		t.Fatalf("switch overview right tab to top tools: %v", err)
	}
	if !tester.HasText("list_prs") {
		t.Fatal("expected top tools tab to render list_prs")
	}
	if err := tester.Click("连接客户端"); err != nil {
		t.Fatalf("open clients page: %v", err)
	}
	if uiApp.CurrentView() != appstate.ViewClients {
		t.Fatal("expected client configuration page")
	}

	// 2. Services list, Add Service Modal, and Service Detail tabs.
	if err := tester.Click("服务"); err != nil {
		t.Fatalf("nav services: %v", err)
	}
	if !tester.HasText("Billing REST API") {
		t.Fatal("expected services list to render Billing REST API")
	}
	if err := tester.Click("自定义接入"); err != nil {
		t.Fatalf("open add service modal: %v", err)
	}
	for _, tab := range []string{"MCP 远程 HTTP / SSE", "OpenAPI / Swagger 导入", "粘贴 mcpServers JSON", "MCP Stdio 本地进程"} {
		if err := tester.Click(tab); err != nil {
			t.Fatalf("click add modal tab %q: %v", tab, err)
		}
	}
	if err := tester.Click("关闭"); err != nil {
		t.Fatalf("close add service modal: %v", err)
	}
	if err := tester.Click("Billing REST API"); err != nil {
		t.Fatalf("open service detail: %v", err)
	}
	if !tester.HasText("工具") || tester.HasText("健康与维护概览") {
		t.Fatal("expected simplified service detail tabs")
	}
	for _, want := range []string{"全部 2", "写操作 1", "只读 1", "1 / 1 已开启", "· 可修改或创建上游数据"} {
		if !tester.HasText(want) {
			t.Fatalf("expected aligned tool filter/group text %q, texts=%v", want, tester.Texts())
		}
	}
	if err := tester.Click("refund_charge"); err != nil {
		t.Fatalf("open tool inspector: %v", err)
	}
	for _, want := range []string{"受仓库只读策略约束", "复制 ID", "标记为写操作", "只读仓库绑定将自动拦截写操作"} {
		if !tester.HasText(want) {
			t.Fatalf("expected aligned tool inspector text %q, texts=%v", want, tester.Texts())
		}
	}
	tester.Key(0, ui.KeyEscape)
	if err := tester.Click("配置"); err != nil {
		t.Fatalf("open configuration: %v", err)
	}
	for _, want := range []string{"授权", "连接与同步", "高级设置（自定义请求头、隐私脱敏、原始 JSON）"} {
		if !tester.HasText(want) {
			t.Fatalf("expected aligned configuration text %q, texts=%v", want, tester.Texts())
		}
	}
	if tester.HasText("配置有未保存的更改") {
		t.Fatal("expected a clean configuration on entry")
	}
	uiApp.services.ServicesState().ConnName = "Unsaved name"
	tester.Frame()
	if !tester.HasText("配置有未保存的更改") {
		t.Fatal("expected the sticky save bar after editing configuration")
	}
	if err := tester.Click("放弃"); err != nil {
		t.Fatalf("discard configuration changes: %v", err)
	}
	if tester.HasText("配置有未保存的更改") || uiApp.services.ServicesState().ConnName != "Billing REST API" {
		t.Fatal("expected discard to restore the saved name and hide the save bar")
	}
	uiApp.ClearActiveService()
	uiApp.services.ServicesState().ListQuery = "list_prs"
	tester.Frame()
	if !tester.HasText("跨服务匹配的工具（1）") {
		t.Fatalf("expected the installed search to match a tool, texts=%v", tester.Texts())
	}
	if err := tester.Click("list_prs"); err != nil {
		t.Fatalf("open installed search result: %v", err)
	}
	if uiApp.ActiveServiceID() != "github" || !tester.HasText("Input Schema") {
		t.Fatal("expected installed search result to open its service inspector")
	}
	tester.Key(0, ui.KeyEscape)
	uiApp.ClearActiveService()
	uiApp.services.ServicesState().ListQuery = ""
	tester.Frame()

	// 2b. MCP Market.
	mktState := uiApp.market.MarketState()
	mktState.Loaded = true
	mktState.Items = []apitypes.MarketServer{
		{
			ID:          "notion",
			ServerID:    "notion",
			Title:       "Notion",
			Publisher:   "Notion",
			Transport:   "http",
			Runs:        "远程",
			Endpoint:    "https://mcp.notion.com/mcp",
			Description: "检索并更新 Notion 工作区页面与数据库。",
			SignIn:      true,
			Featured:    true,
			Inputs:      []apitypes.MarketInput{},
		},
		{
			ID:          "context7",
			ServerID:    "context7",
			Title:       "Context7",
			Publisher:   "Upstash",
			Transport:   "http",
			Runs:        "远程",
			Endpoint:    "https://mcp.context7.com/mcp",
			Description: "任意库的最新文档与代码示例。",
			Featured:    true,
			Inputs:      []apitypes.MarketInput{},
		},
		{
			ID:          "github",
			ServerID:    "github",
			Title:       "GitHub",
			Publisher:   "GitHub",
			Transport:   "http",
			Runs:        "远程",
			Endpoint:    "https://api.githubcopilot.com/mcp/",
			Description: "GitHub 仓库、Issue 与 PR。",
			Featured:    true,
			Installed:   true,
			Inputs: []apitypes.MarketInput{
				{Key: "Authorization", Where: "header", Label: "Personal Access Token", Secret: true, Required: true},
			},
		},
		{
			ID:          "brave-search",
			ServerID:    "brave-search",
			Title:       "Brave Search",
			Publisher:   "Brave",
			Transport:   "stdio",
			Runs:        "npx",
			Command:     "npx",
			Args:        []string{"-y", "@brave/brave-search-mcp-server"},
			Description: "基于 Brave 独立索引的网页搜索。",
			Featured:    true,
			Inputs: []apitypes.MarketInput{
				{Key: "BRAVE_API_KEY", Where: "env", Label: "Brave Search API Key", Secret: true, Required: true},
			},
		},
	}
	if err := tester.Click("市场"); err != nil {
		t.Fatalf("nav market tab: %v", err)
	}
	for _, want := range []string{"Notion", "远程 · 需登录", "云端 SaaS", "Context7", "Brave Search", "本地 · stdio"} {
		if !tester.HasText(want) {
			t.Fatalf("expected market card text %q, texts=%v", want, tester.Texts())
		}
	}
	if err := tester.Click("接入…"); err != nil {
		t.Fatalf("open market install modal: %v", err)
	}
	if !tester.HasText("添加 Brave Search") || !tester.HasText("Brave Search API Key *") {
		t.Fatal("expected market install modal with required input")
	}
	if err := tester.Click("关闭"); err != nil {
		t.Fatalf("close market install modal: %v", err)
	}

	// 3. Quick search and tool inspector.
	tester.Key(ui.Cmd, ui.KeyK)
	if !tester.HasText("list_prs") || !tester.HasText("ESC") {
		t.Fatalf("expected global quick search to show list_prs and ESC hint, texts=%v", tester.Texts())
	}
	if err := tester.Click("list_prs"); err != nil {
		t.Fatalf("open quick search result: %v", err)
	}
	if !tester.HasText("Input Schema") || !tester.HasText("github.list_prs") || uiApp.ActiveServiceID() != "github" {
		t.Fatalf("expected GitHub service and tool inspector, texts=%v", tester.Texts())
	}
	tester.Key(0, ui.KeyEscape)

	// 4. Playground.
	if err := tester.Click("路由沙盒"); err != nil {
		t.Fatalf("nav playground: %v", err)
	}
	if !tester.HasText("路由沙盒") || !tester.HasText("发起路由发现") {
		t.Fatal("expected playground controls to render")
	}

	// 5. Logs & Trace Detail Panel.
	if err := tester.Click("审计日志"); err != nil {
		t.Fatalf("nav logs: %v", err)
	}
	if !tester.HasText("refund customer invoice") {
		t.Fatal("expected logs timeline to render events")
	}
	if err := tester.Click("refund customer invoice"); err != nil {
		t.Fatalf("select log event: %v", err)
	}
	if tester.HasText("完整事件 JSON") {
		t.Fatal("raw event payload should start collapsed")
	}
	if err := tester.Click("显示原始事件"); err != nil {
		t.Fatalf("expand raw event: %v", err)
	}
	if !tester.HasText("完整事件 JSON") || !tester.HasText("Detail 详情载荷") {
		t.Fatal("expected logs trace inspector payload tabs")
	}
	if err := tester.Click("Detail 详情载荷"); err != nil {
		t.Fatalf("click logs payload tab: %v", err)
	}

	// 6. Clients view includes mgw CLI status and Access & Routing nav is gone.
	if tester.HasText("访问与路由") {
		t.Fatal("sidebar should not show removed Access & Routing nav item")
	}
	if err := tester.Click("连接客户端"); err != nil {
		t.Fatalf("nav clients: %v", err)
	}
	if !tester.HasText(buildinfo.Current().CLI) {
		t.Fatalf("clients page should include %s status card", buildinfo.Current().CLI)
	}
}
