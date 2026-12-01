package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"gatewaylab/internal/contracttest"
	"gatewaylab/internal/gateway"
	"gatewaylab/internal/market"
)

func TestOAuthBrowserSignInAndImportMCP(t *testing.T) {
	authSrv, _ := contracttest.OAuthMCP()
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

	g, svcs, err := gateway.NewWithOptions(t.TempDir(), "http://127.0.0.1:0", gateway.Options{OpenBrowser: openBrowserURL})
	if err != nil {
		t.Fatalf("new gateway: %v", err)
	}
	defer g.Close()

	res, err := svcs.Market.InstallMarketServer(context.Background(), market.InstallMarketRequest{
		ID: "custom-saas",
		Server: &market.MarketServer{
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
	if err != nil {
		t.Fatalf("install oauth server: %v", err)
	}
	if res.SyncError != "" || res.ToolCount != 1 || !res.Server.OAuth {
		t.Fatalf("expected 1 imported tool after OAuth flow, got count=%d oauth=%v syncErr=%q", res.ToolCount, res.Server.OAuth, res.SyncError)
	}
}
