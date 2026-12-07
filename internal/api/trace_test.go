package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	coltrace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/routing"
	"github.com/DengNaichen/mcp-gateway/core/tooltrace"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/argbind"
	"github.com/DengNaichen/mcp-gateway/internal/gateway"
	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

func TestMCPToolTraces(t *testing.T) {
	t.Setenv("GATEWAY_ROUTING", "hierarchical,bm25,refine")
	exported := make(chan *coltrace.ExportTraceServiceRequest, 8)
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		request := new(coltrace.ExportTraceServiceRequest)
		if err := proto.Unmarshal(body, request); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		exported <- request
		w.Header().Set("Content-Type", "application/x-protobuf")
		w.WriteHeader(http.StatusOK)
	}))
	defer collector.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", collector.URL)
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_COMPRESSION", "none")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_HEADERS", "")

	dir := t.TempDir()
	g, svcs, err := gateway.New(dir, "http://127.0.0.1:8788")
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	defer func() {
		if !closed {
			_ = g.Close()
		}
	}()
	useKeywordModel(t, g, svcs)
	registerMultiServiceUpstream(t, svcs.Registry)
	var upstreamCalls atomic.Int32
	const privateBody = "private response must not enter trace"
	flaky := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if upstreamCalls.Add(1) == 1 {
			http.Error(w, privateBody, http.StatusServiceUnavailable)
			return
		}
		respond(w, 200, map[string]bool{"ok": true})
	}))
	defer flaky.Close()
	// Give the selected service enough tools for discovery to record local recall.
	if err := svcs.Registry.Update(func(r registry.Registry) (registry.Registry, error) {
		for i, s := range r.Servers {
			if s.ID == "github" {
				r.Servers[i].Endpoint = flaky.URL
			}
		}
		for idx, tool := range r.Tools {
			if tool.ID == "github.list" {
				r.Tools[idx].Description = "Find a GitHub tool"
				for i := range routing.DefaultBM25Threshold {
					extra := tool
					extra.Name = fmt.Sprintf("extra_%d", i)
					extra.ID = "github." + extra.Name
					extra.Description = "Extra GitHub operation"
					r.Tools = append(r.Tools, extra)
				}
				break
			}
		}
		return r, nil
	}); err != nil {
		t.Fatal(err)
	}
	host := httptest.NewServer(Handler(g, svcs))
	defer host.Close()

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "codex-trace-test"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: host.URL + "/mcp?agent=codex"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSession(session)
	call := func(name string, args map[string]any, hostSession, turn string, meta mcp.Meta) {
		t.Helper()
		if turn != "" {
			key := scopeKey(t, dir)
			field := workspace.CurrentContextField()
			hash, err := argbind.CanonicalArgsHash(args, field)
			if err != nil {
				t.Fatal(err)
			}
			signed, err := workspace.SignToken(key, workspace.Claims{
				Agent: "codex", Cwd: dir, SID: hostSession, Turn: turn, CallID: name + "@" + turn, Op: name, ArgsHash: hash,
			})
			if err != nil {
				t.Fatal(err)
			}
			args[field] = signed
		}
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args, Meta: meta})
		if err != nil || result.IsError {
			t.Fatalf("%s: %v, %+v", name, err, result)
		}
	}

	call("discover_tools", map[string]any{"intent": "find github tool"}, "session-a", "first", nil)
	call("invoke_tool", map[string]any{"tool_id": "github.list", "arguments": map[string]any{}}, "session-a", "first", nil)
	call("invoke_tool", map[string]any{"tool_id": "github.list", "arguments": map[string]any{}}, "session-a", "second", nil)
	// The same host turn ID in another session is a different turn.
	call("invoke_tool", map[string]any{"tool_id": "github.list", "arguments": map[string]any{}}, "session-b", "first", nil)

	parent := "00-123456789012345678901234567890ab-1234567890123456-01"
	call("invoke_tool", map[string]any{"tool_id": "github.list", "arguments": map[string]any{}}, "", "", mcp.Meta{"traceparent": parent})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, host.URL+"/api/tools/github.list/schema", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("traceparent", parent)
	direct, err := host.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = direct.Body.Close()
	if direct.StatusCode != http.StatusOK {
		t.Fatalf("REST schema returned %d", direct.StatusCode)
	}
	call("invoke_tool", map[string]any{"tool_id": "github.list", "arguments": map[string]any{}}, "", "", nil)

	req, err = http.NewRequestWithContext(ctx, http.MethodGet, host.URL+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := host.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var events []apitypes.Event
	if err := json.NewDecoder(res.Body).Decode(&events); err != nil {
		t.Fatal(err)
	}
	for _, event := range events {
		if strings.Contains(string(event.Detail), privateBody) {
			t.Fatal("raw retry failure in audit")
		}
		if event.Kind == "agent" && workspace.IsMetaTool(event.Title) {
			t.Fatalf("meta-tool call also recorded a transport-level agent event: %+v", event)
		}
	}
	groups := map[string]map[string]int{}
	var discovery, invocation tooltrace.Snapshot
	for _, event := range events {
		var payload struct {
			Trace tooltrace.Snapshot `json:"trace"`
		}
		if err := json.Unmarshal(event.Detail, &payload); err != nil {
			t.Fatal(err)
		}
		snapshot := payload.Trace
		if snapshot.Group != "" {
			want := "host_turn"
			if snapshot.TraceID == "123456789012345678901234567890ab" {
				want = "traceparent"
			}
			if snapshot.Root.Attributes["gateway.group_source"] != want {
				t.Fatalf("wrong group source: %+v", snapshot.Root)
			}
		}
		if snapshot.Root.ID == "" {
			continue
		}
		if groups[snapshot.Group] == nil {
			groups[snapshot.Group] = map[string]int{}
		}
		groups[snapshot.Group][event.Kind]++
		if snapshot.TraceID == "123456789012345678901234567890ab" && snapshot.Root.ParentID != "1234567890123456" {
			t.Fatalf("wrong upstream parent: %+v", snapshot)
		}
		switch event.Kind {
		case "discover":
			discovery = snapshot
		case "invoke":
			if snapshot.Root.Attributes["gen_ai.tool.call.id"] == "invoke_tool@first" {
				if len(snapshot.Steps) == 1 && snapshot.Steps[0].Attributes["gateway.retry_outcome"] == "recovered" {
					invocation = snapshot
				}
			}
		}
	}
	if len(groups) != 5 || groups[""]["invoke"] != 1 || discovery.Group == "" ||
		discovery.Group != invocation.Group || groups[discovery.Group]["invoke"] != 1 {
		t.Fatalf("incorrect request correlation: %v", groups)
	}
	if !slices.ContainsFunc(discovery.Steps, func(step tooltrace.Span) bool {
		return step.Name == "routing.score_tools" && step.ParentID == discovery.Root.ID && step.Attributes["gen_ai.usage.input_tokens"] == float64(123)
	}) {
		t.Fatalf("missing scoring span with usage: %+v", discovery)
	}
	if !slices.ContainsFunc(discovery.Steps, func(step tooltrace.Span) bool {
		return step.Name == "routing.bm25" && step.ParentID == discovery.Root.ID &&
			step.Attributes["gateway.bm25_top_k"] == float64(routing.DefaultBM25TopK) &&
			step.Attributes["gateway.bm25_fallback"] == false
	}) {
		t.Fatalf("missing local BM25 trace attributes: %+v", discovery)
	}
	if invocation.Root.Attributes["gen_ai.tool.call.id"] != "invoke_tool@first" || invocation.Root.Attributes["gateway.agent"] != "codex" {
		t.Fatalf("missing host call attributes: %+v", invocation.Root)
	}
	if len(invocation.Steps) != 1 || invocation.Steps[0].Name != "upstream.call" || invocation.Steps[0].ParentID != invocation.Root.ID {
		t.Fatalf("missing upstream span: %+v", invocation)
	}
	up := invocation.Steps[0]
	if up.Attributes["gateway.attempts"] != float64(2) || up.Attributes["gateway.retries"] != float64(1) {
		t.Fatalf("retry summary: %+v", up)
	}
	closed = true
	if err := g.Close(); err != nil {
		t.Fatal(err)
	}
	found := false
	var selected, invoked, grouped, retried bool
	for len(exported) > 0 {
		for _, resource := range (<-exported).ResourceSpans {
			for _, scope := range resource.ScopeSpans {
				for _, span := range scope.Spans {
					found = found || span.Name == "routing.score_tools"
					for _, e := range span.Events {
						if e.Name == "upstream.retry" && span.Name == "upstream.call" {
							retried = true
						}
					}
					if strings.Contains(span.String(), privateBody) {
						t.Fatal("raw response in OTLP span")
					}
					for _, attribute := range span.Attributes {
						switch attribute.Key {
						case "gateway.selected_tools":
							for _, tool := range attribute.Value.GetArrayValue().GetValues() {
								selected = selected || span.Name == "discover_tools" && tool.GetStringValue() == "github.list"
							}
						case "gateway.tool_id":
							invoked = invoked || span.Name == "invoke_tool" && attribute.Value.GetStringValue() == "github.list"
						case "gateway.group":
							grouped = grouped || attribute.Value.GetStringValue() == discovery.Group
						}
						if attribute.Value.GetStringValue() == "find github tool" {
							t.Fatal("OTLP spans must not contain the discovery intent")
						}
					}
				}
			}
		}
	}
	if !selected || !invoked || !grouped {
		t.Fatalf("OTLP call correlation missing: selected=%t invoked=%t grouped=%t", selected, invoked, grouped)
	}
	if !retried {
		t.Fatal("OTLP retry event missing")
	}
	if !found {
		t.Fatal("OTLP export is missing routing spans")
	}
	reopened, disk, err := gateway.New(dir, "http://127.0.0.1:8788")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	for _, event := range disk.Activity.Recent() {
		if event.Kind != "discover" {
			continue
		}
		var payload struct {
			Trace tooltrace.Snapshot `json:"trace"`
		}
		if err := json.Unmarshal(event.Detail, &payload); err != nil {
			t.Fatal(err)
		}
		if payload.Trace.TraceID == discovery.TraceID && payload.Trace.Group == discovery.Group {
			return
		}
	}
	t.Fatal("trace did not survive reopening the SQLite activity log")
}
