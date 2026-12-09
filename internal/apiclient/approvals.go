package apiclient

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func (c *Client) Approvals(ctx context.Context, status string, limit int) ([]apitypes.Approval, error) {
	return c.approvalPage(ctx, status, "", limit)
}

func (c *Client) PendingApprovals(ctx context.Context) ([]apitypes.Approval, error) {
	const pageSize = 200
	var out []apitypes.Approval
	var before string
	for {
		rows, err := c.approvalPage(ctx, "pending", before, pageSize)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if len(rows) < pageSize {
			return out, nil
		}
		before = rows[len(rows)-1].ID
	}
}

func (c *Client) approvalPage(ctx context.Context, status, beforeID string, limit int) ([]apitypes.Approval, error) {
	q := url.Values{}
	if beforeID != "" {
		q.Set("before_id", beforeID)
	}
	if status != "" {
		q.Set("status", status)
	}
	if limit != 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	path := "/approvals"
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	return doJSONValue[[]apitypes.Approval](c, ctx, http.MethodGet, path, nil)
}

// GetApproval calls GET /api/approvals/{id}.
func (c *Client) GetApproval(ctx context.Context, id string) (apitypes.Approval, error) {
	return doJSONValue[apitypes.Approval](c, ctx, http.MethodGet, "/approvals/"+pathSegment(id), nil)
}

func (c *Client) Approve(ctx context.Context, id string, req apitypes.ApprovalDecisionRequest) (apitypes.Approval, error) {
	return c.decideApproval(ctx, id, "approve", req)
}

func (c *Client) Deny(ctx context.Context, id string, req apitypes.ApprovalDecisionRequest) (apitypes.Approval, error) {
	return c.decideApproval(ctx, id, "deny", req)
}

func (c *Client) decideApproval(ctx context.Context, id, action string, req apitypes.ApprovalDecisionRequest) (apitypes.Approval, error) {
	return doJSONValue[apitypes.Approval](c, ctx, http.MethodPost, "/approvals/"+pathSegment(id)+"/"+action, req)
}
