package mcpserver_test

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
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/otel/trace"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/approval"
	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/mcpserver"
	"github.com/DengNaichen/mcp-gateway/core/policy"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/routing"
	"github.com/DengNaichen/mcp-gateway/core/tooltrace"
)

// Serve a real HTTP handler at a non-loopback address without allocating a
// socket or requiring the build machine to have an external network interface.
type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func serve(h http.Handler, host, auth string) http.RoundTripper {
	return transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != host {
			return nil, fmt.Errorf("unexpected host %q", r.URL.Host)
		}
		r = r.Clone(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("192.0.2.1"), Port: 443}))
		r.RemoteAddr = "192.0.2.2:12345"
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Result(), nil
	})
}

type approvals struct {
	sync.Mutex
	draft approval.Request
	state string
}

func (a *approvals) Request(_ context.Context, r approval.Request) (approval.Prompt, error) {
	a.Lock()
	defer a.Unlock()
	a.draft, a.state = r, "pending"
	return approval.Prompt{Status: "approval_required", Challenge: approval.Challenge{ApprovalID: "ticket-1"}}, nil
}
func (a *approvals) Lookup(_ context.Context, id string) (approval.Record, error) {
	a.Lock()
	defer a.Unlock()
	if id != "ticket-1" {
		return approval.Record{}, errors.New("unknown ticket")
	}
	return approval.Record{Binding: a.draft.Binding, Status: a.state, RuleID: a.draft.RuleID, Challenge: approval.Challenge{ApprovalID: id}}, nil
}
func (a *approvals) Claim(_ context.Context, id, binding string) (string, error) {
	a.Lock()
	defer a.Unlock()
	if id != "ticket-1" || binding != a.draft.Binding || a.state != "approved" {
		return "", errors.New("ticket unavailable")
	}
	a.state = "executing"
	return "lease-1", nil
}
func (a *approvals) Revoke(context.Context, string, string) error {
	a.Lock()
	defer a.Unlock()
	a.state = "denied"
	return nil
}
func (a *approvals) Consume(_ context.Context, id, lease string) error {
	a.Lock()
	defer a.Unlock()
	if id != "ticket-1" || a.state != "executing" || lease != "lease-1" {
		return errors.New("bad lease")
	}
	a.state = "consumed"
	return nil
}

type subjectKey struct{}

