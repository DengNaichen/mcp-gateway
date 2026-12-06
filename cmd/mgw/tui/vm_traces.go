package tui

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/tracetask"
)

// Traces mirror cmd/gateway-desktop/frontend/src/pages/traces/model.ts: requests that carry a
// detail.trace are grouped by trace.group into agent turns and cut into
// tasks; each task is a waterfall of root requests and their recorded child
// spans. Only what the
// gateway records is shown.

type traceSpan struct {
	ID         string         `json:"span_id"`
	ParentID   string         `json:"parent_span_id"`
	Name       string         `json:"name"`
	Start      time.Time      `json:"start"`
	End        time.Time      `json:"end"`
	Error      bool           `json:"error"`
	Attributes map[string]any `json:"attributes"`
}

type traceRequest struct {
	Event apitypes.Event `json:"-"`
	Trace struct {
		ID    string      `json:"trace_id"`
		Group string      `json:"group"`
		Root  traceSpan   `json:"root"`
		Steps []traceSpan `json:"steps"`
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

// readTraceRequest decodes the trace at the client edge; a request needs a
// root span ID and a valid root interval.
func readTraceRequest(ev apitypes.Event) (traceRequest, bool) {
	var req traceRequest
	if len(ev.Detail) == 0 || json.Unmarshal(ev.Detail, &req) != nil || req.Trace.Root.ID == "" ||
		req.Trace.Root.Start.IsZero() || req.Trace.Root.End.Before(req.Trace.Root.Start) {
		return traceRequest{}, false
	}
	req.Event = ev
	return req, true
}

func (r traceRequest) agent() string {
	if a, ok := r.Trace.Root.Attributes["gateway.agent"].(string); ok && a != "" {
		return a
	}
	return r.Scope.Agent
}

func (r traceRequest) upstream() (traceSpan, bool) {
	i := slices.IndexFunc(r.Trace.Steps, func(s traceSpan) bool { return s.Name == "upstream.call" })
	if i < 0 {
		return traceSpan{}, false
	}
	return r.Trace.Steps[i], true
}

func isMetaToolEvent(kind string) bool {
	return kind == "discover" || kind == "schema" || kind == "invoke"
}
func isErrorStatus(status string) bool { return status == "error" || status == "failed" }

const (
	taskDone    = "done"
	taskFailed  = "failed"
	taskNoTool  = "no_tool"
	taskPending = "pending"
	taskNotRun  = "not_run"
)

var turnStateLabels = map[string]string{
	taskDone: "Done", taskFailed: "Failed", taskNoTool: "No match", taskPending: "Waiting approval", taskNotRun: "Not executed",
}

type traceTask struct {
	ID, Turn, Title, Agent   string
	Repo                     string
	Index, Of                int // position of the task within its turn
	Requests                 []traceRequest
	Start, End, FirstSuccess time.Time
	Discover, Schema, Invoke int
	Errors                   int
	State                    string
}

// buildTraceTasks groups traced meta-tool requests by turn, cuts each turn
// into tasks with tracetask.Split, newest task first, and counts traced
// requests without a turn ID instead of inventing turns.
func buildTraceTasks(events []apitypes.Event) (tasks []traceTask, ungrouped int) {
	groups := map[string][]traceRequest{}
	for _, ev := range events {
		req, ok := readTraceRequest(ev)
		if !ok || !isMetaToolEvent(ev.Kind) {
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
	slices.SortFunc(tasks, func(a, b traceTask) int {
		if c := b.End.Compare(a.End); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return tasks, ungrouped
}

func newTraceTask(group string, turn []traceRequest, start, end int) traceTask {
	reqs := turn[start:end]
	first := reqs[0]
	task := traceTask{ID: group + "/" + first.Trace.Root.ID, Agent: first.agent(), Repo: first.Scope.Repo, Start: first.Trace.Root.Start, Requests: reqs}
	pending := false
	for i, req := range reqs {
		root := req.Trace.Root
		if root.End.After(task.End) {
			task.End = root.End
		}
		if isErrorStatus(req.Event.Status) {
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
			}
		}
	}
	if task.Title == "" {
		task.Title = traceVerb(first.Event.Kind) + " " + first.Event.Title
	}
	last := reqs[len(reqs)-1].Event
	switch {
	case !task.FirstSuccess.IsZero():
		task.State = taskDone
	case pending:
		task.State = taskPending
	case task.Discover == len(reqs) && (last.Status == "no_match" || last.Status == "needs_context"):
		task.State = taskNoTool
	case task.Errors > 0:
		task.State = taskFailed
	default:
		task.State = taskNotRun
	}
	return task
}

func traceVerb(kind string) string {
	switch kind {
	case "discover":
		return "Discover"
	case "schema":
		return "Schema"
	case "invoke":
		return "Execute"
	case "agent", "agent_tool":
		return "Connect"
	}
	// An unknown kind is upstream text like any other.
	return sanitizeLine(kind)
}

func fmtMS(ms int64) string {
	switch {
	case ms >= 1000:
		return fmt.Sprintf("%.2fs", float64(ms)/1000)
	case ms <= 0:
		return "<1ms"
	default:
		return fmt.Sprintf("%dms", ms)
	}
}

func fmtDur(d time.Duration) string { return fmtMS(d.Milliseconds()) }

// traceRow is one waterfall line: a root request, one of its child spans, or
// time spent outside the gateway between covered intervals.
type traceRow struct {
	req        *traceRequest
	span       traceSpan
	depth      int
	gap        bool
	last       bool // last child of its request, for tree glyphs
	start, end time.Time
	children   int
}

const traceGapThreshold = 300 * time.Millisecond

type interval struct{ start, end time.Time }

// coveredIntervals sorts the root intervals and unions overlaps, so parallel
// requests are never counted twice and never produce phantom gaps.
func coveredIntervals(task traceTask) []interval {
	var ivs []interval
	for _, r := range task.Requests {
		ivs = append(ivs, interval{r.Trace.Root.Start, r.Trace.Root.End})
	}
	sort.SliceStable(ivs, func(i, j int) bool { return ivs[i].start.Before(ivs[j].start) })
	var out []interval
	for _, iv := range ivs {
		if n := len(out); n > 0 && !iv.start.After(out[n-1].end) {
			if iv.end.After(out[n-1].end) {
				out[n-1].end = iv.end
			}
			continue
		}
		out = append(out, iv)
	}
	return out
}

// turnGaps lists the gaps of at least 300 ms between covered intervals.
func taskGaps(task traceTask) []interval {
	cov := coveredIntervals(task)
	var gaps []interval
	for i := 1; i < len(cov); i++ {
		if cov[i].start.Sub(cov[i-1].end) >= traceGapThreshold {
			gaps = append(gaps, interval{cov[i-1].end, cov[i].start})
		}
	}
	return gaps
}

// traceRows lays out a turn. Collapsing a request only removes its child rows.
func traceRows(task traceTask, collapsed map[string]bool) []traceRow {
	gaps := taskGaps(task)
	var rows []traceRow
	gi := 0
	for i := range task.Requests {
		req := &task.Requests[i]
		root := req.Trace.Root
		for gi < len(gaps) && !gaps[gi].end.After(root.Start) {
			rows = append(rows, traceRow{gap: true, start: gaps[gi].start, end: gaps[gi].end})
			gi++
		}
		children := slices.Clone(req.Trace.Steps)
		slices.SortStableFunc(children, func(a, b traceSpan) int { return a.Start.Compare(b.Start) })
		rows = append(rows, traceRow{req: req, span: root, start: root.Start, end: root.End, children: len(children)})
		if collapsed[root.ID] {
			continue
		}
		for j, child := range children {
			rows = append(rows, traceRow{req: req, span: child, depth: 1, last: j == len(children)-1, start: child.Start, end: child.End})
		}
	}
	return rows
}

// traceScale maps a time to a fraction of the waterfall width. With
// compression, each outside-gateway gap of length D is drawn as
// min(D, max(1ms, 0.30 × covered gateway time)); every other interval keeps
// its duration, and every boundary goes through the same piecewise-linear map.
type traceScale struct {
	start      time.Time
	shown      time.Duration
	gaps       []interval
	saved      []time.Duration
	compressed bool
}

func newTraceScale(task traceTask, compress bool) traceScale {
	sc := traceScale{start: task.Start, shown: max(task.End.Sub(task.Start), time.Millisecond)}
	if !compress {
		return sc
	}
	var covered time.Duration
	for _, iv := range coveredIntervals(task) {
		covered += iv.end.Sub(iv.start)
	}
	limit := max(covered*3/10, time.Millisecond)
	for _, gap := range taskGaps(task) {
		if d := gap.end.Sub(gap.start); d > limit {
			sc.gaps = append(sc.gaps, gap)
			sc.saved = append(sc.saved, d-limit)
			sc.shown -= d - limit
			sc.compressed = true
		}
	}
	sc.shown = max(sc.shown, time.Millisecond)
	return sc
}

// pos returns t's position in [0, 1].
func (sc traceScale) pos(t time.Time) float64 {
	d := t.Sub(sc.start)
	for i, gap := range sc.gaps {
		length := gap.end.Sub(gap.start)
		switch {
		case !t.Before(gap.end):
			d -= sc.saved[i]
		case t.After(gap.start):
			d -= time.Duration(float64(sc.saved[i]) * float64(t.Sub(gap.start)) / float64(length))
		}
	}
	return min(max(float64(d)/float64(sc.shown), 0), 1)
}

// cols quantizes [start, end] to columns of a bar w cells wide; a sub-cell
// span still gets one cell.
func (sc traceScale) cols(start, end time.Time, w int) (int, int) {
	a := int(sc.pos(start) * float64(w))
	b := int(sc.pos(end)*float64(w) + 0.999)
	a = min(max(a, 0), max(w-1, 0))
	b = min(max(b, a+1), w)
	return a, b
}

// spanFill returns the fill character for an operation so timing stays
// readable without a color legend.
func spanFill(row traceRow) string {
	switch {
	case row.gap:
		return "░"
	case row.depth == 0 && row.req.Event.Kind == "discover":
		return "█"
	case row.depth == 0 && row.req.Event.Kind == "schema":
		return "▓"
	case row.depth == 0:
		return "▆"
	case row.span.Name == "upstream.call":
		return "▒"
	default:
		return "▬"
	}
}

var spanLabels = map[string]string{
	"routing.bm25":            "BM25F ranking",
	"routing.select_services": "Select services",
	"routing.score_tools":     "Score tools",
	"routing.refine":          "Refine",
	"upstream.call":           "Upstream call",
}

func spanLabel(name string) string {
	if l, ok := spanLabels[name]; ok {
		return l
	}
	return sanitizeLine(name)
}

// traceResult describes what the gateway saw for one request, never more.
func traceResult(r traceRequest) (string, bool) {
	ev := r.Event
	switch {
	case ev.Decision == "deny":
		return "Denied by policy " + ev.RuleID + " · not sent upstream", true
	case ev.Status == "pending":
		return "Held for human approval " + ev.RuleID + " · not sent upstream", false
	case isErrorStatus(ev.Status):
		msg := cmp(r.Error, "Error")
		if _, sent := r.upstream(); ev.Kind == "invoke" && !sent {
			msg += " · not sent upstream"
		}
		return msg, true
	case ev.Status == "needs_context":
		return "Needs context: " + r.Question, false
	case ev.Status == "no_match":
		return "No matching tool", false
	case ev.Kind == "discover":
		ids := make([]string, 0, len(r.Tools))
		for _, t := range r.Tools {
			ids = append(ids, t.ID)
		}
		return fmt.Sprintf("Selected %d: %s", len(ids), strings.Join(ids, ", ")), false
	}
	return "OK", false
}

func attrString(attrs map[string]any, keys ...string) string {
	for _, k := range keys {
		switch v := attrs[k].(type) {
		case string:
			if v != "" {
				return v
			}
		case float64:
			return fmt.Sprint(v)
		}
	}
	return ""
}
