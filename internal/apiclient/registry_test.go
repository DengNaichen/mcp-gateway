package apiclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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
