package traces

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/clientconfig"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"
	"github.com/DengNaichen/mcp-gateway/internal/tracetask"

	"github.com/egoist/mygo/ui"
)

type Page struct {
	*appstate.Core
	local *TracePageState
}

// traceSpan is one span recorded on an activity event.
type TraceSpan struct {
	ID         string         `json:"span_id"`
	ParentID   string         `json:"parent_span_id"`
	Name       string         `json:"name"`
	Start      time.Time      `json:"start"`
	End        time.Time      `json:"end"`
	Error      bool           `json:"error"`
	Attributes map[string]any `json:"attributes"`
}

// traceRequest is one gateway request (activity event) carrying a trace.
type traceRequest struct {
	Event apitypes.Event `json:"-"`
	Trace struct {
		ID    string      `json:"trace_id"`
		Group string      `json:"group"`
		Root  TraceSpan   `json:"root"`
		Steps []TraceSpan `json:"steps"`
	} `json:"trace"`
	Scope struct {
		Agent string `json:"agent"`
		Repo  string `json:"repo_name"`
	} `json:"scope"`
	Error        string `json:"error"`
	Question     string `json:"question"`
	Model        string `json:"model"`
	PromptTokens int    `json:"prompt_tokens"`
	Tools        []struct {
		ID       string `json:"id"`
		ServerID string `json:"server_id"`
	} `json:"tools"`
}

func ReadTraceRequest(event apitypes.Event) (traceRequest, bool) {
	var req traceRequest
	if err := json.Unmarshal(event.Detail, &req); err != nil || req.Trace.Root.ID == "" ||
		req.Trace.Root.Start.IsZero() || req.Trace.Root.End.Before(req.Trace.Root.Start) {
		return traceRequest{}, false
	}
	req.Event = event
	return req, true
}

// agent prefers the client named by the verified scope token over the
// observed scope, which may be empty for unsigned requests.
func (r traceRequest) agent() string {
	if agent, ok := r.Trace.Root.Attributes["gateway.agent"].(string); ok && agent != "" {
		return agent
	}
	return r.Scope.Agent
}

func isMetaToolEvent(kind string) bool {
	return kind == "discover" || kind == "schema" || kind == "invoke"
}

const (
	taskDone    = "done"
	taskFailed  = "failed"
	taskNoTool  = "no_tool"
	taskPending = "pending"
	taskNotRun  = "not_run"
)

// TraceTask is one discover intent and the requests that act on it, cut from
// a host turn by tracetask.Split. Turn is the trace group; Index and Of place
// the task within the turn.
type TraceTask struct {
	ID, Turn, Title, Agent   string
	Repo                     string
	Index, Of                int
	Requests                 []traceRequest
	Start, End, FirstSuccess time.Time
	Discover, Schema, Invoke int
	Errors                   int
	State                    string
	pendingApprovalID        string
}

