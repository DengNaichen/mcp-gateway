package shell

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/instance"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/repos"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/telemetry"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"

	"github.com/egoist/mygo/ui"
)

func TestReposPageMasterDetailAndCrossViewIntegration(t *testing.T) {
	now := time.Now()
	scopeLogDetail, _ := json.Marshal(map[string]any{
		"eligible": 1,
		"summary":  "Scoped discovery in observed repo",
		"scope": map[string]any{
			"agent":          "claude",
			"repo_id":        "*",
			"repo_name":      "unconfigured-svc",
			"root":           "/tmp/wt-unconfigured-svc",
			"git_common_dir": "/work/unconfigured-svc/.git",
			"remote_hint":    "github.com/DengNaichen/unconfigured-svc",
			"matched_rule":   "*",
			"status":         "verified_unconfigured",
		},
		"tools": []map[string]any{
			{"id": "github.list_prs", "reason": "Read-only PR lookup"},
		},
	})

	var stateMu sync.Mutex
	boot := apitypes.Bootstrap{
		MCPURL:        "http://127.0.0.1:8788/mcp",
		KeyConfigured: true,
		Registry: apitypes.Registry{
			Servers: []apitypes.Server{
				{
					ID:          "github",
					Name:        "GitHub MCP",
					Description: "Pull request and issue operations",
					Kind:        "mcp",
					Transport:   "stdio",
					Command:     "npx",
					Enabled:     true,
				},
				{
					ID:          "roster",
					Name:        "Roster Tasks",
					Description: "Task and Spec management",
					Kind:        "mcp",
					Transport:   "http",
					Endpoint:    "https://example.com/mcp",
					Enabled:     true,
				},
			},
			Tools: []apitypes.Tool{
				{
					ID:          "github.list_prs",
					ServerID:    "github",
					Name:        "list_prs",
					Description: "List open pull requests.",
					Enabled:     true,
					ReadOnly:    true,
				},
				{
					ID:          "github.merge_pr",
					ServerID:    "github",
					Name:        "merge_pr",
					Description: "Merge a pull request.",
					Enabled:     true,
					ReadOnly:    false,
				},
				{
					ID:          "roster.list_tasks",
					ServerID:    "roster",
					Name:        "list_tasks",
					Description: "List team tasks.",
					Enabled:     true,
					ReadOnly:    true,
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
			EnabledTools:    3,
			ToolsReady:      true,
			ModelConfigured: true,
			ModelReady:      true,
		},
		Scopes: apitypes.ScopeOverview{
			Enforce:     false,
			HookBinPath: "/Users/test/.mcp-gateway/bin/mcp-gateway-hook",
			Repositories: []apitypes.Repository{
				{
					ID:            "repo-gw",
					Name:          "mcp-gateway",
					GitCommonDirs: []string{"/work/mcp-gateway/.git"},
					RootPaths:     []string{"/work/mcp-gateway"},
					RemoteHint:    "https://github.com/DengNaichen/mcp-gateway.git",
					CreatedAt:     "2026-11-16T10:00:00Z",
				},
			},
			Rules: []apitypes.ScopeRule{
				{
					RepoKey: "*",
					Grants:  []apitypes.ServiceGrant{},
				},
				{
					RepoKey: "repo-gw",
					Grants: []apitypes.ServiceGrant{
						{ServerID: "github", Access: "rw"},
						{ServerID: "roster", Access: "ro"},
					},
				},
			},
			Observed: []apitypes.ObservedRepo{
				{
					Fingerprint:  "fp-obs-1",
					Name:         "new-service",
					Kind:         "git",
					Root:         "/tmp/wt-new-service",
					GitCommonDir: "/work/new-service/.git",
					RemoteHint:   "github.com/DengNaichen/new-service",
					LastAgent:    "cursor",
					RequestCount: 2,
				},
			},
		},
		Events: []apitypes.Event{
			{
				ID:         "ev-scope-1",
				Time:       now,
				Kind:       "discover",
				Status:     "selected",
				Title:      "check open PRs in unconfigured repo",
				DurationMS: 29,
				Detail:     scopeLogDetail,
			},
		},
	}

	var (
		lastDiscoverBody string
		savedRepoBodies  []string
	)
	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")

		stateMu.Lock()
		defer stateMu.Unlock()

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/bootstrap":
			_ = json.NewEncoder(w).Encode(boot)

		case r.Method == http.MethodPut && r.URL.Path == "/api/scopes/mode":
			var in struct {
				Enforce bool `json:"enforce"`
			}
			_ = json.Unmarshal(raw, &in)
			boot.Scopes.Enforce = in.Enforce
			_ = json.NewEncoder(w).Encode(in)

		case r.Method == http.MethodPut && r.URL.Path == "/api/scopes/repositories":
			savedRepoBodies = append(savedRepoBodies, strings.TrimSpace(string(raw)))
			var in apitypes.SaveRepositoryRequest
			_ = json.Unmarshal(raw, &in)
			newID := "repo-" + in.Name
			repo := apitypes.Repository{
				ID:            newID,
				Name:          in.Name,
				GitCommonDirs: in.GitCommonDirs,
				RootPaths:     in.RootPaths,
				RemoteHint:    in.RemoteHint,
			}
			if in.Path != "" && len(repo.RootPaths) == 0 {
				repo.RootPaths = []string{in.Path}
			}
			boot.Scopes.Repositories = append(boot.Scopes.Repositories, repo)
			boot.Scopes.Observed = slicesDeleteObserved(boot.Scopes.Observed, in.Name)
			_ = json.NewEncoder(w).Encode(repo)

		case r.Method == http.MethodPut && r.URL.Path == "/api/scopes/rules":
			var rule apitypes.ScopeRule
			_ = json.Unmarshal(raw, &rule)
			replaced := false
			for i := range boot.Scopes.Rules {
				if boot.Scopes.Rules[i].RepoKey == rule.RepoKey {
					boot.Scopes.Rules[i] = rule
					replaced = true
					break
				}
			}
			if !replaced {
				boot.Scopes.Rules = append(boot.Scopes.Rules, rule)
			}
			_ = json.NewEncoder(w).Encode(rule)

		case r.Method == http.MethodDelete && r.URL.Path == "/api/scopes/rules":
			rk := r.URL.Query().Get("repo_key")
			var kept []apitypes.ScopeRule
			for _, item := range boot.Scopes.Rules {
				if item.RepoKey == rk {
					continue
				}
				kept = append(kept, item)
			}
			boot.Scopes.Rules = kept
			_, _ = w.Write([]byte(`{"deleted":true}`))

		case r.Method == http.MethodGet && r.URL.Path == "/api/scopes/snippets":
			ag := r.URL.Query().Get("agent")
			_ = json.NewEncoder(w).Encode(apitypes.ScopeSnippetResponse{
				Agent:        ag,
				ConfigPath:   "/Users/test/." + ag + "/hooks.json",
				MCPURL:       "http://127.0.0.1:8788/mcp?agent=" + ag,
				HookBinPath:  boot.Scopes.HookBinPath,
				Instructions: "将以下片段合并至客户端配置文件：",
				Snippet:      `{"hooks":{"PreToolUse":[{"matcher":"mcp__mcp_gateway__.*"}]}}`,
			})

		case r.Method == http.MethodPost && r.URL.Path == "/api/discover":
			lastDiscoverBody = string(raw)
			_ = json.NewEncoder(w).Encode(apitypes.DiscoverResult{
				ID:       "disc-1",
				Status:   "selected",
				Summary:  "Matched scoped tools",
				Eligible: 3,
				Tools: []apitypes.Selection{
					{
						Tool:   boot.Registry.Tools[0],
						Reason: "Scoped match",
					},
				},
			})

		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer mockSrv.Close()

	cfgRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cfgRoot, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GATEWAY_CLIENT_CONFIG_HOME", cfgRoot)

	rt := &instance.Connection{
		UIURL:  mockSrv.URL,
		MCPURL: boot.MCPURL,
		Mode:   instance.ModeAttached,
	}
	uiApp := NewDesktopUI(appstate.NewCore(rt))
	stateMu.Lock()
	bootCopy := boot
	stateMu.Unlock()
	uiApp.State = &bootCopy
	uiApp.Telemetry = telemetry.ComputeGatewayTelemetry(bootCopy)
	uiApp.Loading = false

	tester := ui.NewTester(uiApp.View, 1400, 920)

	// 1. Navigate to 仓库绑定 in sidebar.
	if !tester.HasText("仓库绑定") {
		t.Fatal("expected sidebar to contain 仓库绑定")
	}
	if err := tester.Click("仓库绑定"); err != nil {
		t.Fatalf("click 仓库绑定: %v", err)
	}
	waitAsyncIdle(t, tester, uiApp)

	if err := tester.Click("单仓库详情"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()

	// Verify Global Default initial state (`*` empty -> 默认无服务, and no legacy client overrides or 6-client preview).
	if !tester.HasText("全局默认") || !tester.HasText("默认无服务") {
		t.Fatal("expected global default card to render")
	}
	if tester.HasText("客户端例外") || tester.HasText("六端生效预览") {
		t.Fatal("did not expect removed 客户端例外 or 六端生效预览 cards")
	}
	if !tester.HasText("最近请求 · 未绑定") || !tester.HasText("new-service") {
		t.Fatal("expected observed unbound repo section to render")
	}

	// 2. Select configured repo `mcp-gateway` and inspect default services only.
	if err := tester.Click("mcp-gateway"); err != nil {
		t.Fatalf("select repo mcp-gateway: %v", err)
	}
	waitAsyncIdle(t, tester, uiApp)

	if !tester.HasText("/work/mcp-gateway/.git") {
		t.Fatal("expected CommonDir in repo detail header")
	}
	if !tester.HasText("仓库默认服务") {
		t.Fatal("expected default services card")
	}
	if tester.HasText("客户端例外") || tester.HasText("六端生效预览") {
		t.Fatal("did not expect removed 客户端例外 or 六端生效预览 cards on repo detail")
	}

	// Expand tool subset drawer on repo default service (`全部工具 (2)`).
	if err := tester.Click("全部工具 (2)"); err != nil {
		t.Fatalf("expand tool subset drawer: %v", err)
	}
	if !tester.HasText("仅选只读工具") || !tester.HasText("merge_pr") {
		t.Fatal("expected tool subset drawer with tools and quick filter")
	}

	// 3. Test Manual Hook Snippet Modal from 仓库绑定.
	if err := tester.Click("手动配置 Hook"); err != nil {
		t.Fatalf("open hook modal: %v", err)
	}
	waitAsyncIdle(t, tester, uiApp)
	if !tester.HasText("PreToolUse") || !tester.HasText("复制配置片段") || !tester.HasText("Antigravity") {
		t.Fatal("expected hook snippet content and Antigravity tab in modal")
	}
	if err := tester.Click("关闭"); err != nil {
		t.Fatalf("close hook modal: %v", err)
	}

	// 4. One-click bind observed Git repo `new-service` (observed from linked worktree `/tmp/wt-new-service`).
	if err := tester.Click("绑定"); err != nil {
		t.Fatalf("click bind observed repo: %v", err)
	}
	waitAsyncIdle(t, tester, uiApp)
	stateMu.Lock()
	repoCountAfterBind := len(boot.Scopes.Repositories)
	var boundNewSvc apitypes.Repository
	if repoCountAfterBind >= 2 {
		boundNewSvc = boot.Scopes.Repositories[1]
	}
	var firstSavedRepoBody string
	if len(savedRepoBodies) > 0 {
		firstSavedRepoBody = savedRepoBodies[0]
	}
	stateMu.Unlock()
	if repoCountAfterBind != 2 {
		t.Fatalf("expected 2 bound repositories after clicking 绑定, got %d", repoCountAfterBind)
	}
	if !strings.Contains(firstSavedRepoBody, `"git_common_dirs":["/work/new-service/.git"]`) ||
		strings.Contains(firstSavedRepoBody, `"root_paths"`) ||
		strings.Contains(firstSavedRepoBody, `"path"`) {
		t.Fatalf("binding Git ObservedRepo must send git_common_dirs without root_paths/path, got: %s", firstSavedRepoBody)
	}
	if gotPrimary := repos.PrimaryRepoPath(boundNewSvc); gotPrimary != "/work/new-service" {
		t.Fatalf("expected primaryRepoPath to resolve to canonical repo dir /work/new-service, got %q", gotPrimary)
	}

	// Navigate to Playground, select repository `mcp-gateway`, and verify repo-only sim_scope.
	if err := tester.Click("路由沙盒"); err != nil {
		t.Fatalf("nav playground: %v", err)
	}
	tester.Frame()
	if tester.HasText("不限") {
		t.Fatal("did not expect removed simulated client selector in Playground")
	}
	if err := tester.Click("管理员全量"); err != nil {
		t.Fatalf("open sim repo selector: %v", err)
	}
	if err := tester.Click("mcp-gateway"); err != nil {
		t.Fatalf("choose mcp-gateway in sim repo selector: %v", err)
	}
	tester.Frame()
	// For repo-gw: github (rw: 2 tools) + roster (ro: 1 tool) = 3 eligible tools!
	if !tester.HasText("候选 3") {
		t.Fatal("expected Playground candidate count to align with repo-gw scope (候选 3)")
	}

	// Run discovery in Playground and verify repo-only sim_scope is transmitted.
	pgSt := uiApp.playground.PlaygroundState()
	pgSt.Intent = "查看待合并 PR"
	tester.Frame()
	if err := tester.Click("发起路由发现"); err != nil {
		t.Fatalf("click 发起路由发现: %v", err)
	}
	waitAsyncIdle(t, tester, uiApp)
	stateMu.Lock()
	gotDiscBody := lastDiscoverBody
	stateMu.Unlock()
	if !strings.Contains(gotDiscBody, `"sim_scope":{"repo_key":"repo-gw"}`) {
		t.Fatalf("expected repo-only sim_scope in /api/discover request, got: %s", gotDiscBody)
	}

	// 5. Verify ViewClients Hook snippet entry.
	if err := tester.Click("连接客户端"); err != nil {
		t.Fatalf("nav 连接客户端: %v", err)
	}
	waitAsyncIdle(t, tester, uiApp)
	if err := tester.Click("Cursor 更多操作"); err != nil {
		t.Fatalf("open Cursor 更多操作: %v", err)
	}
	if err := tester.ChooseMenuItem("查看 Hook 配置"); err != nil {
		t.Fatalf("choose 查看 Hook 配置: %v", err)
	}
	waitAsyncIdle(t, tester, uiApp)
	if !tester.HasText("/Users/test/.cursor/hooks.json") {
		t.Fatal("expected Cursor hook config path in modal")
	}
	if err := tester.Click("关闭"); err != nil {
		t.Fatalf("close client hook modal: %v", err)
	}

	// 6. Verify ViewLogs detail.scope rendering (retains agent for audit), one-click 绑定此仓库, and repo-only 沙盒重放 handoff.
	if err := tester.Click("审计日志"); err != nil {
		t.Fatalf("nav 审计日志: %v", err)
	}
	tester.Frame()
	if !tester.HasText("仓库作用域") || !tester.HasText("/tmp/wt-unconfigured-svc") || !tester.HasText("Claude Code (claude)") || !tester.HasText("命中规则") {
		t.Fatal("expected Logs inspector to display detail.scope fields including client agent")
	}
	if !tester.HasText("绑定此仓库") {
		t.Fatal("expected 绑定此仓库 action on unconfigured repo log event")
	}
	if err := tester.Click("绑定此仓库"); err != nil {
		t.Fatalf("click 绑定此仓库 in logs: %v", err)
	}
	waitAsyncIdle(t, tester, uiApp)

	stateMu.Lock()
	var logSavedRepoBody string
	if len(savedRepoBodies) >= 2 {
		logSavedRepoBody = savedRepoBodies[1]
	}
	stateMu.Unlock()
	if !strings.Contains(logSavedRepoBody, `"git_common_dirs":["/work/unconfigured-svc/.git"]`) ||
		strings.Contains(logSavedRepoBody, `"root_paths"`) ||
		strings.Contains(logSavedRepoBody, `"path"`) {
		t.Fatalf("binding Git repo from Logs must send git_common_dirs without root_paths/path, got: %s", logSavedRepoBody)
	}
	if tester.HasText("绑定此仓库") || !tester.HasText("仓库规则") {
		t.Fatal("expected Logs scope card to switch from 绑定此仓库 to 仓库规则 after binding via git_common_dirs")
	}

	// Replay from logs should carry ONLY the newly bound repo ID (`repo-unconfigured-svc`) into Playground!
	if err := tester.Click("沙盒重放"); err != nil {
		t.Fatalf("click 沙盒重放 in logs: %v", err)
	}
	if uiApp.CurrentView() != appstate.ViewPlayground {
		t.Fatalf("expected ViewPlayground after logs replay, got %s", uiApp.CurrentView())
	}
	if pgSt.SimRepoKey != "repo-unconfigured-svc" {
		t.Fatalf("expected Playground replay scope repo-unconfigured-svc, got %q", pgSt.SimRepoKey)
	}
}

func TestReposRuleEditingAndEnforceToggle(t *testing.T) {
	var (
		mu          sync.Mutex
		savedRules  []apitypes.ScopeRule
		deletedRule string
		deletedRepo string
		enforceSet  []bool
	)

	boot := apitypes.Bootstrap{
		MCPURL: "http://127.0.0.1:8788/mcp",
		Registry: apitypes.Registry{
			Servers: []apitypes.Server{
				{ID: "github", Name: "GitHub MCP", Enabled: true},
			},
			Tools: []apitypes.Tool{
				{ID: "github.list_prs", ServerID: "github", Name: "list_prs", Enabled: true, ReadOnly: true},
				{ID: "github.merge_pr", ServerID: "github", Name: "merge_pr", Enabled: true, ReadOnly: false},
			},
		},
		Scopes: apitypes.ScopeOverview{
			Enforce: false,
			Repositories: []apitypes.Repository{
				{
					ID:            "repo-1",
					Name:          "alpha-repo",
					GitCommonDirs: []string{"/work/alpha/.git"},
					RootPaths:     []string{"/work/alpha"},
				},
			},
			Rules: []apitypes.ScopeRule{
				{RepoKey: "*", Grants: []apitypes.ServiceGrant{}},
				{RepoKey: "repo-1", Grants: []apitypes.ServiceGrant{{ServerID: "github", Access: "ro"}}},
			},
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/bootstrap":
			_ = json.NewEncoder(w).Encode(boot)
		case r.Method == http.MethodPut && r.URL.Path == "/api/scopes/mode":
			var in struct {
				Enforce bool `json:"enforce"`
			}
			_ = json.Unmarshal(raw, &in)
			boot.Scopes.Enforce = in.Enforce
			enforceSet = append(enforceSet, in.Enforce)
			_ = json.NewEncoder(w).Encode(in)
		case r.Method == http.MethodPut && r.URL.Path == "/api/scopes/rules":
			var rule apitypes.ScopeRule
			_ = json.Unmarshal(raw, &rule)
			savedRules = append(savedRules, rule)
			replaced := false
			for i := range boot.Scopes.Rules {
				if boot.Scopes.Rules[i].RepoKey == rule.RepoKey {
					boot.Scopes.Rules[i] = rule
					replaced = true
					break
				}
			}
			if !replaced {
				boot.Scopes.Rules = append(boot.Scopes.Rules, rule)
			}
			_ = json.NewEncoder(w).Encode(rule)
		case r.Method == http.MethodDelete && r.URL.Path == "/api/scopes/rules":
			deletedRule = r.URL.Query().Get("repo_key")
			var kept []apitypes.ScopeRule
			for _, item := range boot.Scopes.Rules {
				if item.RepoKey == deletedRule {
					continue
				}
				kept = append(kept, item)
			}
			boot.Scopes.Rules = kept
			_, _ = w.Write([]byte(`{"deleted":true}`))
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/scopes/repositories/"):
			deletedRepo = strings.TrimPrefix(r.URL.Path, "/api/scopes/repositories/")
			boot.Scopes.Repositories = nil
			_, _ = w.Write([]byte(`{"deleted":true}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	uiApp := NewDesktopUI(appstate.NewCore(&instance.Connection{UIURL: srv.URL, MCPURL: boot.MCPURL, Mode: instance.ModeAttached}))
	mu.Lock()
	bootCopy := boot
	mu.Unlock()
	uiApp.State = &bootCopy
	uiApp.Loading = false
	uiApp.ViewMode = appstate.ViewRepos

	tester := ui.NewTester(uiApp.View, 1400, 920)
	waitAsyncIdle(t, tester, uiApp)

	if err := tester.Click("单仓库详情"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()

	// Toggle Enforce switch.
	if err := tester.Click("启用仓库隔离拦截"); err != nil {
		t.Fatalf("toggle enforce switch: %v", err)
	}
	waitAsyncIdle(t, tester, uiApp)
	mu.Lock()
	gotEnforce := len(enforceSet) > 0 && enforceSet[0]
	mu.Unlock()
	if !gotEnforce {
		t.Fatal("expected SetScopeMode(true) to be called")
	}

	// Select alpha-repo (`本地仓库` subtitle since RemoteHint is empty).
	if !tester.HasText("本地仓库") {
		t.Fatal("expected 本地仓库 fallback when RemoteHint is empty")
	}
	if err := tester.Click("alpha-repo"); err != nil {
		t.Fatalf("select alpha-repo: %v", err)
	}
	waitAsyncIdle(t, tester, uiApp)

	// Select tool subset (`仅选只读工具`) and save default rule.
	if err := tester.Click("全部工具 (2)"); err != nil {
		t.Fatalf("expand subset: %v", err)
	}
	if err := tester.Click("仅选只读工具"); err != nil {
		t.Fatalf("click 仅选只读工具: %v", err)
	}
	if err := tester.Click("保存"); err != nil {
		t.Fatalf("click 保存: %v", err)
	}
	waitAsyncIdle(t, tester, uiApp)

	mu.Lock()
	gotSavedSubset := len(savedRules) == 1 && len(savedRules[0].Grants) == 1 && len(savedRules[0].Grants[0].ToolIDs) == 1 && savedRules[0].Grants[0].ToolIDs[0] == "github.list_prs"
	mu.Unlock()
	if !gotSavedSubset {
		t.Fatalf("expected tool_ids subset [github.list_prs] to be saved, got %+v", savedRules)
	}

	// Restore inheritance (`恢复继承全局` -> DELETE /api/scopes/rules?repo_key=repo-1).
	if err := tester.Click("恢复继承全局"); err != nil {
		t.Fatalf("click 恢复继承全局: %v", err)
	}
	waitAsyncIdle(t, tester, uiApp)
	mu.Lock()
	gotDeletedRule := deletedRule
	mu.Unlock()
	if gotDeletedRule != "repo-1" {
		t.Fatalf("expected deletedRule repo-1, got %q", gotDeletedRule)
	}

	// Delete repository via confirmation dialog (`移除绑定`).
	if err := tester.Click("移除绑定"); err != nil {
		t.Fatalf("click 移除绑定: %v", err)
	}
	tester.Frame()
	// Confirm alert button ("移除绑定").
	if err := tester.Click("移除绑定"); err != nil {
		t.Fatalf("confirm 移除绑定 alert: %v", err)
	}
	waitAsyncIdle(t, tester, uiApp)
	mu.Lock()
	gotDeletedRepo := deletedRepo
	mu.Unlock()
	if gotDeletedRepo != "repo-1" {
		t.Fatalf("expected DeleteRepository(repo-1), got %q", gotDeletedRepo)
	}
}

func waitAsyncIdle(t *testing.T, tester *ui.Tester, uiApp *DesktopUI) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		tester.Frame()
		done := func() bool {
			leave := uiApp.EnterHeadlessFrame()
			defer leave()
			return uiApp.BusyCount == 0
		}()
		if done {
			tester.Frame()
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for async UI work to settle")
		}
		time.Sleep(2 * time.Millisecond)
		tester.Advance(10 * time.Millisecond)
	}
}

func slicesDeleteObserved(in []apitypes.ObservedRepo, name string) []apitypes.ObservedRepo {
	var out []apitypes.ObservedRepo
	for _, o := range in {
		if o.Name != name {
			out = append(out, o)
		}
	}
	return out
}

func policyTestBootstrap(_ string) apitypes.Bootstrap {
	return apitypes.Bootstrap{
		MCPURL: "http://127.0.0.1:8788/mcp",
		Registry: apitypes.Registry{
			Servers: []apitypes.Server{{ID: "github", Name: "GitHub MCP", Enabled: true}},
			Tools: []apitypes.Tool{
				{ID: "github.list_prs", ServerID: "github", Name: "list_prs", Enabled: true, ReadOnly: true},
				{ID: "github.merge_pr", ServerID: "github", Name: "merge_pr", Enabled: true},
			},
		},
		Scopes: apitypes.ScopeOverview{
			Repositories: []apitypes.Repository{{ID: "repo-1", Name: "alpha-repo", RootPaths: []string{"/work/alpha"}}},
			Rules:        []apitypes.ScopeRule{{RepoKey: "*", Grants: []apitypes.ServiceGrant{}}},
		},
		Policies: apitypes.PolicyOverview{Rules: []apitypes.PolicyRule{
			{ID: "pol-repo", Effect: "approve", Enabled: true, RepoKey: "repo-1", ServiceID: "github", Access: "rw", Reason: "merge needs review"},
			{ID: "pol-global", Effect: "deny", Enabled: true, RepoKey: "*", ServiceID: "*", Access: "rw", Reason: "no writes outside repos"},
		}},
	}
}

func TestBuildPolicyRuleFromDraft(t *testing.T) {
	boot := policyTestBootstrap("local")
	opts := repos.BuildPolicyRuleOptions(&boot)
	draft := repos.PolicyRuleDraft{EffectIdx: 1, AccessIdx: 2, RepoLabel: "alpha-repo", ServiceLabel: "GitHub MCP", ToolIDs: "github.merge_pr, github.merge_pr，github.list_prs", Reason: " review "}
	rule, err := repos.BuildPolicyRuleFromDraft(draft, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rule.Effect != "approve" || rule.Access != "rw" || rule.RepoKey != "repo-1" || rule.ServiceID != "github" || !rule.Enabled ||
		rule.Reason != "review" || strings.Join(rule.ToolIDs, ",") != "github.merge_pr,github.list_prs" {
		t.Fatalf("unexpected shared-mode rule: %+v", rule)
	}
	if _, err := repos.BuildPolicyRuleFromDraft(repos.PolicyRuleDraft{EffectIdx: 5}, opts); err == nil {
		t.Fatal("expected invalid effect index to fail")
	}
}

func TestReposPolicyRulesSectionCRUD(t *testing.T) {
	var (
		mu      sync.Mutex
		saved   []apitypes.PolicyRule
		deleted []string
	)
	boot := policyTestBootstrap("local")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/bootstrap":
			_ = json.NewEncoder(w).Encode(boot)
		case r.Method == http.MethodPut && r.URL.Path == "/api/policies/rules":
			var rule apitypes.PolicyRule
			_ = json.Unmarshal(raw, &rule)
			saved = append(saved, rule)
			if rule.ID == "" {
				rule.ID = "pol-new"
				boot.Policies.Rules = append(boot.Policies.Rules, rule)
			} else {
				for i := range boot.Policies.Rules {
					if boot.Policies.Rules[i].ID == rule.ID {
						boot.Policies.Rules[i] = rule
					}
				}
			}
			_ = json.NewEncoder(w).Encode(rule)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/policies/rules/"):
			id := strings.TrimPrefix(r.URL.Path, "/api/policies/rules/")
			deleted = append(deleted, id)
			var kept []apitypes.PolicyRule
			for _, rule := range boot.Policies.Rules {
				if rule.ID != id {
					kept = append(kept, rule)
				}
			}
			boot.Policies.Rules = kept
			_, _ = w.Write([]byte(`{"deleted":true}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	uiApp := NewDesktopUI(appstate.NewCore(&instance.Connection{UIURL: srv.URL, MCPURL: boot.MCPURL, Mode: instance.ModeAttached}))
	mu.Lock()
	bootCopy := boot
	mu.Unlock()
	uiApp.State = &bootCopy
	uiApp.Loading = false
	uiApp.ViewMode = appstate.ViewRepos
	tester := ui.NewTester(uiApp.View, 1400, 1400)
	waitAsyncIdle(t, tester, uiApp)

	if !tester.HasText("额外限制") || !tester.HasText("对未绑定 / 无凭证调用同样生效 · no writes outside repos") {
		t.Fatalf("missing policy section or global hint: %v", tester.Texts())
	}
	globalRect, okG := tester.Find("* · * · rw")
	repoRect, okR := tester.Find("alpha-repo · GitHub MCP · rw")
	if !okG || !okR || globalRect.Y >= repoRect.Y {
		t.Fatalf("global rule must be pinned above repo rule: global=%v(%v) repo=%v(%v)", globalRect, okG, repoRect, okR)
	}

	// Create with defaults: deny · * · * · *.
	if err := tester.Click("新增限制"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if err := tester.Click("保存规则"); err != nil {
		t.Fatal(err)
	}
	waitAsyncIdle(t, tester, uiApp)

	// Toggle the global rule off.
	if err := tester.Click("启用规则 pol-global"); err != nil {
		t.Fatal(err)
	}
	waitAsyncIdle(t, tester, uiApp)

	// Delete the repo rule through the confirm dialog.
	if err := tester.Click("删除规则 pol-repo"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if err := tester.Click("删除"); err != nil {
		t.Fatal(err)
	}
	waitAsyncIdle(t, tester, uiApp)

	mu.Lock()
	defer mu.Unlock()
	if len(saved) != 2 {
		t.Fatalf("saved = %+v, want create + toggle", saved)
	}
	if c := saved[0]; c.ID != "" || c.Effect != "deny" || c.RepoKey != "*" || c.ServiceID != "*" || c.Access != "*" || !c.Enabled {
		t.Fatalf("unexpected created rule: %+v", c)
	}
	if tg := saved[1]; tg.ID != "pol-global" || tg.Enabled || tg.Effect != "deny" || tg.Reason != "no writes outside repos" {
		t.Fatalf("toggle must resend the full rule disabled: %+v", tg)
	}
	if len(deleted) != 1 || deleted[0] != "pol-repo" {
		t.Fatalf("deleted = %v, want [pol-repo]", deleted)
	}
}

func TestReposDetailToolAccessAlignment(t *testing.T) {
	var stateMu sync.Mutex
	boot := apitypes.Bootstrap{
		MCPURL: "http://127.0.0.1:8788/mcp",
		Registry: apitypes.Registry{
			Servers: []apitypes.Server{
				{ID: "github", Name: "GitHub MCP", Description: "Pull request and issue operations", Enabled: true},
				{ID: "docs", Name: "Docs", Description: "Read-only documentation search", Enabled: true},
				{ID: "vercel", Name: "Vercel", Description: "Deployments and projects", Enabled: true},
				{ID: "linear", Name: "Linear", Description: "Issue tracker", Enabled: true},
			},
			Tools: []apitypes.Tool{
				{ID: "github.list_prs", ServerID: "github", Name: "list_prs", Description: "List PRs", Enabled: true, ReadOnly: true},
				{ID: "github.merge_pr", ServerID: "github", Name: "merge_pr", Description: "Merge PR", Enabled: true, ReadOnly: false},
				{ID: "docs.search", ServerID: "docs", Name: "search", Description: "Search docs", Enabled: true, ReadOnly: true},
				{ID: "vercel.list_deployments", ServerID: "vercel", Name: "list_deployments", Description: "List deploys", Enabled: true, ReadOnly: true},
				{ID: "vercel.deploy", ServerID: "vercel", Name: "deploy", Description: "Create deploy", Enabled: true, ReadOnly: false},
				{ID: "linear.list_issues", ServerID: "linear", Name: "list_issues", Description: "List issues", Enabled: true, ReadOnly: true},
			},
		},
		Scopes: apitypes.ScopeOverview{
			Enforce: true,
			Repositories: []apitypes.Repository{
				{ID: "repo-custom", Name: "custom-repo", RootPaths: []string{"/work/custom-repo"}},
				{ID: "repo-inherit", Name: "inherit-repo", RootPaths: []string{"/work/inherit-repo"}},
			},
			Rules: []apitypes.ScopeRule{
				{
					RepoKey: "*",
					Grants: []apitypes.ServiceGrant{
						{ServerID: "docs", Access: "ro"},
					},
				},
				{
					RepoKey: "repo-custom",
					Grants: []apitypes.ServiceGrant{
						{ServerID: "github", Access: "rw"},
						{ServerID: "docs", Access: "rw"},
						{ServerID: "vercel", Access: "ro"},
					},
				},
			},
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		stateMu.Lock()
		defer stateMu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/bootstrap":
			_ = json.NewEncoder(w).Encode(boot)
		case r.Method == http.MethodPut && r.URL.Path == "/api/scopes/rules":
			var rule apitypes.ScopeRule
			_ = json.Unmarshal(raw, &rule)
			replaced := false
			for i := range boot.Scopes.Rules {
				if boot.Scopes.Rules[i].RepoKey == rule.RepoKey {
					boot.Scopes.Rules[i] = rule
					replaced = true
					break
				}
			}
			if !replaced {
				boot.Scopes.Rules = append(boot.Scopes.Rules, rule)
			}
			_ = json.NewEncoder(w).Encode(rule)
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	uiApp := NewDesktopUI(appstate.NewCore(&instance.Connection{UIURL: srv.URL, MCPURL: boot.MCPURL, Mode: instance.ModeAttached}))
	stateMu.Lock()
	bootCopy := boot
	stateMu.Unlock()
	uiApp.State = &bootCopy
	uiApp.Loading = false
	uiApp.ViewMode = appstate.ViewRepos

	tester := ui.NewTester(uiApp.View, 1400, 920)
	waitAsyncIdle(t, tester, uiApp)

	if err := tester.Click("单仓库详情"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	tester.Frame()

	// Global default (`*`) shows header label "全局默认" for the rule column.
	if !tester.HasText("实际可用") || !tester.HasText("1 读 · 上游无写") {
		t.Fatalf("expected global default actual capability row, texts=%v", tester.Texts())
	}

	// Switch to custom-repo.
	if err := tester.Click("custom-repo"); err != nil {
		t.Fatalf("select custom-repo: %v", err)
	}
	tester.Frame()
	tester.Frame()

	for _, want := range []string{"服务", "实际可用", "仓库授权", "1 读 · 1 写", "1 读 · 上游无写", "1 读 · 仓库限制"} {
		if !tester.HasText(want) {
			t.Fatalf("expected %q in custom-repo detail, texts=%v", want, tester.Texts())
		}
	}
	// Service description stays hidden until the tool drawer is expanded.
	if tester.HasText("Pull request and issue operations") {
		t.Fatal("service description should only render inside the expanded tool subset drawer")
	}
	// Distinct server_id ("github") is shown; identical case-insensitive id ("docs") is hidden.
	if !tester.HasText("github") {
		t.Fatal("expected distinct server_id github under GitHub MCP")
	}
	if tester.HasText("docs") {
		t.Fatal("did not expect duplicate server_id docs when name matches case-insensitively")
	}

	// Column headers align with data cells across rows.
	hdrActual, ok1 := tester.Find("实际可用")
	hdrRule, ok2 := tester.Find("仓库授权")
	rowName1, ok3 := tester.Find("GitHub MCP")
	rowName2, ok4 := tester.Find("Docs")
	rowDetail1, ok5 := tester.Find("1 读 · 1 写")
	rowDetail2, ok6 := tester.Find("1 读 · 上游无写")
	rowBtn1, ok7 := tester.Access("全部工具 (2)")
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 || !ok7 {
		t.Fatalf("missing bounds for alignment check: %v %v %v %v %v %v %v", ok1, ok2, ok3, ok4, ok5, ok6, ok7)
	}
	if diff := rowName1.X - rowName2.X; diff < -1 || diff > 1 {
		t.Fatalf("service column misaligned across rows: row1X=%.1f row2X=%.1f", rowName1.X, rowName2.X)
	}
	if diff := hdrActual.X - rowDetail1.X; diff < -1 || diff > 1 {
		t.Fatalf("actual column misaligned: headerX=%.1f row1X=%.1f", hdrActual.X, rowDetail1.X)
	}
	if diff := hdrActual.X - rowDetail2.X; diff < -1 || diff > 1 {
		t.Fatalf("actual column misaligned on row 2: headerX=%.1f row2X=%.1f", hdrActual.X, rowDetail2.X)
	}
	if diff := hdrRule.X - rowBtn1.Bounds.X; diff < -1 || diff > 1 {
		t.Fatalf("rule column misaligned: headerX=%.1f btnX=%.1f", hdrRule.X, rowBtn1.Bounds.X)
	}

	// Expand GitHub MCP tool subset drawer: service description appears inside drawer.
	if err := tester.Click("全部工具 (2)"); err != nil {
		t.Fatalf("expand github drawer: %v", err)
	}
	tester.Frame()
	if !tester.HasText("Pull request and issue operations") {
		t.Fatal("expected service description inside expanded drawer")
	}
	if err := tester.Click("仅选只读工具"); err != nil {
		t.Fatalf("click 仅选只读工具: %v", err)
	}
	if err := tester.Click("保存"); err != nil {
		t.Fatalf("click 保存: %v", err)
	}
	waitAsyncIdle(t, tester, uiApp)
	if !tester.HasText("1 读 · 未选写工具") {
		t.Fatalf("expected actual access to update to 1 读 · 未选写工具 after save, texts=%v", tester.Texts())
	}

	// Add an unsaved service (Linear): shows pending status until saved.
	if err := tester.Click("+ 添加服务"); err != nil {
		t.Fatalf("open add-service menu: %v", err)
	}
	if err := tester.ChooseMenuItem("Linear (linear)"); err != nil {
		t.Fatalf("choose Linear: %v", err)
	}
	tester.Frame()
	if !tester.HasText("待生效") || !tester.HasText("保存后生效") {
		t.Fatalf("expected pending state for newly added unsaved service, texts=%v", tester.Texts())
	}
	if err := tester.Click("保存"); err != nil {
		t.Fatalf("save added service: %v", err)
	}
	waitAsyncIdle(t, tester, uiApp)
	if tester.HasText("待生效") || tester.HasText("保存后生效") {
		t.Fatalf("did not expect pending state after saving, texts=%v", tester.Texts())
	}

	// Select inherit-repo: shows inherited global grants in read-only mode.
	if err := tester.Click("inherit-repo"); err != nil {
		t.Fatalf("select inherit-repo: %v", err)
	}
	tester.Frame()
	tester.Frame()
	if !tester.HasText("未单独设置 · 继承全局默认") || !tester.HasText("Docs") || !tester.HasText("1 读 · 上游无写") {
		t.Fatalf("expected inherited global service rows on inherit-repo, texts=%v", tester.Texts())
	}
	if _, hasRemove := tester.Access("移除"); hasRemove || tester.HasText("全部工具 (1)") {
		t.Fatalf("inherited repo rows must not show inline edit controls, texts=%v", tester.Texts())
	}

	// Narrow viewport (<= 570px right column) hides 3rd column header and folds controls below row.
	if err := tester.Click("custom-repo"); err != nil {
		t.Fatalf("reselect custom-repo: %v", err)
	}
	narrowTester := ui.NewTester(uiApp.View, 900, 920)
	narrowTester.Frame()
	narrowTester.Frame()
	if narrowTester.HasText("仓库授权") {
		t.Fatalf("expected 3rd header label to hide below 570px right column width, texts=%v", narrowTester.Texts())
	}
	nameRect, okN := narrowTester.Find("GitHub MCP")
	rmRect, okR := narrowTester.Find("移除")
	if !okN || !okR || rmRect.Y <= nameRect.Y {
		t.Fatalf("expected narrow layout to fold controls below service row: name=%v(%v) remove=%v(%v)", nameRect, okN, rmRect, okR)
	}
}
