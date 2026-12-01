package upstream

import (
	"context"
	"crypto/rand"
	"errors"
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"gatewaylab/internal/fault"
	"gatewaylab/internal/registry"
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
	id       string
	expires  time.Time
	cancel   context.CancelFunc
	callback *oauthCallback
	done     chan struct{}
	err      error // published by closing done, after the listener has stopped
}

func (u *Service) StartOAuth(ctx context.Context, s Server) (OAuthStartResult, error) {
	var out OAuthStartResult
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if s.Kind != "mcp" || (s.Transport != "http" && s.Transport != "") || !s.OAuth {
		return out, fault.New(fault.Invalid, "OAuth requires an OAuth-enabled HTTP MCP server", nil)
	}
	if err := registry.ValidateURL(s.Endpoint); err != nil {
		return out, fault.New(fault.Invalid, "Invalid HTTP MCP endpoint", nil)
	}
	for name, value := range s.Headers {
		if strings.EqualFold(name, "Authorization") && value != "" {
			return out, fault.New(fault.Invalid, "OAuth login conflicts with the configured Authorization header", nil)
		}
	}
	if err := CheckEnvironment(s, u.serverLookup(s)); err != nil {
		return out, fault.New(fault.Invalid, "Missing environment for the upstream server", nil)
	}
	a, ready, err := u.beginOAuth(s)
	if err != nil {
		return out, err
	}
	select {
	case raw := <-ready:
		remaining := time.Until(a.expires)
		if remaining <= 0 {
			u.removeAttempt(s.ID, a)
			return out, fault.New(fault.Invalid, "OAuth session expired", nil)
		}
		return OAuthStartResult{
			SessionID: a.id, ServerID: s.ID,
			AuthorizationURL: raw, RedirectURL: a.callback.url,
			ExpiresAt: a.expires, ExpiresIn: int(math.Ceil(remaining.Seconds())),
		}, nil
	case <-a.done:
		u.removeAttempt(s.ID, a)
		return out, a.err
	case <-ctx.Done():
		u.removeAttempt(s.ID, a)
		return out, ctx.Err()
	}
}

func (u *Service) beginOAuth(s Server) (*oauthAttempt, <-chan string, error) {
	u.attemptsMu.Lock()
	defer u.attemptsMu.Unlock()
	if u.attemptsClosed {
		return nil, nil, fault.New(fault.Unavailable, "Gateway is closing", nil)
	}
	u.stopAttemptLocked(s.ID)
	if err := u.clearOAuth(oauthSessionKey(s)); err != nil {
		return nil, nil, fault.New(fault.Internal, "Unable to clear the saved OAuth session", nil)
	}
	cb, cleanup, err := listenOAuthCallback(s)
	if err != nil {
		return nil, nil, fault.New(fault.Internal, "Unable to open OAuth callback listener", nil)
	}
	// The request that starts login ends as soon as it receives the URL.
	ctx, cancel := context.WithTimeout(context.Background(), u.attemptTTL)
	expires, _ := ctx.Deadline()
	a := &oauthAttempt{id: rand.Text(), expires: expires.UTC(), cancel: cancel, callback: cb, done: make(chan struct{})}
	ready := make(chan string)
	u.attempts[s.ID] = a
	context.AfterFunc(ctx, func() { u.removeAttempt(s.ID, a) })
	go func() {
		defer close(a.done)
		defer cleanup()
		a.err = u.runOAuth(ctx, s, cb, ready)
	}()
	return a, ready, nil
}

func (u *Service) runOAuth(ctx context.Context, s Server, cb *oauthCallback, ready chan<- string) error {
	published := false
	handler, err := u.callbackHandler(s, cb, func(raw string) error {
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
	})
	if err != nil {
		return fault.New(fault.Internal, "Unable to initialize OAuth", nil)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "gateway-lab", Version: "0.0.1"}, nil)
	session, err := u.connectHTTPMCP(ctx, s, client, handler)
	if session != nil {
		_ = session.Close()
	}
	// The SDK sets its token source only after newOAuthSource persisted it.
	// A later MCP handshake failure does not undo a successful exchange.
	token, _ := handler.TokenSource(ctx)
	// SDK and provider errors can contain codes, response bodies and URLs.
	switch {
	case ctx.Err() != nil:
		return fault.New(fault.Invalid, "OAuth session expired or was cancelled", nil)
	case token != nil:
		return nil
	case !published:
		return fault.New(fault.Invalid, "Upstream did not provide a usable OAuth authorization URL", nil)
	case errors.Is(err, errProviderDenied):
		return fault.New(fault.Invalid, errProviderDenied.Error(), nil)
	default:
		return fault.New(fault.Invalid, "OAuth failed. Check the callback state and issuer or restart login", nil)
	}
}

