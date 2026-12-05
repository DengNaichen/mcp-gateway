package upstream

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"github.com/DengNaichen/mcp-gateway/internal/catalog"
)

const (
	githubOAuthIssuer       = "https://github.com/login/oauth"
	githubOAuthTokenURL     = githubOAuthIssuer + "/access_token"
	githubOAuthExchangeURL  = "https://mcp-gateway-rho.vercel.app/api/github/oauth/token"
	githubOAuthClientIDEnv  = "GATEWAY_GITHUB_OAUTH_CLIENT_ID"
	githubOAuthClientKeyEnv = "GATEWAY_GITHUB_OAUTH_CLIENT_SECRET"
)

// Configured only by the official Stable build. The client ID is public.
var hostedGitHubOAuthClientID string

func githubOAuthClientCredentials() (*oauthex.ClientCredentials, error) {
	id := strings.TrimSpace(os.Getenv(githubOAuthClientIDEnv))
	secret := strings.TrimSpace(os.Getenv(githubOAuthClientKeyEnv))
	if hostedGitHubOAuthClientID != "" && secret == "" && (id == "" || id == hostedGitHubOAuthClientID) {
		return &oauthex.ClientCredentials{ClientID: hostedGitHubOAuthClientID, Issuer: githubOAuthIssuer}, nil
	}
	if id == "" || secret == "" {
		return nil, errors.New("GitHub OAuth 客户端未配置，请设置 GATEWAY_GITHUB_OAUTH_CLIENT_ID 和 GATEWAY_GITHUB_OAUTH_CLIENT_SECRET 后重启网关")
	}
	return &oauthex.ClientCredentials{
		ClientID:         id,
		Issuer:           githubOAuthIssuer,
		ClientSecretAuth: &oauthex.ClientSecretAuth{ClientSecret: secret},
	}, nil
}

// Only the built-in service can use the instance's GitHub OAuth client secret.
type githubOAuthTransport struct {
	base http.RoundTripper
}

func (t githubOAuthTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme == "https" && r.URL.User == nil {
		switch {
		case r.Method == http.MethodGet && r.URL.Host == "api.githubcopilot.com" &&
			strings.HasPrefix(r.URL.Path, "/.well-known/oauth-protected-resource"):
			return t.base.RoundTrip(r)
		case r.Method == http.MethodGet && r.URL.Host == "github.com" && strings.HasPrefix(r.URL.Path, "/.well-known/"):
			return t.base.RoundTrip(r)
		case r.Method == http.MethodPost && r.URL.String() == githubOAuthTokenURL:
			return t.exchange(r)
		}
	}
	return nil, errors.New("GitHub OAuth 服务发现返回了无效的地址")
}

// Route only token requests for the public release client without a secret.
// A direct OAuth App or a session saved by an older release still uses GitHub.
func (t githubOAuthTransport) exchange(r *http.Request) (*http.Response, error) {
	if hostedGitHubOAuthClientID == "" || r.GetBody == nil {
		return t.base.RoundTrip(r)
	}
	body, err := r.GetBody()
	if err != nil {
		_ = r.Body.Close()
		return nil, err
	}
	const maxFormBytes = 16 << 10
	data, err := io.ReadAll(io.LimitReader(body, maxFormBytes+1))
	_ = body.Close()
	if err != nil {
		_ = r.Body.Close()
		return nil, err
	}
	if len(data) > maxFormBytes {
		return t.base.RoundTrip(r)
	}
	form, err := url.ParseQuery(string(data))
	if err != nil || form.Has("client_secret") {
		return t.base.RoundTrip(r)
	}
	clientID := form.Get("client_id")
	if r.Header.Get("Authorization") != "" {
		id, password, ok := r.BasicAuth()
		if !ok || password != "" || clientID != "" {
			return t.base.RoundTrip(r)
		}
		clientID = id
	}
	if clientID != hostedGitHubOAuthClientID {
		return t.base.RoundTrip(r)
	}

	_ = r.Body.Close()
	form.Set("client_id", clientID)
	hosted, err := http.NewRequestWithContext(r.Context(), http.MethodPost, githubOAuthExchangeURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	hosted.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return t.base.RoundTrip(hosted)
}

func oauthHTTPClient(server Server) *http.Client {
	client := &http.Client{Timeout: 30 * time.Second}
	if catalog.IsBuiltinGitHub(server) {
		client.Transport = githubOAuthTransport{base: http.DefaultTransport}
		client.CheckRedirect = noRedirect
	}
	return client
}

func validateGitHubAuthorizationURL(raw string) error {
	target, err := url.Parse(raw)
	if err != nil || target.User != nil || target.Scheme != "https" || target.Host != "github.com" ||
		target.EscapedPath() != "/login/oauth/authorize" {
		return errors.New("GitHub OAuth 授权地址无效")
	}
	return nil
}

type githubOAuthScopes struct {
	granted    []string
	challenged []string
}

func (s *githubOAuthScopes) prepare(resp *http.Response) error {
	s.challenged = nil
	challenges, err := oauthex.ParseWWWAuthenticate(resp.Header.Values("WWW-Authenticate"))
	if err != nil {
		return err
	}
	for _, c := range challenges {
		if c.Scheme == "bearer" && c.Params["scope"] != "" {
			s.challenged = strings.Fields(c.Params["scope"])
			break
		}
	}
	return nil
}

func (s *githubOAuthScopes) filter(_ []string) []string {
	// Discovery advertises all GitHub scopes. Start with public repository
	// contributions and add only the specific scopes a request needs.
	return slices.Concat([]string{"public_repo"}, s.granted, s.challenged)
}
