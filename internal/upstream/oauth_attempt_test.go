package upstream

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/internal/contractmock"
)

func assertListenerClosed(t *testing.T, redirect string) {
	t.Helper()
	u, err := url.Parse(redirect)
	if err != nil {
		t.Fatal("invalid redirect")
	}
	conn, err := net.DialTimeout("tcp", u.Host, time.Second)
	if err == nil {
		_ = conn.Close()
		t.Fatal("callback listener still accepts connections")
	}
}

func TestHeadlessOAuthPersistence(t *testing.T) {
	peer, _ := contractmock.OAuthMCP()
	defer peer.Close()
	var saved sync.Map
	cfg := Config{
		SaveOAuth:   func(k, v string) error { saved.Store(k, v); return nil },
		LoadOAuth:   func(k string) string { v, _ := saved.Load(k); s, _ := v.(string); return s },
		OpenBrowser: func(string) error { t.Error("opened browser"); return errors.New("unexpected browser") },
	}
	server := Server{ID: "remote", Kind: "mcp", Endpoint: peer.URL + "/mcp", OAuth: true}
	svc := New(cfg)
	defer svc.Close()
	start, err := svc.StartOAuth(t.Context(), server)
	if err != nil {
		t.Fatal(err)
	}
	authURL, err := url.Parse(start.AuthorizationURL)
	if err != nil {
		t.Fatal("invalid authorization URL")
	}
	err = svc.CompleteOAuth(t.Context(), server.ID, start.SessionID, OAuthCompleteInput{Code: "auth-code-xyz", State: authURL.Query().Get("state")})
	if err != nil {
		t.Fatal(err)
	}
	assertListenerClosed(t, start.RedirectURL)
	restarted := New(cfg)
	defer restarted.Close()
	result, err := restarted.CallMCP(t.Context(), server, Tool{Name: "search_pages"}, restarted.serverLookup(server), nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.(map[string]any)["text"] != "ok" {
		t.Fatal("unexpected MCP tool response")
	}

	next, err := svc.StartOAuth(t.Context(), server)
	if err != nil {
		t.Fatal(err)
	}
	if !svc.HasOAuthSession(server) || !New(cfg).HasOAuthSession(server) {
		t.Fatal("starting login discarded the saved credential")
	}
	if _, err := svc.CallMCP(t.Context(), server, Tool{Name: "search_pages"}, svc.serverLookup(server), nil); err != nil {
		t.Fatalf("desktop connect during pending login: %v", err)
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	assertListenerClosed(t, next.RedirectURL)
}

func TestHeadlessOAuthExpiry(t *testing.T) {
	peer, _ := contractmock.OAuthMCP()
	defer peer.Close()
	svc := New(Config{OAuthSessionTTL: time.Second})
	defer svc.Close()
	s := Server{ID: "remote", Kind: "mcp", Endpoint: peer.URL + "/mcp", OAuth: true}
	start, err := svc.StartOAuth(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Until(start.ExpiresAt))
	err = svc.CompleteOAuth(t.Context(), s.ID, start.SessionID, OAuthCompleteInput{})
	var f *fault.Error
	if !errors.As(err, &f) || f.Kind != fault.NotFound {
		t.Fatalf("expired session: %v", err)
	}
	// Expiry stops the listener asynchronously.
	redirect, err := url.Parse(start.RedirectURL)
	if err != nil {
		t.Fatal("invalid redirect URL")
	}
	deadline := time.Now().Add(time.Second)
	for {
		conn, err := net.DialTimeout("tcp", redirect.Host, time.Second)
		if err != nil {
			break
		}
		_ = conn.Close()
		if time.Now().After(deadline) {
			t.Fatal("expired listener still accepts connections")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestOAuthCallbackInput(t *testing.T) {
	const redirect = "http://127.0.0.1:1234/callback"
	for _, in := range []OAuthCompleteInput{
		{}, {Code: "private"}, {State: "private"}, {CallbackURL: "%private"},
		{CallbackURL: redirect + "?code=%private"}, {CallbackURL: redirect + "?state=private"},
		{CallbackURL: redirect + "?code=private&state=s", State: "s"},
		{CallbackURL: "https://example.invalid/callback?code=private&state=s"},
	} {
		_, err := in.outcome(redirect, "s")
		if err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("invalid input was accepted or disclosed")
		}
	}
}

func TestHeadlessOAuthStartCancelledBeforeURL(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	svc := New(Config{})
	defer svc.Close()
	// Cancel during discovery, after the listener and worker have started.
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		cancel()
		<-r.Context().Done()
	}))
	defer peer.Close()
	_, err := svc.StartOAuth(ctx, Server{ID: "remote", Kind: "mcp", OAuth: true, Endpoint: peer.URL})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("start: %v", err)
	}
	svc.attemptsMu.Lock()
	defer svc.attemptsMu.Unlock()
	if len(svc.attempts) != 0 {
		t.Fatal("cancelled start retained a session")
	}
}

