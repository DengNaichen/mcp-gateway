package upstream

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DengNaichen/mcp-gateway/core/fault"
)

type counterResult struct {
	Count  int64  `json:"count"`
	PID    int    `json:"pid"`
	Marker string `json:"marker"`
}

// Run the real MCP stdio transport in a separate process, without shell fixtures
// or machine-installed runtimes. os.Exit keeps the Go test harness off stdout.
func TestStdioFixtureProcess(t *testing.T) {
	if os.Getenv("GATEWAY_B2_STDIO_HELPER") != "1" {
		t.Skip("subprocess fixture")
	}
	if address := os.Getenv("HANDSHAKE_GATE"); address != "" {
		conn, err := net.DialTimeout("tcp", address, 5*time.Second)
		if err != nil {
			os.Exit(3)
		}
		var permit [1]byte
		_, err = io.ReadFull(conn, permit[:])
		if err != nil {
			os.Exit(4)
		}
		_ = conn.Close()
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "counter", Version: "1"}, nil)
	var count atomic.Int64
	mcp.AddTool(server, &mcp.Tool{Name: "count", Description: "Count calls"}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, counterResult, error) {
		return nil, counterResult{Count: count.Add(1), PID: os.Getpid(), Marker: os.Getenv("COUNTER_MARKER")}, nil
	})
	if marker := os.Getenv("CRASH_ONCE_FILE"); marker != "" {
		server.AddTool(&mcp.Tool{Name: "crash_once", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			data, _ := os.ReadFile(marker)
			data = append(data, 'x')
			if err := os.WriteFile(marker, data, 0600); err != nil {
				return nil, err
			}
			if len(data) == 1 {
				os.Exit(3)
			}
			return &mcp.CallToolResult{}, nil
		})
	}
	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		os.Exit(2)
	}
	os.Exit(0)
}

