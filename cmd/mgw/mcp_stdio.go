package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/DengNaichen/mcp-gateway/cmd/mgw/internal/redact"
	"github.com/DengNaichen/mcp-gateway/internal/clientconfig"
)

const (
	mcpStdioMaxResponseBytes = 32 << 20 // 32 MiB cap per HTTP response body
	mcpStdioDialTimeout      = 5 * time.Second
)

func runMCPStdioCommand(ctx context.Context, rawArgs []string, defaultEndpoint, defaultAgent string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("mcp-stdio", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	endpoint := fs.String("url", "", "Gateway or MCP endpoint URL")
	agent := fs.String("agent", "", "Agent identity query label (for example gemini)")
	if err := fs.Parse(rawArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return printHelp(stdout, nil, "mcp-stdio")
		}
		return fmt.Errorf("invalid mcp-stdio flag (see %s mcp-stdio --help)", commandName())
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected arguments for mcp-stdio (see %s mcp-stdio --help)", commandName())
	}
	target, err := resolveMCPStdioEndpoint(cmp.Or(*endpoint, defaultEndpoint), cmp.Or(*agent, defaultAgent))
	if err != nil {
		return err
	}
	bridge := newMCPStdioBridge(target, stdout, stderr)
	return bridge.Run(ctx, stdin)
}

func resolveMCPStdioEndpoint(rawEndpoint, agent string) (string, error) {
	raw := strings.TrimSpace(rawEndpoint)
	if err := redact.CheckURL(raw); err != nil {
		return "", err
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("mcp-stdio requires an http or https gateway URL")
	}
	return clientconfig.ClientEndpoint(raw, strings.TrimSpace(agent)), nil
}

type mcpStdioBridge struct {
	endpoint string
	client   *http.Client
	out      io.Writer
	errOut   io.Writer

	writeMu sync.Mutex

	stateMu         sync.RWMutex
	sessionID       string
	protocolVersion string
}

func newMCPStdioBridge(endpoint string, stdout, stderr io.Writer) *mcpStdioBridge {
	transport := &http.Transport{
		Proxy:                 mcpStdioProxy,
		DialContext:           (&net.Dialer{Timeout: mcpStdioDialTimeout, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return &mcpStdioBridge{
		endpoint: endpoint,
		client:   &http.Client{Transport: transport},
		out:      stdout,
		errOut:   stderr,
	}
}

func mcpStdioProxy(req *http.Request) (*url.URL, error) {
	if req != nil && req.URL != nil && isLoopbackHost(req.URL.Hostname()) {
		return nil, nil
	}
	return http.ProxyFromEnvironment(req)
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

type mcpJSONRPCEnvelope struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		ProtocolVersion string `json:"protocolVersion"`
	} `json:"params"`
}

func (b *mcpStdioBridge) Run(ctx context.Context, stdin io.Reader) error {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	reader := bufio.NewReaderSize(stdin, 64*1024)
	var wg sync.WaitGroup

	for {
		line, readErr := reader.ReadBytes('\n')
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			var env mcpJSONRPCEnvelope
			_ = json.Unmarshal(trimmed, &env)
			if env.Method == "initialize" {
				// Run initialize synchronously so negotiated protocol version
				// and session ID are visible to pipelined requests that follow.
				b.forwardMessage(runCtx, trimmed, env)
			} else {
				payload := bytes.Clone(trimmed)
				wg.Add(1)
				go func(msg []byte, meta mcpJSONRPCEnvelope) {
					defer wg.Done()
					b.forwardMessage(runCtx, msg, meta)
				}(payload, env)
			}
		}
		if readErr != nil {
			wg.Wait()
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			return readErr
		}
	}
}

func (b *mcpStdioBridge) forwardMessage(ctx context.Context, payload []byte, env mcpJSONRPCEnvelope) {
	hasID := len(bytes.TrimSpace(env.ID)) > 0

	if env.Method == "initialize" && strings.TrimSpace(env.Params.ProtocolVersion) != "" {
		b.setProtocolVersion(strings.TrimSpace(env.Params.ProtocolVersion))
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.endpoint, bytes.NewReader(payload))
	if err != nil {
		b.reportRequestError(hasID, env.ID, fmt.Errorf("build request: %w", err))
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if sid := b.getSessionID(); sid != "" {
		req.Header.Set("Mcp-Session-Id", sid)
	}
	if env.Method != "initialize" {
		if pv := b.getProtocolVersion(); pv != "" {
			req.Header.Set("MCP-Protocol-Version", pv)
		}
	}

	resp, err := b.client.Do(req) //nolint:gosec // G704: endpoint is validated by resolveMCPStdioEndpoint
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		b.reportRequestError(hasID, env.ID, fmt.Errorf("connect to %s: %w", redact.URL(b.endpoint), err))
		return
	}
	defer func() { _ = resp.Body.Close() }()

	if sid := strings.TrimSpace(resp.Header.Get("Mcp-Session-Id")); sid != "" {
		b.setSessionID(sid)
	}

	if resp.StatusCode == http.StatusAccepted || resp.StatusCode == http.StatusNoContent {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return
	}

	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if mediaType == "text/event-stream" {
		if err := b.forwardSSE(resp.Body, env.Method == "initialize"); err != nil && ctx.Err() == nil {
			b.logStderr("mcp-stdio: read SSE stream: %v", err)
		}
		return
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, mcpStdioMaxResponseBytes+1))
	if err != nil {
		b.reportRequestError(hasID, env.ID, fmt.Errorf("read gateway response: %w", err))
		return
	}
	if len(body) > mcpStdioMaxResponseBytes {
		b.reportRequestError(hasID, env.ID, errors.New("gateway response exceeded maximum size"))
		return
	}
	trimmed := bytes.TrimSpace(body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if hasID && isJSONRPCMessage(trimmed) {
			b.writeJSONLine(trimmed)
			return
		}
		snippet := string(trimmed)
		if len(snippet) > 256 {
			snippet = snippet[:256] + "..."
		}
		if snippet == "" {
			b.reportRequestError(hasID, env.ID, fmt.Errorf("gateway returned HTTP %d", resp.StatusCode))
		} else {
			b.reportRequestError(hasID, env.ID, fmt.Errorf("gateway returned HTTP %d: %s", resp.StatusCode, snippet))
		}
		return
	}
	if len(trimmed) == 0 {
		return
	}
	if env.Method == "initialize" {
		b.captureNegotiatedVersion(trimmed)
	}
	b.writeJSONLine(trimmed)
}

