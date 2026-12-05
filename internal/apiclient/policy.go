package apiclient

import (
	"context"
	"net/http"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func (c *Client) Policies(ctx context.Context) (apitypes.PolicyOverview, error) {
	var out apitypes.PolicyOverview
	err := c.doJSON(ctx, http.MethodGet, "/policies", nil, &out)
	return out, err
}

func (c *Client) SavePolicyRule(ctx context.Context, rule apitypes.PolicyRule) (apitypes.PolicyRule, error) {
	var out apitypes.PolicyRule
	err := c.doJSON(ctx, http.MethodPut, "/policies/rules", rule, &out)
	return out, err
}

func (c *Client) DeletePolicyRule(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodDelete, "/policies/rules/"+pathSegment(id), nil, nil)
}

func (c *Client) EvaluatePolicy(ctx context.Context, req apitypes.PolicyEvaluateRequest) (apitypes.PolicyEvaluateResult, error) {
	var out apitypes.PolicyEvaluateResult
	err := c.doJSON(ctx, http.MethodPost, "/policies/evaluate", req, &out)
	return out, err
}
