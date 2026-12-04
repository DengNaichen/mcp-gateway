package gateway

import (
	"context"
	"slices"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"gatewaylab/internal/fault"
	"gatewaylab/internal/policy"
	"gatewaylab/internal/registry"
	"gatewaylab/internal/routing"
	"gatewaylab/internal/scope"
	"gatewaylab/internal/tooltrace"
)

func (g *Gateway) Discover(ctx context.Context, req DiscoverRequest) (DiscoverResult, error) {
	return g.discoverRegistry(ctx, req, g.registry.Snapshot(), true, g.routing)
}

func (g *Gateway) discoverRegistry(ctx context.Context, req DiscoverRequest, catalog registry.Registry, record bool, opts routing.Options) (result DiscoverResult, retErr error) {
	started := time.Now()
	scopeEv := scope.EventForContext(ctx)
	var request *tooltrace.Request
	if record {
		ctx, request = g.startToolTrace(ctx, "discover_tools", started)
	}
	defer func() {
		result.DurationMS = time.Since(started).Milliseconds()
		if !record {
			return
		}
		if retErr != nil {
			g.activity.Record("discover", "error", req.Intent, started, map[string]any{
				"error": g.ErrorDetail(retErr), "scope": scopeEv, "trace": request.Finish("error", time.Now()),
			})
		} else {
			selected := make([]string, len(result.Tools))
			for i, tool := range result.Tools {
				selected[i] = tool.ID
			}
			trace.SpanFromContext(ctx).SetAttributes(attribute.StringSlice("gateway.selected_tools", selected))
			result.Scope = &scopeEv
			g.activity.Record("discover", result.Status, req.Intent, started, struct {
				DiscoverResult
				Trace tooltrace.Snapshot `json:"trace"`
			}{result, request.Finish(result.Status, time.Now())})
		}
	}()
	if err := g.scope.CheckExecutionScope(ctx); err != nil {
		return result, err
	}
	if strings.TrimSpace(req.Intent) == "" {
		return result, invalid("请描述你需要完成的任务")
	}
	if len(req.Intent)+len(req.Context) > 24000 {
		return result, invalid("任务和上下文合计不能超过 24 KB")
	}
	servers, eligible, approval := g.eligibleTools(ctx, catalog, req)
	result = DiscoverResult{ID: newID(), Status: "no_match", Tools: []Selection{}, Eligible: len(eligible)}
	if len(eligible) == 0 {
		result.Summary = "当前身份下没有已启用的可用工具"
		return result, nil
	}
	s, key := g.model.RuntimeConfig()
	var client routing.Client
	if !opts.Local {
		if strings.TrimSpace(s.Model) == "" {
			return result, fault.New(fault.Conflict, "请先在模型设置中填写模型名称", nil)
		}
		client = routingModel{s, key}
	}
	matched, err := routing.Discover(ctx, client, routingRequest(req), servers, eligible, s.MaxTools, opts)
	result.Status, result.Summary, result.Question = matched.Status, matched.Summary, matched.Question
	result.Servers = matched.Servers
	result.PromptTokens, result.OutputTokens = matched.Usage.PromptTokens, matched.Usage.CompletionTokens
	for _, selection := range matched.Tools {
		result.Tools = append(result.Tools, Selection{Tool: selection.Tool, Reason: selection.Reason, NeedsApproval: approval[selection.ID]})
	}
	// As before, model identity is added only after a successful model decision.
	if matched.Decided {
		result.Model = s.Model
	}
	if err != nil {
		return result, err
	}
	result.DurationMS = time.Since(started).Milliseconds()
	return result, nil
}

func (g *Gateway) eligibleTools(ctx context.Context, catalog registry.Registry, req DiscoverRequest) (map[string]registry.Server, []registry.Tool, map[string]bool) {
	servers := map[string]registry.Server{}
	for _, server := range catalog.Servers {
		if server.Enabled && (!server.Demo || req.IncludeDemo) {
			servers[server.ID] = server
		}
	}
	eligible := []registry.Tool{}
	approval := map[string]bool{}
	for _, t := range catalog.Tools {
		if _, ok := servers[t.ServerID]; !ok || len(req.Services) > 0 && !slices.Contains(req.Services, t.ServerID) {
			continue
		}
		decision := g.authorize(ctx, t)
		if decision.Effect != policy.EffectDeny {
			eligible = append(eligible, t)
			if decision.Effect == policy.EffectApprove {
				approval[t.ID] = true
			}
		}
	}
	return servers, eligible, approval
}
