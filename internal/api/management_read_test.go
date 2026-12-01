package api

import (
	"net/http/httptest"
	"slices"
	"testing"

	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/gateway"
)

func itemIDs[T any](items []T, id func(T) string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, id(item))
	}
	slices.Sort(out)
	return out
}

func serverID(s apitypes.Server) string { return s.ID }
func toolID(t apitypes.Tool) string     { return t.ID }

// TestManagementReadsListServersAndTools: the read endpoints return the same
// definitions as /api/bootstrap, including disabled tools the catalog hides.
func TestManagementReadsListServersAndTools(t *testing.T) {
	f := newActorFixture(t, false)
	if err := f.g.EnableTools("svc", []string{"svc.observe", "svc.develop"}); err != nil {
		t.Fatal(err)
	}
	boot := decodeM1Response[apitypes.Bootstrap](t, f.call(t, "GET", "/api/bootstrap", "", ""), 200)

	servers := decodeM1Response[apitypes.ServerList](t, f.call(t, "GET", "/api/servers", "", ""), 200)
	if got, want := itemIDs(servers.Items, serverID), itemIDs(boot.Registry.Servers, serverID); !slices.Equal(got, want) || !slices.Contains(got, "svc") {
		t.Fatalf("servers = %v, bootstrap has %v", got, want)
	}
	one := decodeM1Response[apitypes.Server](t, f.call(t, "GET", "/api/servers/svc", "", ""), 200)
	if one.ID != "svc" || one.Kind != "http" || !one.Enabled || one.Endpoint == "" {
		t.Fatalf("server: %+v", one)
	}

	all := decodeM1Response[apitypes.ToolList](t, f.call(t, "GET", "/api/tools", "", ""), 200)
	if got, want := itemIDs(all.Items, toolID), itemIDs(boot.Registry.Tools, toolID); !slices.Equal(got, want) {
		t.Fatalf("tools = %v, bootstrap has %v", got, want)
	}
	want := []string{"svc.deploy", "svc.develop", "svc.observe"}
	for _, path := range []string{"/api/servers/svc/tools", "/api/tools?server_id=svc"} {
		tools := decodeM1Response[apitypes.ToolList](t, f.call(t, "GET", path, "", ""), 200)
		if got := itemIDs(tools.Items, toolID); !slices.Equal(got, want) {
			t.Fatalf("%s = %v, want %v", path, got, want)
		}
		for _, tool := range tools.Items {
			if tool.InputSchema == nil || tool.Enabled == (tool.ID == "svc.deploy") {
				t.Fatalf("%s lost the management view of %+v", path, tool)
			}
		}
	}
	for query, want := range map[string][]string{
		"server_id=svc&enabled=true":  {"svc.develop", "svc.observe"},
		"server_id=svc&enabled=false": {"svc.deploy"},
		"server_id=missing":           {},
	} {
		tools := decodeM1Response[apitypes.ToolList](t, f.call(t, "GET", "/api/tools?"+query, "", ""), 200)
		if got := itemIDs(tools.Items, toolID); !slices.Equal(got, want) || tools.Items == nil {
			t.Fatalf("?%s = %v, want %v", query, got, want)
		}
	}
	for _, value := range []string{"", "1", "yes", "TRUE"} {
		decodeM1Response[apitypes.Error](t, f.call(t, "GET", "/api/tools?enabled="+value, "", ""), 400)
	}
	for _, path := range []string{"/api/servers/missing", "/api/servers/missing/tools"} {
		if e := decodeM1Response[apitypes.Error](t, f.call(t, "GET", path, "", ""), 404); e.Code != "server_not_found" {
			t.Fatalf("%s: %+v", path, e)
		}
	}
}

func TestManagementReadsSettingsAndModelProfiles(t *testing.T) {
	f := newActorFixture(t, false)
	boot := decodeM1Response[apitypes.Bootstrap](t, f.call(t, "GET", "/api/bootstrap", "", ""), 200)

	settings := decodeM1Response[apitypes.SettingsStatus](t, f.call(t, "GET", "/api/settings", "", ""), 200)
	if settings.Settings != boot.Settings || settings.KeyConfigured != boot.KeyConfigured || settings.CredentialsPersistent != boot.CredentialsPersistent {
		t.Fatalf("settings = %+v, bootstrap has %+v key=%v persistent=%v", settings, boot.Settings, boot.KeyConfigured, boot.CredentialsPersistent)
	}
	// The body is a superset of Settings, so it also decodes as the bootstrap type.
	if plain := decodeM1Response[apitypes.Settings](t, f.call(t, "GET", "/api/settings", "", ""), 200); plain != boot.Settings {
		t.Fatalf("settings as Settings = %+v", plain)
	}

	profiles := decodeM1Response[apitypes.ModelProfileList](t, f.call(t, "GET", "/api/model-profiles", "", ""), 200)
	if !slices.Equal(profiles.Items, boot.Profiles) || len(profiles.Items) == 0 {
		t.Fatalf("profiles = %+v, bootstrap has %+v", profiles.Items, boot.Profiles)
	}
	active := slices.IndexFunc(profiles.Items, func(p apitypes.ModelProfile) bool { return p.Active })
	if active < 0 || profiles.ActiveID != profiles.Items[active].ID {
		t.Fatalf("active_id %q does not name the active profile: %+v", profiles.ActiveID, profiles.Items)
	}
}

