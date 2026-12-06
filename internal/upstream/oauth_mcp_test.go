package upstream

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

func TestCachedOAuthMCPPoolRetiresOnRotationAndLogout(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	peer := mcp.NewServer(&mcp.Implementation{Name: "protected", Version: "1"}, nil)
	peer.AddTool(&mcp.Tool{Name: "read", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return peer }, &mcp.StreamableHTTPOptions{JSONResponse: true})
	var initializes atomic.Int32
	deletes := make(chan string, 4)
	var want atomic.Value
	want.Store("Bearer original")
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			deletes <- r.Header.Get("Authorization")
		}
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
			if r.Header.Get("Authorization") != want.Load().(string) {
				t.Error("MCP POST used the wrong OAuth token")
			}
			switch message.Method {
			case "server/discover":
				w.WriteHeader(http.StatusNotFound)
				return
			case "initialize":
				initializes.Add(1)
			}
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(host.Close)

	u := New(Config{})
	u.listenCallback = func(Server) (*oauthCallback, func(), error) {
		t.Error("cached OAuth invocation attempted to bind a listener")
		return nil, nil, errors.New("unexpected browser flow")
	}
	t.Cleanup(func() { _ = u.Close() })
	server := Server{ID: "protected", Endpoint: host.URL, Kind: "mcp", OAuth: true}
	source, err := u.newOAuthSource(oauthSessionKey(server), &oauth2.Config{}, &oauth2.Token{AccessToken: "original"}, ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	tool := Tool{Name: "read", ReadOnly: true}
	call := func() error {
		_, err := u.CallMCP(WithoutInteractiveOAuth(ctx), server, tool, nil, nil)
		return err
	}
	for range 3 {
		if err := call(); err != nil {
			t.Fatal(err)
		}
	}
	if count := initializes.Load(); count != 1 {
		t.Fatalf("cached OAuth initialized %d sessions for 3 calls, want 1", count)
	}
	expectDelete := func(want string) {
		t.Helper()
		select {
		case token := <-deletes:
			if token != want {
				t.Fatal("DELETE used a token from a different session")
			}
		case <-ctx.Done():
			t.Fatal("pool did not close the old session")
		}
	}

	cached := source.(*oauthSessionSource)
	cached.mu.Lock()
	cached.source = oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "rotated"})
	cached.mu.Unlock()
	want.Store("Bearer rotated")
	if err := call(); err != nil {
		t.Fatal(err)
	}
	if count := initializes.Load(); count != 2 {
		t.Fatalf("OAuth rotation initialized %d total sessions, want 2", count)
	}
	expectDelete("Bearer original")
	join, err := u.CancelOAuthAfter(server.ID, true, func(bool) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	join()
	expectDelete("Bearer rotated")
	if err := call(); !errors.Is(err, errOAuthExpired) {
		t.Fatalf("logged-out call returned %v, want expired OAuth", err)
	}
}
