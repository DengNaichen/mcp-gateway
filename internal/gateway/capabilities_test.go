package gateway

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/request"
	"github.com/DengNaichen/mcp-gateway/core/routing"
	"github.com/DengNaichen/mcp-gateway/internal/model"
	"github.com/DengNaichen/mcp-gateway/internal/scope"
)

func TestRoutingModelReceivesSummariesOnly(t *testing.T) {
	schema := objectSchema(map[string]any{"payload": map[string]any{"type": "string", "description": strings.Repeat("large schema ", 5000)}})
	candidates := []registry.Tool{{ID: "s.large", ServerID: "s", Name: "large", Description: "Inspect payload", InputSchema: schema, Adapter: "private.mjs", Revision: "private"}}
	full := mustJSON(t, candidates)
	small := mustJSON(t, routing.SummarizeTools(candidates))
	if len(small)*20 >= len(full) {
		t.Fatal("summary did not materially reduce payload")
	}
	t.Logf("candidate payload: %d -> %d bytes", len(full), len(small))
	modelServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Input string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if body.Input == "" || strings.Contains(body.Input, "input_schema") || strings.Contains(body.Input, "private.mjs") {
			t.Error("schema or execution details reached model")
		}
		respond(w, 200, decisionFixture("selected", 0.9))
	}))
	defer modelServer.Close()
	_, _, err := selectWithModel(context.Background(), model.Settings{BaseURL: modelServer.URL, Model: "fixture", MaxTools: 1, TimeoutSeconds: 5}, "", core.DiscoverRequest{Intent: "payload"}, candidates)
	if err != nil {
		t.Fatal(err)
	}
}

