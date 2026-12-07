package core

import (
	"github.com/DengNaichen/mcp-gateway/core/approval"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/request"
)

// DiscoverRequest describes the capability to look up within the verified identity's grants.
type DiscoverRequest struct {
	SkillID     string   `json:"-"`
	Intent      string   `json:"intent" jsonschema:"Describe the capability needed for the current task, in natural language"`
	Context     string   `json:"context,omitempty" jsonschema:"Relevant known information and actions already attempted; avoid secrets"`
	Services    []string `json:"services,omitempty" jsonschema:"Optional service IDs to search within when the task names a service; leave empty to search every service"`
	IncludeDemo bool     `json:"include_demo,omitempty"`
}

// Selection includes the registry definition and why the router chose the tool.
type Selection struct {
	registry.Tool
	Reason        string `json:"reason"`
	NeedsApproval bool   `json:"needs_approval,omitempty"`
}

// DiscoverResult contains the host-facing selection and audit metrics.
type DiscoverResult struct {
	ID           string              `json:"id"`
	Status       string              `json:"status"`
	Model        string              `json:"model,omitempty"`
	Summary      string              `json:"summary"`
	Question     string              `json:"question,omitempty"`
	Tools        []Selection         `json:"tools"`
	Servers      []string            `json:"servers,omitempty"` // services chosen by hierarchical routing
	Eligible     int                 `json:"eligible"`
	DurationMS   int64               `json:"duration_ms"`
	PromptTokens int                 `json:"prompt_tokens"`
	OutputTokens int                 `json:"output_tokens"`
	Scope        *request.EventScope `json:"scope,omitempty"`
}

// InvokeRequest identifies a tool and its arguments. To retry after approval,
// supply the original arguments and the returned ApprovalID.
type InvokeRequest struct {
	CLIServiceID string         `json:"-"`
	SkillID      string         `json:"skill_id,omitempty"`
	ApprovalID   string         `json:"approval_id,omitempty"`
	ToolID       string         `json:"tool_id" jsonschema:"Registered tool ID returned by discover_tools"`
	Arguments    map[string]any `json:"arguments" jsonschema:"Arguments conforming to the selected tool input_schema"`
	Fields       []string       `json:"fields,omitempty" jsonschema:"Optional dot-separated response fields to retain; arrays are traversed automatically"`
}

// InvokeResult carries redacted Data after execution or an Approval challenge
// when operator review is required.
type InvokeResult struct {
	Status     string              `json:"status,omitempty"`
	Approval   *approval.Challenge `json:"approval,omitempty"`
	ID         string              `json:"id"`
	ToolID     string              `json:"tool_id"`
	Protocol   string              `json:"protocol"`
	Data       any                 `json:"data"`
	DurationMS int64               `json:"duration_ms"`
}
