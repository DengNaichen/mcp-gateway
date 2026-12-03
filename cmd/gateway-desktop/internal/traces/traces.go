package traces

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/clientconfig"
	"gatewaylab/internal/i18n"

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
		ID string `json:"id"`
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
	turnDone    = "done"
	turnFailed  = "failed"
	turnNoTool  = "no_tool"
	turnPending = "pending"
	turnNotRun  = "not_run"
)

type traceTurn struct {
	ID, Title, Agent, Repo   string
	Requests                 []traceRequest
	Start, End, FirstSuccess time.Time
	Discover, Schema, Invoke int
	Errors                   int
	State                    string
}

// buildTraceTurns groups traced requests by turn and counts traced requests
// whose client sent no turn ID, which the page links to the audit log instead
// of inventing a turn for them.
func BuildTraceTurns(events []apitypes.Event) (turns []traceTurn, ungrouped int) {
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
	for id, reqs := range groups {
		slices.SortStableFunc(reqs, func(a, b traceRequest) int { return a.Trace.Root.Start.Compare(b.Trace.Root.Start) })
		turns = append(turns, newTraceTurn(id, reqs))
	}
	slices.SortFunc(turns, func(a, b traceTurn) int {
		if order := b.End.Compare(a.End); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	return turns, ungrouped
}

func newTraceTurn(id string, reqs []traceRequest) traceTurn {
	first := reqs[0]
	turn := traceTurn{ID: id, Agent: first.agent(), Repo: first.Scope.Repo, Start: first.Trace.Root.Start, Requests: reqs}
	pending := false
	for i, req := range reqs {
		root := req.Trace.Root
		if root.End.After(turn.End) {
			turn.End = root.End
		}
		if appstate.LogsIsErrorStatus(req.Event.Status) {
			turn.Errors++
		}
		switch req.Event.Kind {
		case "discover":
			turn.Discover++
			if turn.Title == "" {
				turn.Title = strings.TrimSpace(req.Event.Title)
			}
		case "schema":
			turn.Schema++
		case "invoke":
			turn.Invoke++
			if req.Event.Status == "success" && (turn.FirstSuccess.IsZero() || root.End.Before(turn.FirstSuccess)) {
				turn.FirstSuccess = root.End
			}
			if req.Event.Status == "pending" && !slices.ContainsFunc(reqs[i+1:], func(later traceRequest) bool {
				return later.Event.Kind == "invoke" && later.Event.Title == req.Event.Title && later.Event.Status == "success"
			}) {
				pending = true
			}
		}
	}
	if turn.Title == "" {
		turn.Title = TraceVerb(first.Event.Kind) + " " + first.Event.Title
	}
	last := reqs[len(reqs)-1].Event
	switch {
	case !turn.FirstSuccess.IsZero():
		turn.State = turnDone
	case pending:
		turn.State = turnPending
	case turn.Discover == len(reqs) && appstate.LogsIsUnmatchedStatus(last.Status):
		turn.State = turnNoTool
	case turn.Errors > 0:
		turn.State = turnFailed
	default:
		turn.State = turnNotRun
	}
	return turn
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
	case turnFailed:
		return theme.SailDangerInk, theme.ToneDanger
	case turnNoTool, turnPending:
		return theme.SailWarningInk, theme.ToneWarning
	case turnNotRun:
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

// traceTick labels ruler ticks; sub-10 ms turns keep a decimal so the ticks
// stay distinct instead of all reading "<1 ms".
func traceTick(d time.Duration) string {
	if d == 0 {
		return "0"
	}
	if d < 10*time.Millisecond {
		return fmt.Sprintf("%.1f ms", float64(d)/float64(time.Millisecond))
	}
	return traceDuration(d)
}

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
