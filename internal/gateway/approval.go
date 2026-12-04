package gateway

import (
	"context"

	"gatewaylab/internal/activity"
	"gatewaylab/internal/governance"
	"gatewaylab/internal/policy"
	"gatewaylab/internal/registry"
	"gatewaylab/internal/scope"
)

type Approval = governance.Approval
type ApprovalChallenge = governance.ApprovalChallenge

func (g *Gateway) Approvals(_ context.Context, status string, limit int) ([]Approval, int, error) {
	return g.governance.Approvals(status, limit)
}

// Approval returns one approval by ID.
func (g *Gateway) Approval(_ context.Context, id string) (Approval, error) {
	return g.governance.Approval(id)
}

func (g *Gateway) DecideApproval(_ context.Context, id, decision, note string) (Approval, error) {
	return g.governance.DecideApproval(id, decision, note)
}

func approvalHash(req InvokeRequest, ev scope.EventScope, t registry.Tool, s registry.Server) (string, error) {
	return governance.ApprovalHash(governance.ApprovalBinding{
		Agent: ev.Agent, RepoID: ev.RepoID, GitCommonDir: ev.GitCommonDir, Root: ev.Root,
		Protocol: s.Kind, SkillID: req.SkillID, Arguments: req.Arguments,
	}, t, func() string { return targetFingerprint(s) })
}

func (g *Gateway) requestApproval(ctx context.Context, req InvokeRequest, t registry.Tool, s registry.Server, hash string, d policy.Decision) (InvokeResult, error) {
	sc := g.scope.ExecutionScope(ctx)
	prompt, err := g.governance.RequestApproval(Approval{
		Agent: sc.Event.Agent, RequesterSession: sc.RequesterSession,
		RepoID: sc.Event.RepoID, RepoName: sc.Event.RepoName, Protocol: s.Kind, ServiceID: s.ID,
		Action: t.ID, ReadOnly: t.ReadOnly, RuleID: d.RuleID, Reason: d.Reason,
	}, hash, g.upstream.RedactResponse(req.Arguments, s))
	return approvalInvokeResult(prompt), err
}

func (g *Gateway) retryApproval(ctx context.Context, req InvokeRequest, t registry.Tool, server registry.Server, hash string, audit *activity.AuditMeta) (InvokeResult, string, error) {
	// Order rule updates against the final policy evaluation and lease claim.
	g.publicationConfigMu.RLock()
	defer g.publicationConfigMu.RUnlock()
	prompt, lease, err := g.governance.RetryApproval(req.ApprovalID, hash, t, server, func(current registry.Tool) policy.Decision {
		return g.authorizeWithSkill(ctx, current, req.SkillID)
	}, audit)
	return approvalInvokeResult(prompt), lease, err
}

func approvalInvokeResult(prompt *governance.ApprovalPrompt) InvokeResult {
	if prompt == nil {
		return InvokeResult{}
	}
	return InvokeResult{ToolID: prompt.Action, Protocol: prompt.Protocol, Status: prompt.Status, Approval: &prompt.Challenge}
}
