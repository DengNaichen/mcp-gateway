package core

import (
	"context"
	"slices"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/policy"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/routing"
	"github.com/DengNaichen/mcp-gateway/core/tooltrace"
	"github.com/DengNaichen/mcp-gateway/internal/remote"
)

func (g *Runtime) Discover(ctx context.Context, req DiscoverRequest) (result DiscoverResult, retErr error) {
	started := time.Now()
	callID := newID()
	id, err := g.opts.ResolveIdentity(ctx)
	scopeEv := id.Scope
	ctx, request := g.opts.Tracer.Start(ctx, "discover_tools", started, id.Trace)
	record := func(status string, detail map[string]any, t tooltrace.Snapshot) {
		g.opts.Audit(ctx, Event{ID: callID, TraceID: t.TraceID, ErrorCode: auditFaultCode(retErr), Duration: time.Since(started), Subject: id.Principal.Subject, Kind: "discover", Status: status, Title: g.opts.DiscoverAuditTitle(req.Intent), Started: started, Detail: detail})
	}
	defer func() {
		result.DurationMS = time.Since(started).Milliseconds()

		if retErr != nil {
			result.ID = callID
			t := request.Finish("error", time.Now())
			detail := map[string]any{"scope": scopeEv, "trace": t, "services": req.Services}
			addAuditFailure(detail, retErr, "discovery", remote.AttemptFailure{})
			if g.opts.ErrorDetail != nil {
				detail["error"] = g.opts.ErrorDetail(retErr)
			}
			detail["phase"], detail["dispatched"] = "discovery", false
			record("error", detail, t)
		} else {
			selected := make([]string, len(result.Tools))
			for i, tool := range result.Tools {
				selected[i] = tool.ID
			}
			trace.SpanFromContext(ctx).SetAttributes(attribute.StringSlice("gateway.selected_tools", selected))
			result.Scope = &scopeEv
			t := request.Finish(result.Status, time.Now())
			record(result.Status, discoveryAuditDetail(result, req.Services, t), t)
		}
	}()
	if err != nil {
		return result, err
	}
	if strings.TrimSpace(req.Intent) == "" {
		return result, fault.New(fault.Invalid, "请描述你需要完成的任务", nil)
	}
	if len(req.Intent)+len(req.Context) > 24000 {
		return result, fault.New(fault.Invalid, "任务和上下文合计不能超过 24 KB", nil)
	}
	if req.SkillID != "" && !registry.ValidID(req.SkillID) {
		return result, fault.New(fault.Invalid, "Invalid skill ID", nil)
	}
	var snapshot Snapshot
	if err := g.opts.ReadSnapshot(ctx, id, req.SkillID, func(_ context.Context, s Snapshot) error { snapshot = s; return nil }); err != nil {
		return result, err
	}
	if err := snapshot.validateRules(); err != nil {
		return result, err
	}
	servers, eligible, approval := eligibleTools(id, snapshot, req)
	result = DiscoverResult{ID: callID, Status: "no_match", Tools: []Selection{}, Eligible: len(eligible)}
	if len(eligible) == 0 {
		result.Summary = "当前身份下没有已启用的可用工具"
		return result, nil
	}
	if !snapshot.Routing.Local && (strings.TrimSpace(snapshot.Model) == "" || snapshot.Client == nil) {
		return result, fault.New(fault.Conflict, "请先在模型设置中填写模型名称", nil)
	}
	if snapshot.MaxTools == 0 {
		snapshot.MaxTools = 5
	}
	var index *routing.BM25Index
	if snapshot.PreparedCatalog != nil {
		index = snapshot.PreparedCatalog.BM25()
	}
	matched, err := index.Discover(ctx, snapshot.Client, routing.Request{Intent: req.Intent, Context: req.Context, Services: req.Services}, servers, eligible, snapshot.MaxTools, snapshot.Routing)
	result.Status, result.Summary, result.Question = matched.Status, matched.Summary, matched.Question
	result.Servers = matched.Servers
	result.PromptTokens, result.OutputTokens = matched.Usage.PromptTokens, matched.Usage.CompletionTokens
	for _, selection := range matched.Tools {
		result.Tools = append(result.Tools, Selection{Tool: registry.CloneTool(selection.Tool), Reason: selection.Reason, NeedsApproval: approval[selection.ID]})
	}
	if matched.Decided {
		result.Model = snapshot.Model
	}
	if err != nil {
		return result, err
	}
	return result, nil
}

func eligibleTools(id Identity, snapshot Snapshot, req DiscoverRequest) (map[string]registry.Server, []registry.Tool, map[string]bool) {
	r := snapshot.Catalog
	if snapshot.PreparedCatalog != nil {
		r = snapshot.PreparedCatalog.View()
	}
	servers := map[string]registry.Server{}
	for _, server := range r.Servers {
		if server.Enabled && (!server.Demo || req.IncludeDemo) {
			servers[server.ID] = server
		}
	}
	eligible := []registry.Tool{}
	approval := map[string]bool{}
	for _, t := range r.Tools {
		if _, ok := servers[t.ServerID]; !ok || len(req.Services) > 0 && !slices.Contains(req.Services, t.ServerID) {
			continue
		}
		decision := snapshot.AuthorizeWithoutTrace(id, t, req.SkillID)
		if decision.Effect != policy.EffectDeny {
			eligible = append(eligible, t)
			if decision.Effect == policy.EffectApprove {
				approval[t.ID] = true
			}
		}
	}
	return servers, eligible, approval
}

// The log inspector uses these display fields. Keep schemas and examples in
// discovery responses and the catalog, where callers can request them.
func discoveryAuditDetail(result DiscoverResult, services []string, trace tooltrace.Snapshot) map[string]any {
	tools := make([]map[string]any, 0, len(result.Tools))
	for _, selection := range result.Tools {
		tool := map[string]any{
			"id": selection.ID, "server_id": selection.ServerID, "name": selection.Name,
			"description": selection.Description, "read_only": selection.ReadOnly,
			"reason": selection.Reason, "needs_approval": selection.NeedsApproval,
		}
		if selection.Revision != "" {
			tool["revision"] = selection.Revision
		}
		tools = append(tools, tool)
	}
	detail := map[string]any{
		"id": result.ID, "status": result.Status, "summary": result.Summary, "tools": tools,
		"eligible": result.Eligible, "duration_ms": result.DurationMS,
		"prompt_tokens": result.PromptTokens, "output_tokens": result.OutputTokens,
		"scope": result.Scope, "trace": trace,
	}
	if len(services) != 0 {
		detail["services"] = services
	}
	if len(result.Servers) != 0 {
		detail["servers"] = result.Servers
	}
	if result.Model != "" {
		detail["model"] = result.Model
	}
	if result.Question != "" {
		detail["question"] = result.Question
	}
	return detail
}
