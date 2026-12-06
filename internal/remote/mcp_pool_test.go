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

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/oauth2"
)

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
