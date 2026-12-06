package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMCPStdioEndToEndWithStreamableHTTPServer(t *testing.T) {
	var gotAgents []string
	var mu sync.Mutex
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotAgents = append(gotAgents, r.URL.Query().Get("agent"))
		mu.Unlock()
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		switch req.Method {
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
			return
		case "initialize":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":{"protocolVersion":"2024-11-05","capabilities":{"tools":{}},"serverInfo":{"name":"test-gateway","version":"1.0"}}}`, req.ID)
		case "tools/list":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":{"tools":[{"name":"discover_tools","description":"Find tools","annotations":{"readOnlyHint":true,"idempotentHint":true,"destructiveHint":false},"inputSchema":{"type":"object","properties":{"intent":{"type":"string"}},"required":["intent"]}}]}}`, req.ID)
		case "tools/call":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":{"content":[{"type":"text","text":"ok"}]}}`, req.ID)
		default:
			http.Error(w, "unexpected method", http.StatusBadRequest)
		}
	}))
	defer host.Close()

	inReader, inWriter := io.Pipe()
	outReader, outWriter := io.Pipe()
	var stderr bytes.Buffer

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- execute(ctx, []string{"mcp-stdio", "-url", host.URL + "/mcp?agent=gemini"}, inReader, outWriter, &stderr)
		_ = outWriter.Close()
	}()

	outScanner := bufio.NewReader(outReader)
	send := func(msg string) {
		t.Helper()
		if _, err := io.WriteString(inWriter, msg+"\n"); err != nil {
			t.Fatalf("write stdin: %v", err)
		}
	}
	recv := func() map[string]any {
		t.Helper()
		line, err := outScanner.ReadString('\n')
		if err != nil {
			t.Fatalf("read stdout: %v (stderr=%q)", err, stderr.String())
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("unmarshal stdout line %q: %v", line, err)
		}
		return obj
	}

	// 1. Initialize + initialized notification
	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"Gemini","version":"1.0"}}}`)
	initResp := recv()
	if initResp["id"] != float64(1) {
		t.Fatalf("initialize id = %v, want 1", initResp["id"])
	}
	send(`{"jsonrpc":"2.0","method":"notifications/initialized","params":{}}`)

	// 2. List tools and verify annotations pass through unmodified
	send(`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	listResp := recv()
	result, _ := listResp["result"].(map[string]any)
	tools, _ := result["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("tools count = %d, want 1 (%v)", len(tools), listResp)
	}
	tool := tools[0].(map[string]any)
	ann := tool["annotations"].(map[string]any)
	if ann["readOnlyHint"] != true || ann["destructiveHint"] != false {
		t.Fatalf("annotations = %v, want readOnlyHint=true destructiveHint=false", ann)
	}

	// 3. Call tool with a large (>100KB) payload to verify no 64KB scanner cap
	bigIntent := strings.Repeat("x", 100*1024)
	callPayload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      3,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "discover_tools",
			"arguments": map[string]any{"intent": bigIntent},
		},
	})
	send(string(callPayload))
	callResp := recv()
	if callResp["id"] != float64(3) || callResp["error"] != nil {
		t.Fatalf("unexpected tools/call response: %v", callResp)
	}

	_ = inWriter.Close()
	if err := <-errCh; err != nil {
		t.Fatalf("mcp-stdio exited with error: %v (stderr=%q)", err, stderr.String())
	}

	mu.Lock()
	defer mu.Unlock()
	if len(gotAgents) < 3 {
		t.Fatalf("expected >=3 forwarded HTTP calls, got %d", len(gotAgents))
	}
	for _, a := range gotAgents {
		if a != "gemini" {
			t.Errorf("forwarded agent query = %q, want gemini", a)
		}
	}
}

func TestMCPStdioSSESessionAndProtocolHeaders(t *testing.T) {
	var seenSession, seenVersion string
	var mu sync.Mutex
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var env struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&env)
		if env.Method == "initialize" {
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Mcp-Session-Id", "sess-123")
			_, _ = io.WriteString(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"protocolVersion\":\"2025-03-26\",\"capabilities\":{}}}\n\n")
			return
		}
		mu.Lock()
		seenSession = r.Header.Get("Mcp-Session-Id")
		seenVersion = r.Header.Get("MCP-Protocol-Version")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, "{\"jsonrpc\":\"2.0\",\"id\":%v,\"result\":{\"ok\":true}}\n", env.ID)
	}))
	defer host.Close()

	// Pipeline initialize and ping back-to-back to verify initialize runs before ping.
	stdin := strings.NewReader(strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping","params":{}}`,
	}, "\n") + "\n")
	var stdout, stderr bytes.Buffer
	if err := execute(context.Background(), []string{"-url", host.URL, "-agent", "gemini", "mcp-stdio"}, stdin, &stdout, &stderr); err != nil {
		t.Fatalf("mcp-stdio failed: %v (stderr=%q)", err, stderr.String())
	}

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("stdout lines = %d, want 2: %q", len(lines), stdout.String())
	}
	mu.Lock()
	defer mu.Unlock()
	if seenSession != "sess-123" {
		t.Errorf("Mcp-Session-Id = %q, want sess-123", seenSession)
	}
	if seenVersion != "2025-03-26" {
		t.Errorf("MCP-Protocol-Version = %q, want 2025-03-26", seenVersion)
	}
}

func TestMCPStdioConcurrentRequestsAndErrorFallback(t *testing.T) {
	var inFlight atomic.Int32
	bothRunning := make(chan struct{})
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var env struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&env)
		if env.Method == "fail" {
			http.Error(w, "gateway unavailable", http.StatusServiceUnavailable)
			return
		}
		if inFlight.Add(1) == 2 {
			close(bothRunning)
		}
		select {
		case <-bothRunning:
		case <-time.After(2 * time.Second):
		}
		inFlight.Add(-1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"ok":true}}`, env.ID)
	}))
	defer host.Close()

	stdin := strings.NewReader(strings.Join([]string{
		`{"jsonrpc":"2.0","id":10,"method":"slow","params":{}}`,
		`{"jsonrpc":"2.0","id":11,"method":"slow","params":{}}`,
		`{"jsonrpc":"2.0","id":12,"method":"fail","params":{}}`,
	}, "\n") + "\n")
	var stdout, stderr bytes.Buffer
	if err := execute(context.Background(), []string{"mcp-stdio", "-url", host.URL + "/mcp"}, stdin, &stdout, &stderr); err != nil {
		t.Fatalf("mcp-stdio failed: %v", err)
	}

	got := map[int]map[string]any{}
	for _, line := range strings.Split(strings.TrimSpace(stdout.String()), "\n") {
		var msg map[string]any
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			t.Fatalf("bad JSON line %q: %v", line, err)
		}
		got[int(msg["id"].(float64))] = msg
	}
	if len(got) != 3 {
		t.Fatalf("got %d responses, want 3: %v", len(got), got)
	}
	if got[12]["error"] == nil {
		t.Fatalf("expected JSON-RPC error for HTTP 503 response, got %v", got[12])
	}
}

func TestMCPStdioRejectsEmbeddedURLCredentials(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := execute(context.Background(), []string{"mcp-stdio", "-url", "http://user:pass@127.0.0.1:8788/mcp"}, strings.NewReader(""), &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error for URL with embedded credentials")
	}
}
