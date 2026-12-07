package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/modelclient"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DengNaichen/mcp-gateway/internal/gateway"
)

// useRateLimitedModel points the gateway at a provider that always answers 429
// with a delay longer than the gateway's retry cap, so the gateway must give up
// at once and pass the delay on instead of waiting.
func useRateLimitedModel(t *testing.T, g *gateway.Gateway, svcs gateway.Services) *atomic.Int32 {
	t.Helper()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		respond(w, 429, map[string]any{"error": map[string]any{
			"code": 429, "status": "RESOURCE_EXHAUSTED", "message": "Rate limit exceeded for key live-model-key. Please retry in 119.2s.",
			"details": []map[string]any{{"@type": "type.googleapis.com/google.rpc.RetryInfo", "retryDelay": "119.2s"}},
		}})
	}))
	t.Cleanup(server.Close)
	settings, _ := svcs.Model.Config()
	settings.BaseURL, settings.Model = server.URL, "fixture"
	if err := g.SaveSettings(settings, "live-model-key", false); err != nil {
		t.Fatal(err)
	}
	return &calls
}

func TestUpstreamRateLimitSurfacesAs429(t *testing.T) {
	t.Setenv("GATEWAY_ROUTING", "hierarchical,bm25,refine")
	g, svcs, _ := testGateway(t)
	registerMultiServiceUpstream(t, svcs.Registry)
	calls := useRateLimitedModel(t, g, svcs)
	host := httptest.NewServer(Handler(g, svcs))
	defer host.Close()

	body, _ := json.Marshal(map[string]any{"intent": "list github issues"})
	started := time.Now()
	resp, err := http.Post(host.URL+"/api/discover", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 429 || resp.Header.Get("Retry-After") != "120" || payload["code"] != modelclient.CodeRateLimited || payload["retry_after_seconds"] != float64(120) {
		t.Fatalf("got %d Retry-After=%q %v", resp.StatusCode, resp.Header.Get("Retry-After"), payload)
	}
	if strings.Contains(fmt.Sprint(payload), "live-model-key") {
		t.Fatalf("HTTP error leaked the model key: %v", payload)
	}
	if calls.Load() != 1 || time.Since(started) > 5*time.Second {
		t.Fatalf("gateway waited out a delay beyond its cap: %d calls in %s", calls.Load(), time.Since(started))
	}

	client := mcp.NewClient(&mcp.Implementation{Name: "rate-limit-test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: host.URL + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSession(session)
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "discover_tools", Arguments: map[string]any{"intent": "list github issues"}})
	if err != nil {
		t.Fatalf("tool failure must be a tool result, not a protocol error: %v", err)
	}
	var structured struct {
		Code              string `json:"code"`
		RetryAfterSeconds int    `json:"retry_after_seconds"`
		Status            int    `json:"status"`
	}
	if err := json.Unmarshal(mustJSON(t, result.StructuredContent), &structured); err != nil {
		t.Fatalf("decode structured error: %v (%+v)", err, result)
	}
	if !result.IsError || structured.Code != modelclient.CodeRateLimited || structured.RetryAfterSeconds != 120 || structured.Status != 429 {
		t.Fatalf("MCP result lacks structured rate-limit error: %+v", result)
	}
	if text := result.Content[0].(*mcp.TextContent).Text; strings.Contains(text, "live-model-key") || !strings.Contains(text, "[redacted]") {
		t.Fatalf("MCP error text not redacted: %s", text)
	}
}

func TestModelErrorStatusMapping(t *testing.T) {
	for _, tc := range []struct {
		err        error
		status     int
		code       string
		retryAfter string
	}{
		{&modelclient.Error{Kind: modelclient.ErrRateLimited, Code: modelclient.CodeRateLimited, Message: "限速", RetryAfter: 10500 * time.Millisecond}, 429, modelclient.CodeRateLimited, "11"},
		{&modelclient.Error{Kind: modelclient.ErrRateLimited, Code: modelclient.CodeQuotaExhausted, Message: "配额用尽"}, 429, modelclient.CodeQuotaExhausted, ""},
		{&modelclient.Error{Kind: modelclient.ErrTimeout, Code: modelclient.CodeTimeout, Message: "超时"}, 504, modelclient.CodeTimeout, ""},
		{&modelclient.Error{Kind: modelclient.ErrUpstream, Code: modelclient.CodeAuthFailed, Message: "key 无效"}, 502, modelclient.CodeAuthFailed, ""},
		{&modelclient.Error{Kind: modelclient.ErrUpstream, Code: modelclient.CodeUnavailable, Message: "上游故障"}, 502, modelclient.CodeUnavailable, ""},
	} {
		t.Run(tc.code, func(t *testing.T) {
			w := httptest.NewRecorder()
			fail(w, tc.err)
			var payload map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status || payload["code"] != tc.code || w.Header().Get("Retry-After") != tc.retryAfter {
				t.Fatalf("got %d %v Retry-After=%q", w.Code, payload, w.Header().Get("Retry-After"))
			}
		})
	}
}

func TestModelProfileSaveRequiresReachableModel(t *testing.T) {
	g, svcs, _ := testGateway(t)
	var pingCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pingCalls.Add(1)
		switch r.URL.Path {
		case "/systemone":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<!doctype html><html><body>SPA</body></html>"))
		case "/v1/systemone":
			if r.Header.Get("Authorization") != "Bearer valid-key" {
				respond(w, 401, map[string]any{"error": map[string]any{"message": "invalid key"}})
				return
			}
			respond(w, 200, map[string]any{
				"answers": map[string]any{
					"route_status": map[string]any{"type": "choice", "choice": "no_match"},
					"tool_0":       map[string]any{"type": "noul", "noul": 0.1},
				},
			})
		default:
			w.WriteHeader(404)
		}
	}))
	defer upstream.Close()

	handler := Handler(g, svcs)
	doReq := func(method, path string, body any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(method, "http://127.0.0.1"+path, bytes.NewReader(raw)))
		return w
	}

	// 1. PUT /api/model-profiles refuses to save when endpoint returns HTML (preserving 502).
	badRes := doReq("PUT", "/api/model-profiles", map[string]any{
		"base_url":        upstream.URL + "/systemone",
		"model":           "jev",
		"max_tools":       4,
		"timeout_seconds": 15,
		"api_key":         "valid-key",
	})
	if badRes.Code != 502 || !strings.Contains(badRes.Body.String(), "HTML") {
		t.Fatalf("expected 502 HTML error, got %d %s", badRes.Code, badRes.Body.String())
	}
	if cfg, _ := svcs.Model.Config(); cfg.Model == "jev" {
		t.Fatalf("broken profile must not be saved: %+v", cfg)
	}

	// 2. POST /api/setup/model also refuses to overwrite saved config when ping fails (preserving 502).
	setupBad := doReq("POST", "/api/setup/model", map[string]any{
		"base_url":        upstream.URL + "/v1",
		"model":           "jev",
		"max_tools":       4,
		"timeout_seconds": 15,
		"api_key":         "wrong-key",
	})
	if setupBad.Code != 502 {
		t.Fatalf("expected 502 when ping fails, got %d %s", setupBad.Code, setupBad.Body.String())
	}
	if cfg, _ := svcs.Model.Config(); cfg.Model == "jev" {
		t.Fatalf("failed setup/model must not overwrite settings: %+v", cfg)
	}

	// 3. After POST /api/model/ping succeeds, PUT /api/model-profiles saves without re-pinging.
	callsBeforePing := pingCalls.Load()
	pingRes := doReq("POST", "/api/model/ping", map[string]any{
		"base_url":        upstream.URL + "/v1",
		"model":           "jev",
		"max_tools":       4,
		"timeout_seconds": 15,
		"api_key":         "valid-key",
	})
	if pingRes.Code != 200 {
		t.Fatalf("expected ping 200, got %d %s", pingRes.Code, pingRes.Body.String())
	}
	saveRes := doReq("PUT", "/api/model-profiles", map[string]any{
		"base_url":        upstream.URL + "/v1",
		"model":           "jev",
		"max_tools":       6,
		"timeout_seconds": 15,
		"api_key":         "valid-key",
	})
	if saveRes.Code != 200 {
		t.Fatalf("expected save 200 after passing ping, got %d %s", saveRes.Code, saveRes.Body.String())
	}
	if pingCalls.Load() != callsBeforePing+1 {
		t.Fatalf("expected cached ping to avoid second upstream call: before=%d after=%d", callsBeforePing, pingCalls.Load())
	}
	if cfg, hasKey := svcs.Model.Config(); cfg.Model != "jev" || cfg.MaxTools != 6 || !hasKey {
		t.Fatalf("expected saved jev config, got %+v hasKey=%v", cfg, hasKey)
	}
}

