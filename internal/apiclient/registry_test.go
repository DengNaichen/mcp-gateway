package apiclient

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gatewaylab/internal/apitypes"
)

func TestManagementReadClient(t *testing.T) {
	seen := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.RequestURI()
		seen[key] = true
		switch key {
		case "GET /api/servers":
			_, _ = w.Write([]byte(`{"items":[{"id":"svc","name":"Service","kind":"http"}]}`))
		case "GET /api/servers/a%2Fb":
			_, _ = w.Write([]byte(`{"id":"a/b","name":"Slash"}`))
		case "GET /api/servers/svc/tools", "GET /api/tools", "GET /api/tools?enabled=false&server_id=svc":
			_, _ = w.Write([]byte(`{"items":[{"id":"svc.read","server_id":"svc","enabled":false}]}`))
		case "GET /api/settings":
			_, _ = w.Write([]byte(`{"base_url":"https://model.example/v1","model":"m","max_tools":4,"timeout_seconds":45,"key_configured":true,"credentials_persistent":false}`))
		case "GET /api/model-profiles":
			_, _ = w.Write([]byte(`{"items":[{"id":"default","active":true}],"active_id":"default"}`))
		case "GET /api/approvals/apv_1":
			_, _ = w.Write([]byte(`{"id":"apv_1","status":"pending"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"missing","code":"server_not_found"}`))
		}
	}))
	defer srv.Close()
	c, ctx := New(srv.URL), context.Background()

	servers, err := c.ListServers(ctx)
	if err != nil || len(servers) != 1 || servers[0].ID != "svc" {
		t.Fatalf("ListServers: %+v %v", servers, err)
	}
	if s, err := c.GetServer(ctx, "a/b"); err != nil || s.ID != "a/b" {
		t.Fatalf("GetServer: %+v %v", s, err)
	}
	disabled := false
	for name, list := range map[string]func() ([]apitypes.Tool, error){
		"ListServerTools": func() ([]apitypes.Tool, error) { return c.ListServerTools(ctx, "svc") },
		"ListTools":       func() ([]apitypes.Tool, error) { return c.ListTools(ctx, apitypes.ToolFilter{}) },
		"ListTools filtered": func() ([]apitypes.Tool, error) {
			return c.ListTools(ctx, apitypes.ToolFilter{ServerID: "svc", Enabled: &disabled})
		},
	} {
		if tools, err := list(); err != nil || len(tools) != 1 || tools[0].ID != "svc.read" {
			t.Fatalf("%s: %+v %v", name, tools, err)
		}
	}
	if s, err := c.GetSettings(ctx); err != nil || s.Model != "m" || !s.KeyConfigured {
		t.Fatalf("GetSettings: %+v %v", s, err)
	}
	if p, err := c.ListModelProfiles(ctx); err != nil || p.ActiveID != "default" || len(p.Items) != 1 {
		t.Fatalf("ListModelProfiles: %+v %v", p, err)
	}
	if a, err := c.GetApproval(ctx, "apv_1"); err != nil || a.ID != "apv_1" {
		t.Fatalf("GetApproval: %+v %v", a, err)
	}
	var apiErr *APIError
	if _, err := c.GetServer(ctx, "missing"); !errors.As(err, &apiErr) || apiErr.Status != 404 || apiErr.Code != "server_not_found" {
		t.Fatalf("missing server: %v", err)
	}
	if len(seen) != 9 {
		t.Fatalf("unexpected requests: %v", seen)
	}
}

// A patch sends only the fields that are set: an unset field must not reach
// the gateway as a zero value, and an explicitly empty map must.
func TestPatchClientSendsOnlySetFields(t *testing.T) {
	bodies := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies[r.Method+" "+r.URL.Path] = string(raw)
		_, _ = w.Write([]byte(`{"id":"saved"}`))
	}))
	defer srv.Close()
	c, ctx := New(srv.URL), context.Background()

	disabled, cleared := false, map[string]string{}
	if s, err := c.PatchServer(ctx, "svc", apitypes.PatchServerRequest{Enabled: &disabled}); err != nil || s.ID != "saved" {
		t.Fatalf("PatchServer: %+v %v", s, err)
	}
	if _, err := c.PatchServer(ctx, "clear", apitypes.PatchServerRequest{Headers: &cleared}); err != nil {
		t.Fatal(err)
	}
	actors := []string{"developer"}
	if tool, err := c.PatchTool(ctx, "svc.read", apitypes.PatchToolRequest{Enabled: &disabled, Actors: &actors}); err != nil || tool.ID != "saved" {
		t.Fatalf("PatchTool: %+v %v", tool, err)
	}
	if err := c.DeleteTool(ctx, "svc.read"); err != nil {
		t.Fatal(err)
	}
	profile := apitypes.SaveModelProfileRequest{ModelProfile: apitypes.ModelProfile{ID: "spare", Model: "m"}, SkipPing: true, KeepActive: true}
	if _, err := c.SaveModelProfileRequest(ctx, profile); err != nil {
		t.Fatal(err)
	}
	if got := bodies["PUT /api/model-profiles"]; !strings.Contains(got, `"skip_ping":true`) || !strings.Contains(got, `"keep_active":true`) {
		t.Fatalf("profile flags were not sent: %s", got)
	}
	if _, err := c.SaveModelProfile(ctx, apitypes.ModelProfile{ID: "spare", Model: "m"}, "", false); err != nil {
		t.Fatal(err)
	}
	for request, want := range map[string]string{
		"PATCH /api/servers/svc":     `{"enabled":false}`,
		"PATCH /api/servers/clear":   `{"headers":{}}`,
		"PATCH /api/tools/svc.read":  `{"enabled":false,"actors":["developer"]}`,
		"DELETE /api/tools/svc.read": ``,
		// The plain save keeps its wire form: neither flag appears.
		"PUT /api/model-profiles": `{"id":"spare","base_url":"","model":"m","max_tools":0,"timeout_seconds":0,"active":false,"key_configured":false}`,
	} {
		if got := bodies[request]; got != want {
			t.Errorf("%s sent %s, want %s", request, got, want)
		}
	}
}
