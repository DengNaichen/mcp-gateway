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

func (u *Service) connectMCP(ctx, processContext context.Context, s Server, lookup func(string) string) (*mcp.ClientSession, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "gateway-lab", Version: "0.0.1"}, nil)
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
		session, cleanup, err := u.connectMCP(ctx, ctx, s, lookup)
		if err != nil {
			return nil, nil, err
		}
		return session, func() {
			cleanup()
			closeSession(session)
		}, nil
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
	u.closeOAuthAttempts()
	u.sessionMu.Lock()
	sessions := u.sessions
	u.sessions = nil
	u.closed = true
	u.sessionMu.Unlock()
	var result error
	for id, current := range sessions {
		if err := current.close(); err != nil {
			result = errors.Join(result, fmt.Errorf("close stdio server %s: %w", id, err))
		}
	}
	return result
}

func (u *Service) CallMCP(ctx context.Context, s Server, t Tool, lookup func(string) string, args map[string]any) (any, error) {
	ctx, interactive, err := u.bindOAuth(ctx, s)
	if err != nil {
		return nil, err
	}
	return remote.InvokeMCP(ctx, s, t, args, interactive, func(ctx context.Context) (remote.SessionHandle, error) {
		h, err := u.openSession(ctx, s, lookup)
		h.SessionBound = s.Transport == "stdio" && (u.statelessStdioRead == nil || !u.statelessStdioRead(s, t))
		return h, err
	})
}
func (u *Service) openSession(ctx context.Context, s Server, lookup func(string) string) (remote.SessionHandle, error) {
	session, release, err := u.Session(ctx, s, lookup)
	if err != nil {
		return remote.SessionHandle{}, err
	}
	return remote.SessionHandle{Session: session, Release: release, ForgetClosed: func(err error) { u.ForgetClosedSession(s.ID, session, err) }}, nil
}