func TestStatelessReplicasShareOnlyHostBackends(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	schema := map[string]any{"type": "object", "properties": map[string]any{"token": map[string]any{"type": "string"}}}
	catalog := registry.Registry{
		Servers: []registry.Server{{ID: "issues", Kind: "http", Enabled: true, Endpoint: "https://upstream.example", Headers: map[string]string{"X-Private": "${KEY}"}}},
		Tools:   []registry.Tool{{ID: "issues.edit", Name: "edit", ServerID: "issues", Enabled: true, Description: "Edit issue", Path: "/edit", Method: "POST", InputSchema: schema}},
	}
	grant := policy.BaselineGrant{ServerID: "issues", Access: "rw", Claims: &policy.Claims{Roles: []string{"editor"}, Attributes: map[string]string{"department": "support"}}}
	snap := core.Snapshot{Catalog: catalog, Grants: []policy.BaselineGrant{grant}, Rules: []policy.Rule{{ID: "review", Enabled: true, RepoKey: "*", ServiceID: "issues", Access: "rw", Effect: policy.EffectApprove}}, Routing: routing.Options{Local: true}, MaxTools: 5}
	tickets := new(approvals)
	const secret = "fixture-kms-value"
	var calls int
	upstream := serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer alice-oauth" || r.Header.Get("X-Private") != secret || r.URL.Path != "/edit" {
			t.Errorf("incorrect upstream credential or path")
		}
		calls++
		_, _ = fmt.Fprintf(w, `{"echo":"%s alice-oauth","token":"private"}`, secret)
	}), "upstream.example", "")
	var events []core.Event
	var mu sync.Mutex
	newReplica := func() http.Handler {
		tracer := tooltrace.New()
		t.Cleanup(func() { _ = tracer.Close() })
		runtime, err := core.New(core.Options{
			ResolveIdentity: func(ctx context.Context) (core.Identity, error) {
				p, ok := ctx.Value(subjectKey{}).(policy.Principal)
				if !ok {
					return core.Identity{}, fault.New(fault.Unauthorized, "Missing principal", nil)
				}
				return core.Identity{Principal: p}, nil
			},
			ReadSnapshot: func(ctx context.Context, _ core.Identity, _ string, use func(context.Context, core.Snapshot) error) error {
				return use(ctx, snap)
			},
			Credentials: func(_ context.Context, id core.Identity, _ registry.Server) (core.Credentials, error) {
				return core.Credentials{Transport: upstream, BearerToken: id.Principal.Subject + "-oauth", Lookup: func(k string) string {
					if k == "KEY" {
						return secret
					}
					return ""
				}}, nil
			},
			Tracer: tracer, Approvals: tickets, Audit: func(_ context.Context, e core.Event) { mu.Lock(); defer mu.Unlock(); events = append(events, e) },
		})
		if err != nil {
			t.Fatal(err)
		}
		handler := mcpserver.Handler(runtime, mcpserver.Options{Implementation: mcp.Implementation{Name: "external", Version: "1"}})
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			subject := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			p := policy.Principal{Subject: subject, Roles: []string{"editor"}, Attributes: map[string]string{"department": "support"}}
			switch subject {
			case "alice", "bob":
			case "viewer":
				p.Roles = nil
			case "sales":
				p.Attributes["department"] = "sales"
			default:
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			handler.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), subjectKey{}, p)))
		})
	}
	connect := func(h http.Handler, subject string) *mcp.ClientSession {
		client := mcp.NewClient(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
		session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: "https://gateway.example/mcp", HTTPClient: &http.Client{Transport: serve(h, "gateway.example", "Bearer "+subject)}, DisableStandaloneSSE: true}, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = session.Close() })
		return session
	}
	call := func(session *mcp.ClientSession, name string, args map[string]any, wantErr bool) map[string]any {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if result.IsError != wantErr {
			t.Fatalf("%s error=%t, payload=%v", name, result.IsError, result.StructuredContent)
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(result.Content[0].(*mcp.TextContent).Text), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	first, second := newReplica(), newReplica()
	alice := connect(first, "alice")
	bad := call(alice, "invoke_tool", map[string]any{"tool_id": "issues.edit", "arguments": map[string]any{}, "unknown": true}, true)
	if bad["status"] != float64(http.StatusBadRequest) {
		t.Fatal(bad)
	}
	if len(events) != 1 || events[0].Status != "error" || events[0].Kind != "invoke" || events[0].Subject != "alice" {
		t.Fatalf("transport rejection audit: %+v", events)
	}
	discover := map[string]any{"intent": "edit issue"}
	if result := call(alice, "discover_tools", discover, false); len(result["tools"].([]any)) != 1 {
		t.Fatal(result)
	}
	for _, subject := range []string{"viewer", "sales"} {
		session := connect(first, subject)
		if result := call(session, "discover_tools", discover, false); len(result["tools"].([]any)) != 0 {
			t.Fatal(result)
		}
		if result := call(session, "invoke_tool", map[string]any{"tool_id": "issues.edit", "arguments": map[string]any{}}, true); result["code"] != "policy_denied" {
			t.Fatal(result)
		}
	}
	args := map[string]any{"tool_id": "issues.edit", "arguments": map[string]any{"token": "private"}}
	out := call(alice, "invoke_tool", args, false)
	if out["status"] != "approval_required" || tickets.draft.Subject != "alice" || tickets.draft.Arguments.(map[string]any)["token"] != "[redacted]" {
		t.Fatalf("draft=%+v", tickets.draft)
	}
	args["approval_id"] = out["approval"].(map[string]any)["approval_id"]
	next := connect(second, "alice")
	if out := call(next, "invoke_tool", args, false); out["status"] != "approval_pending" {
		t.Fatal(out)
	}
	tickets.Lock()
	tickets.state = "approved"
	tickets.Unlock()
	if out := call(connect(second, "bob"), "invoke_tool", args, true); out["code"] != "approval_invalid" {
		t.Fatal(out)
	}
	args["arguments"] = map[string]any{"token": "changed"}
	if out := call(next, "invoke_tool", args, true); out["code"] != "approval_invalid" {
		t.Fatal(out)
	}
	args["arguments"] = map[string]any{"token": "private"}
	data := call(next, "invoke_tool", args, false)["data"].(map[string]any)
	if data["echo"] != "[redacted] [redacted]" || data["token"] != "[redacted]" {
		t.Fatal(data)
	}
	if out := call(next, "invoke_tool", args, true); out["code"] != "approval_invalid" {
		t.Fatal(out)
	}
	if tickets.state != "consumed" || calls != 1 {
		t.Fatalf("state=%s calls=%d", tickets.state, calls)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, e := range events {
		if e.Status == "success" && e.Subject == "alice" && e.Meta.ApprovalID == "ticket-1" {
			trace := e.Detail.(map[string]any)["trace"].(tooltrace.Snapshot)
			if trace.TraceID == "" || len(trace.Steps) == 0 {
				t.Fatal(trace)
			}
			return
		}
	}
	t.Fatal("missing approved invocation in audit sink")
}

func TestRemoteMCPUsesRequestCredentialsBeforeProjection(t *testing.T) {
	schema := map[string]any{"type": "object", "properties": map[string]any{"repo": map[string]any{"type": "string", "x-mcp-header": "repo"}}}
	peer := mcp.NewServer(&mcp.Implementation{Name: "issues", Version: "1"}, nil)
	peer.AddTool(&mcp.Tool{Name: "list", InputSchema: schema}, func(_ context.Context, r *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if info := r.ClientInfo(); info == nil || info.Name != "test-host" || info.Version != "2" {
			t.Errorf("upstream client identity: %+v", info)
		}
		if r.Extra.Header.Get("Mcp-Param-repo") != "docs" {
			t.Error("missing MCP parameter header")
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: `{"items":[{"owner":"alice-token","private":"value","other":"discard"}]}`}}}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return peer }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	upstream := serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if deadline, ok := r.Context().Deadline(); !ok || time.Until(deadline) > 5*time.Second {
			t.Error("upstream request lacks the configured timeout")
		}
		if r.Header.Get("Authorization") != "Bearer alice-token" {
			t.Fatal("wrong upstream bearer token")
		}
		handler.ServeHTTP(w, r)
	}), "remote.example", "")
	tracer := tooltrace.New()
	t.Cleanup(func() { _ = tracer.Close() })
	snap := core.Snapshot{Catalog: registry.Registry{
		Servers: []registry.Server{{ID: "svc", Kind: "mcp", Transport: "http", Enabled: true, OAuth: true, Endpoint: "https://remote.example/mcp", RedactFields: []string{"items.private"}}},
		Tools:   []registry.Tool{{ID: "svc.list", Name: "list", Enabled: true, ReadOnly: true, ServerID: "svc", InputSchema: schema}},
	}, Grants: []policy.BaselineGrant{{ServerID: "svc", Access: "ro"}}}
	var audit core.Event
	runtime, err := core.New(core.Options{
		UpstreamTimeout:        5 * time.Second,
		UpstreamImplementation: mcp.Implementation{Name: "test-host", Version: "2"},
		ResolveIdentity: func(context.Context) (core.Identity, error) {
			return core.Identity{Principal: policy.Principal{Subject: "alice"}}, nil
		},
		ReadSnapshot: func(ctx context.Context, _ core.Identity, _ string, use func(context.Context, core.Snapshot) error) error {
			return use(ctx, snap)
		},
		Credentials: func(_ context.Context, i core.Identity, _ registry.Server) (core.Credentials, error) {
			return core.Credentials{BearerToken: i.Principal.Subject + "-token", Transport: upstream}, nil
		},
		Audit: func(_ context.Context, event core.Event) { audit = event }, Tracer: tracer,
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err := runtime.Invoke(t.Context(), core.InvokeRequest{ToolID: "svc.list", Arguments: map[string]any{"repo": "docs"}, Fields: []string{"items.owner", "items.private"}})
	if err != nil {
		t.Fatal(err)
	}
	if audit.ID == "" || audit.ID != out.ID || audit.TraceID == "" || audit.Duration <= 0 {
		t.Fatalf("invoke %q, event %+v", out.ID, audit)
	}
	raw, err := json.Marshal(out.Data)
	if err != nil || string(raw) != `{"items":[{"owner":"[redacted]","private":"[redacted]"}]}` {
		t.Fatalf("response %s, %v", raw, err)
	}
}

func TestHostServer(t *testing.T) {
	ctx := t.Context()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/read" || r.Header.Get("Authorization") != "Bearer upstream-secret" {
			t.Errorf("unexpected upstream request: %s", r.URL.Path)
		}
		_, _ = fmt.Fprint(w, `{"value":"upstream-secret"}`)
	}))
	t.Cleanup(upstream.Close)

	schema := map[string]any{"type": "object"}
	snapshot := core.Snapshot{
		Catalog: registry.Registry{
			Servers: []registry.Server{{ID: "docs", Kind: "http", Endpoint: upstream.URL, Enabled: true}},
			Tools: []registry.Tool{
				{ID: "docs.read", ServerID: "docs", Path: "/read", Enabled: true, ReadOnly: true, InputSchema: schema},
				{ID: "docs.write", ServerID: "docs", Path: "/write", Enabled: true, InputSchema: schema},
			},
		},
		Routing: routing.Options{Local: true}, MaxTools: 2,
		Grants: []policy.BaselineGrant{{ServerID: "docs", Access: "ro", Claims: &policy.Claims{Subject: "reader"}}},
	}
	tracer := tooltrace.New()
	t.Cleanup(func() { _ = tracer.Close() })
	runtime, err := core.New(core.Options{
		ResolveIdentity: func(ctx context.Context) (core.Identity, error) {
			p, ok := ctx.Value(subjectKey{}).(policy.Principal)
			if !ok {
				return core.Identity{}, fault.New(fault.Unauthorized, "missing principal", nil)
			}
			return core.Identity{Principal: p}, nil
		},
		ReadSnapshot: func(ctx context.Context, _ core.Identity, _ string, use func(context.Context, core.Snapshot) error) error {
			return use(ctx, snapshot)
		},
		Credentials: func(context.Context, core.Identity, registry.Server) (core.Credentials, error) {
			return core.Credentials{BearerToken: "upstream-secret"}, nil
		},
		Audit: func(context.Context, core.Event) {}, Tracer: tracer,
	})
	if err != nil {
		t.Fatal(err)
	}

	caps := &mcp.ServerCapabilities{}
	caps.AddExtension("example.com/docs", nil)
	server := mcp.NewServer(&mcp.Implementation{Name: "docs-host", Version: "1"}, &mcp.ServerOptions{Capabilities: caps})
	mcpserver.RegisterTools(server, runtime, mcpserver.Options{})
	const uri = "docs://host/guide"
	server.AddResource(&mcp.Resource{URI: uri, Name: "guide"}, func(ctx context.Context, _ *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		if trace.SpanContextFromContext(ctx).TraceID().String() != "00112233445566778899aabbccddeeff" {
			return nil, errors.New("missing host trace")
		}
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, Text: "reader guide"}}}, nil
	})
	const bodyLimit = 8 << 10
	handler := mcpserver.HTTPHandler(server, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, MaxRequestBodyBytes: bodyLimit})
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer host-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), subjectKey{}, policy.Principal{Subject: "reader"})))
	}))
	t.Cleanup(host.Close)
	httpClient := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		r = r.Clone(r.Context())
		r.Header.Set("Authorization", "Bearer host-token")
		r.Header.Set("traceparent", "00-00112233445566778899aabbccddeeff-0011223344556677-01")
		return http.DefaultTransport.RoundTrip(r)
	})}
	// A larger, otherwise valid discovery request must hit the host's HTTP limit.
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"discover_tools","arguments":{"intent":"` + strings.Repeat("a", bodyLimit) + `"}}}`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, host.URL, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("host body limit: got HTTP %d", resp.StatusCode)
	}

	client := mcp.NewClient(&mcp.Implementation{Name: "reader", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: host.URL, HTTPClient: httpClient}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	if _, ok := session.InitializeResult().Capabilities.Extensions["example.com/docs"]; !ok {
		t.Fatal("host extension missing from capabilities")
	}
	resources, err := session.ListResources(ctx, nil)
	if err != nil || len(resources.Resources) != 1 || resources.Resources[0].URI != uri {
		t.Fatalf("list resources: %v, %v", resources, err)
	}
	resource, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
	if err != nil || len(resource.Contents) != 1 || resource.Contents[0].Text != "reader guide" {
		t.Fatalf("read resource: %v, %v", resource, err)
	}

	call := func(name string, args map[string]any, wantError bool, dst any) {
		t.Helper()
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || result.IsError != wantError {
			t.Fatalf("%s: %v, %v", name, result, err)
		}
		if err := json.Unmarshal([]byte(result.Content[0].(*mcp.TextContent).Text), dst); err != nil {
			t.Fatal(err)
		}
	}
	var discovered mcpserver.DiscoverResult
	call("discover_tools", map[string]any{"intent": "read docs"}, false, &discovered)
	if len(discovered.Tools) != 1 || discovered.Tools[0].ToolID != "docs.read" {
		t.Fatal(discovered)
	}
	var output mcpserver.InvokeResult
	call("invoke_tool", map[string]any{"tool_id": "docs.read", "arguments": map[string]any{}}, false, &output)
	if data, ok := output.Data.(map[string]any); !ok || data["value"] != "[redacted]" {
		t.Fatal(output)
	}
	var denied struct{ Code string }
	call("invoke_tool", map[string]any{"tool_id": "docs.write", "arguments": map[string]any{}}, true, &denied)
	if denied.Code != "policy_denied" {
		t.Fatal(denied)
	}
}

type timedApprovals struct {
	approvals
	claimed, consumed atomic.Int32
}

func (*timedApprovals) ExecutionLeaseDuration() time.Duration { return 4 * time.Second }
func (a *timedApprovals) Claim(ctx context.Context, id, binding string) (string, error) {
	lease, err := a.approvals.Claim(ctx, id, binding)
	if err == nil {
		a.claimed.Add(1)
	}
	return lease, err
}
func (a *timedApprovals) Consume(ctx context.Context, id, lease string) error {
	a.consumed.Add(1)
	return a.approvals.Consume(ctx, id, lease)
}

func TestApprovedMCPWriteRecoversHandshakeWithinLease(t *testing.T) {
	tickets := new(timedApprovals)
	tracer := tooltrace.New()
	defer tracer.Close()
	var opens, writes atomic.Int32
	upstream := mcp.NewServer(&mcp.Implementation{Name: "issues", Version: "1"}, nil)
	upstream.AddTool(&mcp.Tool{Name: "create", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		writes.Add(1)
		return &mcp.CallToolResult{}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return upstream }, nil)
	transport := transport(func(r *http.Request) (*http.Response, error) {
		if r.Method == "POST" {
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			r.Body = io.NopCloser(bytes.NewReader(raw))
			var req struct{ Method string }
			_ = json.Unmarshal(raw, &req)
			if req.Method == "server/discover" {
				opens.Add(1)
			}
			if opens.Load() == 1 {
				w := httptest.NewRecorder()
				w.WriteHeader(503)
				return w.Result(), nil
			}
			if req.Method == "tools/call" {
				deadline, ok := r.Context().Deadline()
				if !ok || time.Until(deadline) > tickets.ExecutionLeaseDuration() {
					t.Error("execution exceeded lease deadline")
				}
			}
		}
		return serve(handler, "upstream.example", "").RoundTrip(r)
	})
	catalog := registry.Registry{Servers: []registry.Server{{ID: "issues", Kind: "mcp", Endpoint: "https://upstream.example/mcp", Enabled: true}}, Tools: []registry.Tool{{ID: "issues.create", ServerID: "issues", Name: "create", Enabled: true, InputSchema: map[string]any{"type": "object"}}}}
	snap := core.Snapshot{Catalog: catalog, Mode: policy.ScopeBypass, Rules: []policy.Rule{{ID: "review", RepoKey: "*", Enabled: true, Effect: policy.EffectApprove, ServiceID: "issues", Access: "rw"}}}
	runtime, err := core.New(core.Options{ResolveIdentity: func(context.Context) (core.Identity, error) { return core.Identity{}, nil }, Credentials: func(context.Context, core.Identity, registry.Server) (core.Credentials, error) {
		return core.Credentials{Transport: transport}, nil
	}, ReadSnapshot: func(ctx context.Context, _ core.Identity, _ string, use func(context.Context, core.Snapshot) error) error {
		return use(ctx, snap)
	}, Audit: func(context.Context, core.Event) {}, Tracer: tracer, Approvals: tickets})
	if err != nil {
		t.Fatal(err)
	}
	req := core.InvokeRequest{ToolID: "issues.create"}
	challenge, err := runtime.Invoke(t.Context(), req)
	if err != nil || challenge.Approval == nil {
		t.Fatalf("challenge=%+v err=%v", challenge, err)
	}
	tickets.Lock()
	tickets.state = "approved"
	tickets.Unlock()
	req.ApprovalID = challenge.Approval.ApprovalID
	if _, err = runtime.Invoke(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	if _, err = runtime.Invoke(t.Context(), req); err == nil {
		t.Fatal("consumed approval reused")
	}
	if opens.Load() != 2 || writes.Load() != 1 || tickets.claimed.Load() != 1 || tickets.consumed.Load() != 1 {
		t.Fatalf("opens=%d writes=%d claims=%d consumes=%d", opens.Load(), writes.Load(), tickets.claimed.Load(), tickets.consumed.Load())
	}
}
