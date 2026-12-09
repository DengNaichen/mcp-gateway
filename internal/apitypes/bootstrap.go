package apitypes

import (
	"encoding/json"
	"time"
)

// Health is returned by GET /api/health.
type Health struct {
	Status       string `json:"status"`
	Version      string `json:"version"`
	Channel      string `json:"channel"`
	Application  string `json:"application"`
	InstanceID   string `json:"instance_id"`
	DataIdentity string `json:"data_identity"`
}

// Event is one entry of the activity log.
type Event struct {
	ID         string          `json:"id"`
	Time       time.Time       `json:"time"`
	Kind       string          `json:"kind"`
	Status     string          `json:"status"`
	Title      string          `json:"title"`
	DurationMS int64           `json:"duration_ms"`
	Detail     json.RawMessage `json:"detail,omitempty"`
	RepoID     string          `json:"repo_id,omitempty"`
	ServiceID  string          `json:"service_id,omitempty"`
	Protocol   string          `json:"protocol,omitempty"`
	Action     string          `json:"action,omitempty"`
	Decision   string          `json:"decision,omitempty"`
	RuleID     string          `json:"rule_id,omitempty"`
	ApprovalID string          `json:"approval_id,omitempty"`
	SkillID    string          `json:"skill_id,omitempty"`
}

// EventPage is returned by GET /api/events/query. NextCursor continues to
// older events through before. On an after query it is always set, is a
// position in commit order rather than a time, and continues through after.
type EventPage struct {
	Items      []Event `json:"items"`
	NextCursor string  `json:"next_cursor"`
	HasMore    bool    `json:"has_more"`
}

// EventFilter is the query of GET /api/events/query. Before takes an
// RFC3339Nano timestamp or a "time|id" cursor. After takes the NextCursor of
// the preceding After page, or either of those forms as a starting point; with
// After, events come in the order they were committed.
type EventFilter struct {
	RepoID, ServiceID, Protocol, Decision, Status, Query, Before, Action, SkillID string
	RequestHost, Since, Until                                                     string
	Kind, RuleID, ApprovalID, After                                               string
	HasTrace                                                                      bool
	Limit                                                                         int
}

// ConnectionCheck is the latest connectivity check of a source or the model
// (POST /api/setup/source).
type ConnectionCheck struct {
	Status    string    `json:"status"`
	Message   string    `json:"message"`
	Detail    string    `json:"detail,omitempty"`
	CheckedAt time.Time `json:"checked_at"`
	ToolCount int       `json:"tool_count,omitempty"`
	Stale     bool      `json:"stale"`
}

// SetupStatus is returned by GET /api/setup/status.
type SetupStatus struct {
	Sources          int                         `json:"sources"`
	EnabledTools     int                         `json:"enabled_tools"`
	ToolsReady       bool                        `json:"tools_ready"`
	ModelConfigured  bool                        `json:"model_configured"`
	ModelReady       bool                        `json:"model_ready"`
	ModelCheck       *ConnectionCheck            `json:"model_check"`
	SourceChecks     map[string]ConnectionCheck  `json:"source_checks"`
	SourceReadiness  map[string]ServiceReadiness `json:"source_readiness"`
	AgentLastRequest *Event                      `json:"agent_last_request"`
}

// PulseBucket covers [Start,End). Empty service keys group requests without a recorded service.
type PulseBucket struct {
	Start        time.Time           `json:"start"`
	End          time.Time           `json:"end"`
	Total        int                 `json:"total"`
	Error        int                 `json:"error"`
	Success      int                 `json:"success"`
	Pending      int                 `json:"pending"`
	NoMatch      int                 `json:"no_match"`
	NeedsContext int                 `json:"needs_context"`
	Kinds        map[string]int      `json:"kinds,omitempty"`
	Hosts        map[string]Traffic  `json:"hosts,omitempty"`
	Services     map[string]Traffic  `json:"services,omitempty"`
	Eligible     int                 `json:"eligible"`
	Returned     int                 `json:"returned"`
	Paired       int                 `json:"paired"`
	Tools        map[string]ToolHits `json:"tools,omitempty"`
}

type Traffic struct {
	Calls         int `json:"calls"`
	Errors        int `json:"errors"`
	UnknownAccess int `json:"unknown_access,omitempty"`
	Writes        int `json:"writes"`
}

type ToolHits struct {
	Hits     int       `json:"hits"`
	Name     string    `json:"name,omitempty"`
	ServerID string    `json:"server_id,omitempty"`
	Access   string    `json:"access,omitempty"`
	EventID  string    `json:"event_id"`
	Time     time.Time `json:"time"`
}

// Bootstrap is returned by GET /api/bootstrap: everything the control plane
// needs to render its first screen.
type Bootstrap struct {
	Skills                []Skill                 `json:"skills"`
	ApprovalRevision      string                  `json:"approval_revision"`
	PendingApprovals      int                     `json:"pending_approvals"`
	Approvals             []Approval              `json:"approvals"`
	Registry              Registry                `json:"registry"`
	ToolDefaults          map[string]ToolDefaults `json:"tool_defaults,omitempty"`
	Settings              Settings                `json:"settings"`
	KeyConfigured         bool                    `json:"key_configured"`
	CredentialsPersistent bool                    `json:"credentials_persistent"`
	Profiles              []ModelProfile          `json:"profiles"`
	Events                []Event                 `json:"events"`
	Pulse                 []PulseBucket           `json:"pulse,omitempty"`
	MCPURL                string                  `json:"mcp_url"`
	Setup                 SetupStatus             `json:"setup"`
	Scopes                ScopeOverview           `json:"scopes"`
	Policies              PolicyOverview          `json:"policies"`
}

// ToolDefaults records the upstream description and access hint at import.
type ToolDefaults struct {
	Description string `json:"description"`
	ReadOnly    bool   `json:"read_only"`
}

// Error is the body of every /api error response.
type Error struct {
	Error             string `json:"error"`
	Detail            string `json:"detail,omitempty"`
	Code              string `json:"code,omitempty"`
	RetryAfterSeconds int    `json:"retry_after_seconds,omitempty"`
}

// Acknowledgement bodies of mutation endpoints that return no resource.
type (
	Saved struct {
		Saved bool `json:"saved"`
	}
	Deleted struct {
		Deleted bool `json:"deleted"`
	}
	Cancelled struct {
		Cancelled bool `json:"cancelled"`
	}
	Published struct {
		Published bool `json:"published"`
	}
	RolledBack struct {
		RolledBack bool `json:"rolled_back"`
	}
	Dismissed struct {
		Dismissed bool `json:"dismissed"`
	}
)

// WebhookResult is returned by POST /api/maintenance/sources/{id}/webhook/{provider}.
type WebhookResult struct {
	Ignored   bool   `json:"ignored,omitempty"`
	Accepted  bool   `json:"accepted,omitempty"`
	Duplicate bool   `json:"duplicate,omitempty"`
	Pending   bool   `json:"pending,omitempty"`
	RunID     string `json:"run_id,omitempty"`
}