// BuildTraceTasks groups traced requests by turn, cuts each turn into tasks
// and counts traced requests whose client sent no turn ID, which the page
// links to the audit log instead of inventing a turn for them.
func BuildTraceTasks(events []apitypes.Event) (tasks []TraceTask, ungrouped int) {
	groups := make(map[string][]traceRequest)
	for _, event := range events {
		req, ok := ReadTraceRequest(event)
		if !ok || !isMetaToolEvent(event.Kind) {
			continue
		}
		if req.Trace.Group == "" {
			ungrouped++
			continue
		}
		groups[req.Trace.Group] = append(groups[req.Trace.Group], req)
	}
	for group, reqs := range groups {
		slices.SortStableFunc(reqs, func(a, b traceRequest) int {
			if c := a.Trace.Root.Start.Compare(b.Trace.Root.Start); c != 0 {
				return c
			}
			return strings.Compare(a.Event.ID, b.Event.ID)
		})
		steps := make([]tracetask.Step, len(reqs))
		for i, req := range reqs {
			steps[i] = tracetask.Step{Kind: req.Event.Kind, Service: req.Event.ServiceID}
			for _, tool := range req.Tools {
				steps[i].SelectedServices = append(steps[i].SelectedServices, tool.ServerID)
			}
		}
		starts := tracetask.Split(steps)
		for i, start := range starts {
			end := len(reqs)
			if i+1 < len(starts) {
				end = starts[i+1]
			}
			task := newTraceTask(group, reqs, start, end)
			task.Turn, task.Index, task.Of = group, i+1, len(starts)
			tasks = append(tasks, task)
		}
	}
	slices.SortFunc(tasks, func(a, b TraceTask) int {
		if order := b.End.Compare(a.End); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	return tasks, ungrouped
}

func newTraceTask(group string, turn []traceRequest, start, end int) TraceTask {
	reqs := turn[start:end]
	first := reqs[0]
	task := TraceTask{ID: group + "/" + first.Trace.Root.ID, Agent: first.agent(), Repo: first.Scope.Repo, Start: first.Trace.Root.Start, Requests: reqs}
	pending := false
	for i, req := range reqs {
		root := req.Trace.Root
		if root.End.After(task.End) {
			task.End = root.End
		}
		if appstate.LogsIsErrorStatus(req.Event.Status) {
			task.Errors++
		}
		switch req.Event.Kind {
		case "discover":
			task.Discover++
			if task.Title == "" {
				task.Title = strings.TrimSpace(req.Event.Title)
			}
		case "schema":
			task.Schema++
		case "invoke":
			task.Invoke++
			if req.Event.Status == "success" && (task.FirstSuccess.IsZero() || root.End.Before(task.FirstSuccess)) {
				task.FirstSuccess = root.End
			}
			if req.Event.Status == "pending" && !slices.ContainsFunc(turn[start+i+1:], func(later traceRequest) bool {
				return later.Event.Kind == "invoke" && later.Event.Status == "success" && later.Event.Title == req.Event.Title &&
					(req.Event.ApprovalID == "" || later.Event.ApprovalID == req.Event.ApprovalID)
			}) {
				pending = true
				task.pendingApprovalID = req.Event.ApprovalID
			}
		}
	}
	if task.Title == "" {
		task.Title = TraceVerb(first.Event.Kind) + " " + first.Event.Title
	}
	last := reqs[len(reqs)-1].Event
	switch {
	case !task.FirstSuccess.IsZero():
		task.State = taskDone
	case pending:
		task.State = taskPending
	case task.Discover == len(reqs) && appstate.LogsIsUnmatchedStatus(last.Status):
		task.State = taskNoTool
	case task.Errors > 0:
		task.State = taskFailed
	default:
		task.State = taskNotRun
	}
	return task
}

func TraceVerb(kind string) string {
	switch kind {
	case "discover":
		return i18n.T("ops.verb-discover")
	case "schema":
		return i18n.T("ops.verb-schema")
	case "invoke":
		return i18n.T("ops.verb-invoke")
	case "agent", "agent_tool":
		return i18n.T("ops.verb-connect")
	default:
		return kind
	}
}

func traceStateLabel(state string) string {
	return i18n.T("ops.trace-state-" + strings.ReplaceAll(state, "_", "-"))
}

func traceStateTone(state string) (ui.Color, theme.BadgeTone) {
	switch state {
	case taskFailed:
		return theme.SailDangerInk, theme.ToneDanger
	case taskNoTool, taskPending:
		return theme.SailWarningInk, theme.ToneWarning
	case taskNotRun:
		return theme.SailInkFaint, theme.ToneNeutral
	default:
		return theme.SailSuccessInk, theme.ToneSuccess
	}
}

func traceClientName(agent string) string {
	if agent == "" {
		return ""
	}
	return clientconfig.ClientDisplayName(agent)
}

func fmtDurationMS(ms int64) string {
	if ms >= 1000 {
		return fmt.Sprintf("%.2f s", float64(ms)/1000)
	}
	if ms == 0 {
		return "<1 ms"
	}
	return fmt.Sprintf("%d ms", ms)
}

func traceDuration(d time.Duration) string { return fmtDurationMS(d.Milliseconds()) }

func traceSpanName(name string) string {
	switch name {
	case "routing.select_services":
		return i18n.T("ops.trace-service-selection")
	case "routing.score_tools":
		return i18n.T("ops.trace-tool-scoring")
	case "routing.bm25":
		return i18n.T("ops.trace-bm25")
	case "routing.refine":
		return i18n.T("ops.trace-refine")
	case "upstream.call":
		return i18n.T("ops.trace-upstream")
	default:
		return name
	}
}

func (r traceRequest) upstream() (TraceSpan, bool) {
	i := slices.IndexFunc(r.Trace.Steps, func(s TraceSpan) bool { return s.Name == "upstream.call" })
	if i < 0 {
		return TraceSpan{}, false
	}
	return r.Trace.Steps[i], true
}

// result describes what the gateway saw for one request, never more.
func (r traceRequest) result() (string, theme.BadgeTone) {
	ev := r.Event
	switch {
	case ev.Decision == "deny":
		return i18n.T("ops.trace-result-denied", ev.RuleID), theme.ToneDanger
	case ev.Status == "pending":
		return i18n.T("ops.trace-result-pending", ev.RuleID), theme.ToneWarning
	case appstate.LogsIsErrorStatus(ev.Status):
		msg := r.Error
		if msg == "" {
			msg = i18n.T("ops.status-error")
		}
		if _, sent := r.upstream(); ev.Kind == "invoke" && !sent {
			msg += i18n.T("ops.trace-result-not-sent")
		}
		return msg, theme.ToneDanger
	case ev.Status == "needs_context":
		return i18n.T("ops.trace-result-needs-context", r.Question), theme.ToneWarning
	case ev.Status == "no_match":
		return i18n.T("ops.trace-result-no-match"), theme.ToneWarning
	case ev.Kind == "discover":
		ids := make([]string, 0, len(r.Tools))
		for _, tool := range r.Tools {
			ids = append(ids, tool.ID)
		}
		return i18n.T("ops.trace-result-selected", len(ids), strings.Join(ids, ", ")), theme.ToneSuccess
	default:
		return i18n.T("ops.trace-result-ok"), theme.ToneSuccess
	}
}
