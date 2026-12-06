package shell

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/instance"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/logs"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"

	"github.com/egoist/mygo/ui"
)

func waitForUI(t *testing.T, tester *ui.Tester, u *DesktopUI, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		tester.Frame()
		ok := func() bool {
			leave := u.EnterHeadlessFrame()
			defer leave()
			return cond()
		}()
		if ok {
			tester.Frame()
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for UI condition")
		}
		time.Sleep(2 * time.Millisecond)
		tester.Advance(10 * time.Millisecond)
	}
}

func logsLedgerBootstrap() apitypes.Bootstrap {
	now := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	return apitypes.Bootstrap{
		Registry: apitypes.Registry{Servers: []apitypes.Server{
			{ID: "gh", Name: "gh CLI", Enabled: true},
			{ID: "github", Name: "GitHub MCP", Enabled: true},
		}},
		Scopes: apitypes.ScopeOverview{Repositories: []apitypes.Repository{{ID: "repo-1", Name: "alpha-repo"}}},
		Events: []apitypes.Event{
			{ID: "ev-local-allow", Time: now, Kind: "invoke", Status: "ok", Title: "github.list_issues", Protocol: "mcp", Decision: "allow", ServiceID: "github"},
			{ID: "ev-local-deny", Time: now.Add(-time.Minute), Kind: "invoke", Status: "denied", Title: "gh pr merge 1", Protocol: "cli", Decision: "deny", ServiceID: "gh", RepoID: "repo-1", RuleID: "policy:pol-1"},
		},
	}
}

func TestLogsUnifiedLedgerQueriesBackend(t *testing.T) {
	var (
		mu      sync.Mutex
		queries []url.Values
	)
	boot := logsLedgerBootstrap()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/events/query" {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		mu.Lock()
		queries = append(queries, r.URL.Query())
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(apitypes.EventPage{Items: []apitypes.Event{{
			ID: "ev-remote-approve", Time: time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC), Kind: "invoke", Status: "pending",
			Title: "gh pr merge 482", Protocol: "cli", Decision: "approve", ServiceID: "gh", Action: "gh.pr.merge",
			RuleID: "policy:pol-2", ApprovalID: "apv-7f3a21", RepoID: "repo-1",
		}}})
	}))
	defer srv.Close()

	u := NewDesktopUI(appstate.NewCore(&instance.Connection{UIURL: srv.URL, Mode: instance.ModeAttached}))
	u.State = &boot
	u.Loading = false
	tester := ui.NewTester(func(c *ui.Context) {
		defer u.EnterHeadlessFrame()()
		u.logs.RenderLogs(c)
	}, 1400, 1200)

	// No filter: Bootstrap.Events render directly, deny gets a red badge.
	if !tester.HasText("github.list_issues") || !tester.HasText("gh pr merge 1") {
		t.Fatalf("expected local events without filters: %v", tester.Texts())
	}
	mu.Lock()
	if len(queries) != 0 {
		t.Fatalf("unfiltered view must not query: %v", queries)
	}
	mu.Unlock()

	if err := tester.Click("CLI"); err != nil {
		t.Fatal(err)
	}
	waitForUI(t, tester, u, func() bool { return u.logs.LogsState().Remote.Loaded })
	if !tester.HasText("gh pr merge 482") || tester.HasText("github.list_issues") {
		t.Fatalf("filtered view should render backend page: %v", tester.Texts())
	}
	mu.Lock()
	q := queries[len(queries)-1]
	mu.Unlock()
	if q.Get("protocol") != "cli" || q.Get("limit") != "200" || q.Has("repo_id") {
		t.Fatalf("unexpected query: %v", q)
	}

	// Inspector shows the audit metadata card.
	for _, want := range []string{"审计元信息", "rule_id", "policy:pol-2", "approval_id", "apv-7f3a21", "action", "gh.pr.merge"} {
		if !tester.HasText(want) {
			t.Fatalf("inspector missing %q", want)
		}
	}
}

