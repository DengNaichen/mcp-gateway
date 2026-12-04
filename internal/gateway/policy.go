package gateway

import (
	"context"
	"slices"

	"gatewaylab/internal/fault"
	"gatewaylab/internal/governance"
	"gatewaylab/internal/policy"
	"gatewaylab/internal/registry"
	"gatewaylab/internal/scope"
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

func (g *Gateway) authorize(ctx context.Context, t registry.Tool) policy.Decision {
	return g.authorizeWithSkill(ctx, t, "")
}

func (g *Gateway) authorizeWithSkill(ctx context.Context, t registry.Tool, skillID string) policy.Decision {
	resolved := g.scope.ExecutionScope(ctx)
	in := policy.Input{
		Available:       t.Enabled,
		ScopeMode:       policy.ScopeEnforced,
		RepoID:          resolved.Event.RepoID,
		BaselineRuleKey: resolved.Rule.RepoKey,
		ServiceID:       t.ServerID,
		ToolID:          t.ID,
		ReadOnly:        t.ReadOnly,
		SkillID:         skillID,
	}
	switch resolved.Mode {
	case scope.ModeBypass:
		in.ScopeMode = policy.ScopeBypass
	case scope.ModeCompatUnscoped:
		in.ScopeMode = policy.ScopeCompatUnscoped
	case scope.ModeEnforced:
		in.BaselineGrants = make([]policy.BaselineGrant, len(resolved.Rule.Grants))
		for i, grant := range resolved.Rule.Grants {
			in.BaselineGrants[i] = policy.BaselineGrant(grant)
		}
	}

	return g.governance.Evaluate(in)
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
		return g.authorize(ctx, tool), nil
	}
	return policy.Decision{}, fault.New(fault.NotFound, "工具不存在", nil)
}
