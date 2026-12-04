package upstream

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/oauthex"
)

const (
	githubOAuthIssuer       = "https://github.com/login/oauth"
	githubOAuthClientIDEnv  = "GATEWAY_GITHUB_OAUTH_CLIENT_ID"
	githubOAuthClientKeyEnv = "GATEWAY_GITHUB_OAUTH_CLIENT_SECRET"
)

func githubOAuthClientCredentials() (*oauthex.ClientCredentials, error) {
	id := strings.TrimSpace(os.Getenv(githubOAuthClientIDEnv))
	secret := strings.TrimSpace(os.Getenv(githubOAuthClientKeyEnv))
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
		case r.Method == http.MethodPost && r.URL.String() == githubOAuthIssuer+"/access_token":
			return t.base.RoundTrip(r)
		}
	}
	return nil, errors.New("GitHub OAuth 服务发现返回了无效的地址")
}

func oauthHTTPClient(server Server) *http.Client {
	client := &http.Client{Timeout: 30 * time.Second}
	if server.IsBuiltinGitHub() {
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
