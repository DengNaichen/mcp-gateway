package gateway

import (
	"encoding/json"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/DengNaichen/mcp-gateway/core/policy"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/activity"
	"github.com/DengNaichen/mcp-gateway/internal/contractmock"
	"github.com/DengNaichen/mcp-gateway/internal/maintenance"
	"github.com/DengNaichen/mcp-gateway/internal/model"
	"github.com/DengNaichen/mcp-gateway/internal/scope"
	"github.com/DengNaichen/mcp-gateway/internal/store"
)

type auditReader struct {
	g         *Gateway
	cursor    string
	forbidden []string
}

func (r *auditReader) next(t *testing.T) []store.ConfigChange {
	t.Helper()
	page, err := r.g.activity.Query(activity.Filter{Kind: "config", After: r.cursor})
	if err != nil {
		t.Fatal(err)
	}
	r.cursor = page.NextCursor
	var result []store.ConfigChange
	for _, ev := range page.Items {
		for _, value := range r.forbidden {
			if value != "" && strings.Contains(ev.Title+string(ev.Detail), value) {
				t.Fatalf("%s contains a fixture value", ev.ID)
			}
		}
		var c store.ConfigChange
		d := json.NewDecoder(strings.NewReader(string(ev.Detail)))
		d.DisallowUnknownFields()
		if err := d.Decode(&c); err != nil {
			t.Fatal(err)
		}
		if c.Fields == nil || !slices.IsSorted(c.Fields) || c.Operation != ev.Action {
			t.Fatalf("invalid config detail: %s", ev.Detail)
		}
		result = append(result, c)
	}
	return result
}
func expectChange(t *testing.T, changes []store.ConfigChange, object, id, op string, fields ...string) {
	t.Helper()
	for _, c := range changes {
		if c.Object == object && c.ID == id && c.Operation == op {
			if fields != nil && !slices.Equal(fields, c.Fields) {
				t.Fatalf("%s %s fields %v, want %v", object, id, c.Fields, fields)
			}
			return
		}
	}
	t.Fatalf("missing %s %s %s in %+v", op, object, id, changes)
}

