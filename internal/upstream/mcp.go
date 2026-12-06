package upstream

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DengNaichen/mcp-gateway/internal/procutil"
	"github.com/DengNaichen/mcp-gateway/internal/remote"
)

var mcpImplementation = mcp.Implementation{Name: "gateway-lab", Version: "0.0.1"}

func (u *Service) connectMCP(ctx, processContext context.Context, s Server, lookup func(string) string) (*mcp.ClientSession, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	client := mcp.NewClient(&mcpImplementation, nil)
	if err := remote.CheckEnvironment(s, lookup); err != nil {
		return nil, nil, err
	}
	if s.Transport == "stdio" {
		command, err := procutil.CommandContext(processContext, s.Command, s.Args...)
		if err != nil {
			return nil, nil, fmt.Errorf("prepare stdio mcp server: %w", err)
		}
		command.Dir = s.WorkDir
		shimEnv := command.Env
		command.Env = procutil.ProcessEnvironment(nil)
		for key, value := range s.Env {
			command.Env = append(command.Env, key+"="+os.Expand(value, lookup))
		}
		command.Env = append(command.Env, shimEnv...)
		command.Stderr = os.Stderr
		session, err := client.Connect(ctx, stdioTransport(command), nil)
		if err != nil {
			return nil, nil, fmt.Errorf("start stdio mcp server: %w", err)
		}
		return session, func() {}, nil
	}
	var oauthHandler auth.OAuthHandler
	cleanup := func() {}
	if s.OAuth && s.Headers["Authorization"] == "" {
		h, closeCallback, err := u.oauthHandlerForServer(ctx, s)
		if err != nil {
			return nil, nil, fmt.Errorf("setup oauth handler: %w", err)
		}
		cleanup = closeCallback
		oauthHandler = h
	}
	session, err := remote.ConnectMCP(ctx, nil, s, client, oauthHandler, lookup)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return session, cleanup, nil
}

func closeSession(session *mcp.ClientSession) {
	if err := session.Close(); err != nil {
		slog.Debug("close mcp session", "error", err)
	}
}

type stdioSession struct {
	fingerprint string
	ready       chan struct{}
	err         error
	session     *mcp.ClientSession
	cancel      context.CancelFunc
}

