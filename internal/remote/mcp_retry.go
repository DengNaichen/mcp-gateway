package remote

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/oauth2"

	"github.com/DengNaichen/mcp-gateway/core/fault"
)

type SessionHandle struct {
	Session      *mcp.ClientSession
	Release      func()
	ForgetClosed func(error)
	// SessionBound reads depend on the state of this particular process.
	SessionBound bool
}
type OpenSession func(context.Context) (SessionHandle, error)

// ErrMCPReauthorize signals that OAuth succeeded and the operation must
// continue on a session initialized with the new credential.
var ErrMCPReauthorize = errors.New("MCP authorization changed")

type mcpHandshakeError struct{ error }

func (e *mcpHandshakeError) Unwrap() error { return e.error }

type wireKey struct{}
type cleanupDeadlineKey struct{}
type wireObservation struct {
	last         atomic.Pointer[CallError]
	write        bool
	handshake    bool
	sent         atomic.Bool
	authorized   atomic.Bool
	reauthorized atomic.Bool
}

func withWire(ctx context.Context, write bool) (context.Context, *wireObservation) {
	w := &wireObservation{write: write}
	return context.WithValue(ctx, wireKey{}, w), w
}
func wire(ctx context.Context) *wireObservation {
	w, _ := ctx.Value(wireKey{}).(*wireObservation)
	return w
}

func (w *wireObservation) failure(err error, handshake bool) error {
	if w.reauthorized.Load() {
		return ErrMCPReauthorize
	}
	if err == nil {
		return nil
	}
	if e := w.last.Load(); e != nil && e.Reason == "session_expired" {
		copy := *e
		copy.NotSent = handshake
		if handshake {
			copy.phase = "handshake"
		}
		return &copy
	}
	// A completed application-level rejection takes precedence over HTTP status.
	// The SDK also uses a WireError (-32005) for its local ErrRejected.
	// A witnessed HTTP/transport failure distinguishes that synthetic error.
	if rpc, ok := errors.AsType[*jsonrpc.Error](err); ok && (rpc.Code != -32005 || w.last.Load() == nil) {
		if handshake {
			return &mcpHandshakeError{err}
		}
		return err
	}
	if w.authorized.Load() {
		return err
	}
	var e CallError
	switch observed := w.last.Load(); {
	case errors.Is(err, mcp.ErrSessionMissing):
		e = CallError{Reason: "session_expired", Transient: true}
	case observed != nil:
		e = *observed
	case errors.Is(err, mcp.ErrConnectionClosed):
		e = CallError{Reason: "session_expired", Transient: true}
	default:
		reason := networkReason(err)
		if reason == "" && !w.write {
			return err
		}
		e = CallError{Reason: firstReason(reason), Transient: reason != ""}
	}
	if handshake {
		e.phase = "handshake"
	}
	e.NotSent = handshake
	return &e
}

type executionOAuth struct {
	auth.OAuthHandler
	tokenFailure atomic.Pointer[error] // one refresh failure ends authentication on this connection
}

var errTokenFailure = errors.New("OAuth 刷新失败，请检查授权后再试")

func noteAuthorization(ctx context.Context) {
	if r, ok := ctx.Value(reportKey{}).(*Report); ok {
		r.authorizationUsed.Store(true)
	}
}
func (h *executionOAuth) TokenSource(ctx context.Context) (oauth2.TokenSource, error) {
	if failure := h.tokenFailure.Load(); failure != nil {
		return nil, *failure
	}
	source, err := h.OAuthHandler.TokenSource(ctx)
	if err != nil {
		return nil, h.stopRefresh(ctx, err)
	}
	if source == nil {
		return nil, nil
	}
	return monitoredTokenSource{source: source, ctx: ctx, handler: h}, nil
}

func (h *executionOAuth) stopRefresh(ctx context.Context, err error) error {
	noteAuthorization(ctx)
	// Token endpoint bodies may contain secrets. The host already distinguishes
	// revoked and temporarily unavailable credentials with sanitized errors.
	if _, raw := errors.AsType[*oauth2.RetrieveError](err); raw {
		err = errTokenFailure
	}
	h.tokenFailure.CompareAndSwap(nil, &err)
	return *h.tokenFailure.Load()
}

type monitoredTokenSource struct {
	handler *executionOAuth
	source  oauth2.TokenSource
	ctx     context.Context
}

func (s monitoredTokenSource) Token() (*oauth2.Token, error) {
	tok, err := s.source.Token()
	if err != nil {
		return nil, s.handler.stopRefresh(s.ctx, err)
	}
	return tok, err
}

