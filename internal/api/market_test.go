package api

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/contractmock"
)

func TestOAuthBrowserSignInAndImportMCP(t *testing.T) {
	t.Setenv("GATEWAY_AUTH_FILE", "")
	authSrv, _ := contractmock.OAuthMCP()
	defer authSrv.Close()

	// Simulate user completing browser login on the redirect callback.
	openBrowserURL := func(rawURL string) error {
		u, err := url.Parse(rawURL)
		if err != nil {
			return err
		}
		q := u.Query()
		redirectURI := q.Get("redirect_uri")
		state := q.Get("state")
		go func() {
			cb := fmt.Sprintf("%s?code=auth-code-xyz&state=%s&iss=%s", redirectURI, url.QueryEscape(state), url.QueryEscape(authSrv.URL))
			resp, err := http.Get(cb)
			if err == nil {
				_ = resp.Body.Close()
			}
		}()
		return nil
	}

	instance, err := Open(t.TempDir(), "http://localhost", Options{OpenBrowser: openBrowserURL})
	if err != nil {
		t.Fatalf("new gateway: %v", err)
	}
	defer instance.Close()

	body := mustJSON(t, apitypes.InstallMarketRequest{
		ID: "custom-saas",
		Server: &apitypes.MarketServer{
			ID:        "custom-saas",
			ServerID:  "custom-saas",
			Title:     "Custom SaaS",
			Publisher: "SaaS",
			Transport: "http",
			Runs:      "远程",
			Endpoint:  authSrv.URL + "/mcp",
			SignIn:    true,
		},
	})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://localhost/api/market/install", bytes.NewReader(body))
	out := httptest.NewRecorder()
	instance.Handler().ServeHTTP(out, req)
	res := decodeM1Response[apitypes.InstallMarketResult](t, out, http.StatusOK)
	events := configEvents(t, instance.Handler())
	requireConfigEvent(t, events, "server", "custom-saas", "create")
	requireConfigEvent(t, events, "oauth", "custom-saas", "update")
	requireConfigEvent(t, events, "tool", "custom-saas.search_pages", "create")
	if res.SyncError != "" || res.ToolCount != 1 || !res.Server.OAuth {
		t.Fatalf("expected 1 imported tool after OAuth flow, got count=%d oauth=%v syncErr=%q", res.ToolCount, res.Server.OAuth, res.SyncError)
	}
	setupReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://localhost/api/setup/status", nil)
	setupOut := httptest.NewRecorder()
	instance.Handler().ServeHTTP(setupOut, setupReq)
	setup := decodeM1Response[apitypes.SetupStatus](t, setupOut, http.StatusOK)
	r := setup.SourceReadiness["custom-saas"]
	if r.Status != apitypes.ReadinessNoOpenTools || r.ToolCount != 1 || r.EnabledTools != 0 ||
		r.Credentials.OAuth == nil || !r.Credentials.OAuth.Authorized || setup.SourceChecks["custom-saas"].Status != "success" {
		t.Fatalf("successful OAuth sync did not verify the source: %+v", r)
	}

}