func (b *mcpStdioBridge) forwardSSE(body io.Reader, isInitialize bool) error {
	reader := bufio.NewReaderSize(body, 64*1024)
	var dataLines [][]byte
	flush := func() {
		if len(dataLines) == 0 {
			return
		}
		joined := bytes.TrimSpace(bytes.Join(dataLines, []byte("\n")))
		dataLines = dataLines[:0]
		if len(joined) == 0 {
			return
		}
		if isInitialize {
			b.captureNegotiatedVersion(joined)
		}
		b.writeJSONLine(joined)
	}
	for {
		line, err := reader.ReadBytes('\n')
		line = bytes.TrimRight(line, "\r\n")
		switch {
		case len(line) == 0:
			flush()
		case bytes.HasPrefix(line, []byte("data:")):
			data := bytes.TrimPrefix(line, []byte("data:"))
			if len(data) > 0 && data[0] == ' ' {
				data = data[1:]
			}
			dataLines = append(dataLines, bytes.Clone(data))
		}
		if err != nil {
			flush()
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func (b *mcpStdioBridge) captureNegotiatedVersion(raw []byte) {
	var resp struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
		} `json:"result"`
	}
	if json.Unmarshal(raw, &resp) == nil && strings.TrimSpace(resp.Result.ProtocolVersion) != "" {
		b.setProtocolVersion(strings.TrimSpace(resp.Result.ProtocolVersion))
	}
}

func isJSONRPCMessage(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	var obj struct {
		JSONRPC string `json:"jsonrpc"`
	}
	return json.Unmarshal(raw, &obj) == nil && obj.JSONRPC == "2.0"
}

func (b *mcpStdioBridge) reportRequestError(hasID bool, id json.RawMessage, err error) {
	b.logStderr("mcp-stdio: %v", err)
	if !hasID {
		return
	}
	payload, marshalErr := json.Marshal(struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Error   struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}{
		JSONRPC: "2.0",
		ID:      id,
		Error: struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}{
			Code:    -32000,
			Message: err.Error(),
		},
	})
	if marshalErr != nil {
		return
	}
	b.writeJSONLine(payload)
}

func (b *mcpStdioBridge) writeJSONLine(raw []byte) {
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		b.logStderr("mcp-stdio: invalid JSON response from gateway: %v", err)
		return
	}
	compact.WriteByte('\n')
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	if _, err := b.out.Write(compact.Bytes()); err != nil {
		b.logStderr("mcp-stdio: write stdout: %v", err)
	}
}

func (b *mcpStdioBridge) logStderr(format string, args ...any) {
	if b.errOut == nil {
		return
	}
	_, _ = fmt.Fprintf(b.errOut, format+"\n", args...)
}

func (b *mcpStdioBridge) getSessionID() string {
	b.stateMu.RLock()
	defer b.stateMu.RUnlock()
	return b.sessionID
}

func (b *mcpStdioBridge) setSessionID(id string) {
	b.stateMu.Lock()
	defer b.stateMu.Unlock()
	b.sessionID = id
}

func (b *mcpStdioBridge) getProtocolVersion() string {
	b.stateMu.RLock()
	defer b.stateMu.RUnlock()
	return b.protocolVersion
}

func (b *mcpStdioBridge) setProtocolVersion(version string) {
	b.stateMu.Lock()
	defer b.stateMu.Unlock()
	b.protocolVersion = version
}
