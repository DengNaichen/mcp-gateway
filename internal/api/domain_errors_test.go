package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/modelclient"

	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/openapi"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/routing"
	"github.com/DengNaichen/mcp-gateway/internal/maintenance"
	"github.com/DengNaichen/mcp-gateway/internal/maintenance/sandbox"
	"github.com/DengNaichen/mcp-gateway/internal/model"
	"github.com/DengNaichen/mcp-gateway/internal/remote"
	"github.com/DengNaichen/mcp-gateway/internal/scope"
	"github.com/DengNaichen/mcp-gateway/internal/secrets"
	"github.com/DengNaichen/mcp-gateway/internal/upstream"
)

func TestDomainErrorHTTPCompatibility(t *testing.T) {
	cause := errors.New("隐藏的原因")
	for _, tc := range []struct {
		name       string
		err        error
		status     int
		body       string
		retryAfter string
	}{
		{"app", problem(422, "请求无效", fault.New(fault.Conflict, "内部冲突", nil)), 422, `{"error":"请求无效"}`, ""},
		{"fault-invalid", fault.New(fault.Invalid, "参数无效", cause), 400, `{"error":"参数无效"}`, ""},
		{"fault-not-found", fault.New(fault.NotFound, "资源不存在", nil), 404, `{"error":"资源不存在"}`, ""},
		{"fault-forbidden", fault.New(fault.Forbidden, "访问被拒绝", nil), 403, `{"error":"访问被拒绝"}`, ""},
		{"fault-conflict", fault.New(fault.Conflict, "配置冲突", nil), 409, `{"error":"配置冲突"}`, ""},
		{"fault-upstream", fault.New(fault.Upstream, "下游工具调用失败", &modelclient.Error{Kind: modelclient.ErrInvalid, Message: "配置无效"}), 502, `{"error":"下游工具调用失败"}`, ""},
		{"fault-internal", fault.New(fault.Internal, "内部错误", nil), 500, `{"error":"内部错误"}`, ""},
		{"fault-unauthorized", fault.New(fault.Unauthorized, "未认证", nil), 401, `{"error":"未认证"}`, ""},
		{"fault-rate-limited", fault.NewDetailed(fault.RateLimited, "gw_rate_limited", "请求过多", 1200*time.Millisecond, cause), 429, `{"error":"请求过多","code":"gw_rate_limited","retry_after_seconds":2}`, "2"},
		{"fault-too-large", fault.New(fault.TooLarge, "请求过大", nil), 413, `{"error":"请求过大"}`, ""},
		{"fault-timeout", fault.NewDetailed(fault.Timeout, "gw_timeout", "上游超时", 0, nil), 504, `{"error":"上游超时","code":"gw_timeout"}`, ""},
		{"fault-unavailable", fault.NewDetailed(fault.Unavailable, "gw_unavailable", "服务不可用", 3*time.Second, nil), 503, `{"error":"服务不可用","code":"gw_unavailable","retry_after_seconds":3}`, "3"},
		{"fault-unprocessable", fault.NewDetailed(fault.Unprocessable, "tool_execution_error", "element did not take focus", 0, nil), 422, `{"error":"element did not take focus","code":"tool_execution_error"}`, ""},
		{"fault-unknown", fault.New(fault.Kind(255), "未知故障", nil), 500, `{"error":"未知故障"}`, ""},
		{"model-invalid", &modelclient.Error{Kind: modelclient.ErrInvalid, Message: "配置无效"}, 400, `{"error":"配置无效"}`, ""},
		{"model-missing", &modelclient.Error{Kind: model.ErrNotFound, Message: "配置不存在"}, 404, `{"error":"配置不存在"}`, ""},
		{"model-upstream", &modelclient.Error{Kind: modelclient.ErrUpstream, Message: "模型不可达", Cause: cause}, 502, `{"error":"模型不可达"}`, ""},
		{"model-rate-limited", &modelclient.Error{Kind: modelclient.ErrRateLimited, Code: modelclient.CodeRateLimited, Message: "模型限流", RetryAfter: 1200 * time.Millisecond}, 429, `{"error":"模型限流","code":"model_rate_limited","retry_after_seconds":2}`, "2"},
		{"model-timeout", &modelclient.Error{Kind: modelclient.ErrTimeout, Code: modelclient.CodeTimeout, Message: "模型超时", RetryAfter: -time.Second}, 504, `{"error":"模型超时","code":"model_timeout"}`, ""},
		{"model-default", &modelclient.Error{Kind: cause, Message: "模型错误"}, 400, `{"error":"模型错误"}`, ""},
		{"model-matching-cause", &modelclient.Error{Kind: modelclient.ErrUpstream, Message: "模型错误", Cause: modelclient.ErrRateLimited}, 429, `{"error":"模型错误"}`, ""},
		{"scope-invalid", &scope.Error{Kind: scope.ErrInvalid, Message: "范围无效"}, 400, `{"error":"范围无效"}`, ""},
		{"scope-conflict", &scope.Error{Kind: scope.ErrConflict, Message: "范围变化"}, 409, `{"error":"范围变化"}`, ""},
		{"scope-forbidden", &scope.Error{Kind: scope.ErrForbidden, Code: "scope_required", Message: "需要范围"}, 403, `{"error":"需要范围","code":"scope_required"}`, ""},
		{"scope-default", &scope.Error{Kind: cause, Message: "范围错误"}, 400, `{"error":"范围错误"}`, ""},
		{"routing-invalid", &routing.Error{Kind: routing.ErrInvalid, Message: "任务无效"}, 400, `{"error":"任务无效"}`, ""},
		{"routing-answer", &routing.Error{Kind: routing.ErrModelResponse, Message: "回答无效"}, 502, `{"error":"回答无效"}`, ""},
		{"routing-default", &routing.Error{Kind: cause, Message: "路由错误"}, 502, `{"error":"路由错误"}`, ""},
		{"upstream-invalid", &upstream.Error{Kind: remote.ErrInvalid, Message: "服务无效"}, 400, `{"error":"服务无效"}`, ""},
		{"upstream-failed", &upstream.Error{Kind: upstream.ErrUpstream, Message: "服务不可达"}, 502, `{"error":"服务不可达"}`, ""},
		{"upstream-default", &upstream.Error{Kind: cause, Message: "服务错误"}, 502, `{"error":"服务错误"}`, ""},
		{"upstream-fault-cause", &upstream.Error{Kind: upstream.ErrUpstream, Message: "服务错误", Cause: fault.New(fault.Conflict, "内部冲突", nil)}, 409, `{"error":"内部冲突"}`, ""},
		{"maintenance-invalid", &maintenance.Error{Kind: maintenance.ErrInvalid, Message: "任务无效"}, 400, `{"error":"任务无效"}`, ""},
		{"maintenance-missing", &maintenance.Error{Kind: maintenance.ErrNotFound, Message: "任务不存在"}, 404, `{"error":"任务不存在"}`, ""},
		{"maintenance-conflict", &maintenance.Error{Kind: maintenance.ErrConflict, Message: "任务冲突"}, 409, `{"error":"任务冲突"}`, ""},
		{"maintenance-unavailable", &maintenance.Error{Kind: maintenance.ErrUnavailable, Message: "任务不可用"}, 503, `{"error":"任务不可用"}`, ""},
		{"maintenance-unauthorized", &maintenance.Error{Kind: maintenance.ErrUnauthorized, Message: "任务未认证"}, 401, `{"error":"任务未认证"}`, ""},
		{"maintenance-forbidden", &maintenance.Error{Kind: maintenance.ErrForbidden, Message: "任务被拒绝"}, 403, `{"error":"任务被拒绝"}`, ""},
		{"maintenance-default", &maintenance.Error{Kind: cause, Message: "维护错误", Cause: maintenance.ErrInvalid}, 500, `{"error":"维护错误"}`, ""},
		{"secrets", &secrets.Error{Message: "凭据不可用"}, 503, `{"error":"凭据不可用"}`, ""},
		{"registry", &registry.ValidationError{Message: "定义无效", Cause: cause}, 400, `{"error":"定义无效"}`, ""},
		{"openapi", &openapi.ValidationError{Message: "OpenAPI 无效"}, 400, `{"error":"OpenAPI 无效"}`, ""},
		{"sandbox", &sandbox.ValidationError{Message: "沙箱路径无效"}, 400, `{"error":"沙箱路径无效"}`, ""},
		{"unclassified", cause, 500, `{"error":"操作失败，请查看后端日志"}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			fail(w, fmt.Errorf("wrapped: %w", tc.err))
			if w.Code != tc.status || w.Body.String() != tc.body+"\n" || w.Header().Get("Retry-After") != tc.retryAfter {
				t.Fatalf("got status %d, body %q, Retry-After %q; want %d, %q, %q",
					w.Code, w.Body.String(), w.Header().Get("Retry-After"), tc.status, tc.body+"\n", tc.retryAfter)
			}
		})
	}
	t.Run("invoke-upstream-validation-stays-400", func(t *testing.T) {
		g, svcs, _ := testGateway(t)
		if err := svcs.Registry.SaveServer(registry.Server{
			ID: "svc", Name: "Svc", Kind: "http", Endpoint: "http://127.0.0.1:1", Enabled: true,
		}); err != nil {
			t.Fatal(err)
		}
		if err := svcs.Registry.SaveTool(registry.Tool{
			ID:          "svc.get",
			ServerID:    "svc",
			Name:        "get",
			Description: "get item",
			Enabled:     true,
			Method:      "GET",
			Path:        "/items/{id}",
			InputSchema: objectSchema(map[string]any{"path": objectSchema(map[string]any{"id": map[string]any{"type": "string"}}, "id")}, "path"),
			HTTP: &registry.HTTPMapping{
				Parameters: []registry.HTTPParameter{{Name: "id", In: "path", Style: "simple"}},
				Responses:  map[string]registry.HTTPResponse{"200": {MediaType: "application/json"}},
			},
		}); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		Handler(g, svcs).ServeHTTP(w, httptest.NewRequest("POST", "http://127.0.0.1/api/invoke", strings.NewReader(`{"tool_id":"svc.get","arguments":{"path":{"id":".."}}}`)))
		if w.Code != 400 || w.Body.String() != "{\"error\":\"路径参数不能是相对路径片段\"}\n" || w.Header().Get("Retry-After") != "" {
			t.Fatalf("unexpected upstream path validation response: %d %s Retry-After=%q", w.Code, w.Body.String(), w.Header().Get("Retry-After"))
		}
		for _, event := range svcs.Activity.Recent() {
			if event.Kind == "invoke" && event.Title == "svc.get" {
				var detail struct {
					Error string `json:"error"`
				}
				if err := json.Unmarshal(event.Detail, &detail); err != nil {
					t.Fatal(err)
				}
				if event.Status != "error" || detail.Error != "Tool call failed" {
					t.Fatalf("unexpected invoke audit error: %s %s", event.Status, event.Detail)
				}
				return
			}
		}
		t.Fatal("no invoke audit event")
	})
}

func TestUpstreamImportErrorHTTPCompatibility(t *testing.T) {
	g, svcs, _ := testGateway(t)
	if err := svcs.Registry.SaveServer(registry.Server{
		ID: "offline", Name: "Offline", Kind: "mcp", Transport: "stdio", Command: t.TempDir() + "/missing",
	}); err != nil {
		t.Fatal(err)
	}
	host := httptest.NewServer(http.NotFoundHandler())
	defer host.Close()
	handler := Handler(g, svcs)
	for _, tc := range []struct {
		name   string
		path   string
		input  string
		status int
		body   string
	}{
		{"invalid-document-url", "/api/servers/openapi", `{"spec_url":"file:///openapi.json"}`, 400, `{"error":"文档 URL 必须是有效的 HTTP(S) 地址"}`},
		{"missing-document", "/api/servers/openapi", `{"spec_url":"` + host.URL + `"}`, 502, `{"error":"下载文档失败: HTTP 404"}`},
		{"mcp-connect-failure", "/api/servers/offline/sync", "", 502, `{"error":"连接 MCP 服务失败"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httptest.NewRequest("POST", "http://127.0.0.1"+tc.path, strings.NewReader(tc.input))
			handler.ServeHTTP(w, req)
			if w.Code != tc.status || w.Body.String() != tc.body+"\n" || w.Header().Get("Retry-After") != "" {
				t.Fatalf("got status %d, body %q, Retry-After %q; want %d, %q, empty Retry-After",
					w.Code, w.Body.String(), w.Header().Get("Retry-After"), tc.status, tc.body+"\n")
			}
		})
	}
}
