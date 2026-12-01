package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"gatewaylab/internal/apiclient"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/buildinfo"
)

// TestManagementClientAgainstRealBackend drives the management surface a CLI
// uses through apiclient against the real backend, authenticated only by a
// bearer local admin token. internal/api and internal/apiclient may not import
// each other, so this is where their agreement on paths, bodies and response
// types is checked end to end.
func TestManagementClientAgainstRealBackend(t *testing.T) {
	const token = "e2e-local-admin-token"
	t.Setenv("GATEWAY_AUTH_FILE", "")
	t.Setenv("GATEWAY_CREDENTIAL_STORE", "memory")
	t.Setenv("GATEWAY_EXECUTION_MODE", "")
	t.Setenv(adminTokenEnv, token)
	t.Setenv(buildinfo.EnvironmentKey(adminTokenEnv), token)
	instance, err := openGateway(t.TempDir(), "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.Close() })
	srv := httptest.NewServer(instance.Handler())
	t.Cleanup(srv.Close)
	ctx := context.Background()
	admin := apiclient.New(srv.URL, apiclient.WithToken(token))
	anonymous := apiclient.New(srv.URL)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	apiError := func(err error, status int, code string) {
		t.Helper()
		var apiErr *apiclient.APIError
		if !errors.As(err, &apiErr) || apiErr.Status != status || apiErr.Code != code {
			t.Fatalf("got %v, want HTTP %d %s", err, status, code)
		}
	}

	// Identity: health needs no credential; auth/me tells the two callers apart.
	health, err := anonymous.Health(ctx)
	if err != nil || health.Status != "ok" || health.InstanceID == "" {
		t.Fatalf("health: %+v %v", health, err)
	}
	if me, err := anonymous.AuthMe(ctx); err != nil || me.Admin || !me.LocalAdminRequired {
		t.Fatalf("anonymous identity: %+v %v", me, err)
	}
	if me, err := admin.AuthMe(ctx); err != nil || !me.Admin || !me.Authenticated || !me.LocalAdminRequired {
		t.Fatalf("admin identity: %+v %v", me, err)
	}
	_, err = anonymous.ListServers(ctx)
	apiError(err, http.StatusForbidden, "")

	// Servers: create, read, patch one field, and keep the saved credential.
	source := apitypes.Server{ID: "api", Name: "API", Kind: "http", Endpoint: "http://127.0.0.1:1", Enabled: true,
		Headers: map[string]string{"Authorization": "Bearer ${API_TOKEN}"}, RedactFields: []string{"secret"}}
	_, err = admin.SaveServer(ctx, source)
	must(err)
	must(admin.SaveServerCredentials(ctx, "api", map[string]string{"API_TOKEN": "s3cret"}))
	servers, err := admin.ListServers(ctx)
	must(err)
	if !slices.ContainsFunc(servers, func(s apitypes.Server) bool { return s.ID == "api" }) {
		t.Fatalf("ListServers: %+v", servers)
	}
	disabled, enabled := false, true
	patched, err := admin.PatchServer(ctx, "api", apitypes.PatchServerRequest{Enabled: &disabled})
	must(err)
	if patched.Enabled || patched.Headers["Authorization"] != source.Headers["Authorization"] || !slices.Equal(patched.RedactFields, source.RedactFields) {
		t.Fatalf("PatchServer dropped fields: %+v", patched)
	}
	if got, err := admin.GetServer(ctx, "api"); err != nil || got.Enabled || len(got.Headers) != 1 {
		t.Fatalf("GetServer: %+v %v", got, err)
	}
	creds, err := admin.ServerCredentials(ctx, "api")
	must(err)
	if len(creds.Credentials) != 1 || !creds.Credentials[0].Saved {
		t.Fatalf("PatchServer deleted the saved credential: %+v", creds)
	}
	_, err = admin.PatchServer(ctx, "api", apitypes.PatchServerRequest{Enabled: &enabled})
	must(err)
	_, err = admin.GetServer(ctx, "missing")
	apiError(err, http.StatusNotFound, "server_not_found")

	// Tools: create two, toggle one, delete the other.
	for _, name := range []string{"read", "write"} {
		_, err := admin.SaveTool(ctx, apitypes.Tool{ID: "api." + name, ServerID: "api", Name: name, Description: name + " records", Enabled: true,
			Actors: []string{"developer"}, Tags: []string{}, Method: "POST", Path: "/" + name, InputSchema: map[string]any{"type": "object"}})
		must(err)
	}
	tool, err := admin.PatchTool(ctx, "api.read", apitypes.PatchToolRequest{Enabled: &disabled})
	must(err)
	if tool.Enabled || tool.Description != "read records" || tool.InputSchema == nil {
		t.Fatalf("PatchTool: %+v", tool)
	}
	off, err := admin.ListTools(ctx, apitypes.ToolFilter{ServerID: "api", Enabled: &disabled})
	must(err)
	if len(off) != 1 || off[0].ID != "api.read" {
		t.Fatalf("ListTools disabled: %+v", off)
	}
	must(admin.DeleteTool(ctx, "api.read"))
	apiError(admin.DeleteTool(ctx, "api.read"), http.StatusNotFound, "tool_not_found")
	left, err := admin.ListServerTools(ctx, "api")
	must(err)
	if len(left) != 1 || left[0].ID != "api.write" || !left[0].Enabled {
		t.Fatalf("ListServerTools: %+v", left)
	}

	// Model: read settings and profiles, add a spare profile offline.
	before, err := admin.GetSettings(ctx)
	must(err)
	spare, err := admin.SaveModelProfileRequest(ctx, apitypes.SaveModelProfileRequest{
		ModelProfile: apitypes.ModelProfile{ID: "spare", BaseURL: "http://127.0.0.1:1/v1", Model: "offline", MaxTools: 4, TimeoutSeconds: 30},
		SkipPing:     true, KeepActive: true,
	})
	must(err)
	profiles, err := admin.ListModelProfiles(ctx)
	must(err)
	after, err := admin.GetSettings(ctx)
	must(err)
	if spare.Active || profiles.ActiveID == "spare" || profiles.ActiveID == "" || len(profiles.Items) < 2 || after != before {
		t.Fatalf("offline spare profile: %+v profiles=%+v settings=%+v", spare, profiles, after)
	}

	// Approvals: a 202 challenge, read and decided with the bearer token alone.
	_, err = admin.SavePolicyRule(ctx, apitypes.PolicyRule{Effect: "approve", Enabled: true, RepoKey: "*", ServiceID: "api", Access: "rw"})
	must(err)
	invoke := apitypes.InvokeRequest{ToolID: "api.write", Arguments: map[string]any{}, Actor: "developer"}
	out, err := anonymous.InvokeWithOptions(ctx, invoke, apiclient.WithAgent("gatewayctl"))
	must(err)
	challenge, pending := apiclient.PendingApproval(out)
	if !pending || challenge.ApprovalID == "" || out.Status != "approval_required" {
		t.Fatalf("approval challenge: %+v", out)
	}
	if got, err := admin.GetApproval(ctx, challenge.ApprovalID); err != nil || got.Status != "pending" || got.Action != "api.write" {
		t.Fatalf("GetApproval: %+v %v", got, err)
	}
	if listed, err := admin.Approvals(ctx, "pending", 10); err != nil || len(listed) != 1 || listed[0].ID != challenge.ApprovalID {
		t.Fatalf("Approvals: %+v %v", listed, err)
	}
	if got, err := admin.Deny(ctx, challenge.ApprovalID, apitypes.ApprovalDecisionRequest{}); err != nil || got.Status != "denied" {
		t.Fatalf("Deny: %+v %v", got, err)
	}
	_, err = admin.GetApproval(ctx, "apv_missing")
	apiError(err, http.StatusNotFound, "approval_not_found")

	// Events: filter by approval, read one, then follow from its cursor.
	page, err := admin.QueryEvents(ctx, apitypes.EventFilter{ApprovalID: challenge.ApprovalID, Kind: "invoke"})
	must(err)
	if len(page.Items) != 1 || page.Items[0].Status != "pending" {
		t.Fatalf("events of the approval: %+v", page.Items)
	}
	event, err := admin.GetEvent(ctx, page.Items[0].ID)
	must(err)
	if event.ID != page.Items[0].ID || len(event.Detail) == 0 || event.ApprovalID != challenge.ApprovalID {
		t.Fatalf("GetEvent: %+v", event)
	}
	newest, err := admin.QueryEvents(ctx, apitypes.EventFilter{Limit: 1})
	must(err)
	follow, err := admin.QueryEvents(ctx, apitypes.EventFilter{After: apiclient.EventCursor(newest.Items[0])})
	must(err)
	if len(follow.Items) != 0 || follow.NextCursor == "" {
		t.Fatalf("follow from the newest event: %+v", follow)
	}
	_, err = anonymous.InvokeWithOptions(ctx, apitypes.InvokeRequest{ToolID: "api.missing", Arguments: map[string]any{}})
	apiError(err, http.StatusNotFound, "")
	follow, err = admin.QueryEvents(ctx, apitypes.EventFilter{After: follow.NextCursor})
	must(err)
	if len(follow.Items) != 1 || follow.Items[0].Title != "api.missing" {
		t.Fatalf("follower missed the new event: %+v", follow.Items)
	}

	// An ID that looks like a route or like path navigation still addresses
	// its own resource.
	for _, id := range []string{"query", ""} {
		if got, err := admin.GetEvent(ctx, id); !errors.Is(err, apiclient.ErrInvalidEventID) {
			t.Fatalf("GetEvent(%q) = %+v, %v", id, got, err)
		}
	}
	for _, id := range []string{".", ".."} {
		_, err := admin.SaveServer(ctx, apitypes.Server{ID: id, Name: "Dots", Kind: "http", Endpoint: "https://dots.example.com", Enabled: true})
		must(err)
		if got, err := admin.GetServer(ctx, id); err != nil || got.ID != id {
			t.Fatalf("GetServer(%q) = %+v, %v", id, got, err)
		}
		if got, err := admin.PatchServer(ctx, id, apitypes.PatchServerRequest{Enabled: &disabled}); err != nil || got.ID != id || got.Enabled {
			t.Fatalf("PatchServer(%q) = %+v, %v", id, got, err)
		}
		if tools, err := admin.ListServerTools(ctx, id); err != nil || len(tools) != 0 {
			t.Fatalf("ListServerTools(%q) = %+v, %v", id, tools, err)
		}
		must(admin.DeleteServer(ctx, id))
		apiError(admin.DeleteServer(ctx, id), http.StatusNotFound, "server_not_found")
	}

	// Deleting the server is no longer a silent success the second time.
	must(admin.DeleteServer(ctx, "api"))
	apiError(admin.DeleteServer(ctx, "api"), http.StatusNotFound, "server_not_found")
}
