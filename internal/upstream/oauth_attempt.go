package upstream

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/oauth2"

	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/catalog"
	"github.com/DengNaichen/mcp-gateway/internal/remote"
)

type OAuthStartResult struct {
	SessionID        string
	ServerID         string
	AuthorizationURL string
	RedirectURL      string
	ExpiresAt        time.Time
	ExpiresIn        int
}

type OAuthCompleteInput struct {
	CallbackURL string
	Code        string
	State       string
	Iss         string
}

type oauthAttempt struct {
	id        string
	expires   time.Time
	ctx       context.Context
	cancel    context.CancelFunc
	redirect  string
	round     *oauthRound
	published chan string
	done      chan struct{}
	err       error // published by closing done, after the listener has stopped
}

func (u *Service) StartOAuth(ctx context.Context, server Server) (OAuthStartResult, error) {
	wait, err := u.RegisterOAuth(ctx, server)
	if err != nil {
		return OAuthStartResult{}, err
	}
	return wait()
}

// RegisterOAuth binds the attempt to this server while the caller still owns
// its configuration snapshot. The returned function waits for discovery.
func (u *Service) RegisterOAuth(ctx context.Context, s Server) (func() (OAuthStartResult, error), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.Kind != "mcp" || (s.Transport != "http" && s.Transport != "") || !s.OAuth {
		return nil, fault.New(fault.Invalid, "此服务必须启用 HTTP MCP 和 OAuth", nil)
	}
	if err := registry.ValidateURL(s.Endpoint); err != nil {
		return nil, fault.New(fault.Invalid, "HTTP MCP 端点无效", nil)
	}
	for name, value := range s.Headers {
		if strings.EqualFold(name, "Authorization") && value != "" {
			return nil, fault.New(fault.Invalid, "OAuth 登录与已配置的 Authorization 请求头冲突", nil)
		}
	}
	if err := remote.CheckEnvironment(s, u.serverLookup(s)); err != nil {
		return nil, fault.New(fault.Invalid, "上游服务缺少所需的环境变量", nil)
	}
	if catalog.IsBuiltinGitHub(s) {
		if _, err := githubOAuthClientCredentials(); err != nil {
			return nil, fault.New(fault.Invalid, err.Error(), nil)
		}
	}
	a, err := u.beginOAuth(s)
	if err != nil {
		return nil, err
	}
	return func() (OAuthStartResult, error) { return u.waitOAuth(ctx, s.ID, a) }, nil
}

func (u *Service) waitOAuth(ctx context.Context, id string, a *oauthAttempt) (OAuthStartResult, error) {
	var out OAuthStartResult
	discovery := time.NewTimer(15 * time.Second)
	defer discovery.Stop()
	select {
	case raw := <-a.published:
		remaining := time.Until(a.expires)
		if remaining <= 0 {
			u.removeAttempt(id, a)
			return out, fault.New(fault.Invalid, "OAuth 会话已过期", nil)
		}
		u.attemptsMu.Lock()
		defer u.attemptsMu.Unlock()
		if u.attempts[id] != a || a.ctx.Err() != nil || u.attemptsClosed {
			return out, fault.New(fault.NotFound, "未找到有效的 OAuth 会话", nil)
		}
		if u.beforeOAuthStart != nil {
			if err := u.beforeOAuthStart(id); err != nil {
				a.cancel()
				return out, err
			}
		}
		a.id = rand.Text()
		return OAuthStartResult{
			SessionID: a.id, ServerID: id,
			AuthorizationURL: raw, RedirectURL: a.redirect,
			ExpiresAt: a.expires, ExpiresIn: int(math.Ceil(remaining.Seconds())),
		}, nil
	case <-a.done:
		u.removeAttempt(id, a)
		return out, a.err
	case <-discovery.C:
		u.removeAttempt(id, a)
		slog.Warn("OAuth discovery timed out", "server", id)
		return out, fault.New(fault.Upstream, "上游 OAuth 服务发现超时", nil)
	case <-ctx.Done():
		u.removeAttempt(id, a)
		return out, ctx.Err()
	}
}

func (u *Service) beginOAuth(s Server) (*oauthAttempt, error) {
	u.attemptsMu.Lock()
	defer u.attemptsMu.Unlock()
	if u.attemptsClosed {
		return nil, fault.New(fault.Unavailable, "网关正在关闭", nil)
	}
	cb, cleanup, err := listenOAuthCallback(s)
	if err != nil {
		return nil, fault.New(fault.Internal, "无法监听 OAuth 回调", nil)
	}
	// The request that starts login ends as soon as it receives the URL.
	ctx, cancel := context.WithTimeout(context.Background(), u.attemptTTL)
	expires, _ := ctx.Deadline()
	a := &oauthAttempt{expires: expires.UTC(), ctx: ctx, cancel: cancel, redirect: cb.url, round: cb.current, published: make(chan string), done: make(chan struct{})}
	previous := u.attempts[s.ID]
	if previous != nil {
		previous.cancel()
	}
	u.attempts[s.ID] = a
	context.AfterFunc(ctx, func() { u.removeAttempt(s.ID, a) })
	go func() {
		defer close(a.done)
		defer cleanup()
		// A replacement may write the same credential. Only this server waits
		// for its old worker, outside both the registry and attempts locks.
		if previous != nil {
			<-previous.done
		}
		a.err = u.runOAuth(ctx, s, cb, a.published)
	}()
	return a, nil
}

