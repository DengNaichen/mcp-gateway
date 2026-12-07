package mcpserver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/mcpserver"
	"github.com/DengNaichen/mcp-gateway/core/policy"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/tooltrace"
)

func TestInvokeToolPoolsRemoteMCP(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	schema := map[string]any{"type": "object"}
	var tenant, subject, bearer atomic.Value
	peer := mcp.NewServer(&mcp.Implementation{Name: "upstream", Version: "1"}, nil)
	peer.AddTool(&mcp.Tool{Name: "list", InputSchema: schema}, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if req.Extra.Header.Get("Authorization") != "Bearer "+bearer.Load().(string) {
			t.Error("upstream call used a different bearer than its credential snapshot")
		}
		tenant := map[string]int{"one": 1, "two": 2}[req.Extra.Header.Get("X-Tenant")]
		return &mcp.CallToolResult{StructuredContent: map[string]any{"tenant": tenant, "session": req.Session.ID()}}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return peer }, &mcp.StreamableHTTPOptions{JSONResponse: true})
	var initializes, deletes atomic.Int32
	var expiry atomic.Int32
	var reject atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			deletes.Add(1)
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
			switch message.Method {
			case "server/discover":
				w.WriteHeader(http.StatusNotFound)
				return
			case "initialize":
				initializes.Add(1)
			case "tools/call":
				if status := expiry.Swap(0); status != 0 {
					if r.Header.Get("Mcp-Session-Id") == "" {
						t.Error("expiry test requires a stateful session")
					}
					reject.Store(true)
					w.WriteHeader(int(status))
					return
				}
			}
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(upstream.Close)
	server := registry.Server{ID: "pool", Kind: "mcp", Endpoint: upstream.URL, Enabled: true, Headers: map[string]string{"X-Tenant": "${TENANT}"}}
	snapshot := core.Snapshot{
		Catalog: registry.Registry{
			Servers: []registry.Server{server},
			Tools:   []registry.Tool{{ID: "pool.list", ServerID: server.ID, Name: "list", Enabled: true, ReadOnly: true, InputSchema: schema}},
		},
		Grants: []policy.BaselineGrant{{ServerID: server.ID, Access: "ro"}},
	}
	tenant.Store("one")
	subject.Store("alice")
	bearer.Store("first-token")
	tracer := tooltrace.New()
	t.Cleanup(func() { _ = tracer.Close() })
	runtime, err := core.New(core.Options{
		ResolveIdentity: func(context.Context) (core.Identity, error) {
			return core.Identity{Principal: policy.Principal{Subject: subject.Load().(string)}}, nil
		},
		ReadSnapshot: func(ctx context.Context, _ core.Identity, _ string, use func(context.Context, core.Snapshot) error) error {
			return use(ctx, snapshot)
		},
		Credentials: func(context.Context, core.Identity, registry.Server) (core.Credentials, error) {
			value := tenant.Load().(string)
			return core.Credentials{Lookup: func(string) string { return value }, BearerToken: bearer.Load().(string)}, nil
		},
		Audit: func(context.Context, core.Event) {}, Tracer: tracer, UpstreamRetry: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runtime.Close)
	gateway := mcpserver.Handler(runtime, mcpserver.Options{ErrorPayload: func(err error) map[string]any {
		t.Errorf("invoke error: %v", err)
		return map[string]any{"error": err.Error()}
	}})
	client := mcp.NewClient(&mcp.Implementation{Name: "pooled-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: "https://gateway.example/mcp", DisableStandaloneSSE: true,
		HTTPClient: &http.Client{Transport: serve(gateway, "gateway.example", "")},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	invoke := func(wantTenant int) string {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "invoke_tool", Arguments: map[string]any{"tool_id": "pool.list"}})
		if err != nil || result.IsError {
			t.Errorf("invoke_tool returned %+v, %v", result, err)
			return ""
		}
		raw, err := json.Marshal(result.StructuredContent)
		if err != nil {
			t.Errorf("marshal StructuredContent: %v", err)
			return ""
		}
		var payload struct {
			Data struct {
				Tenant  int    `json:"tenant"`
				Session string `json:"session"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Errorf("unmarshal StructuredContent: %v", err)
			return ""
		}
		if payload.Data.Tenant != wantTenant {
			t.Errorf("upstream tenant = %v, want %v", payload.Data.Tenant, wantTenant)
		}
		return payload.Data.Session
	}

	first := invoke(1)
	invoke(1)
	invoke(1)
	if count := initializes.Load(); count != 1 {
		t.Fatalf("3 consecutive invoke_tool calls initialized %d upstream sessions, want 1", count)
	}
	t.Log("3 consecutive invoke_tool calls initialized 1 upstream session")

	tenant.Store("two")
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() { invoke(2) })
	}
	group.Wait()
	if count := initializes.Load(); count != 2 {
		t.Fatalf("8 calls after changing the header initialized %d total sessions, want 2", count)
	}

	for _, status := range []int{http.StatusNotFound, http.StatusGone} {
		count := initializes.Load()
		expiry.Store(int32(status))
		reject.Store(false)
		if id := invoke(2); id == first || id == "" || !reject.Load() || initializes.Load() != count+1 {
			t.Fatalf("HTTP %d did not transparently reinitialize the upstream session", status)
		}
	}

	bearer.Store("second-token")
	alice := invoke(2)
	subject.Store("bob")
	if bob := invoke(2); bob == alice || bob == "" || initializes.Load() != 6 {
		t.Fatal("bearer rotation or principal change reused a previous upstream session")
	}
	runtime.Close()
	if deletes.Load() < 4 {
		t.Fatalf("only %d sessions received DELETE on eviction and shutdown", deletes.Load())
	}
}
