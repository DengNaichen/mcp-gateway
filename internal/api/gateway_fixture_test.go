package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/gateway"
)

// gatewayFixture serves one HTTP service with read and write tools.
type gatewayFixture struct {
	g             *gateway.Gateway
	svcs          gateway.Services
	handler       http.Handler
	upstreamCalls atomic.Int32
}

func newGatewayFixture(t *testing.T) *gatewayFixture {
	t.Helper()
	return newGatewayFixtureWithOptions(t, gateway.Options{})
}

func newGatewayFixtureWithOptions(t *testing.T, opts gateway.Options) *gatewayFixture {
	t.Helper()
	g, svcs, err := gateway.NewWithOptions(t.TempDir(), "http://localhost", opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.Close() })
	f := &gatewayFixture{g: g, svcs: svcs, handler: Handler(g, svcs)}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/observe" {
			f.upstreamCalls.Add(1)
		}
		respond(w, 200, map[string]string{"status": "ok"})
	}))
	t.Cleanup(upstream.Close)
	if err := svcs.Registry.SaveServer(registry.Server{ID: "svc", Name: "Service", Kind: "http", Endpoint: upstream.URL, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []registry.Tool{
		{ID: "svc.observe", Name: "observe", Description: "read status", ReadOnly: true, Method: "GET", Path: "/observe"},
		{ID: "svc.develop", Name: "develop", Description: "read status", ReadOnly: true, Method: "GET", Path: "/develop"},
		{ID: "svc.deploy", Name: "deploy", Description: "change status", Method: "POST", Path: "/deploy"},
	} {
		tool.ServerID, tool.Enabled, tool.InputSchema = "svc", true, objectSchema(map[string]any{})
		if err := svcs.Registry.SaveTool(tool); err != nil {
			t.Fatal(err)
		}
	}
	useKeywordModel(t, g, svcs)
	return f
}

func (f *gatewayFixture) call(t *testing.T, method, path, _, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	out := httptest.NewRecorder()
	f.handler.ServeHTTP(out, req)
	return out
}

func toolIDs(t *testing.T, body []byte) []string {
	t.Helper()
	var payload struct {
		Tools []struct {
			ID string `json:"id"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode tools: %v (%s)", err, body)
	}
	ids := make([]string, 0, len(payload.Tools))
	for _, tool := range payload.Tools {
		ids = append(ids, tool.ID)
	}
	slices.Sort(ids)
	return ids
}