// serviceCatalogFixture registers the servers in the given order:
//   - alpha: two read-only tools open to everyone
//   - beta: a read tool and a write tool
//   - demo: a demo service
//   - off: a disabled service with an enabled tool
//   - empty: an enabled service without tools
//   - hidden: an enabled service whose only tool is disabled
func serviceCatalogFixture(t *testing.T, order ...string) *Gateway {
	t.Helper()
	t.Setenv("GATEWAY_AUTH_FILE", "")
	g, svcs, err := New(t.TempDir(), "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.Close() })
	// Start from an empty registry: a new data directory is seeded with demo services.
	for _, seeded := range svcs.Registry.Servers() {
		if err := svcs.Registry.DeleteServer(seeded.ID); err != nil {
			t.Fatal(err)
		}
	}
	tools := map[string][]registry.Tool{
		"alpha": {
			{ID: "alpha.get", ReadOnly: true, Enabled: true},
			{ID: "alpha.list", ReadOnly: true, Enabled: true},
		},
		"beta": {
			{ID: "beta.read", ReadOnly: true, Enabled: true},
			{ID: "beta.write", Enabled: true},
		},
		"demo":   {{ID: "demo.read", ReadOnly: true, Enabled: true}},
		"off":    {{ID: "off.read", ReadOnly: true, Enabled: true}},
		"empty":  nil,
		"hidden": {{ID: "hidden.read", ReadOnly: true}},
	}
	for _, id := range order {
		server := registry.Server{ID: id, Name: strings.ToUpper(id), Description: id + " service", Kind: "http", Endpoint: "http://localhost", Enabled: id != "off", Demo: id == "demo"}
		if err := svcs.Registry.SaveServer(server); err != nil {
			t.Fatal(err)
		}
		for _, tool := range tools[id] {
			tool.ServerID, tool.Name, tool.Description = id, tool.ID, "Service catalog fixture"
			tool.Method, tool.Path, tool.InputSchema = "GET", "/", objectSchema(map[string]any{})
			if err := svcs.Registry.SaveTool(tool); err != nil {
				t.Fatal(err)
			}
		}
	}
	return g
}

var serviceCatalogOrder = []string{"beta", "off", "alpha", "hidden", "demo", "empty"}

func TestCatalogResponsesDoNotAliasPublishedDefinitions(t *testing.T) {
	t.Setenv("GATEWAY_ROUTING", "local")
	g := serviceCatalogFixture(t, "alpha")
	tool, err := g.ToolSchema(t.Context(), "alpha.get")
	if err != nil {
		t.Fatal(err)
	}
	tool.Tags = []string{"original tag"}
	if err := g.registry.SaveTool(tool.Tool); err != nil {
		t.Fatal(err)
	}
	view, err := g.ToolSchema(t.Context(), tool.ID)
	if err != nil {
		t.Fatal(err)
	}
	view.InputSchema["type"] = "string"
	result, err := g.Runtime.Discover(t.Context(), core.DiscoverRequest{Intent: tool.ID})
	if err != nil || len(result.Tools) == 0 || result.Tools[0].ID != tool.ID {
		t.Fatalf("could not discover %s: %+v, %v", tool.ID, result, err)
	}
	result.Tools[0].InputSchema["type"] = "integer"
	list := g.Catalog(t.Context(), false)
	list.Tools[0].Tags[0] = "modified"
	published, _ := g.registry.ReadOnly().Tool(tool.ID)
	if published.InputSchema["type"] != "object" || !slices.Equal(published.Tags, []string{"original tag"}) {
		t.Fatalf("response mutation reached the catalog: %+v", published)
	}
}

func TestServiceCatalogSummarizesAuthorizedServices(t *testing.T) {
	g := serviceCatalogFixture(t, serviceCatalogOrder...)
	ctx := t.Context()
	alpha := ServiceSummary{ID: "alpha", Name: "ALPHA", Description: "alpha service", AccessMode: "ro", ToolCount: 2}
	beta := ServiceSummary{ID: "beta", Name: "BETA", Description: "beta service", AccessMode: "rw", ToolCount: 2}
	betaReadOnly := ServiceSummary{ID: "beta", Name: "BETA", Description: "beta service", AccessMode: "ro", ToolCount: 1}
	demo := ServiceSummary{ID: "demo", Name: "DEMO", Description: "demo service", AccessMode: "ro", ToolCount: 1}
	scoped := func(grants ...scope.ServiceGrant) context.Context {
		return scope.WithRequestScope(ctx, scope.ResolvedRequestScope{Mode: scope.ModeEnforced, Rule: scope.ScopeRule{RepoKey: "repo", Grants: grants}})
	}
	for _, tc := range []struct {
		name        string
		ctx         context.Context
		includeDemo bool
		want        []ServiceSummary
	}{
		{"enabled write tool gives write access", ctx, false, []ServiceSummary{alpha, beta}},
		{"demo services are opt-in", ctx, true, []ServiceSummary{alpha, beta, demo}},
		{"read-only grant hides the write tool", scoped(scope.ServiceGrant{ServerID: "beta", Access: "ro"}), false, []ServiceSummary{betaReadOnly}},
		{"tool grant narrows the count", scoped(scope.ServiceGrant{ServerID: "alpha", Access: "rw", ToolIDs: []string{"alpha.get"}}, scope.ServiceGrant{ServerID: "beta", Access: "rw"}), false,
			[]ServiceSummary{{ID: "alpha", Name: "ALPHA", Description: "alpha service", AccessMode: "ro", ToolCount: 1}, beta}},
		{"empty baseline grants nothing", scoped(), true, []ServiceSummary{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := g.ServiceCatalog(tc.ctx, tc.includeDemo)
			if got.Services == nil || !slices.Equal(got.Services, tc.want) {
				t.Fatalf("services: %+v, want %+v", got.Services, tc.want)
			}
			// The summary counts exactly the tools the full catalog lists.
			counts := map[string]int{}
			for _, server := range g.Catalog(tc.ctx, tc.includeDemo).Servers {
				counts[server.ID] = server.ToolCount
			}
			if len(counts) != len(got.Services) {
				t.Fatalf("catalog lists %v, summary %+v", counts, got.Services)
			}
			for _, service := range got.Services {
				if counts[service.ID] != service.ToolCount {
					t.Fatalf("%s: catalog counts %d tools, summary %d", service.ID, counts[service.ID], service.ToolCount)
				}
			}
		})
	}
}

func TestServiceCatalogReportsRepositoryScope(t *testing.T) {
	g := serviceCatalogFixture(t, serviceCatalogOrder...)
	ctx := t.Context()
	withEvent := func(mode scope.EvalMode, ev request.EventScope) context.Context {
		return scope.WithRequestScope(ctx, scope.ResolvedRequestScope{Mode: mode, Event: ev})
	}
	for _, tc := range []struct {
		name string
		ctx  context.Context
		want ServiceCatalog
	}{
		{"no scope", ctx, ServiceCatalog{ScopeStatus: "unscoped"}},
		{"bypass", withEvent(scope.ModeBypass, request.EventScope{Status: "bypass"}), ServiceCatalog{ScopeStatus: "bypass"}},
		{"missing status", withEvent(scope.ModeCompatUnscoped, request.EventScope{}), ServiceCatalog{ScopeStatus: "unscoped"}},
		{"bound repository with its own rule", withEvent(scope.ModeCompatUnscoped, request.EventScope{RepoID: "repo-1", RepoName: "Repo", MatchedRule: "repo-1", Status: "observed"}),
			ServiceCatalog{RepoID: "repo-1", RepoKey: "repo-1", RepoName: "Repo", ScopeStatus: "observed"}},
		{"bound repository under the default rule", withEvent(scope.ModeCompatUnscoped, request.EventScope{RepoID: "repo-1", RepoName: "Repo", MatchedRule: "*", Status: "observed"}),
			ServiceCatalog{RepoID: "repo-1", RepoKey: "*", RepoName: "Repo", ScopeStatus: "observed"}},
		{"bound repository without a matched rule", withEvent(scope.ModeCompatUnscoped, request.EventScope{RepoID: "repo-1", RepoName: "Repo", Status: "observed"}),
			ServiceCatalog{RepoID: "repo-1", RepoKey: "repo-1", RepoName: "Repo", ScopeStatus: "observed"}},
		{"unbound workspace", withEvent(scope.ModeCompatUnscoped, request.EventScope{RepoName: "scratch", MatchedRule: "*", Status: "observed"}),
			ServiceCatalog{RepoKey: "*", RepoName: "scratch", ScopeStatus: "observed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := g.ServiceCatalog(tc.ctx, false)
			if len(got.Services) != 2 {
				t.Fatalf("services: %+v", got.Services)
			}
			got.Services, got.ETag = nil, ""
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("scope: %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestServiceCatalogETag(t *testing.T) {
	g := serviceCatalogFixture(t, serviceCatalogOrder...)
	ctx := t.Context()
	base := g.ServiceCatalog(ctx, false)
	if len(base.ETag) != 32 || strings.Trim(base.ETag, "0123456789abcdef") != "" {
		t.Fatalf("etag %q is not 32 lowercase hex characters", base.ETag)
	}
	if again := g.ServiceCatalog(ctx, false); again.ETag != base.ETag {
		t.Fatalf("etag changed without a state change: %s then %s", base.ETag, again.ETag)
	}
	reordered := serviceCatalogFixture(t, "empty", "demo", "hidden", "alpha", "off", "beta").ServiceCatalog(ctx, false)
	if reordered.ETag != base.ETag || !slices.Equal(reordered.Services, base.Services) {
		t.Fatalf("registration order changed the summary: %+v, want %+v", reordered, base)
	}

	// The tag is the first half of the SHA-256 of this canonical document.
	empty := g.ServiceCatalog(scope.WithRequestScope(ctx, scope.ResolvedRequestScope{
		Mode: scope.ModeEnforced, Rule: scope.ScopeRule{RepoKey: "*"}, Event: request.EventScope{RepoName: "scratch", MatchedRule: "*", Status: "unconfigured"},
	}), false)
	sum := sha256.Sum256([]byte(`{"repo_id":"","repo_key":"*","repo_name":"scratch","scope_status":"unconfigured","services":[]}`))
	if want := hex.EncodeToString(sum[:16]); empty.ETag != want {
		t.Fatalf("canonical etag: %s, want %s", empty.ETag, want)
	}
	if raw := string(mustJSON(t, empty)); !strings.Contains(raw, `"services":[]`) || strings.Contains(raw, `"repo_id"`) {
		t.Fatalf("empty catalog JSON: %s", raw)
	}

	seen := map[string]string{base.ETag: "base"}
	distinct := func(name string, c ServiceCatalog) {
		t.Helper()
		if other, dup := seen[c.ETag]; dup {
			t.Fatalf("%s has the same etag as %s: %+v", name, other, c)
		}
		seen[c.ETag] = name
	}
	distinct("empty baseline", empty)
	distinct("demo included", g.ServiceCatalog(ctx, true))
	for _, ev := range []request.EventScope{
		{Status: "bypass"},
		{RepoID: "repo-1", RepoName: "Repo", MatchedRule: "repo-1", Status: "observed"},
		{RepoID: "repo-2", RepoName: "Repo", MatchedRule: "repo-2", Status: "observed"},
		{RepoID: "repo-1", RepoName: "Repo", MatchedRule: "*", Status: "observed"},
		{RepoID: "repo-1", RepoName: "Renamed", MatchedRule: "repo-1", Status: "observed"},
		{RepoID: "repo-1", RepoName: "Repo", MatchedRule: "repo-1", Status: "verified"},
	} {
		distinct(fmt.Sprintf("scope %+v", ev), g.ServiceCatalog(scope.WithRequestScope(ctx, scope.ResolvedRequestScope{Mode: scope.ModeCompatUnscoped, Event: ev}), false))
	}

	reg := g.registry
	alpha := reg.Snapshot().Servers[slices.IndexFunc(reg.Snapshot().Servers, func(s registry.Server) bool { return s.ID == "alpha" })]
	alpha.Description = "alpha service, revised"
	if err := reg.SaveServer(alpha); err != nil {
		t.Fatal(err)
	}
	distinct("description changed", g.ServiceCatalog(ctx, false))

	tool := func(id string) registry.Tool {
		tools := reg.Snapshot().Tools
		return tools[slices.IndexFunc(tools, func(t registry.Tool) bool { return t.ID == id })]
	}
	list := tool("alpha.list")
	list.ReadOnly = false
	if err := reg.SaveTool(list); err != nil {
		t.Fatal(err)
	}
	changed := g.ServiceCatalog(ctx, false)
	if changed.Services[0].AccessMode != "rw" || changed.Services[0].ToolCount != 2 {
		t.Fatalf("alpha after a tool became writable: %+v", changed.Services[0])
	}
	distinct("access mode changed", changed)

	get := tool("alpha.get")
	get.Enabled = false
	if err := reg.SaveTool(get); err != nil {
		t.Fatal(err)
	}
	changed = g.ServiceCatalog(ctx, false)
	if changed.Services[0].AccessMode != "rw" || changed.Services[0].ToolCount != 1 {
		t.Fatalf("alpha after a tool was disabled: %+v", changed.Services[0])
	}
	distinct("tool count changed", changed)
}
