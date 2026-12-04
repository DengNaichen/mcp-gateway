package upstream

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"gatewaylab/internal/registry"

	"github.com/modelcontextprotocol/go-sdk/auth"
)

type githubTestTransport func(*http.Request) (*http.Response, error)

func (f githubTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestGitHubOAuthUsesRegisteredAppAndAddsChallengedScopes(t *testing.T) {
	t.Setenv(githubOAuthClientIDEnv, "gateway-client")
	t.Setenv(githubOAuthClientKeyEnv, "gateway-secret")
	server := Server{ID: "github", Kind: "mcp", Transport: "http", Endpoint: registry.GitHubMCPEndpoint, OAuth: true}
	var tokenScope string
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
		case githubOAuthIssuer + "/access_token":
			if req.FormValue("client_id") != "gateway-client" || req.FormValue("client_secret") != "gateway-secret" ||
				req.FormValue("code") != "sample-auth-code" || req.FormValue("code_verifier") == "" {
				t.Error("token exchange did not use the registered client and PKCE")
			}
			body = map[string]any{"access_token": "oauth-access-token", "refresh_token": "oauth-refresh-token", "scope": tokenScope}
		default:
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
		service := New(config)
		initial, err := service.cachedOAuth(oauthSessionKey(server), oauthHTTPClient(server))
		if err != nil {
			t.Fatal(err)
		}
		opened := false
		fetch := func(_ context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
			opened = true
			u, err := url.Parse(args.URL)
			if err != nil {
				return nil, err
			}
			q := u.Query()
			got := strings.Fields(q.Get("scope"))
			want := slices.Clone(round.want)
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) || q.Get("client_id") != "gateway-client" || q.Get("code_challenge_method") != "S256" {
				t.Errorf("authorization scopes = %v, want %v, with the registered client and S256", got, want)
			}
			return &auth.AuthorizationResult{Code: "sample-auth-code", State: q.Get("state"), Iss: githubOAuthIssuer}, nil
		}
		handler, err := newOAuthHandler(server, "http://127.0.0.1:9123/callback", initial, fetch, service.oauthSaver(server))
		if err != nil {
			t.Fatal(err)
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
		if !opened || saved == "" {
			t.Fatal("consent was skipped or the OAuth session was not saved")
		}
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