func TestModelEndpointsPreserveUpstreamStatusAndRetryAfter(t *testing.T) {
	rateLimited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		respond(w, 429, map[string]any{"error": map[string]any{
			"code": 429, "status": "RESOURCE_EXHAUSTED", "message": "Rate limit exceeded. Please retry in 119.2s.",
			"details": []map[string]any{{"@type": "type.googleapis.com/google.rpc.RetryInfo", "retryDelay": "119.2s"}},
		}})
	}))
	defer rateLimited.Close()

	badGateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		respond(w, 401, map[string]any{"error": map[string]any{"message": "invalid key"}})
	}))
	defer badGateway.Close()

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()

	g, svcs, _ := testGateway(t)
	handler := Handler(g, svcs)

	call := func(ctx context.Context, method, path, baseURL string) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(map[string]any{
			"base_url":        baseURL + "/v1",
			"model":           "jev",
			"max_tools":       4,
			"timeout_seconds": 15,
			"api_key":         "test-key",
		})
		req := httptest.NewRequest(method, "http://127.0.0.1"+path, bytes.NewReader(raw)).WithContext(ctx)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}

	for _, tc := range []struct {
		method, path string
	}{
		{"POST", "/api/model/ping"},
		{"POST", "/api/setup/model"},
		{"PUT", "/api/model-profiles"},
	} {
		t.Run(tc.path+"/429", func(t *testing.T) {
			res := call(context.Background(), tc.method, tc.path, rateLimited.URL)
			var payload map[string]any
			if err := json.Unmarshal(res.Body.Bytes(), &payload); err != nil {
				t.Fatal(err)
			}
			if res.Code != 429 || res.Header().Get("Retry-After") != "120" || payload["code"] != modelclient.CodeRateLimited || payload["retry_after_seconds"] != float64(120) {
				t.Fatalf("got %d Retry-After=%q %v", res.Code, res.Header().Get("Retry-After"), payload)
			}
		})
		t.Run(tc.path+"/502", func(t *testing.T) {
			res := call(context.Background(), tc.method, tc.path, badGateway.URL)
			var payload map[string]any
			if err := json.Unmarshal(res.Body.Bytes(), &payload); err != nil {
				t.Fatal(err)
			}
			if res.Code != 502 || payload["code"] != modelclient.CodeAuthFailed {
				t.Fatalf("got %d %v", res.Code, payload)
			}
		})
		t.Run(tc.path+"/504", func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
			defer cancel()
			res := call(ctx, tc.method, tc.path, slow.URL)
			var payload map[string]any
			if err := json.Unmarshal(res.Body.Bytes(), &payload); err != nil {
				t.Fatal(err)
			}
			if res.Code != 504 || payload["code"] != modelclient.CodeTimeout {
				t.Fatalf("got %d %v", res.Code, payload)
			}
		})
	}
}
