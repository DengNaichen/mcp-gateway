package api

import (
	"gatewaylab/internal/gateway"
	"gatewaylab/internal/registry"
)

// Agent-facing MCP payloads are intentionally decoupled from /api/* control-plane
// DTOs so internal telemetry (tokens, duration, model, scope) and registry/wire
// metadata (actors, enabled, adapter, revision, HTTP/output schemas) stay in the
// control plane and activity logs rather than the calling agent's context window.

type mcpToolView struct {
	ToolID        string         `json:"tool_id"`
	Service       string         `json:"service"`
	Description   string         `json:"description"`
	ReadOnly      bool           `json:"read_only"`
	NeedsApproval bool           `json:"needs_approval,omitempty"`
	InputSchema   map[string]any `json:"input_schema,omitempty"`
	Example       map[string]any `json:"example,omitempty"`
}

type mcpDiscoverResult struct {
	Status   string        `json:"status"`
	Message  string        `json:"message,omitempty"`
	Question string        `json:"question,omitempty"`
	Tools    []mcpToolView `json:"tools"`
}

type mcpApprovalChallenge struct {
	ApprovalID string `json:"approval_id"`
	ExpiresIn  int    `json:"expires_in"`
	Message    string `json:"message"`
}

type mcpInvokeResult struct {
	Data any `json:"data"`
}

type mcpInvokeApprovalResult struct {
	Status   string               `json:"status"`
	Approval mcpApprovalChallenge `json:"approval"`
}

func mcpToolFromRegistry(t registry.Tool, needsApproval, includeSchema bool) mcpToolView {
	view := mcpToolView{
		ToolID:        t.ID,
		Service:       t.ServerID,
		Description:   t.Description,
		ReadOnly:      t.ReadOnly,
		NeedsApproval: needsApproval,
	}
	if includeSchema {
		view.InputSchema = t.InputSchema
		view.Example = t.Example
	}
	return view
}

func mcpDiscoverPresentation(result gateway.DiscoverResult, summaryOnly bool) mcpDiscoverResult {
	tools := make([]mcpToolView, 0, len(result.Tools))
	for _, selection := range result.Tools {
		tools = append(tools, mcpToolFromRegistry(selection.Tool, selection.NeedsApproval, !summaryOnly))
	}
	out := mcpDiscoverResult{
		Status:   result.Status,
		Question: result.Question,
		Tools:    tools,
	}
	if result.Status != "selected" {
		out.Message = result.Summary
	}
	return out
}

func mcpToolSchemaPresentation(schema gateway.ToolSchema) mcpToolView {
	return mcpToolFromRegistry(schema.Tool, schema.NeedsApproval, true)
}

func mcpInvokePresentation(result gateway.InvokeResult) any {
	if result.Approval != nil {
		return mcpInvokeApprovalResult{
			Status: result.Status,
			Approval: mcpApprovalChallenge{
				ApprovalID: result.Approval.ApprovalID,
				ExpiresIn:  result.Approval.ExpiresIn,
				Message:    result.Approval.Message,
			},
		}
	}
	return mcpInvokeResult{Data: result.Data}
}
