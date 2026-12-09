package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/internal/input"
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
	cleanupDeadline time.Time
	headers         map[string]string
	lifetime        context.Context
	base            http.RoundTripper
}

func (t headerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	if t.lifetime != nil && req.Method != http.MethodDelete && t.lifetime.Err() != nil {
		return nil, mcp.ErrConnectionClosed
	}
	if req.Method == http.MethodDelete && !t.cleanupDeadline.IsZero() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, t.cleanupDeadline)
		defer cancel()
	}
	r := req.Clone(ctx)
	w := wire(req.Context())
	if w != nil && w.handshake && r.Header.Get("Mcp-Protocol-Version") != "" {
		// The SDK may inherit the downstream protocol version from a host
		// MCP request. Legacy initialize negotiates its own version.
		message := requestMethod(req)
		if message.Method == "initialize" {
			r.Header.Set("Mcp-Protocol-Version", message.Params.ProtocolVersion)
		}
	}
	for k, v := range t.headers {
		r.Header.Set(k, v)
	}
	for k, v := range callHeadersFromContext(req.Context()) {
		r.Header.Set(k, v)
	}
	write := w != nil && w.write && r.Method == http.MethodPost
	if write && !w.sent.CompareAndSwap(false, true) {
		// The SDK sends cancellation with a detached copy of the call context.
		// Permit that notification without overwriting the original attempt's evidence.
		if !isCancellation(req) {
			return nil, errors.New("duplicate tool dispatch blocked")
		}
		w = nil
	}
	if w != nil && !w.handshake && r.Method == http.MethodPost {
		MarkDispatched(r.Context())
	}
	base, _ := transportFor(t.base, write && replayable(r))
	resp, err := t.roundTrip(r, base)
	if w != nil && r.Method == http.MethodPost {
		var failure *CallError
		if err == nil && resp.ContentLength > 8<<20 {
			closeBody(resp)
			e := &CallError{Reason: "response_too_large"}
			w.last.Store(e)
			return nil, e
		}
		if err != nil {
			if reason := networkReason(err); reason != "" {
				failure = &CallError{Reason: reason, Transient: true}
			} else if t.lifetime != nil && t.lifetime.Err() != nil {
				failure = &CallError{Reason: "session_expired", Transient: true}
			}
		} else if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			failure = mcpStatus(resp)
			if r.Header.Get("Mcp-Session-Id") != "" && (resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone) {
				failure = &CallError{Reason: "session_expired", Status: resp.StatusCode, Transient: true}
			}
		}
		if resp != nil {
			resp.Body = &observedBody{ReadCloser: resp.Body, wire: w, remaining: 8 << 20}
		}
		w.last.Store(failure)
	}
	return resp, err
}

func (t headerTransport) roundTrip(req *http.Request, base http.RoundTripper) (*http.Response, error) {
	if t.lifetime == nil || req.Method == http.MethodDelete {
		return base.RoundTrip(req)
	}
	ctx, cancel := context.WithCancel(req.Context())
	stop := context.AfterFunc(t.lifetime, cancel)
	release := func() {
		stop()
		cancel()
	}
	resp, err := base.RoundTrip(req.WithContext(ctx))
	if err != nil {
		release()
		return resp, err
	}
	resp.Body = &mcpResponseBody{ReadCloser: resp.Body, release: release}
	return resp, nil
}

type mcpResponseBody struct {
	io.ReadCloser
	release func()
}

func (b *mcpResponseBody) Close() error {
	defer b.release()
	return b.ReadCloser.Close()
}

func isCancellation(req *http.Request) bool {
	// Use the SDK's JSON-RPC body as the authority for both protocol versions.
	return requestMethod(req).Method == "notifications/cancelled"
}

type mcpRequestMethod struct {
	Method string
	Params struct{ ProtocolVersion string }
}

func requestMethod(req *http.Request) mcpRequestMethod {
	if req.GetBody == nil {
		return mcpRequestMethod{}
	}
	body, err := req.GetBody()
	if err != nil {
		return mcpRequestMethod{}
	}
	defer func() { _ = body.Close() }()
	var msg mcpRequestMethod
	if json.NewDecoder(body).Decode(&msg) != nil {
		return mcpRequestMethod{}
	}
	return msg
}

// For transient HTTP statuses the SDK discards the response without decoding
// it. A complete JSON-RPC rejection remains a terminal application response.
func mcpStatus(resp *http.Response) *CallError {
	e := statusFailure(resp, true)
	if !e.Transient || resp.ContentLength == 0 {
		return e
	}
	raw, err := input.ReadBounded(resp.Body, 8<<20)
	closeBody(resp)
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	if err != nil {
		if errors.Is(err, input.ErrTooLarge) {
			return &CallError{Reason: "response_too_large"}
		}
		return e
	}
	msg, err := jsonrpc.DecodeMessage(raw)
	if reply, ok := msg.(*jsonrpc.Response); err == nil && ok {
		if rpc, ok := errors.AsType[*jsonrpc.Error](reply.Error); ok {
			return &CallError{Reason: "rpc_error", RPCCode: new(int(rpc.Code))}
		}
	}
	return e
}