func TestStdioConcurrentHandshake(t *testing.T) {
	for _, replace := range []bool{false, true} {
		t.Run(fmt.Sprintf("replace=%v", replace), func(t *testing.T) {
			gate, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
			if err != nil {
				t.Fatal(err)
			}
			defer gate.Close()
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			service := New(Config{})
			defer service.Close()
			slow := Server{ID: "slow", Transport: "stdio", Command: executable, Args: []string{"-test.run=^TestStdioFixtureProcess$"}, Env: map[string]string{"GATEWAY_B2_STDIO_HELPER": "1", "HANDSHAKE_GATE": gate.Addr().String()}}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			run := func(ctx context.Context, s Server) <-chan error {
				result := make(chan error, 1)
				go func() {
					_, _, err := service.Session(ctx, s, service.serverLookup(s))
					result <- err
				}()
				return result
			}
			owner, stop := context.WithCancel(ctx)
			defer stop()
			first := run(owner, slow)
			if err := gate.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
				t.Fatal(err)
			}
			conn, err := gate.Accept()
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			waiter, stopWait := context.WithTimeout(ctx, 100*time.Millisecond)
			defer stopWait()
			_, _, err = service.Session(waiter, slow, service.serverLookup(slow))
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("waiter: %v", err)
			}
			fast := slow
			fast.ID = "fast"
			fast.Env = map[string]string{"GATEWAY_B2_STDIO_HELPER": "1"}
			if err := <-run(ctx, fast); err != nil {
				t.Fatal(err)
			}
			if replace {
				fast.ID = slow.ID
				if err := <-run(ctx, fast); err != nil {
					t.Fatal(err)
				}
				if err := <-first; !errors.Is(err, context.Canceled) {
					t.Fatalf("obsolete session: %v", err)
				}
				return
			}
			stop()
			if err := <-first; !errors.Is(err, context.Canceled) {
				t.Fatalf("owner: %v", err)
			}
			var pending []<-chan error
			for range 12 {
				pending = append(pending, run(ctx, slow))
			}
			if _, err := conn.Write([]byte{1}); err != nil {
				t.Fatal(err)
			}
			for _, result := range pending {
				if err := <-result; err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestStdioSessionReuseReconfigurationAndClose(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	testStdioSession(t, executable)
}

func testStdioSession(t *testing.T, executable string) {
	t.Helper()
	service := New(Config{LookupEnv: func(string, string) string { return "runtime-secret" }})
	t.Cleanup(func() { _ = service.Close() })
	server := Server{ID: "counter", Kind: "mcp", Transport: "stdio", Command: executable, Args: []string{"-test.run=^TestStdioFixtureProcess$"}, Env: map[string]string{"GATEWAY_B2_STDIO_HELPER": "1", "COUNTER_MARKER": "${MARKER}"}}
	tool := Tool{Name: "count"}
	call := func() counterResult {
		t.Helper()
		raw, err := service.CallMCP(context.Background(), server, tool, service.serverLookup(server), map[string]any{})
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(raw)
		if err != nil {
			t.Fatal(err)
		}
		var result counterResult
		if err := json.Unmarshal(b, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	first, second := call(), call()
	if first.Count != 1 || second.Count != 2 || first.PID != second.PID || second.Marker != "runtime-secret" {
		t.Fatalf("session not reused or env not expanded: %+v %+v", first, second)
	}
	// Ending one caller's context must not end the pooled process.
	ctx, cancel := context.WithCancel(context.Background())
	_, release, err := service.Session(ctx, server, service.serverLookup(server))
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	release()
	if next := call(); next.Count != 3 || next.PID != first.PID {
		t.Fatalf("caller cancellation ended session: %+v", next)
	}
	server.Env["COUNTER_MARKER"] = "changed"
	reconfigured := call()
	if reconfigured.Count != 1 || reconfigured.PID == first.PID || reconfigured.Marker != "changed" {
		t.Fatalf("reconfiguration retained stale process: %+v", reconfigured)
	}
	current, release, err := service.Session(context.Background(), server, service.serverLookup(server))
	if err != nil {
		t.Fatal(err)
	}
	release()
	if err := current.Close(); err != nil {
		t.Fatal(err)
	}
	stale := current
	var evictions sync.WaitGroup
	for range 8 {
		evictions.Go(func() { service.ForgetClosedSession(server.ID, stale, mcp.ErrConnectionClosed) })
	}
	evictions.Wait()
	restarted := call()
	service.ForgetClosedSession(server.ID, stale, mcp.ErrConnectionClosed)
	if next := call(); next.PID != restarted.PID || next.Count != 2 {
		t.Fatalf("stale eviction removed replacement: %+v", next)
	}
	if restarted.Count != 1 || restarted.PID == reconfigured.PID {
		t.Fatalf("closed session not discarded: %+v", restarted)
	}
	current, release, err = service.Session(context.Background(), server, service.serverLookup(server))
	if err != nil {
		t.Fatal(err)
	}
	release()
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := current.CallTool(context.Background(), &mcp.CallToolParams{Name: "count", Arguments: map[string]any{}}); !errors.Is(err, mcp.ErrConnectionClosed) {
		t.Fatalf("Close left pooled transport open: %v", err)
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestMCPImportAndResultShapes(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	for i, tc := range []struct {
		name    string
		result  *mcp.CallToolResult
		want    string
		wantErr string
	}{
		{"structured", &mcp.CallToolResult{StructuredContent: map[string]any{"answer": 42}}, `{"answer":42}`, ""},
		{"json", &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: `{"answer":42}`}}}, `{"answer":42}`, ""},
		{"text", &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "hello"}}}, `{"text":"hello"}`, ""},
		{"many", &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "a"}, &mcp.TextContent{Text: "b"}}}, `{"content":[{"type":"text","text":"a"},{"type":"text","text":"b"}]}`, ""},
		{"error", &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "failed"}}}, "", "failed"},
	} {
		server.AddTool(&mcp.Tool{Name: tc.name, Description: "Fixture " + strconv.Itoa(i), InputSchema: map[string]any{"type": "object"}, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) { return tc.result, nil })
	}
	host := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	defer host.Close()
	service := New(Config{})
	defer service.Close()
	source := Server{ID: "remote", Kind: "mcp", Endpoint: host.URL}
	imported, err := service.ImportTools(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if len(imported) != 5 {
		t.Fatalf("imported=%v", imported)
	}
	for _, tool := range imported {
		if tool.Enabled || !tool.ReadOnly || tool.ID != "remote."+tool.Name || tool.ServerID != "remote" {
			t.Fatalf("changed imported definition: %+v", tool)
		}
	}
	var wg sync.WaitGroup
	for _, tool := range imported {
		wg.Add(1)
		go func() {
			defer wg.Done()
			raw, err := service.CallMCP(context.Background(), source, tool, service.serverLookup(source), map[string]any{})
			if tool.Name == "error" {
				var fe *fault.Error
				if !errors.As(err, &fe) || fe.Kind != fault.Unprocessable || fe.Code != "tool_execution_error" || fe.Message != "failed" {
					t.Errorf("error=%v", err)
				}
				return
			}
			if err != nil {
				t.Error(err)
				return
			}
			b, err := json.Marshal(raw)
			if err != nil {
				t.Error(err)
				return
			}
			switch tool.Name {
			case "json", "structured":
				if string(b) != `{"answer":42}` {
					t.Errorf("%s=%s", tool.Name, b)
				}
			case "text":
				if string(b) != `{"text":"hello"}` {
					t.Errorf("text=%s", b)
				}
			case "many":
				var content map[string][]any
				if err := json.Unmarshal(b, &content); err != nil || len(content["content"]) != 2 {
					t.Errorf("content=%s err=%v", b, err)
				}
			}
		}()
	}
	wg.Wait()
}

