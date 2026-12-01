package api

import (
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/registry"
	"gatewaylab/internal/scope"
	"gatewaylab/internal/workspace"
)

// catalogServices calls GET /api/catalog/services. cwd, when set, adds a scope
// token signed for that working directory and op.
func catalogServices(t *testing.T, f *actorFixture, query, bearer, cwd, op string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("GET", "http://localhost/api/catalog/services"+query, nil)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if cwd != "" {
		token, ok := signMCPArgs(t, f.svcs.DataDir, "codex", cwd, false, op, nil)[workspace.CurrentContextField()].(string)
		if !ok {
			t.Fatal("fixture did not produce a signed scope token")
		}
		req.Header.Set("X-Gateway-Scope", token)
	}
	out := httptest.NewRecorder()
	f.handler.ServeHTTP(out, req)
	return out
}

func wantServices(t *testing.T, got apitypes.ServiceCatalog, want ...apitypes.ServiceSummary) {
	t.Helper()
	if got.Services == nil || !slices.Equal(got.Services, want) {
		t.Fatalf("services: %+v, want %+v", got.Services, want)
	}
}

func wantScope(t *testing.T, got apitypes.ServiceCatalog, repoID, repoKey, repoName, status string) {
	t.Helper()
	if got.RepoID != repoID || got.RepoKey != repoKey || got.RepoName != repoName || got.ScopeStatus != status {
		t.Fatalf("scope: %+v, want repo_id=%q repo_key=%q repo_name=%q scope_status=%q", got, repoID, repoKey, repoName, status)
	}
}

func svcSummary(mode string, tools int) apitypes.ServiceSummary {
	return apitypes.ServiceSummary{ID: "svc", Name: "Service", AccessMode: mode, ToolCount: tools}
}

func TestCatalogServicesListsAuthorizedServicesWithoutTools(t *testing.T) {
	f := newActorFixture(t, false)
	reg := f.svcs.Registry
	for _, server := range []registry.Server{
		{ID: "off", Name: "Disabled", Kind: "http", Endpoint: "http://localhost"},
		{ID: "bare", Name: "No tools", Kind: "http", Endpoint: "http://localhost", Enabled: true},
		{ID: "aaa", Name: "Sorts first", Description: "Read-only service", Kind: "http", Endpoint: "http://localhost", Enabled: true},
	} {
		if err := reg.SaveServer(server); err != nil {
			t.Fatal(err)
		}
	}
	for _, tool := range []registry.Tool{
		{ID: "off.read", ServerID: "off", Enabled: true},
		{ID: "aaa.read", ServerID: "aaa", Enabled: true},
		{ID: "aaa.disabled", ServerID: "aaa"},
	} {
		tool.Name, tool.Description, tool.Actors, tool.ReadOnly = tool.ID, "fixture", []string{"*"}, true
		tool.Method, tool.Path, tool.InputSchema = "GET", "/", objectSchema(map[string]any{})
		if err := reg.SaveTool(tool); err != nil {
			t.Fatal(err)
		}
	}
	aaa := apitypes.ServiceSummary{ID: "aaa", Name: "Sorts first", Description: "Read-only service", AccessMode: "ro", ToolCount: 1}

	res := catalogServices(t, f, "", "", "", "")
	all := decodeM1Response[apitypes.ServiceCatalog](t, res, 200)
	wantServices(t, all, aaa, svcSummary("rw", 3))
	for _, leaked := range []string{`"tools"`, `"servers"`, "input_schema", "svc.observe"} {
		if strings.Contains(res.Body.String(), leaked) {
			t.Fatalf("summary exposes %s: %s", leaked, res.Body)
		}
	}
	wantServices(t, decodeM1Response[apitypes.ServiceCatalog](t, catalogServices(t, f, "?actor=developer&include_demo=false", "", "", ""), 200), aaa, svcSummary("rw", 3))
	// The observer group reaches a single read tool of svc.
	wantServices(t, decodeM1Response[apitypes.ServiceCatalog](t, catalogServices(t, f, "?actor=observer", "", "", ""), 200), aaa, svcSummary("ro", 1))

	var demo []string
	for _, server := range reg.Servers() {
		if server.Demo && server.Enabled {
			demo = append(demo, server.ID)
		}
	}
	if len(demo) == 0 {
		t.Fatal("fixture has no demo service")
	}
	withDemo := decodeM1Response[apitypes.ServiceCatalog](t, catalogServices(t, f, "?include_demo=true", "", "", ""), 200)
	ids := make([]string, len(withDemo.Services))
	for i, service := range withDemo.Services {
		ids[i] = service.ID
	}
	want := slices.Sorted(slices.Values(append(demo, "aaa", "svc")))
	if !slices.Equal(ids, want) || withDemo.ETag == all.ETag {
		t.Fatalf("include_demo=true: %v (etag %s), want %v and a new etag", ids, withDemo.ETag, want)
	}
}

