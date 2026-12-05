package repos

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func TestScopeAPIClientContract(t *testing.T) {
	var (
		mu       sync.Mutex
		recorded []struct {
			Method string
			URI    string
			Body   string
		}
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		recorded = append(recorded, struct {
			Method string
			URI    string
			Body   string
		}{
			Method: r.Method,
			URI:    r.URL.RequestURI(),
			Body:   strings.TrimSpace(string(raw)),
		})
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/bootstrap":
			_, _ = w.Write([]byte(`{
				"mcp_url": "http://127.0.0.1:8788/mcp",
				"scopes": {
					"enforce": true,
					"hook_bin_path": "/Users/test/.mcp-gateway/bin/mcp-gateway-hook",
					"repositories": [
						{
							"id": "repo-1",
							"name": "mcp-gateway",
							"git_common_dirs": ["/work/mcp-gateway/.git"],
							"root_paths": ["/work/mcp-gateway"],
							"remote_hint": "https://github.com/DengNaichen/mcp-gateway.git",
							"created_at": "2026-11-16T10:00:00Z"
						}
					],
					"rules": [
						{"repo_key": "*", "grants": []},
						{"repo_key": "repo-1", "grants": [{"server_id": "github", "access": "ro"}]}
					],
					"observed": [
						{
							"fingerprint": "fp-1",
							"name": "demo-app",
							"kind": "git",
							"root": "/work/demo-app",
							"git_common_dir": "/work/demo-app/.git",
							"remote_hint": "github.com/acme/demo-app",
							"last_agent": "claude",
							"last_seen": "2026-11-16T10:05:00Z",
							"request_count": 3
						}
					]
				}
			}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/scopes":
			_, _ = w.Write([]byte(`{"enforce":true,"hook_bin_path":"/bin/hook","repositories":[],"rules":[],"observed":[]}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/scopes/mode":
			_, _ = w.Write([]byte(`{"enforce":true}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/scopes/repositories":
			_, _ = w.Write([]byte(`{"id":"repo-2","name":"new-repo","git_common_dirs":["/tmp/new/.git"],"root_paths":["/tmp/new"],"remote_hint":"","created_at":"2026-11-16T10:10:00Z"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/scopes/repositories/repo-2":
			_, _ = w.Write([]byte(`{"deleted":true}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/scopes/rules":
			_, _ = w.Write(raw)
		case r.Method == http.MethodDelete && r.URL.Path == "/api/scopes/rules":
			_, _ = w.Write([]byte(`{"deleted":true}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/scopes/snippets":
			_, _ = w.Write([]byte(`{
				"agent": "opencode",
				"config_path": "/Users/test/.config/opencode/plugins/mcp-gateway.js",
				"mcp_url": "http://127.0.0.1:8788/mcp?agent=opencode",
				"hook_bin_path": "/Users/test/.mcp-gateway/bin/mcp-gateway-hook",
				"instructions": "Save plugin and restart OpenCode.",
				"snippet": "export default async function plugin(ctx) {}"
			}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/discover":
			_, _ = w.Write([]byte(`{"id":"d1","status":"selected","summary":"ok","tools":[],"eligible":1}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/invoke":
			_, _ = w.Write([]byte(`{"id":"i1","tool_id":"github.list_prs","protocol":"mcp","data":{"ok":true},"duration_ms":12}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	c := apiclient.New(srv.URL)

	boot, err := c.Bootstrap(ctx)
	if err != nil {
		t.Fatalf("apitypes.Bootstrap: %v", err)
	}
	if !boot.Scopes.Enforce || len(boot.Scopes.Repositories) != 1 || len(boot.Scopes.Observed) != 1 {
		t.Fatalf("unexpected apitypes.Bootstrap.Scopes: %+v", boot.Scopes)
	}
	if boot.Scopes.Repositories[0].ID != "repo-1" || boot.Scopes.Observed[0].Fingerprint != "fp-1" {
		t.Fatalf("unexpected repo/observed IDs: %+v", boot.Scopes)
	}

	if _, err := c.GetScopes(ctx); err != nil {
		t.Fatalf("GetScopes: %v", err)
	}
	if err := c.SetScopeMode(ctx, true); err != nil {
		t.Fatalf("SetScopeMode: %v", err)
	}
	savedRepo, err := c.SaveRepository(ctx, apitypes.SaveRepositoryRequest{Name: "new-repo", Path: "/tmp/new"})
	if err != nil || savedRepo.ID != "repo-2" {
		t.Fatalf("SaveRepository: repo=%+v err=%v", savedRepo, err)
	}
	if err := c.DeleteRepository(ctx, "repo-2"); err != nil {
		t.Fatalf("DeleteRepository: %v", err)
	}

	// Nil Grants must marshal as `"grants":[]` rather than null.
	emptyRule, err := c.SaveScopeRule(ctx, apitypes.ScopeRule{RepoKey: "*"})
	if err != nil || emptyRule.Grants == nil {
		t.Fatalf("SaveScopeRule empty: rule=%+v err=%v", emptyRule, err)
	}
	if err := c.DeleteScopeRule(ctx, "repo-1"); err != nil {
		t.Fatalf("DeleteScopeRule: %v", err)
	}

	snip, err := c.GetHookSnippet(ctx, "opencode")
	if err != nil || snip.Agent != "opencode" || !strings.Contains(snip.Snippet, "plugin") {
		t.Fatalf("GetHookSnippet: snip=%+v err=%v", snip, err)
	}

	// Discover without sim_scope omits sim_scope; DiscoverScoped includes sim_scope.
	if _, err := c.Discover(ctx, apitypes.DiscoverRequest{Intent: "check prs"}); err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if _, err := c.DiscoverScoped(ctx, apitypes.DiscoverRequest{Intent: "check prs"}, &apitypes.SimScope{RepoKey: "repo-1"}); err != nil {
		t.Fatalf("DiscoverScoped: %v", err)
	}
	if _, err := c.InvokeScoped(ctx, apitypes.InvokeRequest{ToolID: "github.list_prs", Arguments: map[string]any{}}, &apitypes.SimScope{RepoKey: "*"}); err != nil {
		t.Fatalf("InvokeScoped: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	var (
		sawEmptyGrants   bool
		sawDeleteRuleURI bool
		sawNoSimScope    bool
		sawDiscoverScope bool
		sawInvokeScope   bool
	)
	for _, rec := range recorded {
		if rec.Method == http.MethodPut && rec.URI == "/api/scopes/rules" && strings.Contains(rec.Body, `"grants":[]`) {
			sawEmptyGrants = true
		}
		if rec.Method == http.MethodDelete && rec.URI == "/api/scopes/rules?repo_key=repo-1" {
			sawDeleteRuleURI = true
		}
		if rec.Method == http.MethodPost && rec.URI == "/api/discover" && !strings.Contains(rec.Body, `"sim_scope"`) {
			sawNoSimScope = true
		}
		if rec.Method == http.MethodPost && rec.URI == "/api/discover" && strings.Contains(rec.Body, `"sim_scope":{"repo_key":"repo-1"}`) {
			sawDiscoverScope = true
		}
		if rec.Method == http.MethodPost && rec.URI == "/api/invoke" && strings.Contains(rec.Body, `"sim_scope":{"repo_key":"*"}`) {
			sawInvokeScope = true
		}
	}
	if !sawEmptyGrants || !sawDeleteRuleURI || !sawNoSimScope || !sawDiscoverScope || !sawInvokeScope {
		t.Fatalf("wire contract mismatch: emptyGrants=%v delRule=%v noSim=%v discSim=%v invSim=%v",
			sawEmptyGrants, sawDeleteRuleURI, sawNoSimScope, sawDiscoverScope, sawInvokeScope)
	}
}

func TestSortPolicyRulesForDisplayPinsGlobal(t *testing.T) {
	got := sortPolicyRulesForDisplay([]apitypes.PolicyRule{
		{ID: "a", RepoKey: "repo-1"}, {ID: "b", RepoKey: "*"}, {ID: "c", RepoKey: "repo-2"}, {ID: "d", RepoKey: "*"},
	})
	var ids []string
	for _, r := range got {
		ids = append(ids, r.ID)
	}
	if strings.Join(ids, ",") != "b,d,a,c" {
		t.Fatalf("order = %v, want global rules first in stable order", ids)
	}
}
