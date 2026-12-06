package upstream

import (
	"os"
	"sync"
	"time"

	"golang.org/x/oauth2"
)

type Config struct {
	// StatelessStdioRead may attest that a read can be repeated in a replacement process.
	StatelessStdioRead func(Server, Tool) bool
	BeforeOAuthStart   func(serverID string) error

	OAuthSessionTTL time.Duration
	LookupEnv       func(string, string) string
	LookupSecret    func(string, string) string
	OpenBrowser     func(string) error
	LoadOAuth       func(string) string
	SaveOAuth       func(string, string) error
}
type Service struct {
	statelessStdioRead func(Server, Tool) bool
	closed             bool // protected by sessionMu
	startupTimeout     time.Duration
	beforeOAuthStart   func(string) error

	attemptsMu     sync.Mutex
	attempts       map[string]*oauthAttempt // keyed by server ID
	attemptsClosed bool
	attemptTTL     time.Duration
	lookupEnv      func(string, string) string
	lookupSecret   func(string, string) string
	openBrowser    func(string) error
	loadOAuth      func(string) string
	saveOAuth      func(string, string) error
	sessionMu      sync.Mutex
	sessions       map[string]*stdioSession
	oauthInitMu    sync.Mutex
	oauthMu        sync.RWMutex
	oauthTokens    map[string]oauth2.TokenSource
}

func New(config Config) *Service {
	if config.LookupEnv == nil {
		config.LookupEnv = func(_ string, key string) string { return os.Getenv(key) }
	}
	if config.OpenBrowser == nil {
		config.OpenBrowser = defaultOpenBrowserURL
	}
	if config.OAuthSessionTTL <= 0 {
		config.OAuthSessionTTL = 5 * time.Minute
	}
	return &Service{
		statelessStdioRead: config.StatelessStdioRead,
		startupTimeout:     8 * time.Second,
		beforeOAuthStart:   config.BeforeOAuthStart,

		lookupEnv:    config.LookupEnv,
		lookupSecret: config.LookupSecret,
		openBrowser:  config.OpenBrowser,
		loadOAuth:    config.LoadOAuth,
		saveOAuth:    config.SaveOAuth,
		sessions:     make(map[string]*stdioSession),
		oauthTokens:  make(map[string]oauth2.TokenSource),
		attempts:     make(map[string]*oauthAttempt),
		attemptTTL:   config.OAuthSessionTTL,
	}
}
func (u *Service) serverLookup(s Server) func(string) string {
	if s.Kind == "cli" {
		return func(key string) string {
			if u.lookupSecret == nil {
				return ""
			}
			return u.lookupSecret(s.ID, key)
		}
	}
	return func(key string) string { return u.lookupEnv(s.ID, key) }
}

// TokenSecrets snapshots token sources under their owner lock, then resolves
// them without holding it. Callers use these values only for error redaction.
func (u *Service) TokenSecrets() []string {
	u.oauthMu.RLock()
	sources := make([]oauth2.TokenSource, 0, len(u.oauthTokens))
	for _, ts := range u.oauthTokens {
		sources = append(sources, ts)
	}
	u.oauthMu.RUnlock()
	secrets := []string{}
	for _, ts := range sources {
		if session, ok := ts.(*oauthSessionSource); ok {
			secrets = append(secrets, session.secrets()...)
			continue
		}
		if tok, err := ts.Token(); err == nil && tok != nil && tok.AccessToken != "" {
			secrets = append(secrets, tok.AccessToken)
		}
	}
	return secrets
}