func TestCatalogServicesReportsRepositoryScopeAndETag(t *testing.T) {
	f := newActorFixture(t, false)
	bound, unbound := t.TempDir(), t.TempDir()
	repo, err := f.svcs.Scope.SaveRepository(t.Context(), scope.SaveRepositoryRequest{Name: "Scoped", Path: bound})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svcs.Scope.SaveScopeRule(scope.ScopeRule{RepoKey: repo.ID, Grants: []scope.ServiceGrant{{ServerID: "svc", Access: "ro"}}}); err != nil {
		t.Fatal(err)
	}
	get := func(query, cwd string) apitypes.ServiceCatalog {
		t.Helper()
		return decodeM1Response[apitypes.ServiceCatalog](t, catalogServices(t, f, query, "", cwd, "catalog_services"), 200)
	}
	etags := map[string]string{}
	distinct := func(name string, c apitypes.ServiceCatalog) {
		t.Helper()
		if len(c.ETag) != 32 || strings.Trim(c.ETag, "0123456789abcdef") != "" {
			t.Fatalf("%s: etag %q is not 32 lowercase hex characters", name, c.ETag)
		}
		if other, dup := etags[c.ETag]; dup {
			t.Fatalf("%s has the same etag as %s: %+v", name, other, c)
		}
		etags[c.ETag] = name
	}

	// Without enforcement a local caller is unrestricted and a signed token only identifies the workspace.
	bypass := get("", "")
	wantScope(t, bypass, "", "", "", "bypass")
	wantServices(t, bypass, svcSummary("rw", 3))
	distinct("bypass", bypass)
	if again := get("?sim_scope=", ""); again.ETag != bypass.ETag {
		t.Fatalf("explicit full view changed the etag: %+v, want %+v", again, bypass)
	}
	observed := get("", bound)
	wantScope(t, observed, repo.ID, repo.ID, "Scoped", "observed")
	wantServices(t, observed, svcSummary("rw", 3))
	distinct("observed", observed)
	observedUnbound := get("", unbound)
	wantScope(t, observedUnbound, "", "*", filepath.Base(unbound), "observed")
	wantServices(t, observedUnbound, svcSummary("rw", 3))
	distinct("observed unbound", observedUnbound)

	// The read-only grant hides the write tool, so the service reads as read-only with fewer tools.
	simulated := get("?sim_scope="+repo.ID, "")
	wantScope(t, simulated, repo.ID, repo.ID, "Scoped", "simulated")
	wantServices(t, simulated, svcSummary("ro", 2))
	distinct("simulated", simulated)
	if again := get("?sim_scope="+repo.ID, ""); again.ETag != simulated.ETag {
		t.Fatalf("etag changed without a state change: %s then %s", simulated.ETag, again.ETag)
	}
	simulatedUnbound := get("?sim_scope=*", "")
	wantScope(t, simulatedUnbound, "*", "*", "未绑定新仓库", "simulated")
	wantServices(t, simulatedUnbound)
	distinct("simulated unbound", simulatedUnbound)

	if err := f.svcs.Scope.SetScopeMode(true); err != nil {
		t.Fatal(err)
	}
	if res := decodeM1Response[apitypes.Error](t, catalogServices(t, f, "", "", "", ""), 403); res.Code != "scope_required" {
		t.Fatalf("enforcement without a scope token: %+v", res)
	}
	verified := get("?agent=codex", bound)
	wantScope(t, verified, repo.ID, repo.ID, "Scoped", "verified")
	wantServices(t, verified, svcSummary("ro", 2))
	distinct("verified", verified)
	unconfigured := get("", unbound)
	wantScope(t, unconfigured, "", "*", filepath.Base(unbound), "unconfigured")
	wantServices(t, unconfigured)
	distinct("unconfigured", unconfigured)

	// Catalog read tokens open the summary; other operations and agents do not.
	for _, op := range []string{"catalog", "discover_tools"} {
		got := decodeM1Response[apitypes.ServiceCatalog](t, catalogServices(t, f, "", "", bound, op), 200)
		if got.ETag != verified.ETag {
			t.Fatalf("token for %s: %+v, want %+v", op, got, verified)
		}
	}
	for _, tc := range []struct{ query, op string }{{"", "invoke_tool"}, {"", "get_tool_schema"}, {"?agent=claude", "catalog_services"}} {
		if res := decodeM1Response[apitypes.Error](t, catalogServices(t, f, tc.query, "", bound, tc.op), 403); res.Code != "scope_invalid" {
			t.Fatalf("token for %s on %q: %+v", tc.op, tc.query, res)
		}
	}

	// Rebinding the rule, the access mode, the tool count and the description each change the etag.
	if _, err := f.svcs.Scope.SaveScopeRule(scope.ScopeRule{RepoKey: repo.ID, Grants: []scope.ServiceGrant{{ServerID: "svc", Access: "rw"}}}); err != nil {
		t.Fatal(err)
	}
	writable := get("", bound)
	wantServices(t, writable, svcSummary("rw", 3))
	distinct("write grant", writable)
	if _, err := f.svcs.Scope.SaveScopeRule(scope.ScopeRule{RepoKey: repo.ID, Grants: []scope.ServiceGrant{{ServerID: "svc", Access: "rw", ToolIDs: []string{"svc.observe", "svc.deploy"}}}}); err != nil {
		t.Fatal(err)
	}
	fewer := get("", bound)
	wantServices(t, fewer, svcSummary("rw", 2))
	distinct("fewer tools", fewer)
	server := f.svcs.Registry.Servers()[slices.IndexFunc(f.svcs.Registry.Servers(), func(s registry.Server) bool { return s.ID == "svc" })]
	server.Description = "Deploys"
	if err := f.svcs.Registry.SaveServer(server); err != nil {
		t.Fatal(err)
	}
	described := get("", bound)
	wantServices(t, described, apitypes.ServiceSummary{ID: "svc", Name: "Service", Description: "Deploys", AccessMode: "rw", ToolCount: 2})
	distinct("description", described)
	if err := f.svcs.Scope.DeleteScopeRule(repo.ID); err != nil {
		t.Fatal(err)
	}
	fallback := get("", bound)
	wantScope(t, fallback, repo.ID, "*", "Scoped", "verified")
	wantServices(t, fallback)
	distinct("default rule", fallback)
}

