package apiclient

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func TestClientJSONAndBinaryRequests(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/discover":
			var req apitypes.DiscoverRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatalf("decode discover: %v", err)
			}
			if req.Intent != "list prs" {
				t.Fatalf("unexpected discover request: %+v", req)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"d1","status":"selected","summary":"ok","tools":[{"id":"github.list_prs","server_id":"github","name":"list_prs","description":"list","tags":[],"input_schema":{"type":"object"},"read_only":true}],"duration_ms":42,"prompt_tokens":100}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/market/icon":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write([]byte(`<svg/>`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	client := New(srv.URL, WithTimeout(5*time.Second))
	disc, err := client.Discover(ctx, apitypes.DiscoverRequest{Intent: "list prs"})
	if err != nil || len(disc.Tools) != 1 || disc.Tools[0].ID != "github.list_prs" || disc.Tools[0].InputSchema == nil || disc.PromptTokens != 100 {
		t.Fatalf("Discover unexpected: res=%+v err=%v", disc, err)
	}
	icon, ct, err := client.MarketIcon(ctx, "github", "")
	if err != nil || string(icon) != "<svg/>" || ct != "image/svg+xml" {
		t.Fatalf("MarketIcon unexpected: icon=%q ct=%q err=%v", string(icon), ct, err)
	}
}

func TestRateLimitAndErrorMetadata(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/discover":
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limited","detail":"provider 429","code":"rate_limited","retry_after_seconds":7}`))
		case "/api/settings":
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"error":"upstream failed","retry_after_seconds":3}`))
		case "/api/scopes/rules":
			var rule apitypes.ScopeRule
			if err := json.NewDecoder(r.Body).Decode(&rule); err != nil {
				t.Fatalf("decode rule: %v", err)
			}
			if rule.Grants == nil {
				t.Fatal("expected non-nil empty Grants slice")
			}
			_ = json.NewEncoder(w).Encode(rule)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := New(srv.URL)
	ctx := context.Background()

	_, err := c.Discover(ctx, apitypes.DiscoverRequest{Intent: "x"})
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %v", err)
	}
	if apiErr.Status != http.StatusTooManyRequests || apiErr.RetryAfter != 7*time.Second || apiErr.Code != "rate_limited" || apiErr.Detail != "provider 429" {
		t.Fatalf("unexpected APIError: %+v", apiErr)
	}

	err = c.SaveSettings(ctx, apitypes.Settings{}, "", false)
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusBadGateway || apiErr.RetryAfter != 3*time.Second {
		t.Fatalf("expected fallback RetryAfter from JSON body, got %v", err)
	}

	// Nil Grants must marshal as [] rather than null.
	saved, err := c.SaveScopeRule(ctx, apitypes.ScopeRule{RepoKey: "*"})
	if err != nil || saved.Grants == nil || len(saved.Grants) != 0 {
		t.Fatalf("unexpected SaveScopeRule result: saved=%+v err=%v", saved, err)
	}
}

func TestUnauthorizedErrorFormatting(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	c := New(srv.URL)
	_, err := c.Bootstrap(context.Background())
	if !IsUnauthorized(err) || !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized, got %v", err)
	}
	if !strings.Contains(err.Error(), ErrUnauthorized.Error()) {
		t.Fatalf("expected error message to include ErrUnauthorized text, got %q", err.Error())
	}
}

func TestCatalogServices(t *testing.T) {
	const body = `{"repo_id":"repo-1","repo_key":"repo-1","repo_name":"Repo","scope_status":"verified","etag":"0123456789abcdef0123456789abcdef","services":[{"id":"github","name":"GitHub","description":"Pull requests","access_mode":"rw","tool_count":3}]}`
	want := apitypes.ServiceCatalog{
		RepoID: "repo-1", RepoKey: "repo-1", RepoName: "Repo", ScopeStatus: "verified", ETag: "0123456789abcdef0123456789abcdef",
		Services: []apitypes.ServiceSummary{{ID: "github", Name: "GitHub", Description: "Pull requests", AccessMode: "rw", ToolCount: 3}},
	}
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		if r.URL.Query().Get("agent") == "unknown" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"scope_invalid: unknown agent","code":"scope_invalid"}`))
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	c := New(srv.URL)
	ctx := t.Context()

	for _, tc := range []struct {
		name         string
		call         func() (apitypes.ServiceCatalog, error)
		query, scope string
	}{
		{"defaults", func() (apitypes.ServiceCatalog, error) { return c.CatalogServices(ctx, false) }, "", ""},
		{"include demo", func() (apitypes.ServiceCatalog, error) { return c.CatalogServices(ctx, true) }, "include_demo=true", ""},
		{"scope token", func() (apitypes.ServiceCatalog, error) {
			return c.CatalogServicesWithScope(ctx, "codex", "signed-token", false)
		}, "agent=codex", "signed-token"},
		{"scope token with demo", func() (apitypes.ServiceCatalog, error) {
			return c.CatalogServicesWithScope(ctx, "codex", "signed-token", true)
		}, "agent=codex&include_demo=true", "signed-token"},
		{"scope token without agent", func() (apitypes.ServiceCatalog, error) {
			return c.CatalogServicesWithScope(ctx, "", "signed-token", false)
		}, "", "signed-token"},
		{"no scope token", func() (apitypes.ServiceCatalog, error) { return c.CatalogServicesWithScope(ctx, "codex", "", false) }, "agent=codex", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := tc.call()
			if err != nil || out.ETag != want.ETag || out.RepoKey != want.RepoKey || out.ScopeStatus != want.ScopeStatus || len(out.Services) != 1 || out.Services[0] != want.Services[0] {
				t.Fatalf("result: %+v, %v", out, err)
			}
			if got.Method != http.MethodGet || got.URL.Path != "/api/catalog/services" || got.URL.RawQuery != tc.query {
				t.Fatalf("request: %s %s", got.Method, got.URL)
			}
			if _, sent := got.Header["X-Gateway-Scope"]; got.Header.Get("X-Gateway-Scope") != tc.scope || sent != (tc.scope != "") {
				t.Fatalf("X-Gateway-Scope: %q", got.Header["X-Gateway-Scope"])
			}
		})
	}

	_, err := c.CatalogServicesWithScope(ctx, "unknown", "signed-token", false)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusForbidden || apiErr.Code != "scope_invalid" {
		t.Fatalf("expected scope_invalid, got %v", err)
	}
}

