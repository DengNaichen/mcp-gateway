package upstream

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"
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
	return cmd.Start()
}

// An authorization failure is terminal for this connection. The MCP SDK can
// fall back from server/discover to initialize, but replaying browser OAuth on
// that fallback cannot reuse the already-consumed loopback callback.
type oauthHandler struct {
	*auth.AuthorizationCodeHandler
	mu  sync.Mutex
	err error
}

func (h *oauthHandler) Authorize(ctx context.Context, req *http.Request, resp *http.Response) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.err != nil {
		_ = resp.Body.Close()
		return h.err
	}
	h.err = h.AuthorizationCodeHandler.Authorize(ctx, req, resp)
	return h.err
}

func (u *Service) oauthHandlerForServer(server Server) (auth.OAuthHandler, func(), error) {
	serverID := oauthSessionKey(server)
	existingTS, err := u.cachedOAuth(serverID)
	if err != nil {
		return nil, nil, err
	}

	if existingTS != nil {
		h, err := newOAuthHandler("http://127.0.0.1/callback", existingTS, func(context.Context, *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
			if err := u.clearOAuth(serverID); err != nil {
				return nil, err
			}
			return nil, errors.New("OAuth 授权已失效，请重新触发同步以完成浏览器登录")
		}, nil)
		return h, func() {}, err
	}
	cb, cleanup, err := listenOAuthCallback(server)
	if err != nil {
		return nil, nil, err
	}
	h, err := cb.handler(u.openBrowser, u.oauthSaver(server))
	if err != nil {
		cleanup()
		return nil, nil, err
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

func (cb *oauthCallback) handler(publish func(string) error, save oauthTokenSaver) (*oauthHandler, error) {
	fetch := func(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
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
	return newOAuthHandler(cb.url, nil, fetch, save)
}

func (u *Service) oauthSaver(server Server) oauthTokenSaver {
	return func(_ context.Context, cfg *oauth2.Config, tok *oauth2.Token) (oauth2.TokenSource, error) {
		source, err := u.newOAuthSource(oauthSessionKey(server), cfg, tok)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errSaveOAuth, err)
		}
		return source, nil
	}
}

func newOAuthHandler(redirect string, initial oauth2.TokenSource, fetch auth.AuthorizationCodeFetcher, save oauthTokenSaver) (*oauthHandler, error) {
	h, err := auth.NewAuthorizationCodeHandler(&auth.AuthorizationCodeHandlerConfig{
		RedirectURL: redirect,
		DynamicClientRegistrationConfig: &auth.DynamicClientRegistrationConfig{
			Metadata: &oauthex.ClientRegistrationMetadata{
				ClientName:              "MCP Gateway",
				RedirectURIs:            []string{redirect},
				GrantTypes:              []string{"authorization_code", "refresh_token"},
				ResponseTypes:           []string{"code"},
				TokenEndpointAuthMethod: "none",
			},
		},
		RequestRefreshToken:      true,
		AcceptUnadvertisedIss:    true,
		Client:                   &http.Client{Timeout: 30 * time.Second},
		InitialTokenSource:       initial,
		AuthorizationCodeFetcher: fetch,
		NewTokenSource:           save,
	})
	if err != nil {
		return nil, err
	}
	return &oauthHandler{AuthorizationCodeHandler: h}, nil
}
