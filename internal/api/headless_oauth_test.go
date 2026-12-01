package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gatewaylab/internal/contracttest"
	"gatewaylab/internal/gateway"
	"gatewaylab/internal/registry"
)

func TestHeadlessOAuthHTTP(t *testing.T) {
	const admin = "headless-oauth-test-admin-token-0123456789"
	t.Setenv("GATEWAY_AUTH_FILE", "")
	peer, _ := contracttest.OAuthMCP()
	defer peer.Close()
	g, services, err := gateway.NewWithOptions(t.TempDir(), "http://localhost", gateway.Options{
		LocalAdminToken: admin,
		OpenBrowser: func(string) error {
			t.Error("headless login opened a browser")
			return errors.New("unexpected browser")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	server := registry.Server{ID: "remote", Name: "Remote", Kind: "mcp", Endpoint: peer.URL + "/mcp", OAuth: true}
	if err := g.SaveServer(server); err != nil {
		t.Fatal(err)
	}
	handler := Handler(g, services)
	post := func(ctx context.Context, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(ctx, http.MethodPost, "http://localhost/api/servers/remote/oauth/"+path, strings.NewReader(body))
		r.Header.Set("X-Gateway-Admin-Token", admin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	for _, body := range []string{`{"private-field":1}`, `{} {"code":"private-code"}`, ""} {
		w := post(t.Context(), "complete", body)
		if w.Code != 400 || strings.Contains(w.Body.String(), "private-") {
			t.Fatalf("unexpected invalid-input response (HTTP %d)", w.Code)
		}
	}
	if w := post(t.Context(), "start", "null"); w.Code != 400 {
		t.Fatal("accepted null start request")
	}
	w := post(t.Context(), "start", "{}")
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("start with empty object: HTTP %d", w.Code)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if w := post(ctx, "start", ""); w.Code != http.StatusRequestTimeout {
		t.Fatalf("cancelled start: HTTP %d", w.Code)
	}

	unavailable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "private-provider-response", http.StatusServiceUnavailable)
	}))
	defer unavailable.Close()
	server.Endpoint = unavailable.URL
	if err := g.SaveServer(server); err != nil {
		t.Fatal(err)
	}
	w = post(t.Context(), "start", "")
	if w.Code != http.StatusBadGateway || strings.Contains(w.Body.String(), "private-") {
		t.Fatalf("upstream failure: HTTP %d", w.Code)
	}
}