func TestMCPImportErrorsHaveDomainKinds(t *testing.T) {
	service := New(Config{})
	defer service.Close()
	_, err := service.ImportTools(context.Background(), Server{ID: "absent", Transport: "stdio", Command: "/nonexistent/gateway-b2-test"})
	failure, ok := errors.AsType[*fault.Error](err)
	if !errors.Is(err, ErrUpstream) || !ok || failure.Kind != fault.Upstream || failure.Message != "连接 MCP 服务失败" {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := fmt.Sprint(failure); got == failure.Message {
		t.Fatal("transport cause lost")
	}
}

func TestCallMCPForwardsXMCPHeader(t *testing.T) {
	type listPRArgs struct {
		Owner string `json:"owner"`
		Repo  string `json:"repo"`
	}
	mcpServer := mcp.NewServer(&mcp.Implementation{Name: "github-stub", Version: "1"}, nil)
	mcp.AddTool(mcpServer, &mcp.Tool{Name: "list_pull_requests", Description: "List PRs"}, func(context.Context, *mcp.CallToolRequest, listPRArgs) (*mcp.CallToolResult, map[string]any, error) {
		return nil, map[string]any{"ok": true}, nil
	})

	var mu sync.Mutex
	var gotOwnerHeader, gotRepoHeader, gotAuth string
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return mcpServer }, nil)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Mcp-Param-owner") != "" || r.Header.Get("Mcp-Param-repo") != "" {
			mu.Lock()
			gotOwnerHeader = r.Header.Get("Mcp-Param-owner")
			gotRepoHeader = r.Header.Get("Mcp-Param-repo")
			gotAuth = r.Header.Get("Authorization")
			mu.Unlock()
		}
		handler.ServeHTTP(w, r)
	}))
	defer ts.Close()

	service := New(Config{})
	defer func() { _ = service.Close() }()

	srv := Server{
		ID:        "github",
		Kind:      "mcp",
		Transport: "http",
		Endpoint:  ts.URL,
		Headers:   map[string]string{"Authorization": "Bearer test-token"},
	}
	tool := Tool{
		ID:   "github.list_pull_requests",
		Name: "list_pull_requests",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"owner": map[string]any{"type": "string", "x-mcp-header": "owner"},
				"repo":  map[string]any{"type": "string", "x-mcp-header": "repo"},
			},
		},
	}

	res, err := service.CallMCP(context.Background(), srv, tool, service.serverLookup(srv), map[string]any{
		"owner": "DengNaichen",
		"repo":  "mcp-gateway",
	})
	if err != nil {
		t.Fatalf("CallMCP failed: %v", err)
	}
	b, _ := json.Marshal(res)
	if string(b) != `{"ok":true}` {
		t.Fatalf("unexpected result: %s", b)
	}

	mu.Lock()
	defer mu.Unlock()
	if gotOwnerHeader != "DengNaichen" || gotRepoHeader != "mcp-gateway" || gotAuth != "Bearer test-token" {
		t.Fatalf("unexpected headers: owner=%q repo=%q auth=%q", gotOwnerHeader, gotRepoHeader, gotAuth)
	}
}

