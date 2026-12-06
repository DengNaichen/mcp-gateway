package upstream

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"

	"github.com/DengNaichen/mcp-gateway/internal/catalog"
)

// parseBrowserURL only lets OAuth authorization URLs reach the OS opener. The URL
// comes from the remote server's OAuth metadata, so without this a malicious
// server could make the OS open file:// paths or other registered app schemes.
func parseBrowserURL(rawURL string) (*url.URL, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("OAuth 授权地址无效")
	}
	switch u.Scheme {
	case "https":
		return u, nil
	case "http":
		if host := u.Hostname(); host == "localhost" || net.ParseIP(host).IsLoopback() {
			return u, nil
		}
	}
	return nil, fmt.Errorf("OAuth 授权地址必须使用 https（本机地址可用 http）")
}

func defaultOpenBrowserURL(rawURL string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", rawURL) //nolint:gosec // G204: fixed binary; rawURL is the remote OAuth authorization URL, restricted to http(s) by parseBrowserURL
	case "windows":
		// rundll32 hands the URL to the protocol handler without cmd.exe parsing,
		// so characters such as & in the query cannot start another command.
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL) //nolint:gosec // G204: fixed binary; rawURL restricted to http(s) by parseBrowserURL
	default:
		cmd = exec.Command("xdg-open", rawURL) //nolint:gosec // G204: fixed binary; rawURL restricted to http(s) by parseBrowserURL
	}
	cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return strings.EqualFold(name, githubOAuthClientKeyEnv)
	})
	return cmd.Start()
}

// An authorization failure is terminal for this connection. The MCP SDK can
// fall back from server/discover to initialize, but replaying browser OAuth on
// that fallback cannot reuse the already-consumed loopback callback.
type oauthHandler struct {
	*auth.AuthorizationCodeHandler
	mu           sync.Mutex
	err          error
	githubScopes *githubOAuthScopes
	revoke       func() error
	rejectWrite  func() error
	finish       func()
}

func (h *oauthHandler) RejectWrite(status int) error {
	if status == http.StatusUnauthorized && h.rejectWrite != nil {
		return h.rejectWrite()
	}
	return errors.New("upstream authorization rejected")
}

func (h *oauthHandler) Authorize(ctx context.Context, req *http.Request, resp *http.Response) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.err != nil {
		_ = resp.Body.Close()
		return h.err
	}
	if h.revoke != nil && resp.StatusCode == http.StatusUnauthorized {
		_ = resp.Body.Close()
		h.err = h.revoke()
		return h.err
	}
	if h.githubScopes != nil {
		if err := h.githubScopes.prepare(resp); err != nil {
			_ = resp.Body.Close()
			h.err = err
			return err
		}
	}
	if h.finish != nil {
		defer h.finish()
	}
	h.err = h.AuthorizationCodeHandler.Authorize(ctx, req, resp)
	var retrieve *oauth2.RetrieveError
	if h.githubScopes != nil && errors.As(h.err, &retrieve) {
		return errors.New("GitHub OAuth 令牌交换失败")
	}
	return h.err
}

type backgroundOAuthKey struct{}

// WithoutInteractiveOAuth allows cached credentials and refresh tokens but prevents browser prompts.
func WithoutInteractiveOAuth(ctx context.Context) context.Context {
	return context.WithValue(ctx, backgroundOAuthKey{}, true)
}

type oauthBindingKey struct{}
type oauthBinding struct {
	key         string
	source      oauth2.TokenSource
	replacement atomic.Pointer[oauthSessionSource]
}

func (b *oauthBinding) current() oauth2.TokenSource {
	if source := b.replacement.Load(); source != nil {
		return source
	}
	return b.source
}

// Freeze the token source across attempts. Refresh may rotate tokens on this
// source; a concurrent logout or a new login must not change the account used.
func (u *Service) bindOAuth(ctx context.Context, s Server) (context.Context, bool, error) {
	if s.Transport == "stdio" || !s.OAuth || s.Headers["Authorization"] != "" {
		return ctx, false, nil
	}
	key := oauthSessionKey(s)
	source, err := u.cachedOAuth(key, oauthHTTPClient(s))
	if err != nil {
		return ctx, false, err
	}
	interactive := ctx.Value(backgroundOAuthKey{}) == nil && (source == nil || catalog.IsBuiltinGitHub(s))
	return context.WithValue(ctx, oauthBindingKey{}, &oauthBinding{key: key, source: source}), interactive, nil
}
func (u *Service) boundOAuth(ctx context.Context, key string, s Server) (oauth2.TokenSource, error) {
	bound, ok := ctx.Value(oauthBindingKey{}).(*oauthBinding)
	if !ok {
		return u.cachedOAuth(key, oauthHTTPClient(s))
	}
	u.oauthMu.RLock()
	defer u.oauthMu.RUnlock()
	source := bound.current()
	if bound.key != key || u.oauthTokens[key] != source {
		return nil, errOAuthExpired
	}
	return source, nil
}

