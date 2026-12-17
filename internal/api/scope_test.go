package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"

	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/mcpserver"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/routing"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/argbind"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/catalog"
	"github.com/DengNaichen/mcp-gateway/internal/gateway"
	"github.com/DengNaichen/mcp-gateway/internal/maintenance"
	"github.com/DengNaichen/mcp-gateway/internal/scope"
	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

func initGitRepoForScopeTest(t *testing.T, dir, remoteURL string, withCommit bool) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", realDir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v in %s: %v\n%s", args, realDir, err, out)
		}
	}
	git("init")
	if remoteURL != "" {
		git("remote", "add", "origin", remoteURL)
	}
	if withCommit {
		if err := os.WriteFile(filepath.Join(realDir, "README.md"), []byte("# repo\n"), 0644); err != nil {
			t.Fatal(err)
		}
		git("add", "README.md")
		git("commit", "-m", "initial")
	}
	return realDir
}

func signMCPArgs(t *testing.T, dataDir, agent, cwd string, ambiguous bool, op string, args map[string]any) map[string]any {
	t.Helper()
	ctxField := workspace.CurrentContextField()
	cloned := make(map[string]any, len(args)+1)
	for k, v := range args {
		if k != ctxField {
			cloned[k] = v
		}
	}
	hash, err := argbind.CanonicalArgsHash(cloned, ctxField)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	tok, err := workspace.SignToken(scopeKey(t, dataDir), workspace.Claims{
		Channel:   buildinfo.Current().Channel,
		Agent:     agent,
		Cwd:       cwd,
		Ambiguous: ambiguous,
		Op:        op,
		ArgsHash:  hash,
		SID:       "test-sid",
		IAT:       now.Unix(),
		EXP:       now.Add(60 * time.Second).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	cloned[ctxField] = tok
	return cloned
}

func registerMultiServiceUpstream(t *testing.T, reg *catalog.Service) {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		respond(w, 200, map[string]any{"ok": true, "path": r.URL.Path, "method": r.Method})
	}))
	t.Cleanup(upstream.Close)

	for _, srv := range []struct {
		id   string
		name string
		desc string
	}{
		{"github", "GitHub", "代码仓库 PR 与 Issue 管理"},
		{"gitlab", "GitLab", "CI Pipeline 与合并请求"},
		{"roster", "Roster", "团队任务与 Spec 管理"},
	} {
		if err := reg.SaveServer(registry.Server{
			ID:          srv.id,
			Name:        srv.name,
			Description: srv.desc,
			Kind:        "http",
			Endpoint:    upstream.URL,
			Enabled:     true,
		}); err != nil {
			t.Fatal(err)
		}
		for _, spec := range []struct {
			name     string
			desc     string
			readOnly bool
			method   string
		}{
			{"list", "List items in " + srv.id, true, "GET"},
			{"get", "Get single item in " + srv.id, true, "GET"},
			{"mutate", "Create or update item in " + srv.id, false, "POST"},
		} {
			if err := reg.SaveTool(registry.Tool{
				ID:          srv.id + "." + spec.name,
				ServerID:    srv.id,
				Name:        spec.name,
				Description: spec.desc,
				Tags:        []string{srv.id, spec.name},
				InputSchema: objectSchema(map[string]any{}),
				Enabled:     true,
				ReadOnly:    spec.readOnly,
				Method:      spec.method,
				Path:        "/" + srv.id + "/" + spec.name,
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestScopeRulesSurviveRegistryReconciliation(t *testing.T) {
	g, svcs, err := gateway.New(t.TempDir(), "http://127.0.0.1:8789")
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	if err := svcs.Registry.SaveServer(registry.Server{ID: "svc", Name: "Svc", Description: "legacy", Kind: "http", Endpoint: "http://127.0.0.1:9999", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	overview := svcs.Scope.ScopeOverview()
	if overview.Enforce {
		t.Fatal("default enforce must be false")
	}
	if len(overview.Rules) != 1 || overview.Rules[0].RepoKey != "*" || len(overview.Rules[0].Grants) != 0 {
		t.Fatalf("expected out-of-the-box * -> [] rule, got %+v", overview.Rules)
	}

	// Bind a repo + rule referencing 'svc', then reconcile servers/tools via SaveServer/SaveTool
	// and confirm rules survive reconciliation.
	repoDir := initGitRepoForScopeTest(t, filepath.Join(t.TempDir(), "app"), "", false)
	repo, err := svcs.Scope.SaveRepository(context.Background(), scope.SaveRepositoryRequest{Name: "app", Path: repoDir})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svcs.Scope.SaveScopeRule(scope.ScopeRule{
		RepoKey: repo.ID,
		Grants:  []scope.ServiceGrant{{ServerID: "svc", Access: "rw"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := svcs.Registry.SaveServer(registry.Server{ID: "svc", Name: "Svc Updated", Description: "updated", Kind: "http", Endpoint: "http://127.0.0.1:9999", Enabled: true}); err != nil {
		t.Fatalf("SaveServer failed after scope_rules added: %v", err)
	}
	if err := svcs.Registry.SaveTool(registry.Tool{ID: "svc.ping", ServerID: "svc", Name: "ping", Description: "ping", InputSchema: objectSchema(map[string]any{}), Enabled: true, ReadOnly: true, Method: "GET", Path: "/ping"}); err != nil {
		t.Fatalf("SaveTool failed after scope_rules added: %v", err)
	}
	after := svcs.Scope.ScopeOverview()
	if len(after.Rules) != 2 {
		t.Fatalf("scope_rules lost after writeRegistry: %+v", after.Rules)
	}
}

func TestMCPScopeSecurityInvariantsWorktreesAndPrecedence(t *testing.T) {
	workspace.ClearCache()
	g, svcs, _ := testGateway(t)
	useKeywordModel(t, g, svcs)
	registerMultiServiceUpstream(t, svcs.Registry)

	host := httptest.NewServer(Handler(g, svcs))
	defer host.Close()

	// Create repos:
	// - repoMain + linked git worktree + subdir
	// - repoEvilClone: DIFFERENT local path with IDENTICAL origin RemoteHint (must NOT auto-authorize!)
	// - repoEmpty: empty `git init` without commits or remote
	// - dirPlain (/base/proj) and sibling /base/proj-old (segment boundary test!)
	base := t.TempDir()
	realBase, _ := filepath.EvalSymlinks(base)
	repoMain := initGitRepoForScopeTest(t, filepath.Join(realBase, "gateway-repo"), "https://github.com/DengNaichen/mcp-gateway.git", true)
	repoWT := filepath.Join(realBase, "gateway-wt")
	if out, err := exec.Command("git", "-C", repoMain, "worktree", "add", "-b", "wt-1", repoWT).CombinedOutput(); err != nil {
		t.Fatalf("git worktree add: %v\n%s", err, out)
	}
	repoWTSub := filepath.Join(repoWT, "internal", "sub")
	if err := os.MkdirAll(repoWTSub, 0755); err != nil {
		t.Fatal(err)
	}

	repoEvilClone := initGitRepoForScopeTest(t, filepath.Join(realBase, "evil-clone"), "https://github.com/DengNaichen/mcp-gateway.git", true)
	repoEmpty := initGitRepoForScopeTest(t, filepath.Join(realBase, "fresh-empty"), "", false)

	dirProj := filepath.Join(realBase, "proj")
	dirProjOld := filepath.Join(realBase, "proj-old")
	if err := os.MkdirAll(dirProj, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dirProjOld, 0755); err != nil {
		t.Fatal(err)
	}

	connectAgent := func(agent string, extraHeaders map[string]string) *mcp.ClientSession {
		t.Helper()
		endpoint := host.URL + "/mcp"
		if agent != "" {
			endpoint += "?agent=" + agent
		}
		var hc *http.Client
		if len(extraHeaders) > 0 {
			hc = &http.Client{Transport: headerTransport{headers: extraHeaders, base: http.DefaultTransport}}
		}
		cl := mcp.NewClient(&mcp.Implementation{Name: "test-" + agent, Version: "1"}, nil)
		sess, err := cl.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: endpoint, HTTPClient: hc}, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { closeSession(sess) })
		return sess
	}

	codexSess := connectAgent("codex", nil)
	claudeSess := connectAgent("claude", nil)
	cursorSess := connectAgent("cursor", nil)

	ctxField := workspace.CurrentContextField()

	// --- Invariant 1: Even when enforce == false, invalid/expired/replayed/tampered/agent-mismatched _gw_ctx MUST fail 403 scope_invalid! ---
	// 1a. Forged token string
	err := toolCallErr(codexSess.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "discover_tools",
		Arguments: map[string]any{"intent": "github list", ctxField: "v1.bad.sig"},
	}))
	if err == nil || !strings.Contains(err.Error(), "scope_invalid") {
		t.Fatalf("expected scope_invalid when enforce==false on bad token, got: %v", err)
	}

	// 1b. Valid token used once succeeds, replayed a second time MUST fail 403 scope_invalid!
	signedOnce := signMCPArgs(t, svcs.DataDir, "codex", repoMain, false, "discover_tools", map[string]any{"intent": "github list"})
	if err := toolCallErr(codexSess.CallTool(context.Background(), &mcp.CallToolParams{Name: "discover_tools", Arguments: signedOnce})); err != nil {
		t.Fatalf("first call with valid token failed: %v", err)
	}
	err = toolCallErr(codexSess.CallTool(context.Background(), &mcp.CallToolParams{Name: "discover_tools", Arguments: signedOnce}))
	if err == nil || !strings.Contains(err.Error(), "scope_invalid") {
		t.Fatalf("replayed JTI was not rejected with scope_invalid: %v", err)
	}

	// 1c. Argument tampering after signing (ArgsHash mismatch) -> 403 scope_invalid!
	tampered := signMCPArgs(t, svcs.DataDir, "codex", repoMain, false, "invoke_tool", map[string]any{"tool_id": "github.list", "arguments": map[string]any{}})
	tampered["tool_id"] = "github.mutate"
	err = toolCallErr(codexSess.CallTool(context.Background(), &mcp.CallToolParams{Name: "invoke_tool", Arguments: tampered}))
	if err == nil || !strings.Contains(err.Error(), "scope_invalid") {
		t.Fatalf("tampered arguments not rejected with scope_invalid: %v", err)
	}

	// 1d. Agent mismatch (?agent=claude URL receiving token signed for codex) -> 403 scope_invalid!
	mismatch := signMCPArgs(t, svcs.DataDir, "codex", repoMain, false, "discover_tools", map[string]any{"intent": "github list"})
	err = toolCallErr(claudeSess.CallTool(context.Background(), &mcp.CallToolParams{Name: "discover_tools", Arguments: mismatch}))
	if err == nil || !strings.Contains(err.Error(), "scope_invalid") {
		t.Fatalf("agent-mismatched token not rejected with scope_invalid: %v", err)
	}

	// 1e. Expired token -> 403 scope_invalid!
	expiredHash, _ := argbind.CanonicalArgsHash(map[string]any{"intent": "github"}, ctxField)
	expiredTok, err := workspace.SignToken(scopeKey(t, svcs.DataDir), workspace.Claims{
		Channel:  buildinfo.Current().Channel,
		Agent:    "codex",
		Cwd:      repoMain,
		Op:       "discover_tools",
		ArgsHash: expiredHash,
		IAT:      time.Now().Add(-120 * time.Second).Unix(),
		EXP:      time.Now().Add(-60 * time.Second).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	err = toolCallErr(codexSess.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "discover_tools",
		Arguments: map[string]any{"intent": "github", ctxField: expiredTok},
	}))
	if err == nil || !strings.Contains(err.Error(), "scope_invalid") {
		t.Fatalf("expired token not rejected with scope_invalid: %v", err)
	}

	// 1f. Raw HTTP POST /mcp verifies exact HTTP 403 status code on scope_invalid.
	rawRPC, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "discover_tools",
			"arguments": map[string]any{"intent": "github", ctxField: "v1.invalid.sig"},
		},
	})
	httpResp, err := http.Post(host.URL+"/mcp?agent=codex", "application/json", bytes.NewReader(rawRPC))
	if err != nil {
		t.Fatal(err)
	}
	_ = httpResp.Body.Close()
	if httpResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected HTTP 403 on /mcp scope_invalid, got %d", httpResp.StatusCode)
	}

	// --- Bind repositories & configure precedence rules ---
	boundMain, err := svcs.Scope.SaveRepository(context.Background(), scope.SaveRepositoryRequest{Name: "mcp-gateway", Path: repoMain})
	if err != nil {
		t.Fatal(err)
	}
	boundEmpty, err := svcs.Scope.SaveRepository(context.Background(), scope.SaveRepositoryRequest{Name: "fresh-empty", Path: repoEmpty})
	if err != nil {
		t.Fatal(err)
	}
	boundDir, err := svcs.Scope.SaveRepository(context.Background(), scope.SaveRepositoryRequest{Name: "proj", Path: dirProj})
	if err != nil {
		t.Fatal(err)
	}

	// Configure repository-level precedence rules:
	// - "*" remains default [] (0 tools for unconfigured repos, regardless of client agent)
	// - mcp-gateway -> roster RW + github subset [github.list]
	// - fresh-empty -> github RO
	// - proj -> gitlab RW
	for _, r := range []scope.ScopeRule{
		{RepoKey: boundMain.ID, Grants: []scope.ServiceGrant{
			{ServerID: "roster", Access: "rw"},
			{ServerID: "github", Access: "rw", ToolIDs: []string{"github.list"}},
		}},
		{RepoKey: boundEmpty.ID, Grants: []scope.ServiceGrant{{ServerID: "github", Access: "ro"}}},
		{RepoKey: boundDir.ID, Grants: []scope.ServiceGrant{{ServerID: "gitlab", Access: "rw"}}},
	} {
		if _, err := svcs.Scope.SaveScopeRule(r); err != nil {
			t.Fatal(err)
		}
	}

	// Enable enforcement!
	if err := svcs.Scope.SetScopeMode(true); err != nil {
		t.Fatal(err)
	}

	// --- Invariant 2: Missing _gw_ctx when enforce == true MUST return 403 scope_required (NEVER fall back to global pool!) ---
	err = toolCallErr(codexSess.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "discover_tools",
		Arguments: map[string]any{"intent": "roster list"},
	}))
	if err == nil || !strings.Contains(err.Error(), "scope_required") {
		t.Fatalf("missing _gw_ctx did not return scope_required: %v", err)
	}

	// --- Invariant 3: Ambiguous workspace when enforce == true MUST return 403 ambiguous_workspace ---
	ambigArgs := signMCPArgs(t, svcs.DataDir, "cursor", "", true, "discover_tools", map[string]any{"intent": "roster list"})
	err = toolCallErr(cursorSess.CallTool(context.Background(), &mcp.CallToolParams{Name: "discover_tools", Arguments: ambigArgs}))
	if err == nil || !strings.Contains(err.Error(), "ambiguous_workspace") {
		t.Fatalf("ambiguous workspace did not return ambiguous_workspace: %v", err)
	}

	// --- Invariant 4: Worktree subdir automatically hits boundMain via shared CommonDir; all agents share the repo rule! ---
	// Codex in repoWTSub: gets roster RW (roster.mutate allowed!) + github.list ONLY (github.get & gitlab.list denied!).
	wtInvokeOK := signMCPArgs(t, svcs.DataDir, "codex", repoWTSub, false, "invoke_tool", map[string]any{"tool_id": "roster.mutate", "arguments": map[string]any{}})
	if res, err := codexSess.CallTool(context.Background(), &mcp.CallToolParams{Name: "invoke_tool", Arguments: wtInvokeOK}); err != nil || res.IsError {
		t.Fatalf("codex in linked worktree subdir failed authorized roster.mutate: %v %+v", err, res)
	}
	wtSubsetDenied := signMCPArgs(t, svcs.DataDir, "codex", repoWTSub, false, "invoke_tool", map[string]any{"tool_id": "github.get", "arguments": map[string]any{}})
	if err := toolCallErr(codexSess.CallTool(context.Background(), &mcp.CallToolParams{Name: "invoke_tool", Arguments: wtSubsetDenied})); err == nil {
		t.Fatal("codex accessed github.get excluded by ToolIDs subset")
	}
	wtSubsetAllowed := signMCPArgs(t, svcs.DataDir, "codex", repoWTSub, false, "invoke_tool", map[string]any{"tool_id": "github.list", "arguments": map[string]any{}})
	if err := toolCallErr(codexSess.CallTool(context.Background(), &mcp.CallToolParams{Name: "invoke_tool", Arguments: wtSubsetAllowed})); err != nil {
		t.Fatalf("codex denied github.list included in ToolIDs subset: %v", err)
	}

	// Claude in repoMain shares the same repo rule as Codex: roster.mutate allowed, gitlab.list denied.
	claudeGitlab := signMCPArgs(t, svcs.DataDir, "claude", repoMain, false, "invoke_tool", map[string]any{"tool_id": "gitlab.list", "arguments": map[string]any{}})
	if err := toolCallErr(claudeSess.CallTool(context.Background(), &mcp.CallToolParams{Name: "invoke_tool", Arguments: claudeGitlab})); err == nil {
		t.Fatal("claude accessed ungranted gitlab.list inside mcp-gateway")
	}
	claudeWrite := signMCPArgs(t, svcs.DataDir, "claude", repoMain, false, "invoke_tool", map[string]any{"tool_id": "roster.mutate", "arguments": map[string]any{}})
	if err := toolCallErr(claudeSess.CallTool(context.Background(), &mcp.CallToolParams{Name: "invoke_tool", Arguments: claudeWrite})); err != nil {
		t.Fatalf("claude denied authorized repo tool roster.mutate: %v", err)
	}

	// --- Invariant 5: Evil clone with identical RemoteHint at different path MUST NOT match mcp-gateway! ---
	// Unconfigured repoEvilClone falls through to "*" = [] -> 0 tools for any agent, and records in Observed!
	evilDiscover := signMCPArgs(t, svcs.DataDir, "codex", repoEvilClone, false, "discover_tools", map[string]any{"intent": "roster list"})
	evilRes, err := codexSess.CallTool(context.Background(), &mcp.CallToolParams{Name: "discover_tools", Arguments: evilDiscover})
	if err != nil {
		t.Fatalf("discover in unconfigured repo returned error instead of 0-tool no_match: %v", err)
	}
	evilText := evilRes.Content[0].(*mcp.TextContent).Text
	var evilOut mcpserver.DiscoverResult
	if err := json.Unmarshal([]byte(evilText), &evilOut); err != nil {
		t.Fatalf("decode discover output: %v (%s)", err, evilText)
	}
	if evilOut.Status != "no_match" || len(evilOut.Tools) != 0 {
		t.Fatalf("evil clone with spoofed RemoteHint got tools! %s", evilText)
	}
	// Verify repoEvilClone was recorded in scope_observations!
	ov := svcs.Scope.ScopeOverview()
	if !slices.ContainsFunc(ov.Observed, func(o scope.ObservedRepo) bool { return o.Root == repoEvilClone && o.LastAgent == "codex" }) {
		t.Fatalf("expected evil-clone in Observed, got %+v", ov.Observed)
	}
	claudeUnconf := signMCPArgs(t, svcs.DataDir, "claude", repoEvilClone, false, "invoke_tool", map[string]any{"tool_id": "gitlab.list", "arguments": map[string]any{}})
	if err := toolCallErr(claudeSess.CallTool(context.Background(), &mcp.CallToolParams{Name: "invoke_tool", Arguments: claudeUnconf})); err == nil {
		t.Fatal("claude in unconfigured repo bypassed empty global default")
	}

	// --- Invariant 6: Empty `git init` repo without origin & Dir segment-boundary (/proj != /proj-old) ---
	emptyRead := signMCPArgs(t, svcs.DataDir, "cursor", repoEmpty, false, "invoke_tool", map[string]any{"tool_id": "github.list", "arguments": map[string]any{}})
	if err := toolCallErr(cursorSess.CallTool(context.Background(), &mcp.CallToolParams{Name: "invoke_tool", Arguments: emptyRead})); err != nil {
		t.Fatalf("empty git init repo failed to match CommonDir: %v", err)
	}
	emptyWrite := signMCPArgs(t, svcs.DataDir, "cursor", repoEmpty, false, "invoke_tool", map[string]any{"tool_id": "github.mutate", "arguments": map[string]any{}})
	if err := toolCallErr(cursorSess.CallTool(context.Background(), &mcp.CallToolParams{Name: "invoke_tool", Arguments: emptyWrite})); err == nil {
		t.Fatal("RO repo grant allowed write tool github.mutate")
	}
	projOK := signMCPArgs(t, svcs.DataDir, "cursor", dirProj, false, "invoke_tool", map[string]any{"tool_id": "gitlab.mutate", "arguments": map[string]any{}})
	if err := toolCallErr(cursorSess.CallTool(context.Background(), &mcp.CallToolParams{Name: "invoke_tool", Arguments: projOK})); err != nil {
		t.Fatalf("/proj dir anchor failed: %v", err)
	}
	projOldDenied := signMCPArgs(t, svcs.DataDir, "cursor", dirProjOld, false, "invoke_tool", map[string]any{"tool_id": "gitlab.mutate", "arguments": map[string]any{}})
	if err := toolCallErr(cursorSess.CallTool(context.Background(), &mcp.CallToolParams{Name: "invoke_tool", Arguments: projOldDenied})); err == nil {
		t.Fatal("/proj-old erroneously matched /proj dir anchor!")
	}

	// Regression: an unbound Git repo nested inside bound KindDir `dirProj` MUST NOT fall through
	// to inherit `dirProj`'s RootPaths grants!
	nestedUntrustedGit := initGitRepoForScopeTest(t, filepath.Join(dirProj, "nested-untrusted-git"), "", false)
	nestedDenied := signMCPArgs(t, svcs.DataDir, "cursor", nestedUntrustedGit, false, "invoke_tool", map[string]any{"tool_id": "gitlab.mutate", "arguments": map[string]any{}})
	if err := toolCallErr(cursorSess.CallTool(context.Background(), &mcp.CallToolParams{Name: "invoke_tool", Arguments: nestedDenied})); err == nil {
		t.Fatal("unbound Git repo nested inside bound KindDir RootPaths inherited parent dir grants!")
	}

	// --- Verify Activity Logs contain detail.scope (including agent for audit) ---
	events := svcs.Activity.Recent()
	foundDiscoverScope := false
	foundInvokeScope := false
	for _, ev := range events {
		var detail map[string]any
		if json.Unmarshal(ev.Detail, &detail) != nil {
			continue
		}
		sc, ok := detail["scope"].(map[string]any)
		if !ok {
			continue
		}
		if ev.Kind == "discover" && sc["status"] != "" {
			foundDiscoverScope = true
		}
		if ev.Kind == "invoke" && sc["repo_id"] == boundMain.ID && sc["agent"] == "codex" && sc["matched_rule"] == boundMain.ID {
			foundInvokeScope = true
		}
	}
	if !foundDiscoverScope || !foundInvokeScope {
		t.Fatalf("missing detail.scope in activity events (discover=%v invoke=%v)", foundDiscoverScope, foundInvokeScope)
	}
}