type observedBody struct {
	io.ReadCloser
	wire      *wireObservation
	remaining int64
}

func (b *observedBody) Read(p []byte) (int, error) {
	if int64(len(p)) > b.remaining+1 {
		p = p[:b.remaining+1]
	}
	n, err := b.ReadCloser.Read(p)
	if int64(n) > b.remaining {
		e := &CallError{Reason: "response_too_large"}
		b.wire.last.Store(e)
		return 0, e
	}
	b.remaining -= int64(n)
	if err != nil && err != io.EOF {
		if reason := networkReason(err); reason != "" {
			b.wire.last.Store(&CallError{Reason: reason, Transient: true})
		}
	}
	return n, err
}

func resolveMCPHeaders(s Server, lookup func(string) string) (map[string]string, error) {
	headers := make(map[string]string, len(s.Headers))
	for name, value := range s.Headers {
		key := http.CanonicalHeaderKey(name)
		resolved := os.Expand(value, lookup)
		if other, exists := headers[key]; exists && other != resolved {
			return nil, fmt.Errorf("conflicting MCP request header %q", key)
		}
		headers[key] = resolved
	}
	return headers, nil
}

func ConnectMCP(ctx context.Context, transport http.RoundTripper, s Server, client *mcp.Client, handler auth.OAuthHandler, lookup func(string) string) (*mcp.ClientSession, error) {
	headers, err := resolveMCPHeaders(s, lookup)
	if err != nil {
		return nil, err
	}
	deadline, _ := ctx.Value(cleanupDeadlineKey{}).(time.Time)
	return connectMCP(ctx, s.Endpoint, client, handler, headerTransport{headers: headers, cleanupDeadline: deadline, base: transport})
}

// A pooled transport's detached SDK context must not retain the first caller's
// credentials, trace, or retry report. Request contexts still reach RoundTrip.
type pooledTransport struct{ *mcp.StreamableClientTransport }

func (t pooledTransport) Connect(context.Context) (mcp.Connection, error) {
	return t.StreamableClientTransport.Connect(context.Background())
}

func connectMCP(ctx context.Context, endpoint string, client *mcp.Client, handler auth.OAuthHandler, wire headerTransport) (*mcp.ClientSession, error) {
	if handler != nil {
		handler = &executionOAuth{OAuthHandler: handler}
	}
	httpClient := &http.Client{Transport: wire, CheckRedirect: noRedirect}
	stream := &mcp.StreamableClientTransport{
		Endpoint:             endpoint,
		HTTPClient:           httpClient,
		OAuthHandler:         handler,
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}
	var transport mcp.Transport = stream
	if wire.lifetime != nil {
		transport = pooledTransport{stream}
	}
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return nil, fmt.Errorf("connect native mcp server: %w", err)
	}
	return session, nil
}

func ClosedMCP(err error) bool {
	if errors.Is(err, mcp.ErrConnectionClosed) || errors.Is(err, mcp.ErrSessionMissing) {
		return true
	}
	e, ok := errors.AsType[*CallError](err)
	return ok && e.Reason == "session_expired"
}

// ClosedStdio recognizes a broken process pipe even if EOF wins the race with
// the SDK marking its JSON-RPC connection closed.
func ClosedStdio(err error) bool {
	return errors.Is(err, mcp.ErrConnectionClosed) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.ErrClosedPipe) || errors.Is(err, syscall.EPIPE)
}

func callMCP(ctx context.Context, stdio bool, session *mcp.ClientSession, t Tool, args map[string]any) (any, error) {
	callCtx := withCallHeaders(ctx, mcpParamHeaders(t.InputSchema, args))
	callCtx, w := withWire(callCtx, !t.ReadOnly)
	if stdio {
		MarkDispatched(ctx)
	}
	result, err := session.CallTool(callCtx, &mcp.CallToolParams{Name: t.Name, Arguments: args})
	if err != nil {
		classified := w.failure(err, false)
		if stdio && ClosedStdio(err) {
			classified = errors.Join(classified, mcp.ErrConnectionClosed)
		}
		return nil, classified
	}
	if result.IsError {
		messages := []string{}
		for _, content := range result.Content {
			if text, ok := content.(*mcp.TextContent); ok {
				messages = append(messages, text.Text)
			}
		}
		message := strings.TrimSpace(strings.Join(messages, "\n"))
		if len(message) > 4000 {
			message = message[:4000]
		}
		if message == "" {
			message = "Tool returned an error"
		}
		return nil, &fault.Error{
			Kind:          fault.Unprocessable,
			Code:          "tool_execution_error",
			Message:       message,
			PublicMessage: message,
		}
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