func (u *Service) oauthHandlerForServer(ctx context.Context, server Server) (auth.OAuthHandler, func(), error) {
	serverID := oauthSessionKey(server)
	generation := u.remoteSessions.Generation(server.ID)
	if configGeneration, ok := ctx.Value(oauthConfigGenerationKey{}).(uint64); ok && generation.Config != configGeneration {
		return nil, nil, context.Canceled
	}
	existing, err := u.boundOAuth(ctx, serverID, server)
	if err != nil {
		return nil, nil, err
	}
	expired := func(source oauth2.TokenSource) error {
		if err := u.clearOAuth(serverID, source, func() bool {
			return u.remoteSessions.Generation(server.ID).Config == generation.Config
		}); err != nil {
			return err
		}
		return errOAuthExpired
	}
	background := ctx.Value(backgroundOAuthKey{}) != nil
	if existing == nil && background {
		return nil, nil, errOAuthExpired
	}
	if existing != nil && (background || !catalog.IsBuiltinGitHub(server)) {
		h, err := newOAuthHandler(server, "http://127.0.0.1/callback", existing, func(context.Context, *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
			return nil, expired(existing)
		}, nil, oauthHTTPClient(server))
		if err == nil {
			h.rejectWrite = func() error { return expired(existing) }
		}
		return h, func() {}, err
	}
	// Compare at persistence time so an in-flight browser exchange cannot
	// restore an authorization after logout or overwrite a newer login.
	expected := existing
	persist := u.oauthSaver(server, func() bool {
		return u.oauthTokens[serverID] == expected && u.remoteSessions.Generation(server.ID) == generation
	})
	save := func(ctx context.Context, cfg *oauth2.Config, tok *oauth2.Token) (oauth2.TokenSource, error) {
		source, err := persist(ctx, cfg, tok)
		if err == nil {
			expected = source
			generation.Auth++
		}
		return source, err
	}
	client := oauthHTTPClient(server)
	redirect := ""
	var fetch auth.AuthorizationCodeFetcher
	cleanup := func() {}
	var lazy *lazyGitHubCallback
	if existing != nil {
		lazy = &lazyGitHubCallback{server: server, publish: u.openBrowser, base: client.Transport, listen: u.listenCallback}
		client.Transport = lazy
		redirect, fetch = pendingGitHubRedirect, lazy.fetch
		saveToken := save
		save = func(ctx context.Context, cfg *oauth2.Config, tok *oauth2.Token) (oauth2.TokenSource, error) {
			cfg.RedirectURL = lazy.callback.url
			return saveToken(ctx, cfg, tok)
		}
	} else {
		cb, stop, err := u.listenCallback(server)
		if err != nil {
			return nil, nil, err
		}
		redirect, fetch, cleanup = cb.url, cb.fetch(u.openBrowser), stop
	}
	h, err := newOAuthHandler(server, redirect, existing, fetch, save, client)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	if lazy != nil {
		h.finish = lazy.close
	}

	if existing != nil {
		h.rejectWrite = func() error { return expired(existing) }
		h.revoke = func() error {
			source, _ := h.TokenSource(context.Background())
			return expired(source)
		}
	}
	return h, cleanup, nil
}

type callbackOutcome struct {
	result *auth.AuthorizationResult
	err    error
}

// A desktop connection can request another round for additional scopes.
type oauthCallback struct {
	url     string
	mu      sync.Mutex
	current *oauthRound
}

type oauthRound struct {
	state     string // set before publishing the authorization URL
	once      sync.Once
	delivered chan struct{}
	out       callbackOutcome
}

func (round *oauthRound) deliver(out callbackOutcome) {
	round.once.Do(func() { round.out = out; close(round.delivered) })
}

var errSaveOAuth = errors.New("无法保存 OAuth 凭据")

type providerError string

func (e providerError) Error() string {
	if e == "" {
		return "OAuth 授权服务返回错误"
	}
	return "OAuth 授权服务返回错误：" + string(e)
}

// Only RFC 6749 authorization endpoint error codes are safe to display.
func authorizationError(code string) providerError {
	switch code {
	case "invalid_request", "unauthorized_client", "access_denied", "unsupported_response_type", "invalid_scope", "server_error", "temporarily_unavailable":
		return providerError(code)
	default:
		return providerError("")
	}
}