// Keep a local process alive across discovery and calls so stateful tools can
// preserve their session. Reconfiguration or gateway shutdown closes it.
func (u *Service) Session(ctx context.Context, s Server, lookup func(string) string) (*mcp.ClientSession, func(), error) {
	if s.Transport != "stdio" {
		h, err := u.openRemoteSession(ctx, s, lookup, "", u.MCPConfigGeneration(s.ID), false)
		return h.Session, h.Release, err
	}
	fingerprint, err := Fingerprint(s, lookup)
	if err != nil {
		return nil, nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	u.sessionMu.Lock()
	if u.closed {
		u.sessionMu.Unlock()
		return nil, nil, context.Canceled
	}
	current := u.sessions[s.ID]
	if current == nil || current.fingerprint != fingerprint {
		previous := current
		processContext, cancel := context.WithCancel(context.Background())
		current = &stdioSession{fingerprint: fingerprint, cancel: cancel, ready: make(chan struct{})}
		if u.sessions == nil {
			u.sessions = make(map[string]*stdioSession)
		}
		u.sessions[s.ID] = current
		u.sessionMu.Unlock()
		s.Env, s.Headers, s.Args = maps.Clone(s.Env), maps.Clone(s.Headers), slices.Clone(s.Args)
		go u.startSession(processContext, s, lookup, current, previous)
	} else {
		u.sessionMu.Unlock()
	}
	select {
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	case <-current.ready:
		if current.err != nil {
			return nil, nil, current.err
		}
		return current.session, func() {}, nil
	}
}

func (u *Service) startSession(ctx context.Context, s Server, lookup func(string) string, flight, previous *stdioSession) {
	if previous != nil {
		if err := previous.close(); err != nil {
			slog.Debug("close replaced stdio session", "error", err)
		}
	}
	startup, stop := context.WithTimeout(ctx, u.startupTimeout)
	stopKill := context.AfterFunc(startup, flight.cancel)
	session, _, err := u.connectMCP(startup, ctx, s, lookup)
	stopKill()
	if startup.Err() != nil {
		err = startup.Err()
	}
	stop()
	u.sessionMu.Lock()
	if u.sessions[s.ID] != flight {
		err = context.Canceled
	} else if err != nil {
		delete(u.sessions, s.ID)
	}
	flight.session, flight.err = session, err
	close(flight.ready)
	u.sessionMu.Unlock()
	if err != nil {
		flight.cancel()
	}
}

func (s *stdioSession) close() error {
	select {
	case <-s.ready:
	default:
		s.cancel()
		<-s.ready
	}
	defer s.cancel()
	if s.session != nil {
		return s.session.Close()
	}
	return nil
}

func (u *Service) ForgetClosedSession(id string, session *mcp.ClientSession, err error) {
	if session == nil || !remote.ClosedStdio(err) {
		return
	}
	u.sessionMu.Lock()
	current := u.sessions[id]
	if current == nil || current.session != session {
		u.sessionMu.Unlock()
		return
	}
	delete(u.sessions, id)
	u.sessionMu.Unlock()
	if err := current.close(); err != nil {
		slog.Debug("close stdio session", "error", err)
	}
}

func (u *Service) Close() error {
	u.sessionMu.Lock()
	sessions := u.sessions
	u.sessions = nil
	u.closed = true
	u.sessionMu.Unlock()
	u.closeOAuthAttempts()
	u.remoteSessions.Close()
	var result error
	for id, current := range sessions {
		if err := current.close(); err != nil {
			result = errors.Join(result, fmt.Errorf("close stdio server %s: %w", id, err))
		}
	}
	return result
}

func (u *Service) InvalidateMCP(id string) {
	u.oauthMu.Lock()
	defer u.oauthMu.Unlock()
	u.remoteSessions.Invalidate(id)
}

func (u *Service) MCPConfigGeneration(id string) uint64 {
	return u.remoteSessions.Generation(id).Config
}

func (u *Service) CallMCP(ctx context.Context, s Server, t Tool, lookup func(string) string, args map[string]any) (any, error) {
	return u.CallMCPForPrincipal(ctx, s, t, lookup, args, "", u.MCPConfigGeneration(s.ID))
}

func (u *Service) CallMCPForPrincipal(ctx context.Context, s Server, t Tool, lookup func(string) string, args map[string]any, principal string, configGeneration uint64) (any, error) {
	ctx, interactive, err := u.bindOAuth(ctx, s)
	if err != nil {
		return nil, err
	}
	ctx = context.WithValue(ctx, oauthConfigGenerationKey{}, configGeneration)
	return remote.InvokeMCP(ctx, s, t, args, interactive, func(ctx context.Context) (remote.SessionHandle, error) {
		if s.Transport != "stdio" {
			return u.openRemoteSession(ctx, s, lookup, principal, configGeneration, true)
		}
		h, err := u.openSession(ctx, s, lookup)
		h.SessionBound = u.statelessStdioRead == nil || !u.statelessStdioRead(s, t)
		return h, err
	})
}
func (u *Service) openSession(ctx context.Context, s Server, lookup func(string) string) (remote.SessionHandle, error) {
	if s.Transport != "stdio" {
		return u.openRemoteSession(ctx, s, lookup, "", u.MCPConfigGeneration(s.ID), false)
	}
	session, release, err := u.Session(ctx, s, lookup)
	if err != nil {
		return remote.SessionHandle{}, err
	}
	return remote.SessionHandle{Session: session, Release: release, ForgetClosed: func(err error) { u.ForgetClosedSession(s.ID, session, err) }}, nil
}

func (u *Service) openRemoteSession(ctx context.Context, s Server, lookup func(string) string, principal string, configGeneration uint64, poolOAuth bool) (remote.SessionHandle, error) {
	generation := u.remoteSessions.Generation(s.ID)
	if generation.Config != configGeneration {
		return remote.SessionHandle{}, context.Canceled
	}
	ctx = context.WithValue(ctx, oauthConfigGenerationKey{}, configGeneration)
	connection := remote.MCPConnection{Principal: principal, Generation: generation, Implementation: mcpImplementation}
	if !s.OAuth || s.Headers["Authorization"] != "" {
		return u.remoteSessions.Open(ctx, s, lookup, connection)
	}
	if poolOAuth {
		source, err := u.boundOAuth(ctx, oauthSessionKey(s), s)
		if err != nil {
			return remote.SessionHandle{}, err
		}
		if source != nil {
			token, err := source.Token()
			if err != nil {
				return remote.SessionHandle{}, err
			}
			generation, err = u.oauthMCPGeneration(s, source, token, configGeneration)
			if err != nil {
				return remote.SessionHandle{}, err
			}
			connection.Generation = generation
			connection.Bearer = token.AccessToken
			connection.OAuth = &pooledOAuthHandler{
				service: u, server: s, source: source, token: token, generation: generation,
			}
			return u.remoteSessions.Open(ctx, s, lookup, connection)
		}
	}

	// An initial login has no credential identity to pool. Keep the
	// authorization connection private until a token has been persisted.
	u.sessionMu.Lock()
	closed := u.closed
	u.sessionMu.Unlock()
	if closed {
		return remote.SessionHandle{}, context.Canceled
	}
	session, cleanup, err := u.connectMCP(ctx, ctx, s, lookup)
	if err != nil {
		return remote.SessionHandle{}, err
	}
	return remote.SessionHandle{Session: session, Release: func() {
		cleanup()
		closeSession(session)
	}, ForgetClosed: func(error) {}}, nil
}
