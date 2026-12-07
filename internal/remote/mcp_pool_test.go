package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/fault"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/oauth2"
)

func TestMCPPoolLimitsConcurrentNegotiation(t *testing.T) {
	pool := &MCPPool{MaxSessions: 1}
	defer pool.Close()
	entered := make(chan struct{})
	var first atomic.Bool
	release := make(chan struct{})
	tr := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if first.CompareAndSwap(false, true) {
			close(entered)
		}
		select {
		case <-release:
		case <-r.Context().Done():
		}
		return nil, context.Canceled
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	server := Server{ID: "service", Endpoint: "https://pool.test"}
	go func() { _, err := pool.Open(ctx, server, nil, MCPConnection{Principal: "one", Base: tr}); done <- err }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("configured transport was not called")
	}
	_, err := pool.Open(ctx, server, nil, MCPConnection{Principal: "two", Base: tr})
	if e, ok := errors.AsType[*fault.Error](err); !ok || e.Code != "mcp_pool_full" {
		t.Fatalf("capacity error: %v", err)
	}
	close(release)
	cancel()
	<-done
}

func TestMCPPoolClosesIdleSessionsAndRejectsStaleGeneration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	peer := mcp.NewServer(&mcp.Implementation{Name: "upstream", Version: "1"}, nil)
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return peer }, &mcp.StreamableHTTPOptions{JSONResponse: true})
	deleted := make(chan string, 3)
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			deleted <- r.Header.Get("Mcp-Session-Id")
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(host.Close)
	pool := &MCPPool{idleTimeout: 10 * time.Millisecond}
	t.Cleanup(pool.Close)
	server := Server{ID: "idle", Endpoint: host.URL}
	target := MCPConnection{Implementation: mcp.Implementation{Name: "pool-test", Version: "1"}}
	open := func() SessionHandle {
		t.Helper()
		h, err := OpenMCP(ctx, false, func(ctx context.Context) (SessionHandle, error) { return pool.Open(ctx, server, nil, target) })
		if err != nil {
			t.Fatal(err)
		}
		if h.Session.ID() == "" {
			t.Fatal("mock server did not initialize a stateful session")
		}
		return h
	}
	awaitDelete := func(id string) {
		t.Helper()
		select {
		case got := <-deleted:
			if got != id {
				t.Fatalf("deleted session %q, want %q", got, id)
			}
		case <-ctx.Done():
			t.Fatal("pool failed to close the session")
		}
	}

	first := open()
	first.Release()
	awaitDelete(first.Session.ID())
	second := open()
	if second.Session == first.Session {
		t.Fatal("idle session was reused")
	}
	pool.Invalidate(server.ID)
	second.Release()
	awaitDelete(second.Session.ID())
	if _, err := pool.Open(ctx, server, nil, target); !errors.Is(err, context.Canceled) {
		t.Fatalf("outdated configuration refilled the pool: %v", err)
	}
	target.Generation = pool.Generation(server.ID)
	last := open()
	last.Release()
	pool.Close()
	awaitDelete(last.Session.ID())
}

type changingMCPAuth struct {
	token   string
	changed *atomic.Bool
	rotate  func()
}

func (a *changingMCPAuth) TokenSource(context.Context) (oauth2.TokenSource, error) {
	return oauth2.StaticTokenSource(&oauth2.Token{AccessToken: a.token}), nil
}

func (a *changingMCPAuth) Authorize(_ context.Context, _ *http.Request, resp *http.Response) error {
	closeBody(resp)
	a.changed.Store(true)
	a.rotate()
	return ErrMCPReauthorize
}