func listenOAuthCallback(server Server) (*oauthCallback, func(), error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, nil, fmt.Errorf("listen oauth callback: %w", err)
	}
	cb := &oauthCallback{url: "http://" + ln.Addr().String() + "/callback", current: &oauthRound{delivered: make(chan struct{})}}

	writeCallbackPage := func(w http.ResponseWriter, statusCode int, state oauthCallbackState, errDetail string) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(statusCode)
		_, _ = w.Write(renderOAuthCallbackPage(state, server, errDetail))
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		cb.mu.Lock()
		round := cb.current
		matches := round.state != "" && round.state == q.Get("state")
		cb.mu.Unlock()
		if !matches {
			writeCallbackPage(w, http.StatusBadRequest, oauthCallbackInvalid, "")
			return
		}
		if q.Has("error") || q.Has("error_description") {
			err := authorizationError(q.Get("error"))
			writeCallbackPage(w, http.StatusBadRequest, oauthCallbackError, err.Error())
			round.deliver(callbackOutcome{err: err})
			return
		}
		code := q.Get("code")
		if code == "" {
			writeCallbackPage(w, http.StatusBadRequest, oauthCallbackInvalid, "")
			return
		}
		writeCallbackPage(w, http.StatusOK, oauthCallbackReceived, "")
		round.deliver(callbackOutcome{result: &auth.AuthorizationResult{Code: code, State: q.Get("state"), Iss: q.Get("iss")}})
	})

	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		_ = srv.Serve(ln)
	}()

	var closeOnce sync.Once
	cleanup := func() {
		closeOnce.Do(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := srv.Shutdown(ctx); err != nil {
				_ = srv.Close()
			}
			<-stopped
		})
	}

	return cb, cleanup, nil
}

type oauthTokenSaver func(context.Context, *oauth2.Config, *oauth2.Token) (oauth2.TokenSource, error)

func (cb *oauthCallback) fetch(publish func(string) error) auth.AuthorizationCodeFetcher {
	return func(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
		authURL, err := parseBrowserURL(args.URL)
		if err != nil {
			return nil, err
		}
		state := authURL.Query().Get("state")
		if state == "" {
			return nil, errors.New("OAuth 授权地址缺少 state")
		}
		cb.mu.Lock()
		if cb.current.state != "" {
			cb.current = &oauthRound{delivered: make(chan struct{})}
		}
		round := cb.current
		round.state = state
		cb.mu.Unlock()
		if err := publish(args.URL); err != nil {
			return nil, fmt.Errorf("打开 OAuth 授权页面失败: %w", err)
		}
		select {
		case <-round.delivered:
			out := round.out
			round.out = callbackOutcome{} // Only the SDK needs the authorization code.
			return out.result, out.err
		case <-ctx.Done():
			return nil, fmt.Errorf("等待浏览器 OAuth 登录超时或已取消: %w", ctx.Err())
		}
	}
}

func (u *Service) oauthSaver(server Server, check func() bool) oauthTokenSaver {
	return func(ctx context.Context, cfg *oauth2.Config, tok *oauth2.Token) (oauth2.TokenSource, error) {
		if catalog.IsBuiltinGitHub(server) {
			// GitHub's token response uses a comma-separated scope string.
			if scope, ok := tok.Extra("scope").(string); ok {
				granted := strings.FieldsFunc(scope, func(r rune) bool { return r == ',' || r == ' ' })
				cfg.Scopes = granted
				tok = tok.WithExtra(map[string]any{"scope": strings.Join(granted, " ")})
			}
		}
		// Keep callback plumbing out of the long-lived refresh client.
		ctx = context.WithValue(ctx, oauth2.HTTPClient, oauthHTTPClient(server))
		source, err := u.newOAuthSource(oauthSessionKey(server), cfg, tok, ctx, check)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errSaveOAuth, err)
		}
		return source, nil
	}
}

func newOAuthHandler(server Server, redirect string, initial oauth2.TokenSource, fetch auth.AuthorizationCodeFetcher, save oauthTokenSaver, client *http.Client) (*oauthHandler, error) {
	cfg := &auth.AuthorizationCodeHandlerConfig{
		RedirectURL:              redirect,
		RequestRefreshToken:      true,
		AcceptUnadvertisedIss:    true,
		Client:                   client,
		InitialTokenSource:       initial,
		AuthorizationCodeFetcher: fetch,
		NewTokenSource:           save,
	}
	handler := &oauthHandler{}
	if catalog.IsBuiltinGitHub(server) {
		client, err := githubOAuthClientCredentials()
		if err != nil {
			return nil, err
		}
		handler.githubScopes = &githubOAuthScopes{}
		if session, ok := initial.(*oauthSessionSource); ok {
			handler.githubScopes.granted = session.config.Scopes
		}
		cfg.PreregisteredClient = client
		cfg.ScopeFilter = handler.githubScopes.filter
		cfg.AuthorizationCodeFetcher = func(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
			if err := validateGitHubAuthorizationURL(args.URL); err != nil {
				return nil, err
			}
			return fetch(ctx, args)
		}
	} else {
		cfg.DynamicClientRegistrationConfig = &auth.DynamicClientRegistrationConfig{
			Metadata: &oauthex.ClientRegistrationMetadata{
				ClientName:              "MCP Gateway",
				RedirectURIs:            []string{redirect},
				GrantTypes:              []string{"authorization_code", "refresh_token"},
				ResponseTypes:           []string{"code"},
				TokenEndpointAuthMethod: "none",
			},
		}
	}
	h, err := auth.NewAuthorizationCodeHandler(cfg)
	if err != nil {
		return nil, err
	}
	handler.AuthorizationCodeHandler = h
	return handler, nil
}
