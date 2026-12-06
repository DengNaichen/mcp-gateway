package gateway

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/catalog"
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

// Legacy invokes may lack a service ID. Keep their tool ID until we can
// resolve it against the current catalog, including removed tools.
type invokeKey struct {
	serviceID    string
	legacyToolID string
}

type invokeOutcome struct {
	key     invokeKey
	id      string
	failure ServiceInvokeFailure
	failed  bool
}

func parseInvoke(event store.ActivityRow) invokeOutcome {
	out := invokeOutcome{id: event.ID, failure: ServiceInvokeFailure{Time: event.Time}}
	if event.Status != "success" && event.Status != "error" {
		return out
	}
	toolID := strings.TrimSpace(event.Title)
	var detail invokeReadinessDetail
	if event.Status == "error" || toolID == "" {
		err := json.Unmarshal(event.Detail, &detail)
		if event.Status == "error" && (err != nil || !detail.failedService()) {
			return out
		}
	}
	if toolID == "" {
		toolID = detail.ToolID
		if toolID == "" {
			toolID = detail.Tool
		}
	}
	out.key.serviceID = event.ServiceID
	if event.ServiceID == "" {
		out.key.legacyToolID = toolID
	}
	out.failed = event.Status == "error"
	out.failure.ToolID = toolID
	out.failure.Detail = strings.TrimSpace(detail.Error)
	return out
}

func compareInvoke(a, b invokeOutcome) int {
	if order := a.failure.Time.Compare(b.failure.Time); order != 0 {
		return order
	}
	return strings.Compare(a.id, b.id)
}

type invokeWindow struct {
	// Even rows without service evidence count toward the SQL LIMIT.
	rows   []invokeOutcome
	latest map[invokeKey]invokeOutcome
}

func (w *invokeWindow) add(out invokeOutcome) {
	i, _ := slices.BinarySearchFunc(w.rows, out, func(a, b invokeOutcome) int {
		return compareInvoke(b, a)
	})
	if i >= readinessInvokeLimit {
		return
	}
	w.rows = slices.Insert(w.rows, i, out)
	if out.key != (invokeKey{}) {
		if prev, ok := w.latest[out.key]; !ok || compareInvoke(out, prev) > 0 {
			w.latest[out.key] = out
		}
	}
	if len(w.rows) > readinessInvokeLimit {
		last := w.rows[readinessInvokeLimit]
		if prev, ok := w.latest[last.key]; ok && prev.id == last.id {
			delete(w.latest, last.key)
		}
		w.rows = slices.Delete(w.rows, readinessInvokeLimit, len(w.rows))
	}
}

func (w *invokeWindow) failures(snapshot *catalog.Snapshot) map[string]ServiceInvokeFailure {
	latest := make(map[string]invokeOutcome, len(w.latest))
	for key, out := range w.latest {
		id := key.serviceID
		if id == "" {
			if tool, ok := snapshot.Tool(key.legacyToolID); ok {
				id = tool.ServerID
			}
			if id == "" {
				for _, s := range snapshot.View().Servers {
					if len(s.ID) > len(id) && strings.HasPrefix(key.legacyToolID, s.ID+".") {
						id = s.ID
					}
				}
			}
		}
		if id != "" {
			if prev, ok := latest[id]; !ok || compareInvoke(out, prev) > 0 {
				latest[id] = out
			}
		}
	}
	failures := make(map[string]ServiceInvokeFailure)
	for id, out := range latest {
		if out.failed {
			failures[id] = out.failure
		}
	}
	return failures
}
