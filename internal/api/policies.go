package api

import (
	"net/http"

	"github.com/DengNaichen/mcp-gateway/core/policy"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/gateway"
)

func (g *server) registerPolicies(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/policies", func(w http.ResponseWriter, r *http.Request) {
		respond(w, http.StatusOK, wirePolicyOverview(g.gw.PolicyOverview()))
	})
	mux.HandleFunc("PUT /api/policies/rules", func(w http.ResponseWriter, r *http.Request) {
		var in apitypes.PolicyRule
		if err := decodeStrict(w, r, &in); err != nil {
			fail(w, err)
			return
		}
		rule, err := g.gw.SavePolicyRule(policy.Rule{ID: in.ID, Effect: in.Effect, Enabled: in.Enabled, RepoKey: in.RepoKey, ServiceID: in.ServiceID, ToolIDs: in.ToolIDs, Access: in.Access, Reason: in.Reason, UpdatedAt: in.UpdatedAt})
		if err != nil {
			fail(w, err)
			return
		}
		respond(w, http.StatusOK, wirePolicyRule(rule))
	})
	mux.HandleFunc("DELETE /api/policies/rules/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := g.gw.DeletePolicyRule(r.PathValue("id")); err != nil {
			fail(w, err)
			return
		}
		respond(w, http.StatusOK, apitypes.Deleted{Deleted: true})
	})
	mux.HandleFunc("POST /api/policies/evaluate", func(w http.ResponseWriter, r *http.Request) {
		var in apitypes.PolicyEvaluateRequest
		if err := decodeStrict(w, r, &in); err != nil {
			fail(w, err)
			return
		}
		result, err := g.gw.EvaluatePolicy(r.Context(), gateway.PolicyEvalRequest(in))
		if err != nil {
			fail(w, err)
			return
		}
		respond(w, http.StatusOK, wirePolicyEvaluation(result))
	})
}

func wirePolicyRule(r policy.Rule) apitypes.PolicyRule {
	return apitypes.PolicyRule{ID: r.ID, Effect: r.Effect, Enabled: r.Enabled, RepoKey: r.RepoKey, ServiceID: r.ServiceID, ToolIDs: r.ToolIDs, Access: r.Access, Reason: r.Reason, UpdatedAt: r.UpdatedAt}
}

func wirePolicyOverview(o gateway.PolicyOverview) apitypes.PolicyOverview {
	return apitypes.PolicyOverview{Enforce: o.Enforce, BaselineFrom: o.BaselineFrom, Rules: mapSlice(o.Rules, wirePolicyRule)}
}

func wirePolicyEvaluation(d policy.Decision) apitypes.PolicyEvaluateResult {
	return apitypes.PolicyEvaluateResult{
		Effect: d.Effect, RuleID: d.RuleID, Reason: d.Reason,
		Trace: mapSlice(d.Trace, func(step policy.Step) apitypes.PolicyTraceStep { return apitypes.PolicyTraceStep(step) }),
	}
}
