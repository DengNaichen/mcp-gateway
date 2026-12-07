package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DengNaichen/mcp-gateway/core/modelclient"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/routing"
	"github.com/DengNaichen/mcp-gateway/internal/model"
)

const systemOneMaxQuestions = modelclient.SystemOneMaxQuestions
const openAIMaxTools = modelclient.OpenAIMaxTools
const choiceQuestionName = modelclient.ChoiceQuestionName

type decisionQuestion = modelclient.Question

func toolQuestionName(i int) string { return fmt.Sprintf("tool_%d", i) }

func selectWithModel(ctx context.Context, s model.Settings, key string, req core.DiscoverRequest, tools []registry.Tool) (routing.Decision, routing.Usage, error) {
	return selectTools(ctx, s, key, req, tools, routing.Options{})
}
func selectTools(ctx context.Context, s model.Settings, key string, req core.DiscoverRequest, tools []registry.Tool, opts routing.Options) (routing.Decision, routing.Usage, error) {
	d, u, err := routing.SelectTools(ctx, modelclient.New(s, func() string { return key }, nil), s.MaxTools, routing.Request{Intent: req.Intent, Context: req.Context, Services: req.Services}, tools, opts)
	return d, u, err
}

// Both callbacks return model domain errors through routing.Client; Gateway is
// the boundary that restores the existing public HTTP status and safe message.
func TestRoutingModelErrorMapping(t *testing.T) {
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized) // not retried, keeps the test fast
		_, _ = w.Write([]byte("provider echoed live-key"))
	}))
	defer host.Close()
	for _, method := range []string{"decisions", "choice"} {
		for _, invalidConfig := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/invalid=%v", method, invalidConfig), func(t *testing.T) {
				settings := model.Settings{BaseURL: host.URL, Model: "fixture", TimeoutSeconds: 5}
				wantKind := modelclient.ErrUpstream
				wantMessage := "Decisions 服务返回 HTTP 401: provider echoed [redacted]"
				if invalidConfig {
					settings.BaseURL += "/chat/completions"
					wantKind = modelclient.ErrInvalid
					wantMessage = "当前使用 Decisions API，请将 Base URL 改为 https://api.openai.com/v1 或完整 /decisions 地址"
				}
				client := modelclient.New(settings, func() string { return "live-key" }, nil)
				var err error
				if method == "decisions" {
					_, err = client.Decisions(context.Background(), "task", []string{"relevant?"})
				} else {
					_, _, err = client.Choose(context.Background(), "task", "pick", []routing.Choice{{Value: "s.one"}, {Value: "none"}})
				}
				if !errors.Is(err, wantKind) {
					t.Fatalf("expected model domain error %v, got %v", wantKind, err)
				}
				if err.Error() != wantMessage || strings.Contains(err.Error(), "live-key") {
					t.Fatalf("message changed: %v", err)
				}

			})
		}
	}
}