func TestMCPPoolCompletesAuthorizationOnNewSession(t *testing.T) {
	for _, challenge := range []string{"server/discover", "tools/call"} {
		t.Run(challenge, func(t *testing.T) {
			var changed atomic.Bool
			var calls atomic.Int32
			peer := mcp.NewServer(&mcp.Implementation{Name: "protected", Version: "1"}, nil)
			peer.AddTool(&mcp.Tool{Name: "read", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				calls.Add(1)
				return &mcp.CallToolResult{}, nil
			})
			handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return peer }, &mcp.StreamableHTTPOptions{JSONResponse: true})
			var originalID atomic.Value
			originalID.Store("")
			host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					raw, err := io.ReadAll(r.Body)
					if err != nil {
						t.Error(err)
						return
					}
					r.Body = io.NopCloser(bytes.NewReader(raw))
					var message struct{ Method string }
					if err := json.Unmarshal(raw, &message); err != nil {
						t.Error(err)
						return
					}
					if message.Method == challenge && !changed.Load() {
						originalID.Store(r.Header.Get("Mcp-Session-Id"))
						w.WriteHeader(http.StatusForbidden)
						return
					}
					if message.Method == "tools/call" && (r.Header.Get("Authorization") != "Bearer new" || r.Header.Get("Mcp-Session-Id") == originalID.Load().(string)) {
						t.Error("authorized tool request did not use a new MCP session and credential")
					}
					if message.Method == "server/discover" {
						w.WriteHeader(http.StatusNotFound)
						return
					}
				}
				handler.ServeHTTP(w, r)
			}))
			t.Cleanup(host.Close)
			var pool MCPPool
			t.Cleanup(pool.Close)
			server := Server{ID: "protected", Endpoint: host.URL}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			ctx, report := Observe(ctx, 1)
			_, err := InvokeMCP(ctx, server, Tool{Name: "read", ReadOnly: true}, nil, true, func(ctx context.Context) (SessionHandle, error) {
				token := "old"
				if changed.Load() {
					token = "new"
				}
				return pool.Open(ctx, server, nil, MCPConnection{
					Bearer: token, Generation: pool.Generation(server.ID),
					Implementation: mcp.Implementation{Name: "pool-test", Version: "1"},
					OAuth: &changingMCPAuth{token: token, changed: &changed, rotate: func() {
						pool.InvalidateAuth(server.ID)
					}},
				})
			})
			if err != nil || calls.Load() != 1 || !changed.Load() {
				t.Fatalf("authorized invocation executed %d tools, authorization changed=%v, error=%v", calls.Load(), changed.Load(), err)
			}
			if report.Attempts != 1 {
				t.Fatalf("authorization continuation consumed a transient retry: %+v", report)
			}
		})
	}
}

func TestMCPPoolFirstWaiterCanLeave(t *testing.T) {
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	joined, unblock := make(chan struct{}), make(chan struct{})
	peer := mcp.NewServer(&mcp.Implementation{Name: "peer", Version: "1"}, nil)
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return peer }, nil)
	var blocked atomic.Bool
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if blocked.CompareAndSwap(false, true) {
			close(joined)
			select {
			case <-unblock:
			case <-r.Context().Done():
				return
			}
		}
		handler.ServeHTTP(w, r)
	}))
	defer host.Close()
	pool := new(MCPPool)
	defer pool.Close()
	open := func(ctx context.Context, done chan<- error) {
		h, err := pool.Open(ctx, Server{ID: "one", Endpoint: host.URL}, nil, MCPConnection{Implementation: mcp.Implementation{Name: "client", Version: "1"}})
		if err == nil {
			h.Release()
		}
		done <- err
	}
	first, cancel := context.WithCancel(ctx)
	defer cancel()
	firstErr, secondErr := make(chan error, 1), make(chan error, 1)
	go open(first, firstErr)
	select {
	case <-joined:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	go open(ctx, secondErr)
	for {
		pool.mu.Lock()
		entry := pool.entries[mcpPoolKey{"one", ""}]
		waiting := entry != nil && entry.users == 2
		pool.mu.Unlock()
		if waiting {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(time.Millisecond):
		}
	}
	cancel()
	if err := <-firstErr; !errors.Is(err, context.Canceled) {
		t.Fatalf("first caller: %v", err)
	}
	close(unblock)
	if err := <-secondErr; err != nil {
		t.Fatalf("remaining waiter: %v", err)
	}
}