func TestManagementReadsOneApproval(t *testing.T) {
	f := newApprovalFixture(t, false, adminTestToken)
	id := requireChallenge(t, f.call(t, "POST", "/api/invoke", "", changeBody), "approval_required")

	got := decodeM1Response[apitypes.Approval](t, f.call(t, "GET", "/api/approvals/"+id, adminTestToken, ""), 200)
	if got.ID != id || got.Status != "pending" || got.Action != "svc.change" || got.ServiceID != "svc" {
		t.Fatalf("approval: %+v", got)
	}
	if viaHeader := decodeM1Response[apitypes.Approval](t, localApprovalRequest(f, "GET", "/api/approvals/"+id, ""), 200); viaHeader != got {
		t.Fatalf("header and bearer admins disagree: %+v vs %+v", viaHeader, got)
	}
	decideLocal(t, f, id, "deny")
	if got := decodeM1Response[apitypes.Approval](t, f.call(t, "GET", "/api/approvals/"+id, adminTestToken, ""), 200); got.Status != "denied" {
		t.Fatalf("decided approval: %+v", got)
	}
	if e := decodeM1Response[apitypes.Error](t, f.call(t, "GET", "/api/approvals/apv_missing", adminTestToken, ""), 404); e.Code != "approval_not_found" {
		t.Fatalf("missing approval: %+v", e)
	}
	decodeM1Response[apitypes.Error](t, f.call(t, "GET", "/api/approvals/"+id, "", ""), 403)
}

// requireAdminRead accepts an administrator's read: found or not, and when it
// returns configuration, marked so no cache stores it for another caller.
func requireAdminRead(t *testing.T, got *httptest.ResponseRecorder, path string) {
	t.Helper()
	if got.Code != 200 && got.Code != 404 {
		t.Fatalf("admin GET %s: %d %s", path, got.Code, got.Body)
	}
	if cache := got.Header().Get("Cache-Control"); got.Code == 200 && cache != "no-store" {
		t.Fatalf("admin GET %s: Cache-Control = %q, want no-store", path, cache)
	}
}

// TestManagementReadsRequireAdmin: the read endpoints expose configuration the
// catalog hides, so they are management routes in both modes.
func TestManagementReadsRequireAdmin(t *testing.T) {
	paths := []string{"/api/servers", "/api/servers/svc", "/api/servers/svc/tools", "/api/tools", "/api/settings", "/api/model-profiles", "/api/approvals/apv_missing"}
	t.Run("shared", func(t *testing.T) {
		f := newActorFixture(t, true)
		for _, path := range paths {
			decodeM1Response[apitypes.Error](t, f.call(t, "GET", path, "", ""), 401)
			decodeM1Response[apitypes.Error](t, f.call(t, "GET", path, observerTestToken, ""), 403)
			requireAdminRead(t, f.call(t, "GET", path, adminTestToken, ""), path)
		}
	})
	t.Run("local token", func(t *testing.T) {
		f := newActorFixtureWithOptions(t, false, gateway.Options{LocalAdminToken: adminTestToken})
		for _, path := range paths {
			decodeM1Response[apitypes.Error](t, f.call(t, "GET", path, "", ""), 403)
			requireAdminRead(t, f.call(t, "GET", path, adminTestToken, ""), path)
		}
	})
}

// A catalog call never shows a disabled tool; the management view must.
func TestManagementToolViewIncludesWhatTheCatalogHides(t *testing.T) {
	f := newActorFixture(t, false)
	if err := f.g.EnableTools("svc", nil); err != nil {
		t.Fatal(err)
	}
	if ids := toolIDs(t, f.call(t, "GET", "/api/catalog?actor=developer", "", "").Body.Bytes()); slices.Contains(ids, "svc.deploy") {
		t.Fatalf("catalog shows a disabled tool: %v", ids)
	}
	tools := decodeM1Response[apitypes.ToolList](t, f.call(t, "GET", "/api/servers/svc/tools", "", ""), 200)
	if i := slices.IndexFunc(tools.Items, func(tool apitypes.Tool) bool { return tool.ID == "svc.deploy" }); i < 0 || tools.Items[i].Enabled {
		t.Fatalf("management view: %+v", tools.Items)
	}
}