func TestConfigAuditWrites(t *testing.T) {
	g, svc, err := New(t.TempDir(), "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	const value = "private-fixture-163"
	r := auditReader{g, "seq:0", []string{value, "${SECRET}", "${ENV_SECRET}"}}
	read := func(err error) []store.ConfigChange {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return r.next(t)
	}
	s := registry.Server{ID: "srv", Name: value, Kind: "http", Endpoint: "http://localhost", Headers: map[string]string{"Authorization": "Bearer ${SECRET}"}, Env: map[string]string{"CUSTOM": "${ENV_SECRET}"}}
	expectChange(t, read(g.SaveServer(s)), "server", s.ID, "create", "description", "enabled", "endpoint", "env", "headers", "kind", "name")
	_, err = g.PatchServer(s.ID, ServerPatch{Description: &s.Name, Headers: &s.Headers})
	expectChange(t, read(err), "server", s.ID, "update", "description")
	expectChange(t, read(g.SetServerCredentials(s.ID, map[string]string{"SECRET": value})), "server_credentials", s.ID, "update", "SECRET")
	result := read(g.saveServerCredentials(s, map[string]string{"ENV_SECRET": value}))
	expectChange(t, result, "server_credentials", s.ID, "update", "ENV_SECRET")
	expectChange(t, result, "server", s.ID, "update", "description")
	_, err = g.PatchServer(s.ID, ServerPatch{})
	unchanged := read(err)
	expectChange(t, unchanged, "server", s.ID, "update", []string{}...)
	expectChange(t, read(g.SetServerCredentials(s.ID, map[string]string{"SECRET": value})), "server_credentials", s.ID, "update", []string{}...)
	s.Headers = nil
	result = read(g.saveServerCredentials(s, map[string]string{"ENV_SECRET": value + "-replacement"}))
	expectChange(t, result, "server_credentials", s.ID, "update", "ENV_SECRET")
	expectChange(t, result, "server_credentials", s.ID, "delete", "SECRET")
	s.Env = nil
	result = read(g.SaveServer(s))
	expectChange(t, result, "server_credentials", s.ID, "delete", "ENV_SECRET")
	expectChange(t, result, "server", s.ID, "update", "env")
	tool := registry.Tool{ID: "srv.tool", ServerID: s.ID, Name: "tool", Description: value, Method: "POST", Path: "/private-fixture-163", InputSchema: map[string]any{"type": "object"}}
	expectChange(t, read(g.SaveTool(tool)), "tool", tool.ID, "create")
	enabled := true
	_, err = g.PatchTool(tool.ID, ToolPatch{Enabled: &enabled})
	expectChange(t, read(err), "tool", tool.ID, "update", "enabled")
	expectChange(t, read(g.EnableTools(s.ID, nil)), "tool", tool.ID, "update", "enabled")
	expectChange(t, read(g.DeleteTool(tool.ID)), "tool", tool.ID, "delete")
	spec := []byte("openapi: 3.1.0\npaths: {/ping: {get: {operationId: ping, responses: {'200': {description: private-fixture-163}}}}}")
	_, err = g.ImportOpenAPI(t.Context(), s, spec, "", nil)
	expectChange(t, read(err), "tool", "srv.ping", "create")

	rule, err := g.SavePolicyRule(policy.Rule{Effect: "approve", Enabled: true, RepoKey: "*", ServiceID: "*", Access: "*"})
	expectChange(t, read(err), "policy_rule", rule.ID, "create")
	rule.Effect = "deny"
	_, err = g.SavePolicyRule(rule)
	expectChange(t, read(err), "policy_rule", rule.ID, "update", "effect")
	expectChange(t, read(g.DeletePolicyRule(rule.ID)), "policy_rule", rule.ID, "delete")
	skill, err := g.SaveSkill(registry.Skill{ID: "skill"})
	expectChange(t, read(err), "skill", skill.ID, "create")
	skill.Enabled = true
	_, err = g.SaveSkill(skill)
	expectChange(t, read(err), "skill", skill.ID, "update", "enabled")
	expectChange(t, read(g.DeleteSkill(skill.ID)), "skill", skill.ID, "delete")

	repo, err := svc.Scope.SaveRepository(t.Context(), scope.SaveRepositoryRequest{Name: value, ID: "repo", RootPaths: []string{t.TempDir()}})
	expectChange(t, read(err), "repository", repo.ID, "create")
	_, err = svc.Scope.SetMatrixLayout(scope.ScopeMatrixLayout{RepoOrder: []string{repo.ID}})
	expectChange(t, read(err), "scope_state", "1", "update", "repo_order")
	expectChange(t, read(svc.Scope.SetScopeMode(true)), "scope_state", "1", "update", "enforce")
	_, err = svc.Scope.SaveScopeRule(scope.ScopeRule{RepoKey: repo.ID, Grants: []scope.ServiceGrant{{ServerID: s.ID, Access: "ro"}}})
	expectChange(t, read(err), "scope_rule", repo.ID, "create")
	expectChange(t, read(svc.Scope.DeleteScopeRule(repo.ID)), "scope_rule", repo.ID, "delete")
	expectChange(t, read(svc.Scope.DeleteRepository(repo.ID)), "repository", repo.ID, "delete")

	settings, _ := svc.Model.Config()
	settings.MaxTools = 3
	expectChange(t, read(g.SaveSettings(settings, value, false)), "settings", "1", "update", "api_key", "max_tools")
	p := model.ModelProfile{ID: "profile", BaseURL: "http://localhost", Model: value, MaxTools: 2, TimeoutSeconds: 10}
	_, err = g.StoreModelProfile(p, value, false)
	expectChange(t, read(err), "model_profile", p.ID, "create")
	_, err = g.ActivateModelProfile(p.ID)
	expectChange(t, read(err), "model_profile", p.ID, "update", "active")
	_, err = g.SaveModelProfile(p, "", true)
	expectChange(t, read(err), "model_profile", p.ID, "update", "api_key")
	_, err = g.StoreModelProfile(p, value, false)
	expectChange(t, read(err), "model_profile", p.ID, "update", "api_key")
	result = read(g.DeleteModelProfile(p.ID))
	expectChange(t, result, "model_profile", p.ID, "delete", "active", "api_key", "base_url", "key_configured", "max_tools", "model", "timeout_seconds")

	expectChange(t, read(svc.Maintenance.SaveSource(maintenance.MaintenanceSource{ServerID: s.ID, URLs: []string{"http://localhost/private-fixture-163"}, IntervalMinutes: 60, TimeoutSeconds: 30})), "maintenance_source", s.ID, "create")
	expectChange(t, read(svc.Maintenance.SaveAcceptance(maintenance.AcceptanceSuite{ServerID: s.ID, Routing: []maintenance.RoutingCase{{Name: value, Intent: value, NoMatch: true}}})), "maintenance_acceptance", s.ID, "create")
	result = read(g.DeleteServer(s.ID))
	expectChange(t, result, "server", s.ID, "delete")
	expectChange(t, result, "tool", "srv.ping", "delete")
}

func TestConfigAuditOAuthAndSync(t *testing.T) {
	peer, token := contractmock.OAuthMCP()
	defer peer.Close()
	g, _, err := New(t.TempDir(), "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	s := registry.Server{ID: "remote", Name: "Remote", Kind: "mcp", Endpoint: peer.URL + "/mcp", OAuth: true}
	if err = g.SaveServer(s); err != nil {
		t.Fatal(err)
	}
	r := auditReader{g, "seq:0", []string{peer.URL, token, "auth-code-xyz"}}
	r.next(t)
	start, err := g.StartServerOAuth(t.Context(), s.ID)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(start.AuthorizationURL)
	if err != nil {
		t.Fatal(err)
	}
	state := u.Query().Get("state")
	r.forbidden = append(r.forbidden, state, start.SessionID, start.AuthorizationURL, start.RedirectURL)
	expectChange(t, r.next(t), "oauth", s.ID, "create", "login")
	if err = g.CompleteServerOAuth(t.Context(), s.ID, start.SessionID, OAuthCompleteInput{Code: "auth-code-xyz", State: state}); err != nil {
		t.Fatal(err)
	}
	expectChange(t, r.next(t), "oauth", s.ID, "update", "authorization")
	if _, err = g.ImportMCP(t.Context(), s.ID); err != nil {
		t.Fatal(err)
	}
	expectChange(t, r.next(t), "tool", "remote.search_pages", "create")
	if err = g.ClearServerOAuth(s.ID); err != nil {
		t.Fatal(err)
	}
	expectChange(t, r.next(t), "oauth", s.ID, "delete", "authorization")
	if err = g.ClearServerOAuth(s.ID); err != nil {
		t.Fatal(err)
	}
	expectChange(t, r.next(t), "oauth", s.ID, "delete", []string{}...)
}

func TestConfigAuditRollbackAndRedaction(t *testing.T) {
	b := &credentialBackend{}
	g, _, err := NewWithOptions(t.TempDir(), "http://localhost", Options{CredentialBackend: b})
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	s := registry.Server{ID: "svc", Kind: "http", Name: "Service", Endpoint: "http://localhost", Env: map[string]string{"A": "${SECRET}"}}
	if err = g.saveServerCredentials(s, map[string]string{"SECRET": "hiddenID"}); err != nil {
		t.Fatal(err)
	}
	// The object ID deliberately overlaps an already stored secret.
	if _, err = g.SaveSkill(registry.Skill{ID: "hiddenID"}); err != nil {
		t.Fatal(err)
	}
	ev := g.activity.Recent()[0]
	if strings.Contains(ev.Title+string(ev.Detail), "hiddenID") || !strings.Contains(string(ev.Detail), "[redacted]") {
		t.Fatal(ev)
	}
	saved := string(b.data)
	if _, err = g.db.Exec("CREATE TRIGGER reject_audit BEFORE INSERT ON activity WHEN NEW.kind='config' BEGIN SELECT RAISE(ABORT,'test fault'); END"); err != nil {
		t.Fatal(err)
	}
	s.Name = "edited"
	if err = g.saveServerCredentials(s, map[string]string{"SECRET": "new-value"}); err == nil {
		t.Fatal("write succeeded without audit")
	}
	got, _ := g.oauthServer(s.ID)
	if got.Name != "Service" || string(b.data) != saved || g.credentials.Get(credentialPrefix(s.ID)+"SECRET") != "hiddenID" || g.activity.Recent()[0].ID != ev.ID {
		t.Fatal("failed transaction published config, credentials or cache")
	}
	onDisk, err := store.Registry(g.db).Load()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(onDisk.Servers, func(v registry.Server) bool { return v.ID == s.ID })
	if i < 0 || onDisk.Servers[i].Name != "Service" {
		t.Fatal("failed audit changed SQLite definition")
	}
	if err = g.SetServerCredentials(s.ID, map[string]string{"SECRET": "new-value"}); err == nil || string(b.data) != saved {
		t.Fatal("credential-only audit rollback failed")
	}
}

func TestConfigAuditOAuthRollback(t *testing.T) {
	peer, _ := contractmock.OAuthMCP()
	defer peer.Close()
	g, _, err := New(t.TempDir(), "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	s := registry.Server{ID: "oauth-test", Name: "OAuth", Kind: "mcp", Endpoint: peer.URL + "/mcp", OAuth: true}
	if err = g.SaveServer(s); err != nil {
		t.Fatal(err)
	}
	reject := func() {
		t.Helper()
		if _, err := g.db.Exec("CREATE TRIGGER reject_login BEFORE INSERT ON activity WHEN NEW.kind='config' BEGIN SELECT RAISE(ABORT,'test fault'); END"); err != nil {
			t.Fatal(err)
		}
	}
	allow := func() {
		t.Helper()
		if _, err := g.db.Exec("DROP TRIGGER reject_login"); err != nil {
			t.Fatal(err)
		}
	}
	reject()
	if out, err := g.StartServerOAuth(t.Context(), s.ID); err == nil || out.SessionID != "" || out.AuthorizationURL != "" {
		t.Fatal("returned a login without recording its start")
	}
	allow()
	login, err := g.StartServerOAuth(t.Context(), s.ID)
	if err != nil {
		t.Fatal(err)
	}
	auth, err := url.Parse(login.AuthorizationURL)
	if err != nil {
		t.Fatal(err)
	}
	reject()
	if _, err := g.PatchServer(s.ID, ServerPatch{Endpoint: ptr(peer.URL + "/different")}); err == nil {
		t.Fatal("retarget ignored failed audit")
	}
	if err := g.ClearServerOAuth(s.ID); err == nil {
		t.Fatal("logout ignored failed audit")
	}
	allow()
	if err := g.CompleteServerOAuth(t.Context(), s.ID, login.SessionID, OAuthCompleteInput{State: auth.Query().Get("state"), Code: "auth-code-xyz"}); err != nil {
		t.Fatalf("failed retarget or logout revoked the pending login: %v", err)
	}
	reject()
	if err := g.ClearServerOAuth(s.ID); err == nil || !g.upstream.HasOAuthSession(s) {
		t.Fatal("failed logout removed authorized session")
	}
}

// A retarget and all its audit rows share one registry transaction. Fail the
// OAuth row late enough that the definition and credential events were inserted.
func TestConfigAuditRetargetRollbackAndRetry(t *testing.T) {
	const (
		oldEndpoint = "https://original.example.test"
		newEndpoint = "https://replacement.example.test"
		oauthKey    = "oauth/api/old-target-hash"
		oauthBundle = `{"token":{"access_token":"fixture-access-token","refresh_token":"fixture-refresh-token"}}`
		spec        = `{"openapi":"3.0.0","info":{"title":"test","version":"1"},"paths":{"/ping":{"get":{"operationId":"ping","responses":{"200":{"description":"ok"}}}}}}`
	)
	for _, operation := range []string{"patch", "openapi"} {
		t.Run(operation, func(t *testing.T) {
			t.Setenv("OTHER", "")
			t.Setenv("TOKEN", "")
			g, b := newBlockingGateway(t)
			source := registry.Server{ID: "api", Name: "API", Kind: "http", Endpoint: oldEndpoint, Headers: map[string]string{"X-Token": "${TOKEN}", "X-Other": "${OTHER}"}}
			original := map[string]string{"TOKEN": "fixture-old-token", "OTHER": "fixture-old-other"}
			if err := g.saveServerCredentials(source, original); err != nil {
				t.Fatal(err)
			}
			if err := g.credentials.Update(map[string]string{oauthKey: oauthBundle}, nil); err != nil {
				t.Fatal(err)
			}
			before, err := store.Registry(g.db).Load()
			if err != nil {
				t.Fatal(err)
			}
			backendBefore := slices.Clone(b.data)
			cacheBefore := g.activity.Recent()[0].ID
			reader := auditReader{g, "seq:0", []string{oldEndpoint, newEndpoint, original["TOKEN"], original["OTHER"], "fixture-new-token", "fixture-access-token", "fixture-refresh-token", oauthKey, "${TOKEN}", "${OTHER}"}}
			reader.next(t)
			save := func() ([]string, bool, error) {
				if operation == "patch" {
					res, err := g.PatchServer(source.ID, ServerPatch{Endpoint: ptr(newEndpoint), Credentials: &map[string]string{"TOKEN": "fixture-new-token"}})
					return res.ClearedCredentials, res.OAuthCleared, err
				}
				moved := source
				moved.Endpoint = newEndpoint
				res, err := g.ImportOpenAPI(t.Context(), moved, []byte(spec), "", nil)
				return res.ClearedCredentials, res.OAuthCleared, err
			}
			if _, err := g.db.Exec(`CREATE TRIGGER reject_retarget BEFORE INSERT ON activity
WHEN NEW.kind='config' AND json_extract(NEW.detail,'$.object_type')='oauth'
BEGIN SELECT RAISE(ABORT,'fixture audit failure'); END`); err != nil {
				t.Fatal(err)
			}
			if cleared, oauth, err := save(); err == nil || !strings.Contains(err.Error(), "fixture audit failure") || len(cleared) != 0 || oauth {
				t.Fatalf("failed retarget reported clears or wrong error: %v %v %v", cleared, oauth, err)
			}
			after, err := store.Registry(g.db).Load()
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(before, after) || registeredServer(t, g, source.ID).Endpoint != oldEndpoint || slices.ContainsFunc(g.registry.Snapshot().Tools, func(v registry.Tool) bool { return v.ID == "api.ping" }) {
				t.Fatal("failed retarget changed the catalog")
			}
			requireCredentials(t, g, source.ID, original)
			if !slices.Equal(b.data, backendBefore) || g.credentials.Get(oauthKey) != oauthBundle {
				t.Fatal("failed retarget changed stored credentials")
			}
			if len(reader.next(t)) != 0 || g.activity.Recent()[0].ID != cacheBefore {
				t.Fatal("failed retarget published audit rows")
			}
			if _, err := g.db.Exec("DROP TRIGGER reject_retarget"); err != nil {
				t.Fatal(err)
			}
			cleared, oauth, err := save()
			if err != nil || !oauth {
				t.Fatalf("retry: oauth=%v err=%v", oauth, err)
			}
			events := reader.next(t)
			expectChange(t, events, "server", source.ID, "update", "endpoint")
			expectChange(t, events, "oauth", source.ID, "delete", "authorization")
			wantCleared := []string{"OTHER", "TOKEN"}
			if operation == "patch" {
				wantCleared = []string{"OTHER"}
				expectChange(t, events, "server_credentials", source.ID, "update", "TOKEN")
				requireCredentials(t, g, source.ID, map[string]string{"TOKEN": "fixture-new-token"})
			} else {
				// Import accepts references only. Neither old key was supplied anew.
				expectChange(t, events, "tool", "api.ping", "create")
				requireCredentials(t, g, source.ID, nil)
			}
			expectChange(t, events, "server_credentials", source.ID, "delete", wantCleared...)
			if len(events) != 4 || !slices.Equal(cleared, wantCleared) || g.credentials.Get(oauthKey) != "" {
				t.Fatalf("unexpected retarget result: %d events, cleared=%v", len(events), cleared)
			}
		})
	}
}