func (h *executionOAuth) Authorize(ctx context.Context, req *http.Request, resp *http.Response) error {
	if failure := h.tokenFailure.Load(); failure != nil {
		closeBody(resp)
		return *failure
	}
	if w := wire(req.Context()); w != nil {
		if w.write {
			closeBody(resp)
			if reject, ok := h.OAuthHandler.(interface{ RejectWrite(int) error }); ok {
				return reject.RejectWrite(resp.StatusCode)
			}
			return errors.New("upstream authorization rejected")
		}
		noteAuthorization(ctx)
		w.authorized.Store(true)
	}
	err := h.OAuthHandler.Authorize(ctx, req, resp)
	if w := wire(req.Context()); w != nil && errors.Is(err, ErrMCPReauthorize) {
		w.reauthorized.Store(true)
	}
	return err
}

const negotiationTimeout = 8 * time.Second

// OpenMCP bounds negotiation without tying a pooled stdio process's lifetime
// to one waiter. Interactive authorization retains the enclosing deadline.
func OpenMCP(ctx context.Context, interactive bool, open OpenSession) (SessionHandle, error) {
	if deadline, ok := ctx.Deadline(); ok {
		ctx = context.WithValue(ctx, cleanupDeadlineKey{}, deadline)
	}
	if !interactive {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, negotiationTimeout)
		defer cancel()
	}
	negotiate := func() (SessionHandle, error) {
		attempt, w := withWire(ctx, false)
		w.handshake = true
		h, err := open(attempt)
		return h, w.failure(err, true)
	}
	h, err := negotiate()
	if errors.Is(err, ErrMCPReauthorize) {
		return negotiate()
	}
	return h, err
}

func InvokeMCP(ctx context.Context, s Server, t Tool, args map[string]any, interactive bool, open OpenSession) (any, error) {
	ctx, cancel := boundedCall(ctx)
	defer cancel()
	ctx, r := reportFor(ctx)
	op := operation{server: s.ID, write: !t.ReadOnly, interactive: interactive, toolCall: true}
	acquire := func(ctx context.Context) (SessionHandle, error) { return OpenMCP(ctx, interactive, open) }
	execute := func(ctx context.Context, h SessionHandle) (any, error) {
		defer h.Release()
		if err := ctx.Err(); err != nil {
			return nil, &CallError{Reason: "attempt_timeout", NotSent: true}
		}
		data, err := callMCP(ctx, s.Transport == "stdio", h.Session, t, args)
		if err != nil && h.ForgetClosed != nil {
			h.ForgetClosed(err)
		}
		return data, err
	}
	if t.ReadOnly {
		var boundSession *mcp.ClientSession
		return schedule(ctx, op, func(ctx context.Context) (any, error) {
			h, err := acquire(ctx)
			if err != nil {
				return nil, err
			}
			if h.SessionBound {
				if boundSession != nil && boundSession != h.Session {
					h.Release()
					return nil, lostSession()
				}
				boundSession = h.Session
			}
			data, err := execute(ctx, h)
			if errors.Is(err, ErrMCPReauthorize) {
				// The provider rejected this read before execution. Resume the
				// SDK authorization flow on a new session with the new token.
				h, err = acquire(ctx)
				if err != nil {
					return nil, err
				}
				return execute(ctx, h)
			}
			if h.SessionBound && errors.Is(err, mcp.ErrConnectionClosed) {
				// No protocol annotation promises that a read can move to another process.
				return nil, lostSession()
			}
			return data, err
		})
	}
	op.handshakeOnly = true
	h, err := schedule(ctx, op, acquire)
	if err != nil {
		if _, ok := errors.AsType[*fault.Error](err); !ok {
			return nil, fault.NewRecovery(fault.Upstream, "upstream_not_dispatched", 0)
		}
		return nil, err
	}
	data, err := execute(ctx, h)
	if err != nil {
		r.record("execute", err)
	}
	if e, ok := errors.AsType[*CallError](err); ok {
		if e.Reason == "rpc_error" {
			r.Outcome = "non_retryable"
			return nil, e
		}
		if e.After > 0 {
			r.changeBudget(s.ID, 0, e.After)
		}
		r.Outcome = "skipped_non_idempotent"
		return nil, publicFailure(e, true, errors.Is(ctx.Err(), context.DeadlineExceeded))
	}
	if err == nil {
		r.changeBudget(s.ID, -1, 0)
	} else {
		r.Outcome = "non_retryable"
		err = classifyNonRetryableError(err)
	}
	return data, err
}

func lostSession() error {
	return fault.NewRecovery(fault.Upstream, "upstream_session_lost", 0)
}

// ReadMCP captures the failing page's HTTP response before the SDK reduces it to a status string.
func ReadMCP[T any](ctx context.Context, read func(context.Context) (T, error)) (T, error) {
	ctx, w := withWire(ctx, false)
	value, err := read(ctx)
	return value, w.failure(err, false)
}