// TestCatalogServicesIntersectsPrincipalAndRepositoryScope: a service shows
// only the tools both the authenticated principal and the repository allow.
func TestCatalogServicesIntersectsPrincipalAndRepositoryScope(t *testing.T) {
	f := newActorFixture(t, true)
	cwd := t.TempDir()
	repo, err := f.svcs.Scope.SaveRepository(t.Context(), scope.SaveRepositoryRequest{Name: "Scoped", RootPaths: []string{cwd}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svcs.Scope.SaveScopeRule(scope.ScopeRule{RepoKey: repo.ID, Grants: []scope.ServiceGrant{{ServerID: "svc", Access: "rw", ToolIDs: []string{"svc.observe", "svc.deploy"}}}}); err != nil {
		t.Fatal(err)
	}
	get := func(query, bearer, cwd string) apitypes.ServiceCatalog {
		t.Helper()
		return decodeM1Response[apitypes.ServiceCatalog](t, catalogServices(t, f, query, bearer, cwd, "catalog_services"), 200)
	}
	decodeM1Response[apitypes.Error](t, catalogServices(t, f, "", "", "", ""), 401)

	admin := get("", adminTestToken, "")
	wantScope(t, admin, "", "", "", "bypass")
	wantServices(t, admin, svcSummary("rw", 3))
	for _, query := range []string{"", "?actor=developer", "?actor=owner"} {
		observer := get(query, observerTestToken, "")
		wantScope(t, observer, "", "", "", "unscoped")
		wantServices(t, observer, svcSummary("ro", 1))
	}
	for _, query := range []string{"?sim_scope=", "?sim_scope=" + repo.ID, "?sim_scope=*"} {
		if res := decodeM1Response[apitypes.Error](t, catalogServices(t, f, query, observerTestToken, "", ""), 403); res.Code != "scope_invalid" {
			t.Fatalf("non-admin sim_scope %q: %+v", query, res)
		}
	}
	simulated := get("?sim_scope="+repo.ID, adminTestToken, "")
	wantScope(t, simulated, repo.ID, repo.ID, "Scoped", "simulated")
	wantServices(t, simulated, svcSummary("rw", 2))

	if err := f.svcs.Scope.SetScopeMode(true); err != nil {
		t.Fatal(err)
	}
	for _, bearer := range []string{adminTestToken, observerTestToken} {
		if res := decodeM1Response[apitypes.Error](t, catalogServices(t, f, "", bearer, "", ""), 403); res.Code != "scope_required" {
			t.Fatalf("enforcement without a scope token: %+v", res)
		}
	}
	scopedAdmin := get("", adminTestToken, cwd)
	wantScope(t, scopedAdmin, repo.ID, repo.ID, "Scoped", "verified")
	wantServices(t, scopedAdmin, svcSummary("rw", 2))
	scopedObserver := get("", observerTestToken, cwd)
	wantScope(t, scopedObserver, repo.ID, repo.ID, "Scoped", "verified")
	wantServices(t, scopedObserver, svcSummary("ro", 1))
	if scopedAdmin.ETag == scopedObserver.ETag || scopedAdmin.ETag == admin.ETag {
		t.Fatalf("etag ignored the principal or the scope: %s %s %s", admin.ETag, scopedAdmin.ETag, scopedObserver.ETag)
	}
}