func (u *Service) runOAuth(ctx context.Context, s Server, cb *oauthCallback, ready chan<- string) error {
	published := false
	publish := func(raw string) error {
		if published {
			return errors.New("OAuth server requested authorization again")
		}
		select {
		case ready <- raw:
			published = true
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	save := u.oauthSaver(s, nil)
	handler, err := newOAuthHandler(s, cb.url, nil, cb.fetch(publish), func(saveCtx context.Context, cfg *oauth2.Config, tok *oauth2.Token) (oauth2.TokenSource, error) {
		// Logout and configuration edits revoke this writer under the same
		// lock. They need only wait for a credential write already in progress.
		u.attemptsMu.Lock()
		defer u.attemptsMu.Unlock()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return save(saveCtx, cfg, tok)
	}, oauthHTTPClient(s))
	if err != nil {
		return fault.New(fault.Internal, "无法初始化 OAuth", nil)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "gateway-lab", Version: "0.0.1"}, nil)
	session, err := remote.ConnectMCP(ctx, nil, s, client, handler, u.serverLookup(s))
	if session != nil {
		_ = session.Close()
	}
	// The SDK sets its token source only after newOAuthSource persisted it.
	// A later MCP handshake failure does not undo a successful exchange.
	token, _ := handler.TokenSource(ctx)
	if token != nil {
		return nil
	}
	if ctx.Err() != nil {
		return fault.New(fault.Invalid, "OAuth 会话已过期或取消", nil)
	}
	// The MCP transport can flatten the authorization error on fallback.
	handler.mu.Lock()
	if handler.err != nil {
		err = handler.err
	}
	handler.mu.Unlock()
	return u.oauthFailure(s, published, err)
}

func (u *Service) oauthFailure(s Server, published bool, err error) error {
	var provider providerError
	var retrieve *oauth2.RetrieveError
	var network net.Error
	kind, message := fault.Upstream, "上游服务未提供可用的 OAuth 授权地址"
	// Provider bodies, URLs and issuer errors may contain arbitrary secrets.
	// Log only recognized causes and typed transport metadata.
	cause := fmt.Sprintf("discovery (%T)", err)
	switch {
	case err == nil:
		kind, message, cause = fault.Invalid, "上游服务未要求 OAuth 授权", "MCP connected without an OAuth challenge"
	case errors.Is(err, errSaveOAuth):
		kind, message, cause = fault.Internal, errSaveOAuth.Error(), "credential store write"
	case errors.As(err, &provider):
		kind, message, cause = fault.Invalid, provider.Error(), provider.Error()
		if provider == "server_error" || provider == "temporarily_unavailable" {
			kind = fault.Upstream
		}
	case errors.As(err, &retrieve) && retrieve.Response != nil:
		message = "上游 OAuth 令牌交换失败"
		cause = fmt.Sprintf("token endpoint HTTP %d", retrieve.Response.StatusCode)
		if retrieve.Response.StatusCode == http.StatusBadRequest && retrieve.ErrorCode == "invalid_grant" {
			kind, message = fault.Invalid, "OAuth 授权码无效或已过期"
		}
	case strings.HasPrefix(err.Error(), "failed to register client:"):
		cause = "client registration failed"
	case strings.HasPrefix(err.Error(), "failed to get authorization server metadata:"):
		cause = "authorization server metadata discovery failed"
	case errors.As(err, &network):
		message = "无法连接上游 OAuth 服务"
		cause = fmt.Sprintf("network error (%T), timeout=%t", network, network.Timeout())
	case published:
		// The SDK returns untyped errors for RFC 9207 issuer validation.
		if strings.HasPrefix(err.Error(), "authorization response issuer ") || strings.HasPrefix(err.Error(), "authorization server advertises RFC 9207") {
			kind, message, cause = fault.Invalid, "OAuth 回调的签发者无效", "callback issuer mismatch"
		} else {
			message, cause = "上游 OAuth 授权失败", fmt.Sprintf("authorization (%T)", err)
		}
	}
	// MCP reports transient HTTP failures using their standard reason phrase.
	if !published && err != nil {
		for _, status := range []int{500, 502, 503, 504} {
			if strings.HasSuffix(err.Error(), http.StatusText(status)) {
				cause += fmt.Sprintf(" HTTP %d %s", status, http.StatusText(status))
				break
			}
		}
	}
	slog.Warn("OAuth authorization failed", "server", s.ID, "cause", u.RedactResponse(cause, s))
	return fault.New(kind, message, nil)
}

func (u *Service) removeAttempt(serverID string, a *oauthAttempt) {
	a.cancel()
	<-a.done
	u.attemptsMu.Lock()
	if u.attempts[serverID] == a {
		delete(u.attempts, serverID)
	}
	u.attemptsMu.Unlock()
}

// CancelOAuth revokes the attempt's credential writer synchronously. Call the
// returned function after releasing configuration locks to join network cleanup.
func (u *Service) CancelOAuth(serverID string) func() {
	join, _ := u.CancelOAuthAfter(serverID, false, nil)
	return join
}

// CancelOAuthAfter excludes token writers while committing logout or deletion.
// A failed commit leaves the login usable. Join after releasing config locks.
func (u *Service) CancelOAuthAfter(serverID string, clearCached bool, commit func(pending bool) error) (func(), error) {
	if u == nil {
		if commit != nil {
			return func() {}, commit(false)
		}
		return func() {}, nil
	}
	u.attemptsMu.Lock()
	defer u.attemptsMu.Unlock()
	a := u.attempts[serverID]
	pending := a != nil && a.ctx.Err() == nil
	if pending {
		select {
		case <-a.done:
			pending = false
		default:
		}
	}
	if commit != nil {
		// Lock order matches token restoration and the headless token writer.
		u.oauthInitMu.Lock()
		defer u.oauthInitMu.Unlock()
		u.oauthMu.Lock()
		defer u.oauthMu.Unlock()
		if err := commit(pending); err != nil {
			return nil, err
		}
		if clearCached {
			u.forgetOAuth(serverID)
		}
		u.remoteSessions.Invalidate(serverID)
	}
	if a == nil {
		return func() {}, nil
	}
	a.cancel()
	return func() { u.removeAttempt(serverID, a) }, nil
}

func (u *Service) closeOAuthAttempts() {
	u.attemptsMu.Lock()
	u.attemptsClosed = true
	active := maps.Clone(u.attempts)
	u.attemptsMu.Unlock()
	for _, a := range active {
		a.cancel()
	}
	for id, a := range active {
		u.removeAttempt(id, a)
	}
}

func (u *Service) findAttempt(serverID, sessionID string) (*oauthAttempt, error) {
	if sessionID == "" {
		return nil, fault.New(fault.Invalid, "缺少 OAuth session_id", nil)
	}
	u.attemptsMu.Lock()
	defer u.attemptsMu.Unlock()
	for id, a := range u.attempts {
		if a.id != sessionID {
			continue
		}
		if a.ctx.Err() != nil || !time.Now().Before(a.expires) {
			break
		}
		if id != serverID {
			return nil, fault.New(fault.Invalid, "OAuth 会话属于其他服务", nil)
		}
		return a, nil
	}
	return nil, fault.New(fault.NotFound, "未找到有效的 OAuth 会话", nil)
}

func (u *Service) CompleteOAuth(ctx context.Context, serverID, sessionID string, input OAuthCompleteInput) error {
	a, err := u.findAttempt(serverID, sessionID)
	if err != nil {
		return err
	}
	select {
	case <-a.round.delivered: // A forwarded callback or a concurrent request won.
	default:
		if input == (OAuthCompleteInput{}) {
			return fault.NewDetailed(fault.Invalid, "oauth_callback_pending", "尚未收到 OAuth 回调", 0, nil)
		}
		out, err := input.outcome(a.redirect, a.round.state)
		if err != nil {
			return err
		}
		a.round.deliver(out)
	}
	select {
	case <-a.done:
		// Keep the terminal result available for retries until expiry.
		return a.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (in OAuthCompleteInput) outcome(redirect, expectedState string) (callbackOutcome, error) {
	var out callbackOutcome
	in.CallbackURL = strings.TrimSpace(in.CallbackURL)
	if in.CallbackURL != "" {
		if in.Code != "" || in.State != "" || in.Iss != "" {
			return out, fault.New(fault.Invalid, "请提供 callback_url 或单独的回调字段", nil)
		}
		cb, err := url.Parse(in.CallbackURL)
		if err != nil {
			return out, fault.New(fault.Invalid, "OAuth 回调地址无效", nil)
		}
		q, err := url.ParseQuery(cb.RawQuery)
		cb.RawQuery, cb.ForceQuery = "", false
		if err != nil || cb.String() != redirect {
			return out, fault.New(fault.Invalid, "OAuth 回调地址必须与会话的重定向地址一致", nil)
		}
		if q.Has("error") || q.Has("error_description") {
			if q.Get("state") != expectedState {
				return out, fault.New(fault.Invalid, "OAuth 回调的 state 不匹配", nil)
			}
			return callbackOutcome{err: authorizationError(q.Get("error"))}, nil
		}
		in.Code, in.State, in.Iss = q.Get("code"), q.Get("state"), q.Get("iss")
	}
	if in.Code == "" || in.State == "" {
		return out, fault.New(fault.Invalid, "OAuth 回调需要 code 和 state", nil)
	}
	if in.State != expectedState {
		return out, fault.New(fault.Invalid, "OAuth 回调的 state 不匹配", nil)
	}
	return callbackOutcome{result: &auth.AuthorizationResult{Code: in.Code, State: in.State, Iss: in.Iss}}, nil
}