func TestSingleServiceScopeSkipsHierarchicalSelectServices(t *testing.T) {
	t.Setenv("GATEWAY_ROUTING", "hierarchical")
	g, svcs, _ := testGateway(t)

	registerMultiServiceUpstream(t, svcs.Registry)

	var serviceStageCalls atomic.Int32
	var toolStageCalls atomic.Int32
	modelSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Input     string             `json:"input"`
			Questions []decisionQuestion `json:"questions"`
		}
		var input struct {
			Candidates []routing.Capability `json:"candidates"`
			Services   []any                `json:"services"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		_ = json.Unmarshal([]byte(payload.Input), &input)
		if len(input.Services) > 0 {
			serviceStageCalls.Add(1)
			probs := make([]float64, len(input.Services))
			for i := range probs {
				probs[i] = 0.9
			}
			respond(w, 200, decisionFixture("selected", probs...))
			return
		}
		toolStageCalls.Add(1)
		probs := make([]float64, len(input.Candidates))
		probs[0] = 0.95
		respond(w, 200, decisionFixture("selected", probs...))
	}))
	t.Cleanup(modelSrv.Close)

	settings, _ := svcs.Model.Config()
	settings.BaseURL, settings.Model = modelSrv.URL, "gpt-6-luna"
	if err := g.SaveSettings(settings, "", false); err != nil {
		t.Fatal(err)
	}

	// 1. Unscoped (3 services: github, gitlab, roster) -> must invoke both selectServices (1) and selectTools (1).
	if _, err := g.Runtime.Discover(context.Background(), core.DiscoverRequest{Intent: "list items"}); err != nil {
		t.Fatal(err)
	}
	if serviceStageCalls.Load() != 1 || toolStageCalls.Load() != 1 {
		t.Fatalf("expected 1 service call + 1 tool call unscoped, got service=%d tool=%d", serviceStageCalls.Load(), toolStageCalls.Load())
	}

	// 2. Scoped to single service (roster only) -> selectServices MUST be skipped (0 new calls)!
	repoDir := initGitRepoForScopeTest(t, filepath.Join(t.TempDir(), "single-svc"), "", false)
	repo, err := svcs.Scope.SaveRepository(context.Background(), scope.SaveRepositoryRequest{Name: "single-svc", Path: repoDir})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svcs.Scope.SaveScopeRule(scope.ScopeRule{
		RepoKey: repo.ID,
		Grants:  []scope.ServiceGrant{{ServerID: "roster", Access: "ro"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := svcs.Scope.SetScopeMode(true); err != nil {
		t.Fatal(err)
	}

	serviceStageCalls.Store(0)
	toolStageCalls.Store(0)

	simCtx, err := svcs.Scope.EvaluateSimulatedScope(scope.SimScope{RepoKey: repo.ID})
	if err != nil {
		t.Fatal(err)
	}
	res, err := g.Runtime.Discover(scope.WithRequestScope(context.Background(), simCtx), core.DiscoverRequest{Intent: "list items"})
	if err != nil {
		t.Fatal(err)
	}
	if serviceStageCalls.Load() != 0 || toolStageCalls.Load() != 1 {
		t.Fatalf("expected single-service scope to skip selectServices (0 calls), got service=%d tool=%d", serviceStageCalls.Load(), toolStageCalls.Load())
	}
	if res.Eligible != 2 { // roster.list + roster.get (RO excludes roster.mutate)
		t.Fatalf("expected 2 RO eligible tools in roster, got %d", res.Eligible)
	}

	// 3. Internal TestModel and Maintenance Acceptance MUST bypass repo scope even when enforce == true!
	useKeywordModel(t, g, svcs)
	if _, err := g.TestModel(context.Background(), "list github items"); err != nil {
		t.Fatalf("TestModel blocked by repo scope enforce: %v", err)
	}
	report := svcs.Maintenance.EvaluateAcceptance(context.Background(), maintenance.MaintenanceRun{
		ServerID: "github",
		Server:   registry.Server{ID: "github", Name: "GitHub", Kind: "http", Endpoint: "http://127.0.0.1:9", Enabled: true},
		Tools: []registry.Tool{
			{ID: "github.list", ServerID: "github", Name: "list", Description: "List items in github", Tags: []string{"github"}, InputSchema: objectSchema(map[string]any{}), Enabled: true, ReadOnly: true, Method: "GET", Path: "/list"},
		},
		AcceptanceInput: &maintenance.AcceptanceSuite{
			ServerID: "github",
			Contracts: []maintenance.ContractCase{
				{Name: "c1", ToolID: "github.list", Arguments: map[string]any{}, Exchanges: []maintenance.HTTPExchange{{Method: "GET", Path: "/list", Status: 200, Response: json.RawMessage(`{"ok":true}`)}}, Expected: json.RawMessage(`{"ok":true}`)},
			},
			Routing: []maintenance.RoutingCase{
				{Name: "r1", Intent: "github", Expected: []string{"github.list"}},
			},
		},
	}, t.TempDir())
	if !report.Passed {
		t.Fatalf("evaluateAcceptance failed under enforce==true: %+v", report)
	}
}

func TestEndToEndGatewayHookBinaryToGatewayMCP(t *testing.T) {
	workspace.ClearCache()
	g, svcs, _ := testGateway(t)
	useKeywordModel(t, g, svcs)
	registerMultiServiceUpstream(t, svcs.Registry)

	repoDir := initGitRepoForScopeTest(t, filepath.Join(t.TempDir(), "e2e-repo"), "git@github.com:DengNaichen/mcp-gateway.git", true)
	repo, err := svcs.Scope.SaveRepository(context.Background(), scope.SaveRepositoryRequest{Name: "e2e-repo", Path: repoDir})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svcs.Scope.SaveScopeRule(scope.ScopeRule{
		RepoKey: repo.ID,
		Grants:  []scope.ServiceGrant{{ServerID: "github", Access: "ro"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := svcs.Scope.SetScopeMode(true); err != nil {
		t.Fatal(err)
	}

	hookBin := filepath.Join(t.TempDir(), "gateway-hook.exe")
	buildCmd := exec.Command("go", "build", "-ldflags=-X github.com/DengNaichen/mcp-gateway/internal/buildinfo.channel="+buildinfo.Current().Channel, "-o", hookBin, "../../cmd/gateway-hook")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("build gateway-hook: %v\n%s", err, out)
	}

	slug := buildinfo.Current().Slug
	hookStdin, _ := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse",
		"tool_name":       "mcp__" + slug + "__invoke_tool",
		"cwd":             repoDir,
		"session_id":      "e2e-sess-1",
		"tool_input": map[string]any{
			"tool_id":   "github.list",
			"arguments": map[string]any{},
		},
	})
	hookCmd := exec.Command(hookBin, "claude", "--data", svcs.DataDir)
	hookCmd.Stdin = bytes.NewReader(hookStdin)
	hookOut, err := hookCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run gateway-hook claude: %v\n%s", err, hookOut)
	}

	var hookEnvelope struct {
		HookSpecificOutput struct {
			UpdatedInput map[string]any `json:"updatedInput"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(hookOut, &hookEnvelope); err != nil {
		t.Fatalf("decode hook stdout: %v\n%s", err, hookOut)
	}

	host := httptest.NewServer(Handler(g, svcs))
	defer host.Close()

	cl := mcp.NewClient(&mcp.Implementation{Name: "claude-code", Version: "1"}, nil)
	sess, err := cl.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: host.URL + "/mcp?agent=claude"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSession(sess)

	res, err := sess.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "invoke_tool",
		Arguments: hookEnvelope.HookSpecificOutput.UpdatedInput,
	})
	if err != nil || res.IsError {
		t.Fatalf("end-to-end hook -> MCP call failed: %v %+v", err, res)
	}

	agyClient := mcp.NewClient(&mcp.Implementation{Name: "antigravity", Version: "1"}, nil)
	agySession, err := agyClient.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: host.URL + "/mcp?agent=antigravity"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSession(agySession)

	input := map[string]any{"tool_id": "github.list", "arguments": map[string]any{}}
	unsigned := &mcp.CallToolParams{Name: "invoke_tool", Arguments: input}
	if err := toolCallErr(agySession.CallTool(context.Background(), unsigned)); err == nil || !strings.Contains(err.Error(), "scope_required") {
		t.Fatalf("unsigned Antigravity call should be rejected with scope_required: %v", err)
	}

	lazyEvent, err := json.Marshal(map[string]any{
		"hookEventName": "PreToolUse",
		"cwd":           repoDir,
		"toolCall": map[string]any{
			"name": "call_mcp_tool",
			"args": map[string]any{
				"ServerName": slug + "_" + slug,
				"ToolName":   "invoke_tool",
				"Arguments":  input,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	agyHook := exec.Command(hookBin, "antigravity", "--data", svcs.DataDir)
	agyHook.Stdin = bytes.NewReader(lazyEvent)
	agyOut, err := agyHook.Output()
	if err != nil {
		t.Fatalf("run gateway-hook antigravity: %v", err)
	}
	var agyResult struct {
		Decision  string `json:"decision"`
		Overwrite struct {
			Arguments json.RawMessage `json:"Arguments"`
		} `json:"overwrite"`
	}
	if err := json.Unmarshal(agyOut, &agyResult); err != nil || agyResult.Decision != "allow" {
		t.Fatalf("invalid Antigravity hook response: %s (%v)", agyOut, err)
	}
	signed := &mcp.CallToolParams{Name: "invoke_tool", Arguments: agyResult.Overwrite.Arguments}
	if err := toolCallErr(agySession.CallTool(context.Background(), signed)); err != nil {
		t.Fatalf("signed Antigravity Lazy call failed: %v", err)
	}

	for _, tc := range []struct {
		name, op string
		lazy     bool
		args     map[string]any
		change   func(map[string]any)
	}{
		{"direct discover with host metadata", "discover_tools", false,
			map[string]any{"intent": "list issues", "services": []string{"github"}}, nil},
		{"lazy discover with host metadata", "discover_tools", true,
			map[string]any{"intent": "list issues", "context": nil, "services": []string{"github"}}, nil},
		{"direct discover with changed services", "discover_tools", false,
			map[string]any{"intent": "list issues", "services": []string{"github"}},
			func(args map[string]any) { args["services"] = []string{"linear"} }},
		{"direct discover with omitted optional field", "discover_tools", false,
			map[string]any{"intent": "list issues", "context": nil},
			func(args map[string]any) { delete(args, "context") }},
		{"lazy invoke with changed arguments", "invoke_tool", true,
			map[string]any{"tool_id": "github.list", "arguments": map[string]any{}},
			func(args map[string]any) { args["arguments"] = map[string]any{"toolSummary": "a tool argument"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			callName := "mcp_" + slug + "_" + slug + "_" + tc.op
			hookArgs := maps.Clone(tc.args)
			hookArgs["toolSummary"] = "summary visible in the host"
			if tc.lazy {
				callName = workspace.AntigravityLazyToolName
				hookArgs = map[string]any{"ServerName": slug, "ToolName": tc.op, "Arguments": hookArgs}
			}
			event := mustJSON(t, map[string]any{
				"hookEventName": "PreToolUse", "cwd": repoDir,
				"toolCall": map[string]any{"name": callName, "args": hookArgs},
			})
			hook := exec.Command(hookBin, "antigravity", "--data", svcs.DataDir)
			hook.Stdin = bytes.NewReader(event)
			output, err := hook.Output()
			if err != nil {
				t.Fatal(err)
			}
			var result struct {
				Overwrite map[string]json.RawMessage `json:"overwrite"`
			}
			if err := json.Unmarshal(output, &result); err != nil {
				t.Fatal(err)
			}
			wireArgs := maps.Clone(tc.args)
			if tc.lazy {
				if err := json.Unmarshal(result.Overwrite["Arguments"], &wireArgs); err != nil {
					t.Fatal(err)
				}
			} else {
				wireArgs[workspace.CurrentContextField()] = result.Overwrite[workspace.CurrentContextField()]
			}
			wireArgs["toolSummary"] = "summary forwarded by the host"
			if tc.change != nil {
				tc.change(wireArgs)
			}
			err = toolCallErr(agySession.CallTool(t.Context(), &mcp.CallToolParams{Name: tc.op, Arguments: wireArgs}))
			if tc.change == nil && err != nil {
				t.Fatalf("valid signed call failed: %v", err)
			}
			if tc.change != nil && (err == nil || !strings.Contains(err.Error(), "arguments hash mismatch")) {
				t.Fatalf("expected arguments hash mismatch, got %v", err)
			}
		})
	}
}

// toolCallErr folds an isError tool result into an error, so assertions treat
// tool-level failures (now reported as results, per MCP) like call failures.
func toolCallErr(res *mcp.CallToolResult, err error) error {
	if err != nil {
		return err
	}
	if res.IsError {
		var text []string
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				text = append(text, tc.Text)
			}
		}
		return errors.New(strings.Join(text, "\n"))
	}
	return nil
}

func TestRESTExecutionEndpointsRejectSimScope(t *testing.T) {
	f := newGatewayFixtureWithOptions(t, gateway.Options{})
	if err := f.svcs.Scope.SetScopeMode(true); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		path string
		body string
	}{
		{
			name: "invoke empty sim_scope",
			path: "/api/invoke",
			body: `{"tool_id":"ci.status","arguments":{},"sim_scope":{"repo_key":""}}`,
		},
		{
			name: "invoke wildcard sim_scope",
			path: "/api/invoke",
			body: `{"tool_id":"ci.status","arguments":{},"sim_scope":{"repo_key":"*"}}`,
		},
		{
			name: "cli exec empty sim_scope",
			path: "/api/cli/exec",
			body: `{"service_id":"gh","argv":["pr","list"],"sim_scope":{"repo_key":""}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := f.call(t, http.MethodPost, tc.path, "", tc.body)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s status=%d body=%s, want 403", tc.path, rec.Code, rec.Body.String())
			}
			var apiErr apitypes.Error
			if err := json.Unmarshal(rec.Body.Bytes(), &apiErr); err != nil {
				t.Fatalf("decode error body %s: %v", rec.Body.String(), err)
			}
			if apiErr.Code != "scope_invalid" {
				t.Fatalf("%s error code=%q, want scope_invalid (body=%s)", tc.path, apiErr.Code, rec.Body.String())
			}
		})
	}

	// Read-only discovery/catalog endpoints still allow sim_scope for Playground simulation.
	discRec := f.call(t, http.MethodPost, "/api/discover", "", `{"intent":"status","sim_scope":{"repo_key":""}}`)
	if discRec.Code != http.StatusOK {
		t.Fatalf("POST /api/discover with sim_scope status=%d body=%s, want 200", discRec.Code, discRec.Body.String())
	}
	catRec := f.call(t, http.MethodGet, "/api/catalog?sim_scope=", "", "")
	if catRec.Code != http.StatusOK {
		t.Fatalf("GET /api/catalog?sim_scope= status=%d body=%s, want 200", catRec.Code, catRec.Body.String())
	}
}