func TestHeadlessOAuthConcurrentCompletion(t *testing.T) {
	provider, _ := contractmock.OAuthMCP()
	defer provider.Close()
	exchanging := make(chan struct{})
	release := make(chan struct{})
	var exchanges atomic.Int32
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			if exchanges.Add(1) == 1 {
				close(exchanging)
			}
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		provider.Config.Handler.ServeHTTP(w, r)
	}))
	defer peer.Close()
	svc := New(Config{})
	defer svc.Close()
	releaseExchange := sync.OnceFunc(func() { close(release) })
	defer releaseExchange()
	s := Server{ID: "remote", Kind: "mcp", OAuth: true, Endpoint: peer.URL + "/mcp"}
	start, err := svc.StartOAuth(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	authURL, err := url.Parse(start.AuthorizationURL)
	if err != nil {
		t.Fatal("invalid authorization URL")
	}
	state := authURL.Query().Get("state")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	waiter := make(chan error, 1)
	go func() {
		waiter <- svc.CompleteOAuth(ctx, s.ID, start.SessionID, OAuthCompleteInput{Code: "auth-code-xyz", State: state})
	}()
	select {
	case <-exchanging:
	case <-time.After(5 * time.Second):
		t.Fatal("exchange did not start")
	}
	cancel()
	if err := <-waiter; !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled completion did not return to its caller")
	}
	resp, err := http.Get(start.RedirectURL + "?code=auth-code-xyz&state=" + url.QueryEscape(state))
	if err != nil {
		t.Fatal("forwarded callback failed")
	}
	_ = resp.Body.Close()
	releaseExchange()
	if err := svc.CompleteOAuth(t.Context(), s.ID, start.SessionID, OAuthCompleteInput{}); err != nil {
		t.Fatal(err)
	}
	if exchanges.Load() != 1 {
		t.Fatal("code exchanged more than once")
	}
	assertListenerClosed(t, start.RedirectURL)
}

func TestHeadlessOAuthRequiresChallenge(t *testing.T) {
	svc := New(Config{OpenBrowser: func(string) error { t.Error("opened browser"); return nil }})
	defer svc.Close()
	peer := httptest.NewServer(http.NotFoundHandler())
	defer peer.Close()
	for _, endpoint := range []string{peer.URL, "invalid%private-endpoint"} {
		_, err := svc.StartOAuth(t.Context(), Server{ID: "remote", Kind: "mcp", OAuth: true, Endpoint: endpoint})
		if err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("start accepted or disclosed unusable endpoint")
		}
		svc.attemptsMu.Lock()
		empty := len(svc.attempts) == 0
		svc.attemptsMu.Unlock()
		if !empty {
			t.Fatal("failed start retained a session")
		}
	}
}

func TestHeadlessOAuthFailureDiagnostics(t *testing.T) {
	provider, token := contractmock.OAuthMCP()
	defer provider.Close()
	for _, tc := range []struct {
		name, failPath, diagnostic string
		kind                       fault.Kind
	}{
		{"discovery unavailable", "/mcp", "Service Unavailable", fault.Upstream},
		{"registration failed", "/register", "client registration", fault.Upstream},
		{"exchange failed", "/token", "HTTP 503", fault.Upstream},
		{"store unavailable", "store", "credential store write", fault.Internal},
		{"issuer mismatch", "issuer", "issuer mismatch", fault.Invalid},
		{"handshake failed after persistence", "handshake", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
			defer slog.SetDefault(previous)
			var handshakeFailed atomic.Bool
			peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.failPath == "handshake" && r.URL.Path == "/mcp" && r.Header.Get("Authorization") != "" {
					handshakeFailed.Store(true)
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				if r.URL.Path == tc.failPath {
					w.WriteHeader(http.StatusServiceUnavailable)
					_, _ = io.WriteString(w, token+" /callback?code=auth-code-xyz")
					return
				}
				provider.Config.Handler.ServeHTTP(w, r)
			}))
			defer peer.Close()
			svc := New(Config{SaveOAuth: func(_, _ string) error {
				if tc.failPath == "store" {
					return errors.New(token)
				}
				return nil
			}})
			defer svc.Close()
			server := Server{ID: "remote", Kind: "mcp", OAuth: true, Endpoint: peer.URL + "/mcp"}
			start, err := svc.StartOAuth(t.Context(), server)
			if err == nil {
				auth, parseErr := url.Parse(start.AuthorizationURL)
				if parseErr != nil {
					t.Fatal("invalid authorization URL")
				}
				in := OAuthCompleteInput{Code: "auth-code-xyz", State: auth.Query().Get("state")}
				if tc.failPath == "issuer" {
					in.Iss = "https://private-issuer.invalid/" + token
				}
				err = svc.CompleteOAuth(t.Context(), server.ID, start.SessionID, in)
			}
			if tc.failPath == "handshake" {
				if err != nil || !svc.HasOAuthSession(server) || !handshakeFailed.Load() {
					t.Fatalf("post-exchange handshake: %v", err)
				}
				return
			}
			var f *fault.Error
			if !errors.As(err, &f) || f.Kind != tc.kind {
				t.Fatalf("unexpected fault: %v", err)
			}
			if !strings.Contains(logs.String(), tc.diagnostic) {
				t.Fatalf("missing diagnostic %q", tc.diagnostic)
			}
			for _, secret := range []string{token, "auth-code-xyz", "/callback?", "private-issuer", start.AuthorizationURL, start.RedirectURL} {
				if secret != "" && strings.Contains(logs.String()+err.Error(), secret) {
					t.Fatal("OAuth credential or URL in diagnostics")
				}
			}
		})
	}
}
