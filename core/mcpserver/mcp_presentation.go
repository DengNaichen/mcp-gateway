package mcpserver

import (
	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/registry"
)

// Agent-facing MCP payloads are intentionally decoupled from /api/* control-plane
// DTOs so internal telemetry (tokens, duration, model, scope) and registry/wire
// metadata (enabled, adapter, revision, HTTP/output schemas) stay in the
// control plane and activity logs rather than the calling agent's context window.

// ToolView describes an authorized tool returned by discover_tools.
type ToolView struct {
	ToolID        string         `json:"tool_id"`
	Service       string         `json:"service"`
	Description   string         `json:"description"`
	ReadOnly      bool           `json:"read_only"`
	NeedsApproval bool           `json:"needs_approval,omitempty"`
	InputSchema   map[string]any `json:"input_schema,omitempty"`
	Example       map[string]any `json:"example,omitempty"`
}

type DiscoverResult struct {
	Status   string     `json:"status"`
	Message  string     `json:"message,omitempty"`
	Question string     `json:"question,omitempty"`
	Tools    []ToolView `json:"tools"`
}

// ApprovalChallenge tells the client how to retry an invocation after review.
type ApprovalChallenge struct {
	ApprovalID string `json:"approval_id"`
	ExpiresIn  int    `json:"expires_in"`
	Message    string `json:"message"`
}

type InvokeResult struct {
	Data any `json:"data"`
}

type InvokeApprovalResult struct {
	Status   string            `json:"status"`
	Approval ApprovalChallenge `json:"approval"`
}

func mcpToolFromRegistry(t registry.Tool, needsApproval bool) ToolView {
	return ToolView{
		ToolID:        t.ID,
		Service:       t.ServerID,
		Description:   t.Description,
		ReadOnly:      t.ReadOnly,
		NeedsApproval: needsApproval,
		InputSchema:   t.InputSchema,
		Example:       t.Example,
	}
}

func mcpDiscoverPresentation(result core.DiscoverResult) DiscoverResult {
	tools := make([]ToolView, 0, len(result.Tools))
	for _, selection := range result.Tools {
		tools = append(tools, mcpToolFromRegistry(selection.Tool, selection.NeedsApproval))
	}
	out := DiscoverResult{
		Status:   result.Status,
		Question: result.Question,
		Tools:    tools,
	}
	if result.Status != "selected" {
		out.Message = result.Summary
	}
	return out
}

func mcpInvokePresentation(result core.InvokeResult) any {
	if result.Approval != nil {
		return InvokeApprovalResult{
			Status: result.Status,
			Approval: ApprovalChallenge{
				ApprovalID: result.Approval.ApprovalID,
				ExpiresIn:  result.Approval.ExpiresIn,
				Message:    result.Approval.Message,
			},
		}
	}
	return InvokeResult{Data: result.Data}
}