func TestLogsUnboundFilterAndOfflineFallback(t *testing.T) {
	boot := logsLedgerBootstrap()
	// Unreachable backend: filtered views fall back to Bootstrap.Events.
	u := NewDesktopUI(appstate.NewCore(&instance.Connection{UIURL: "http://127.0.0.1:1", Mode: instance.ModeAttached}))
	u.State = &boot
	u.Loading = false
	st := u.logs.LogsState()
	st.RepoLabel = "未绑定仓库"
	tester := ui.NewTester(func(c *ui.Context) {
		defer u.EnterHeadlessFrame()()
		u.logs.RenderLogs(c)
	}, 1400, 1200)
	waitForUI(t, tester, u, func() bool { return !st.Remote.Loading && st.Remote.Err != "" })
	if st.RepoKey != logs.LogsRepoUnbound {
		t.Fatalf("repoKey = %q, want unbound sentinel", st.RepoKey)
	}
	if !tester.HasText("github.list_issues") || tester.HasText("gh pr merge 1") {
		t.Fatalf("unbound filter must keep only RepoID==\"\" events: %v", tester.Texts())
	}
}

func TestLogsCLIAndSkillAuditDisplay(t *testing.T) {
	ev := apitypes.Event{
		ID: "ev-cli-1", Kind: "invoke", Status: "success", Title: "gh.pr.view",
		Protocol: "cli", ServiceID: "gh", Action: "gh.pr.view", Decision: "allow", RuleID: "scope:repo-1",
		RepoID: "repo-1", SkillID: "release-notes",
		Detail: json.RawMessage(`{"tool_id":"gh.pr.view","skill_trust":"declared"}`),
	}
	if got := logs.LogsCLICommand(ev); got != "gh pr view" {
		t.Fatalf("logsCLICommand = %q", got)
	}
	if got := logs.LogsSkillTrust(ev); got != "declared" {
		t.Fatalf("logsSkillTrust = %q", got)
	}
	if logs.LogsCLICommand(apitypes.Event{Protocol: "mcp", Action: "github.list"}) != "" {
		t.Fatal("non-CLI events must not get a CLI command summary")
	}
	if logs.LogsSkillTrust(apitypes.Event{Detail: json.RawMessage(`{"skill_trust":"declared"}`)}) != "" {
		t.Fatal("skill_trust without skill_id must be ignored")
	}
	if !logs.LogsHasAuditMeta(apitypes.Event{SkillID: "x"}) {
		t.Fatal("skill_id alone is audit metadata")
	}
	if !logs.LogsMatchesFilters(ev, &logs.LogsPageState{ProtocolIdx: 3, Query: "RELEASE-notes"}) {
		t.Fatal("CLI filter + skill_id search must match")
	}
	if logs.LogsMatchesFilters(ev, &logs.LogsPageState{ProtocolIdx: 1}) {
		t.Fatal("MCP filter must exclude CLI events")
	}

	tester := ui.NewTester(func(c *ui.Context) { logs.RenderLogsInspectorAuditCard(c, ev) }, 900, 500)
	for _, want := range []string{"审计元信息", "cli", "gh.pr.view", "CLI 命令", "gh pr view", "skill_id", "release-notes", "skill_trust", "declared", "调用方自述，非认证"} {
		if !tester.HasText(want) {
			t.Fatalf("audit card missing %q: %v", want, tester.Texts())
		}
	}

	verified := ev
	verified.Detail = json.RawMessage(`{"skill_trust":"hook-verified"}`)
	tester = ui.NewTester(func(c *ui.Context) { logs.RenderLogsInspectorAuditCard(c, verified) }, 900, 500)
	if !tester.HasText("hook-verified") || tester.HasText("调用方自述，非认证") {
		t.Fatal("hook-verified trust must render as a quiet status without the declared hint")
	}

	// Timeline row: protocol label plus a quiet skill marker.
	app := NewDesktopUI(appstate.NewCore(&instance.Connection{UIURL: "http://127.0.0.1:1", Mode: instance.ModeAttached}))
	boot := apitypes.Bootstrap{MCPURL: "http://127.0.0.1:8788/mcp", Events: []apitypes.Event{ev}}
	boot.Registry.Servers = []apitypes.Server{{ID: "gh", Name: "GitHub CLI", Kind: "cli", Enabled: true}}
	app.State = &boot
	app.Loading = false
	tester = ui.NewTester(func(c *ui.Context) {
		defer app.EnterHeadlessFrame()()
		app.logs.RenderLogs(c)
	}, 1400, 1000)
	for _, want := range []string{"skill:release-notes", "gh.pr.view", "CLI"} {
		if !tester.HasText(want) {
			t.Fatalf("logs page missing %q: %v", want, tester.Texts())
		}
	}
}
