package gateway

import (
	"context"
	"slices"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/policy"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/governance"
	"github.com/DengNaichen/mcp-gateway/internal/scope"
)

type PolicyOverview struct {
	Enforce      bool
	BaselineFrom string
	Rules        []policy.Rule
}

type PolicyEvalRequest struct {
	ToolID string
	RepoID string
}

func (g *Gateway) PolicyOverview() PolicyOverview {
	return PolicyOverview{Enforce: g.scope.IsEnforced(), BaselineFrom: "scope_rules", Rules: g.governance.Rules()}
}

func (g *Gateway) SavePolicyRule(rule policy.Rule) (policy.Rule, error) {
	if err := g.governance.ValidatePolicyRule(rule); err != nil {
		return policy.Rule{}, err
	}
	g.publicationConfigMu.Lock()
	defer g.publicationConfigMu.Unlock()
	return g.governance.SavePolicyRule(rule)
}

func (g *Gateway) DeletePolicyRule(id string) error {
	if err := governance.ValidatePolicyRuleID(id); err != nil {
		return err
	}
	g.publicationConfigMu.Lock()
	defer g.publicationConfigMu.Unlock()
	return g.governance.DeletePolicyRule(id)
}

func (g *Gateway) EvaluatePolicy(ctx context.Context, req PolicyEvalRequest) (policy.Decision, error) {
	if req.RepoID != "" {
		resolved, err := g.scope.EvaluateSimulatedScope(scope.SimScope{RepoKey: req.RepoID})
		if err != nil {
			return policy.Decision{}, err
		}
		ctx = scope.WithRequestScope(ctx, resolved)
	}

	reg := g.registry.Snapshot()
	for _, tool := range reg.Tools {
		if tool.ID != req.ToolID {
			continue
		}
		tool.Enabled = tool.Enabled && slices.ContainsFunc(reg.Servers, func(s registry.Server) bool {
			return s.ID == tool.ServerID && s.Enabled
		})
		return g.policySnapshot(ctx, "").Authorize(g.identity(ctx), tool, ""), nil
	}
	return policy.Decision{}, fault.New(fault.NotFound, "工具不存在", nil)
}

func (g *Gateway) policySnapshot(ctx context.Context, skillID string) core.Snapshot {
	resolved := g.scope.ExecutionScope(ctx)
	snap := core.Snapshot{Mode: policy.ScopeEnforced, RuleKey: resolved.Rule.RepoKey, Rules: g.governance.Rules()}
	if skillID != "" {
		snap.Skill = g.governance.SkillAdmission(skillID)
	}
	switch resolved.Mode {
	case scope.ModeBypass:
		snap.Mode = policy.ScopeBypass
	case scope.ModeCompatUnscoped:
		snap.Mode = policy.ScopeCompatUnscoped
	case scope.ModeEnforced:
		snap.Grants = make([]policy.BaselineGrant, len(resolved.Rule.Grants))
		for i, grant := range resolved.Rule.Grants {
			snap.Grants[i] = policy.BaselineGrant{ServerID: grant.ServerID, Access: grant.Access, ToolIDs: grant.ToolIDs}
		}
	}

	return snap
}