func TestImportRestartsPagination(t *testing.T) {
	s := mcp.NewServer(&mcp.Implementation{Name: "pages", Version: "1"}, &mcp.ServerOptions{PageSize: 1})
	for _, name := range []string{"alpha", "beta"} {
		s.AddTool(&mcp.Tool{Name: name, InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return &mcp.CallToolResult{}, nil
		})
	}
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{JSONResponse: true})
	var first, second atomic.Int32
	var failAlways atomic.Bool
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			raw, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(raw))
			var msg struct {
				Method string
				Params struct{ Cursor string }
			}
			_ = json.Unmarshal(raw, &msg)
			if msg.Method == "tools/list" {
				if msg.Params.Cursor == "" {
					first.Add(1)
				} else if second.Add(1) == 1 || failAlways.Load() {
					w.WriteHeader(503)
					return
				}
			}
		}
		handler.ServeHTTP(w, r)
	}))
	defer host.Close()
	u := New(Config{})
	defer u.Close()
	srv := Server{ID: "pages", Kind: "mcp", Endpoint: host.URL}
	ts, err := u.ImportTools(t.Context(), srv)
	if err != nil || len(ts) != 2 || ts[0].Name == ts[1].Name || first.Load() != 2 || second.Load() != 2 {
		t.Fatalf("tools=%v first=%d second=%d err=%v", ts, first.Load(), second.Load(), err)
	}
	failAlways.Store(true)
	ts, err = u.ImportTools(t.Context(), srv)
	if err == nil || len(ts) != 0 {
		t.Fatalf("partial list escaped: %v %v", ts, err)
	}
}

func TestStdioHungStartupIsReaped(t *testing.T) {
	gate, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Close()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	u := New(Config{})
	defer u.Close()
	u.startupTimeout = time.Second
	s := Server{ID: "hung", Transport: "stdio", Command: executable, Args: []string{"-test.run=^TestStdioFixtureProcess$"}, Env: map[string]string{"GATEWAY_B2_STDIO_HELPER": "1", "HANDSHAKE_GATE": gate.Addr().String()}}
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, _, err := u.Session(ctx, s, u.serverLookup(s)); done <- err }()
	if err := gate.(*net.TCPListener).SetDeadline(time.Now().Add(4 * time.Second)); err != nil {
		t.Fatal(err)
	}
	conn, err := gate.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := <-done; !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
		t.Fatalf("startup error=%v parent=%v", err, ctx.Err())
	}
	if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var b [1]byte
	if _, err := conn.Read(b[:]); err != io.EOF && !(runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(10054))) {
		t.Fatalf("hung subprocess still connected: %v", err)
	}
	u.sessionMu.Lock()
	cached := u.sessions[s.ID]
	u.sessionMu.Unlock()
	if cached != nil {
		t.Fatal("hung generation still cached")
	}
}

func TestCrashedStdioDispatch(t *testing.T) {
	for _, tc := range []struct {
		name           string
		read, portable bool
		count          int
		code           string
	}{
		{"write", false, false, 1, "upstream_outcome_unknown"},
		{"session_bound", true, false, 1, "upstream_session_lost"},
		{"stateless", true, true, 2, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "calls")
			u := New(Config{StatelessStdioRead: func(Server, Tool) bool { return tc.portable }})
			defer u.Close()
			s := Server{ID: "crash" + tc.name, Kind: "mcp", Transport: "stdio", Command: exe, Args: []string{"-test.run=^TestStdioFixtureProcess$"}, Env: map[string]string{"GATEWAY_B2_STDIO_HELPER": "1", "CRASH_ONCE_FILE": path}}
			_, err = u.CallMCP(t.Context(), s, Tool{Name: "crash_once", ReadOnly: tc.read}, u.serverLookup(s), nil)
			raw, readErr := os.ReadFile(path)
			if readErr != nil || len(raw) != tc.count {
				t.Fatalf("dispatches=%d read=%v err=%v", len(raw), readErr, err)
			}
			if tc.code != "" {
				e, ok := errors.AsType[*fault.Error](err)
				if !ok || e.Code != tc.code {
					t.Fatalf("err=%v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}
