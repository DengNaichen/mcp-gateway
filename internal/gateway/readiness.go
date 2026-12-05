package gateway

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/store"
)

type ReadinessStatus string

const (
	ReadinessDemo               ReadinessStatus = "demo"
	ReadinessDisabled           ReadinessStatus = "disabled"
	ReadinessMissingCredentials ReadinessStatus = "missing_credentials"
	ReadinessOAuthRequired      ReadinessStatus = "oauth_required"
	ReadinessConnectionFailed   ReadinessStatus = "connection_failed"
	ReadinessInvokeFailed       ReadinessStatus = "invoke_failed"
	ReadinessUnverified         ReadinessStatus = "unverified"
	ReadinessNoOpenTools        ReadinessStatus = "no_open_tools"
	ReadinessReady              ReadinessStatus = "ready"
)

type ReadinessAction string

const (
	ReadinessNoAction        ReadinessAction = "none"
	ReadinessFillCredentials ReadinessAction = "fill_credentials"
	ReadinessSignIn          ReadinessAction = "oauth_sign_in"
	ReadinessTestConnection  ReadinessAction = "test_connection"
	ReadinessOpenReadOnly    ReadinessAction = "open_read_only_tools"
	ReadinessOpenTools       ReadinessAction = "open_tools"
)

type ServiceReadiness struct {
	Status        ReadinessStatus       `json:"status"`
	Action        ReadinessAction       `json:"action"`
	Credentials   ServerCredentialInfo  `json:"credentials"`
	MissingVars   []string              `json:"missing_vars,omitempty"`
	InvokeFailure *ServiceInvokeFailure `json:"invoke_failure,omitempty"`
	ToolCount     int                   `json:"tool_count"`
	EnabledTools  int                   `json:"enabled_tools"`
}

type ServiceInvokeFailure struct {
	Time   time.Time `json:"time"`
	ToolID string    `json:"tool_id"`
	Detail string    `json:"detail,omitempty"`
}

func evaluateServiceReadiness(s registry.Server, tools []registry.Tool, check *ConnectionCheck, creds ServerCredentialInfo, failure *ServiceInvokeFailure) ServiceReadiness {
	out := ServiceReadiness{Action: ReadinessNoAction, Credentials: creds, ToolCount: len(tools)}
	if s.Demo {
		out.Status = ReadinessDemo
		return out
	}
	for _, credential := range creds.Credentials {
		if !credential.Configured {
			out.MissingVars = append(out.MissingVars, credential.Name)
		}
	}
	hasReadOnly := false
	for _, tool := range tools {
		if tool.Enabled {
			out.EnabledTools++
		}
		hasReadOnly = hasReadOnly || tool.ReadOnly
	}

	checked := check != nil && !check.Stale && check.Status != ""
	passed := checked && check.Status == "success"
	if failure != nil && !(passed && !failure.Time.After(check.CheckedAt)) {
		out.InvokeFailure = failure
	}
	switch {
	case !s.Enabled:
		out.Status = ReadinessDisabled
	case len(out.MissingVars) > 0:
		out.Status, out.Action = ReadinessMissingCredentials, ReadinessFillCredentials
	case creds.OAuth != nil && !creds.OAuth.Authorized:
		out.Status, out.Action = ReadinessOAuthRequired, ReadinessSignIn
	case checked && check.Status == "error":
		out.Status, out.Action = ReadinessConnectionFailed, ReadinessTestConnection
	case out.InvokeFailure != nil:
		out.Status, out.Action = ReadinessInvokeFailed, ReadinessTestConnection
	case !passed:
		out.Status, out.Action = ReadinessUnverified, ReadinessTestConnection
	case out.EnabledTools == 0:
		out.Status = ReadinessNoOpenTools
		if hasReadOnly {
			out.Action = ReadinessOpenReadOnly
		} else if out.ToolCount > 0 {
			out.Action = ReadinessOpenTools
		}
	default:
		out.Status = ReadinessReady
	}
	return out
}

// Use the wider activity window the TUI used to keep, limited to invokes.
const readinessInvokeLimit = 1000

type invokeReadinessDetail struct {
	ToolID         string `json:"tool_id"`
	Tool           string `json:"tool"`
	Error          string `json:"error"`
	ServiceFailure *bool  `json:"service_failure"`
	Trace          struct {
		Steps []struct {
			Name  string `json:"name"`
			Error bool   `json:"error"`
		} `json:"steps"`
	} `json:"trace"`
}

func (d invokeReadinessDetail) failedService() bool {
	if d.ServiceFailure != nil {
		return *d.ServiceFailure
	}
	// Older ledger rows can establish a failure if the upstream span failed.
	for _, step := range d.Trace.Steps {
		if step.Name == core.UpstreamCallSpan && step.Error {
			return true
		}
	}
	return false
}

func latestServiceInvokes(r registry.Registry, events []store.ActivityRow) map[string]ServiceInvokeFailure {
	owners := make(map[string]string, len(r.Tools))
	for _, tool := range r.Tools {
		owners[tool.ID] = tool.ServerID
	}
	out := make(map[string]ServiceInvokeFailure)
	seen := make(map[string]bool)
	// Find returns rows newest first. Rejections and approval challenges
	// provide no service evidence and must not erase an earlier failure.
	for _, event := range events {
		if event.Status != "success" && event.Status != "error" {
			continue
		}
		if event.ServiceID != "" && seen[event.ServiceID] {
			continue
		}
		toolID := strings.TrimSpace(event.Title)
		var detail invokeReadinessDetail
		if event.Status == "error" || toolID == "" {
			err := json.Unmarshal(event.Detail, &detail)
			if event.Status == "error" && (err != nil || !detail.failedService()) {
				continue
			}
		}
		if toolID == "" {
			toolID = detail.ToolID
			if toolID == "" {
				toolID = detail.Tool
			}
		}
		serviceID := event.ServiceID
		if serviceID == "" {
			serviceID = owners[toolID]
			if serviceID == "" {
				// A historical row may predate the service ID column and
				// refer to a tool that has since been removed.
				for _, s := range r.Servers {
					if len(s.ID) > len(serviceID) && strings.HasPrefix(toolID, s.ID+".") {
						serviceID = s.ID
					}
				}
			}
		}
		if serviceID == "" || seen[serviceID] {
			continue
		}
		seen[serviceID] = true
		if event.Status == "error" {
			out[serviceID] = ServiceInvokeFailure{Time: event.Time, ToolID: toolID, Detail: strings.TrimSpace(detail.Error)}
		}
	}
	return out
}
