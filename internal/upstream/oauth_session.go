package upstream

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
)

var errOAuthExpired = errors.New("OAuth 授权已失效，请重新触发同步以完成浏览器登录")

// Both client registration and tokens belong in the instance's secret store.
// The endpoint hash prevents reusing a service ID from leaking an old session.
type oauthSession struct {
	Config oauth2.Config `json:"config"`
	Token  oauth2.Token  `json:"token"`
}

func oauthSessionKey(s Server) string {
	return fmt.Sprintf("oauth/%s/%x", s.ID, sha256.Sum256([]byte(s.Endpoint)))
}

// HasOAuthSession reports whether a cached or persisted OAuth session exists
// for s's current ID and endpoint.
func (u *Service) HasOAuthSession(s Server) bool {
	if u == nil {
		return false
	}
	key := oauthSessionKey(s)
	u.oauthMu.RLock()
	hasMem := u.oauthTokens[key] != nil
	u.oauthMu.RUnlock()
	if hasMem {
		return true
	}
	return u.loadOAuth != nil && u.loadOAuth(key) != ""
}

func (u *Service) clearOAuth(key string, expected oauth2.TokenSource, check func() bool) error {
	u.oauthMu.Lock()
	defer u.oauthMu.Unlock()
	if u.oauthTokens[key] != expected || check != nil && !check() {
		return nil
	}
	u.invalidateOAuthMCP(key)
	if u.saveOAuth != nil {
		if err := u.saveOAuth(key, ""); err != nil {
			return err
		}
	}
	delete(u.oauthTokens, key)
	return nil
}

// Serialize restoration so concurrent first requests share one refresh source.
// Refresh-token rotation must never race through independent token sources.
func (u *Service) cachedOAuth(key string, client *http.Client) (oauth2.TokenSource, error) {
	u.oauthInitMu.Lock()
	defer u.oauthInitMu.Unlock()
	u.oauthMu.RLock()
	source := u.oauthTokens[key]
	u.oauthMu.RUnlock()
	if source != nil {
		return source, nil
	}
	return u.restoreOAuth(key, client)
}

func (u *Service) restoreOAuth(key string, client *http.Client) (oauth2.TokenSource, error) {
	if u.loadOAuth == nil {
		return nil, nil
	}
	raw := u.loadOAuth(key)
	if raw == "" {
		return nil, nil
	}
	var session oauthSession
	if json.Unmarshal([]byte(raw), &session) != nil || session.Token.AccessToken == "" || session.Config.Endpoint.TokenURL == "" {
		return nil, errors.New("无法读取 OAuth 会话，请重新连接服务")
	}
	u.oauthMu.Lock()
	defer u.oauthMu.Unlock()
	if existing := u.oauthTokens[key]; existing != nil {
		return existing, nil
	}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, client)
	source := &oauthSessionSource{service: u, key: key, config: session.Config, source: session.Config.TokenSource(ctx, &session.Token)}
	source.remember(&session.Token)
	u.oauthTokens[key] = source
	return source, nil
}

func (u *Service) newOAuthSource(key string, cfg *oauth2.Config, token *oauth2.Token, ctx context.Context, check func() bool) (oauth2.TokenSource, error) {
	// The SDK's refresh context has a bounded HTTP client and no login deadline.
	u.oauthMu.Lock()
	defer u.oauthMu.Unlock()
	if check != nil && !check() {
		return nil, errOAuthExpired
	}
	source := &oauthSessionSource{service: u, key: key, config: *cfg, source: cfg.TokenSource(ctx, token)}
	if err := source.save(token); err != nil {
		return nil, err
	}
	u.oauthTokens[key] = source
	u.invalidateOAuthMCP(key)
	return source, nil
}

type oauthSessionSource struct {
	mu      sync.Mutex
	service *Service
	key     string
	config  oauth2.Config
	source  oauth2.TokenSource
	saved   oauthTokenSnapshot
	secrets []string // protected by service.oauthMu
}

type oauthTokenSnapshot struct {
	access, refresh, kind string
	expiry                time.Time
}

func (t oauthTokenSnapshot) matches(token *oauth2.Token) bool {
	return t.access == token.AccessToken && t.refresh == token.RefreshToken &&
		t.kind == token.TokenType && t.expiry.Equal(token.Expiry)
}

func (s *oauthSessionSource) remember(token *oauth2.Token) {
	s.saved = oauthTokenSnapshot{token.AccessToken, token.RefreshToken, token.TokenType, token.Expiry}
	s.secrets = slices.DeleteFunc([]string{token.AccessToken, token.RefreshToken, s.config.ClientSecret}, func(value string) bool {
		return value == ""
	})
}

func (s *oauthSessionSource) save(token *oauth2.Token) error {
	if s.service.saveOAuth != nil {
		raw, err := json.Marshal(oauthSession{Config: s.config, Token: *token})
		if err != nil {
			return errors.New("无法编码 OAuth 会话")
		}
		if err := s.service.saveOAuth(s.key, string(raw)); err != nil {
			return err
		}
	}
	s.remember(token)
	return nil
}

func (s *oauthSessionSource) Token() (*oauth2.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	token, err := s.source.Token()
	if err != nil {
		var retrieve *oauth2.RetrieveError
		if s.saved.refresh == "" || (errors.As(err, &retrieve) && invalidRefreshGrant(retrieve.ErrorCode)) {
			if err := s.service.clearOAuth(s.key, s, nil); err != nil {
				return nil, err
			}
			return nil, errOAuthExpired
		}
		// Token endpoints may echo secrets in error bodies; never expose raw errors.
		return nil, errors.New("OAuth 刷新暂时失败，会话已保留，请稍后重试")
	}
	s.service.oauthMu.Lock()
	defer s.service.oauthMu.Unlock()
	if s.service.oauthTokens[s.key] != s {
		return nil, errOAuthExpired
	}
	if !s.saved.matches(token) {
		if err := s.save(token); err != nil {
			return nil, err
		}
		s.service.invalidateOAuthMCP(s.key)
	}
	return token, nil
}

func invalidRefreshGrant(code string) bool {
	switch code {
	case "invalid_grant", "invalid_client", "bad_refresh_token", "incorrect_client_credentials":
		return true
	default:
		return false
	}
}

func OAuthRedactionSecrets(raw string) []string {
	var session oauthSession
	_ = json.Unmarshal([]byte(raw), &session)
	return []string{session.Token.AccessToken, session.Token.RefreshToken, session.Config.ClientSecret}
}

// forgetOAuth runs under oauthMu after deleting a service's credentials.
func (u *Service) forgetOAuth(serverID string) {
	for key := range u.oauthTokens {
		if strings.HasPrefix(key, "oauth/"+serverID+"/") {
			delete(u.oauthTokens, key)
		}
	}
}

func (u *Service) invalidateOAuthMCP(key string) {
	_, rest, ok := strings.Cut(key, "/")
	if id, _, found := strings.Cut(rest, "/"); ok && found {
		u.remoteSessions.InvalidateAuth(id)
	}
}
