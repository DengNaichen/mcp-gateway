package upstream

import (
	"context"
	"errors"
	"net/http"
	"sync"

	"golang.org/x/oauth2"

	"github.com/DengNaichen/mcp-gateway/internal/remote"
)

type oauthConfigGenerationKey struct{}

func (u *Service) oauthMCPGeneration(s Server, source oauth2.TokenSource, token *oauth2.Token, configGeneration uint64) (remote.MCPGeneration, error) {
	u.oauthMu.RLock()
	defer u.oauthMu.RUnlock()
	if u.oauthTokens[oauthSessionKey(s)] != source {
		return remote.MCPGeneration{}, errOAuthExpired
	}
	if session, ok := source.(*oauthSessionSource); ok && !session.saved.matches(token) {
		return remote.MCPGeneration{}, errOAuthExpired
	}
	generation := u.remoteSessions.Generation(s.ID)
	if generation.Config != configGeneration {
		return remote.MCPGeneration{}, context.Canceled
	}
	return generation, nil
}

// An MCP session keeps the credential used by initialize. Any authorization
// challenge is handled using the current request's context and OAuth binding.
type pooledOAuthHandler struct {
	mu         sync.Mutex
	service    *Service
	server     Server
	source     oauth2.TokenSource
	token      *oauth2.Token
	generation remote.MCPGeneration
}

func (h *pooledOAuthHandler) TokenSource(context.Context) (oauth2.TokenSource, error) {
	return h, nil
}

func (h *pooledOAuthHandler) Token() (*oauth2.Token, error) { return h.token, nil }

func (h *pooledOAuthHandler) Authorize(ctx context.Context, req *http.Request, resp *http.Response) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if resp.StatusCode == http.StatusUnauthorized {
		_ = resp.Body.Close()
		return h.RejectWrite(resp.StatusCode)
	}
	binding, ok := ctx.Value(oauthBindingKey{}).(*oauthBinding)
	if !ok || binding.current() != h.source || h.service.remoteSessions.Generation(h.server.ID) != h.generation {
		_ = resp.Body.Close()
		return errOAuthExpired
	}
	handler, cleanup, err := h.service.oauthHandlerForServer(ctx, h.server)
	if err != nil {
		_ = resp.Body.Close()
		return err
	}
	defer cleanup()
	if err := handler.Authorize(ctx, req, resp); err != nil {
		return err
	}
	source, _ := handler.TokenSource(ctx)
	if source == h.source {
		return nil
	}
	replacement, ok := source.(*oauthSessionSource)
	if !ok {
		return errOAuthExpired
	}
	binding.replacement.Store(replacement)
	return remote.ErrMCPReauthorize
}

func (h *pooledOAuthHandler) RejectWrite(status int) error {
	if status == http.StatusUnauthorized {
		if err := h.service.clearOAuth(oauthSessionKey(h.server), h.source, func() bool {
			return h.service.remoteSessions.Generation(h.server.ID) == h.generation
		}); err != nil {
			return err
		}
		return errOAuthExpired
	}
	return errors.New("upstream authorization rejected")
}