func TestCatalogServicesScopeTokenStaysAtGateway(t *testing.T) {
	redirected := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("scoped request followed an HTTP redirect")
	}))
	t.Cleanup(redirected.Close)
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, redirected.URL, http.StatusFound)
	}))
	t.Cleanup(gateway.Close)

	_, err := New(gateway.URL).CatalogServicesWithScope(t.Context(), "codex", "signed-token", false)
	var redirect *APIError
	if !errors.As(err, &redirect) || redirect.Status != http.StatusFound {
		t.Fatalf("expected redirect response at original gateway, got %v", err)
	}
}

func TestBootstrapConditional(t *testing.T) {
	const firstETag = `"first"`
	const secondETag = `"second"`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/bootstrap" {
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		switch r.Header.Get("If-None-Match") {
		case "":
			w.Header().Set("ETag", firstETag)
			_, _ = w.Write([]byte(`{"mcp_url":"http://localhost/first"}`))
		case firstETag:
			w.Header().Set("ETag", firstETag)
			w.WriteHeader(http.StatusNotModified)
		case `"stale"`:
			w.Header().Set("ETag", secondETag)
			_, _ = w.Write([]byte(`{"mcp_url":"http://localhost/second"}`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer srv.Close()
	c := New(srv.URL)
	boot, tag, err := c.BootstrapConditional(t.Context(), "")
	if err != nil || boot == nil || boot.MCPURL != "http://localhost/first" || tag != firstETag {
		t.Fatalf("initial request: %+v, %q, %v", boot, tag, err)
	}
	boot, tag, err = c.BootstrapConditional(t.Context(), tag)
	if err != nil || boot != nil || tag != firstETag {
		t.Fatalf("conditional hit: %+v, %q, %v", boot, tag, err)
	}
	boot, tag, err = c.BootstrapConditional(t.Context(), `"stale"`)
	if err != nil || boot == nil || boot.MCPURL != "http://localhost/second" || tag != secondETag {
		t.Fatalf("conditional miss: %+v, %q, %v", boot, tag, err)
	}
	boot, _, err = c.BootstrapConditional(t.Context(), secondETag)
	if !IsUnauthorized(err) || boot != nil {
		t.Fatalf("unexpected auth result: %+v, %v", boot, err)
	}
}
