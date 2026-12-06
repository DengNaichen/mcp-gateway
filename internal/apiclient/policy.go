package apiclient

import (
	"context"
	"net/http"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func (c *Client) Policies(ctx context.Context) (apitypes.PolicyOverview, error) {
	return doJSONValue[apitypes.PolicyOverview](c, ctx, http.MethodGet, "/policies", nil)
}

func (c *Client) SavePolicyRule(ctx context.Context, rule apitypes.PolicyRule) (apitypes.PolicyRule, error) {
	return doJSONValue[apitypes.PolicyRule](c, ctx, http.MethodPut, "/policies/rules", rule)
}

func (c *Client) DeletePolicyRule(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodDelete, "/policies/rules/"+pathSegment(id), nil, nil)
}

func (c *Client) EvaluatePolicy(ctx context.Context, req apitypes.PolicyEvaluateRequest) (apitypes.PolicyEvaluateResult, error) {
	return doJSONValue[apitypes.PolicyEvaluateResult](c, ctx, http.MethodPost, "/policies/evaluate", req)
}
