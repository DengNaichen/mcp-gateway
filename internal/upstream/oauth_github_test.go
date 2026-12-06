package upstream

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/catalog"
)

type githubTestTransport func(*http.Request) (*http.Response, error)

func (f githubTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestGitHubOAuthUsesRegisteredAppAndAddsChallengedScopes(t *testing.T) {
	t.Run("configured app", func(t *testing.T) {
		t.Setenv(githubOAuthClientIDEnv, "gateway-client")
		t.Setenv(githubOAuthClientKeyEnv, "gateway-secret")
		testGitHubOAuthScopes(t, githubOAuthTokenURL, "gateway-secret")
	})
	t.Run("hosted release app", func(t *testing.T) {
		t.Setenv(githubOAuthClientIDEnv, "")
		t.Setenv(githubOAuthClientKeyEnv, "")
		testGitHubOAuthScopes(t, githubOAuthExchangeURL, "")
	})
}

func testGitHubOAuthScopes(t *testing.T, tokenURL, secret string) {
	t.Helper()
	originalID := hostedGitHubOAuthClientID
	hostedGitHubOAuthClientID = "gateway-client"
	t.Cleanup(func() { hostedGitHubOAuthClientID = originalID })
	server := Server{ID: "github", Kind: "mcp", Transport: "http", Endpoint: catalog.GitHubMCPEndpoint, OAuth: true}
	var tokenScope, redirectURI string
	var refreshes int
	defaultTransport := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = defaultTransport })
	http.DefaultTransport = githubTestTransport(func(req *http.Request) (*http.Response, error) {
		resp := httptest.NewRecorder()
		resp.Header().Set("Content-Type", "application/json")
		var body map[string]any
		switch req.URL.String() {
		case "https://api.githubcopilot.com/.well-known/oauth-protected-resource/mcp/":
			body = map[string]any{
				"resource": server.Endpoint, "authorization_servers": []string{githubOAuthIssuer},
				"scopes_supported": []string{"repo", "gist", "read:org"},
			}
		case "https://github.com/.well-known/oauth-authorization-server/login/oauth":
			body = map[string]any{
				"issuer": githubOAuthIssuer, "authorization_endpoint": githubOAuthIssuer + "/authorize",
				"token_endpoint": githubOAuthIssuer + "/access_token", "registration_endpoint": githubOAuthIssuer + "/register",
				"token_endpoint_auth_methods_supported":          []string{"client_secret_post"},
				"code_challenge_methods_supported":               []string{"S256"},
				"authorization_response_iss_parameter_supported": true,
				"scopes_supported":                               []string{"offline_access"},
			}
		case tokenURL:
			if req.FormValue("client_id") != "gateway-client" || req.FormValue("client_secret") != secret {
				t.Error("token exchange did not use the expected client credentials")
			}
			switch req.FormValue("grant_type") {
			case "authorization_code":
				if req.FormValue("redirect_uri") != redirectURI {
					t.Error("token exchange used a different redirect URI from the browser")
				}
				if req.FormValue("code") != "sample-auth-code" || req.FormValue("code_verifier") == "" {
					t.Error("token exchange did not use the authorization code and PKCE")
				}
			case "refresh_token":
				refreshes++
				if req.FormValue("refresh_token") != "oauth-refresh-token" {
					t.Error("token refresh did not use the stored refresh token")
				}
			default:
				t.Error("unexpected token grant")
			}
			body = map[string]any{"access_token": "oauth-access-token", "refresh_token": "oauth-refresh-token", "scope": tokenScope}
		default:
			if req.URL.Hostname() == "127.0.0.1" {
				return defaultTransport.RoundTrip(req)
			}
			t.Errorf("unexpected OAuth endpoint %s", req.URL.Path)
			resp.WriteHeader(http.StatusNotFound)
			return resp.Result(), nil
		}
		if err := json.NewEncoder(resp).Encode(body); err != nil {
			return nil, err
		}
		return resp.Result(), nil
	})

	var saved string
	config := Config{
		LoadOAuth: func(string) string { return saved },
		SaveOAuth: func(_, value string) error { saved = value; return nil },
	}
	for _, round := range []struct {
		status    int
		challenge string
		want      []string
		grant     string
	}{
		{http.StatusUnauthorized, "", []string{"public_repo", "offline_access"}, "public_repo"},
		{http.StatusForbidden, "read:org", []string{"public_repo", "read:org", "offline_access"}, "public_repo,read:org"},
		{http.StatusForbidden, "read:user", []string{"public_repo", "read:org", "read:user", "offline_access"}, "public_repo,read:org,read:user"},
	} {
		tokenScope = round.grant
		opened := false
		config.OpenBrowser = func(raw string) error {
			opened = true
			u, err := url.Parse(raw)
			if err != nil {
				return err
			}
			q := u.Query()
			got := strings.Fields(q.Get("scope"))
			want := slices.Clone(round.want)
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) || q.Get("client_id") != "gateway-client" || q.Get("code_challenge_method") != "S256" {
				t.Errorf("authorization scopes = %v, want %v, with the registered client and S256", got, want)
			}
			redirectURI = q.Get("redirect_uri")
			cb, err := url.Parse(redirectURI)
			if err != nil {
				return err
			}
			if cb.Hostname() != "127.0.0.1" || cb.Port() == "" {
				t.Error("browser was not sent to a bound loopback callback")
			}
			cb.RawQuery = url.Values{
				"code": {"sample-auth-code"}, "state": {q.Get("state")}, "iss": {githubOAuthIssuer},
			}.Encode()
			retrieved, err := http.Get(cb.String())
			if err != nil {
				return err
			}
			return retrieved.Body.Close()
		}
		service := New(config)
		listens := 0
		service.listenCallback = func(s Server) (*oauthCallback, func(), error) {
			listens++
			return listenOAuthCallback(s)
		}
		cached := saved != ""
		handler, cleanup, err := service.oauthHandlerForServer(t.Context(), server)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(cleanup)
		if cached {
			source, err := handler.TokenSource(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := source.Token(); err != nil {
				t.Fatal(err)
			}
			if listens != 0 || opened {
				t.Fatal("cached token opened a loopback listener or browser")
			}
		}

		challenge := `Bearer resource_metadata="https://api.githubcopilot.com/.well-known/oauth-protected-resource/mcp/"`
		if round.challenge != "" {
			challenge += `, error="insufficient_scope", scope="` + round.challenge + `"`
		}
		req := httptest.NewRequest(http.MethodPost, server.Endpoint, nil)
		resp := &http.Response{StatusCode: round.status, Header: http.Header{"Www-Authenticate": {challenge}}, Body: http.NoBody}
		if err := handler.Authorize(t.Context(), req, resp); err != nil {
			t.Fatal(err)
		}
		if !opened || listens != 1 || saved == "" {
			t.Fatal("consent was skipped or the OAuth session was not saved")
		}
		var persisted oauthSession
		if err := json.Unmarshal([]byte(saved), &persisted); err != nil {
			t.Fatal("saved session was not valid JSON")
		}
		if persisted.Config.ClientSecret != secret {
			t.Fatal("saved session contained unexpected client credentials")
		}
	}

	var persisted oauthSession
	if err := json.Unmarshal([]byte(saved), &persisted); err != nil {
		t.Fatal(err)
	}
	persisted.Token.Expiry = time.Now().Add(-time.Minute)
	expired, err := json.Marshal(persisted)
	if err != nil {
		t.Fatal(err)
	}
	saved = string(expired)
	service := New(config)
	source, err := service.cachedOAuth(oauthSessionKey(server), oauthHTTPClient(server))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.Token(); err != nil || refreshes != 1 {
		t.Fatalf("restored session refreshes = %d, error = %v", refreshes, err)
	}
}

func TestGitHubOAuthClientRejectsForeignTokenEndpoint(t *testing.T) {
	client := &http.Client{Transport: githubOAuthTransport{base: githubTestTransport(func(*http.Request) (*http.Response, error) {
		t.Error("untrusted token request reached the network")
		return nil, io.EOF
	})}}
	req := httptest.NewRequest(http.MethodPost, "https://example.com/access_token", http.NoBody)
	if _, err := client.Transport.RoundTrip(req); err == nil {
		t.Fatal("untrusted token endpoint accepted")
	}
}