// Workers never acquire attemptsMu. Join a cancelled exchange before clearing
// its credential or allowing a replacement to save a new one.
func (u *Service) stopAttemptLocked(serverID string) {
	if a := u.attempts[serverID]; a != nil {
		a.cancel()
		<-a.done
		delete(u.attempts, serverID)
	}
}

func (u *Service) removeAttempt(serverID string, a *oauthAttempt) {
	u.attemptsMu.Lock()
	defer u.attemptsMu.Unlock()
	if u.attempts[serverID] == a {
		u.stopAttemptLocked(serverID)
	}
}

func (u *Service) CancelOAuth(serverID string) {
	u.attemptsMu.Lock()
	defer u.attemptsMu.Unlock()
	u.stopAttemptLocked(serverID)
}

func (u *Service) closeOAuthAttempts() {
	u.attemptsMu.Lock()
	defer u.attemptsMu.Unlock()
	u.attemptsClosed = true
	for id := range u.attempts {
		u.stopAttemptLocked(id)
	}
}

func (u *Service) findAttempt(serverID, sessionID string) (*oauthAttempt, error) {
	if sessionID == "" {
		return nil, fault.New(fault.Invalid, "Missing OAuth session_id", nil)
	}
	u.attemptsMu.Lock()
	defer u.attemptsMu.Unlock()
	for id, a := range u.attempts {
		if a.id != sessionID {
			continue
		}
		if id != serverID || !time.Now().Before(a.expires) {
			return nil, fault.New(fault.Invalid, "OAuth session expired or belongs to another server", nil)
		}
		return a, nil
	}
	return nil, fault.New(fault.NotFound, "Unknown OAuth session", nil)
}

func (u *Service) CompleteOAuth(ctx context.Context, serverID, sessionID string, input OAuthCompleteInput) error {
	a, err := u.findAttempt(serverID, sessionID)
	if err != nil {
		return err
	}
	select {
	case <-a.callback.delivered: // A forwarded callback or a concurrent request won.
	default:
		out, err := input.outcome(a.callback.url)
		if err != nil {
			return err
		}
		a.callback.deliver(out)
	}
	select {
	case <-a.done:
		u.removeAttempt(serverID, a)
		return a.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (in OAuthCompleteInput) outcome(redirect string) (callbackOutcome, error) {
	var out callbackOutcome
	if in.CallbackURL != "" {
		if in.Code != "" || in.State != "" || in.Iss != "" {
			return out, fault.New(fault.Invalid, "Supply either callback_url or explicit callback fields", nil)
		}
		cb, err := url.Parse(in.CallbackURL)
		if err != nil {
			return out, fault.New(fault.Invalid, "Malformed OAuth callback URL", nil)
		}
		q, err := url.ParseQuery(cb.RawQuery)
		cb.RawQuery, cb.ForceQuery = "", false
		if err != nil || cb.String() != redirect {
			return out, fault.New(fault.Invalid, "OAuth callback must match the session redirect URL", nil)
		}
		if q.Has("error") || q.Has("error_description") {
			return callbackOutcome{err: errProviderDenied}, nil
		}
		in.Code, in.State, in.Iss = q.Get("code"), q.Get("state"), q.Get("iss")
	}
	if in.Code == "" || in.State == "" {
		return out, fault.New(fault.Invalid, "OAuth callback requires code and state", nil)
	}
	return callbackOutcome{result: &auth.AuthorizationResult{Code: in.Code, State: in.State, Iss: in.Iss}}, nil
}
