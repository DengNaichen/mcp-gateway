package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"

	"gatewaylab/internal/procutil"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type callHeadersKey struct{}

func withCallHeaders(ctx context.Context, headers map[string]string) context.Context {
	if len(headers) == 0 {
		return ctx
	}
	return context.WithValue(ctx, callHeadersKey{}, headers)
}

func callHeadersFromContext(ctx context.Context) map[string]string {
	headers, _ := ctx.Value(callHeadersKey{}).(map[string]string)
	return headers
}

// mcpParamHeaders extracts per-call Mcp-Param-* HTTP headers for schema properties
// annotated with "x-mcp-header" (for example GitHub Copilot MCP's owner/repo).
func mcpParamHeaders(schema, args map[string]any) map[string]string {
	props, ok := schema["properties"].(map[string]any)
	if !ok || len(args) == 0 {
		return nil
	}
	var headers map[string]string
	for propName, rawProp := range props {
		propMap, ok := rawProp.(map[string]any)
		if !ok {
			continue
		}
		headerName, ok := propMap["x-mcp-header"].(string)
		headerName = strings.TrimSpace(headerName)
		if !ok || headerName == "" || strings.ContainsAny(headerName, "\r\n:") {
			continue
		}
		val, exists := args[propName]
		if !exists || val == nil {
			continue
		}
		strVal := fmt.Sprint(val)
		if strVal == "" || strings.ContainsAny(strVal, "\r\n") {
			continue
		}
		if headers == nil {
			headers = make(map[string]string)
		}
		headers["Mcp-Param-"+headerName] = strVal
	}
	return headers
}

type headerTransport struct {
	headers map[string]string
	expand  func(string) string
	base    http.RoundTripper
}

func (t headerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	expand := t.expand
	if expand == nil {
		expand = os.ExpandEnv
	}
	for k, v := range t.headers {
		r.Header.Set(k, expand(v))
	}
	for k, v := range callHeadersFromContext(req.Context()) {
		r.Header.Set(k, v)
	}
	return t.base.RoundTrip(r)
}

func (u *Service) connectMCP(ctx, processContext context.Context, s Server) (*mcp.ClientSession, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "gateway-lab", Version: "0.0.1"}, nil)
	if err := CheckEnvironment(s, u.serverLookup(s)); err != nil {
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
			command.Env = append(command.Env, key+"="+os.Expand(value, u.serverLookup(s)))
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
	session, err := u.connectHTTPMCP(ctx, s, client, oauthHandler)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return session, cleanup, nil
}

func (u *Service) connectHTTPMCP(ctx context.Context, s Server, client *mcp.Client, handler auth.OAuthHandler) (*mcp.ClientSession, error) {
	httpClient := &http.Client{Transport: headerTransport{headers: s.Headers, expand: func(value string) string { return os.Expand(value, u.serverLookup(s)) }, base: http.DefaultTransport}, CheckRedirect: noRedirect}
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             s.Endpoint,
		HTTPClient:           httpClient,
		OAuthHandler:         handler,
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("connect native mcp server: %w", err)
	}
	return session, nil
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
func (u *Service) Session(ctx context.Context, s Server) (*mcp.ClientSession, func(), error) {
	if s.Transport != "stdio" {
		session, cleanup, err := u.connectMCP(ctx, ctx, s)
		if err != nil {
			return nil, nil, err
		}
		return session, func() {
			cleanup()
			closeSession(session)
		}, nil
	}
	fingerprint, err := Fingerprint(s, u.serverLookup(s))
	if err != nil {
		return nil, nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	u.sessionMu.Lock()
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
		go u.startSession(processContext, s, current, previous)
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

func (u *Service) startSession(ctx context.Context, s Server, flight, previous *stdioSession) {
	if previous != nil {
		if err := previous.close(); err != nil {
			slog.Debug("close replaced stdio session", "error", err)
		}
	}
	session, _, err := u.connectMCP(ctx, ctx, s)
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
	if session == nil || !errors.Is(err, mcp.ErrConnectionClosed) {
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
	u.sessionMu.Unlock()
	var result error
	for id, current := range sessions {
		if err := current.close(); err != nil {
			result = errors.Join(result, fmt.Errorf("close stdio server %s: %w", id, err))
		}
	}
	return result
}

func (u *Service) CallMCP(ctx context.Context, s Server, t Tool, args map[string]any) (any, error) {
	session, release, err := u.Session(ctx, s)
	if err != nil {
		return nil, err
	}
	defer release()
	callCtx := withCallHeaders(ctx, mcpParamHeaders(t.InputSchema, args))
	result, err := session.CallTool(callCtx, &mcp.CallToolParams{Name: t.Name, Arguments: args})
	if err != nil {
		u.ForgetClosedSession(s.ID, session, err)
		return nil, fmt.Errorf("call native mcp tool: %w", err)
	}
	if result.IsError {
		messages := []string{}
		for _, content := range result.Content {
			if text, ok := content.(*mcp.TextContent); ok {
				messages = append(messages, text.Text)
			}
		}
		message := strings.Join(messages, "\n")
		if len(message) > 4000 {
			message = message[:4000]
		}
		return nil, fmt.Errorf("native mcp tool returned an execution error: %s", message)
	}
	if result.StructuredContent != nil {
		return result.StructuredContent, nil
	}
	if len(result.Content) == 1 {
		if content, ok := result.Content[0].(*mcp.TextContent); ok {
			var data any
			if err := json.Unmarshal([]byte(content.Text), &data); err == nil {
				return data, nil
			}
			return map[string]any{"text": content.Text}, nil
		}
	}
	return map[string]any{"content": result.Content}, nil
}
