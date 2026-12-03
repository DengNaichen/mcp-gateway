package traces

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/telemetry"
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

type TracePageState struct {
	source    *apitypes.Bootstrap
	turns     []traceTurn
	ungrouped int
	query     string
	clientIdx int
	TurnID    string
	SpanID    string
	Collapsed map[string]bool
	compress  bool
	scroll    ui.ScrollState
}

func (u *Page) TracesState() *TracePageState {
	if u.local == nil {
		u.local = &TracePageState{compress: true, Collapsed: map[string]bool{}}
	}
	return u.local
}

// OpenTrace shows the turn containing a request and selects its step.
func (u *Page) OpenTrace(group, spanID string) {
	st := u.TracesState()
	st.query, st.clientIdx = "", 0
	st.TurnID, st.SpanID = group, spanID
	u.Navigate(appstate.ViewTraces)
}

func (st *TracePageState) selectTurn(turn traceTurn) {
	st.TurnID = turn.ID
	st.SpanID = turn.Requests[0].Trace.Root.ID
	for _, req := range turn.Requests {
		if appstate.LogsIsErrorStatus(req.Event.Status) || appstate.LogsIsUnmatchedStatus(req.Event.Status) {
			st.SpanID = req.Trace.Root.ID
			return
		}
	}
}

func (st *TracePageState) matches(turn traceTurn, client string) bool {
	if client != "" && turn.Agent != client {
		return false
	}
	query := strings.ToLower(strings.TrimSpace(st.query))
	if query == "" || strings.Contains(strings.ToLower(turn.Title+" "+traceClientName(turn.Agent)+" "+turn.Repo), query) {
		return true
	}
	return slices.ContainsFunc(turn.Requests, func(req traceRequest) bool {
		return strings.Contains(strings.ToLower(req.Event.Title), query)
	})
}

func traceClients(turns []traceTurn) []string {
	var clients []string
	for _, turn := range turns {
		if turn.Agent != "" && !slices.Contains(clients, turn.Agent) {
			clients = append(clients, turn.Agent)
		}
	}
	slices.Sort(clients)
	return clients
}

func (u *Page) RenderTraces(c *ui.Context) {
	if u.State == nil {
		return
	}
	st := u.TracesState()
	if st.source != u.State {
		st.source = u.State
		st.turns, st.ungrouped = BuildTraceTurns(u.State.Events)
	}
	clients := traceClients(st.turns)
	labels := []string{i18n.T("ops.filter-all")}
	for _, id := range clients {
		labels = append(labels, traceClientName(id))
	}
	if st.clientIdx >= len(labels) {
		st.clientIdx = 0
	}
	client := ""
	if st.clientIdx > 0 {
		client = clients[st.clientIdx-1]
	}
	filtered := make([]traceTurn, 0, len(st.turns))
	for _, turn := range st.turns {
		if st.matches(turn, client) {
			filtered = append(filtered, turn)
		}
	}

	theme.SailSectionHeader(c, i18n.T("nav.traces"), "", func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			label := i18n.T("ops.trace-search")
			theme.SailSearchField(c.Key("trace-search"), &st.query).Placeholder(label).Label(label).Width(236)
			if len(labels) > 2 {
				theme.SailSegmented(c.Key("trace-client"), &st.clientIdx, labels...).Label(i18n.T("ops.trace-client-filter"))
			}
		})
	})

	if len(st.turns) == 0 {
		action, open := "", func() {}
		if st.ungrouped > 0 {
			action, open = i18n.T("ops.trace-ungrouped-open"), func() { u.Navigate(appstate.ViewLogs) }
		}
		theme.SailEmptyState(c, i18n.T("ops.trace-empty"), i18n.T("ops.trace-empty-detail"), action, open)
		return
	}
	if len(filtered) == 0 {
		theme.SailEmptyState(c, i18n.T("ops.trace-no-match"), "", i18n.T("ops.clear-filters"), func() {
			st.query, st.clientIdx = "", 0
		})
		return
	}
	active := filtered[0]
	for _, turn := range filtered {
		if turn.ID == st.TurnID {
			active = turn
			break
		}
	}
	if st.TurnID != active.ID || !slices.ContainsFunc(active.Requests, func(r traceRequest) bool { return r.Trace.Root.ID == st.SpanID }) {
		st.selectTurn(active)
	}
	ui.Row(c).FillWidth().Gap(22).AlignItems(ui.Start).Children(func() {
		u.renderTraceList(c, st, filtered, active.ID)
		u.renderTraceDetail(c, st, active)
	})
}

func (u *Page) renderTraceList(c *ui.Context, st *TracePageState, turns []traceTurn, activeID string) {
	theme.ApplyCardElevation(ui.Column(c.Key("trace-list")).Width(376).Shrink(0).Radius(10).Background(theme.SailBgSurface)).Clip().Children(func() {
		theme.SailListCardHeader(c, i18n.T("ops.trace-turns"), fmt.Sprint(len(turns)), nil)
		ui.Scroll(c.Key("trace-list-scroll")).TrackScroll(&st.scroll).FillWidth().MaxHeight(660).Children(func() {
			for _, turn := range turns {
				renderTraceTurnRow(c, st, turn, turn.ID == activeID)
			}
			if st.ungrouped > 0 {
				ui.Column(c).FillWidth().Padding(12, 18).Gap(6).BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider).Children(func() {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).Children(func() {
						ui.Text(c, i18n.T("ops.trace-ungrouped")).FontSize(11.5).FontWeight(600).TextColor(theme.SailInkFaint)
						ui.Textf(c, "%d", st.ungrouped).FontSize(11.5).TextColor(theme.SailInkFaint).FontFeatures("tnum")
					})
					ui.Text(c, i18n.T("ops.trace-ungrouped-detail")).FontSize(12).TextColor(theme.SailInkMuted)
					if theme.SailSmallButton(c.Key("trace-ungrouped-open"), i18n.T("ops.trace-ungrouped-open")).Clicked() {
						u.Navigate(appstate.ViewLogs)
					}
				})
			}
		})
	})
}

func renderTraceTurnRow(c *ui.Context, st *TracePageState, turn traceTurn, selected bool) {
	bg := theme.SailBgSurface
	if selected {
		bg = theme.SailAccentSoft
	}
	button := ui.ButtonBase(c.Key("trace-turn-"+turn.ID)).Column().FillWidth().Padding(11, 16).Gap(4).
		AlignItems(ui.Stretch).Background(bg).BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider).Cursor(ui.CursorPointer)
	if button.Hovered() && !selected {
		button.Background(theme.SailBgHover)
	}
	dot, tone := traceStateTone(turn.State)
	button.Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			theme.SailStatusDot(c, dot)
			ui.Text(c, turn.Title).Grow(1).MinWidth(0).FontSize(13).FontWeight(550).TextColor(theme.SailInkStrong).SingleLine().Tooltip(turn.Title)
			ui.Text(c, telemetry.FormatTime(turn.Start)).Shrink(0).FontSize(11.5).TextColor(theme.SailInkFaint).FontFeatures("tnum").SingleLine()
		})
		ui.Row(c).FillWidth().Gap(6).Wrap().AlignItems(ui.Center).Padding(0, 0, 0, 14).Children(func() {
			parts := []string{}
			if name := traceClientName(turn.Agent); name != "" {
				parts = append(parts, name)
			}
			parts = append(parts, i18n.T("ops.trace-steps-count", len(turn.Requests)), traceDuration(turn.End.Sub(turn.Start)))
			ui.Text(c, strings.Join(parts, " · ")).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
			if turn.Errors > 0 && turn.State == turnDone {
				ui.Text(c, i18n.T("ops.trace-errors-count", turn.Errors)).FontSize(12).TextColor(theme.SailDangerInk).SingleLine()
			}
			if turn.State != turnDone && turn.State != turnNotRun {
				theme.SailBadge(c, traceStateLabel(turn.State), tone)
			}
		})
	})
	if button.Clicked() {
		st.selectTurn(turn)
	}
}

func (u *Page) renderTraceDetail(c *ui.Context, st *TracePageState, turn traceTurn) {
	theme.ApplyCardElevation(ui.Column(c.Key("trace-detail")).Grow(1).MinWidth(0).Padding(20, 22).Gap(16).
		Radius(10).Background(theme.SailBgSurface)).Children(func() {
		ui.Column(c).FillWidth().Gap(5).Children(func() {
			ui.Text(c, turn.Title).FontSize(16).FontWeight(650).TextColor(theme.SailInkStrong).Selectable()
			meta := []string{}
			for _, part := range []string{traceClientName(turn.Agent), turn.Repo, telemetry.FormatTime(turn.Start)} {
				if part != "" {
					meta = append(meta, part)
				}
			}
			ui.Text(c, strings.Join(meta, " · ")).FontSize(12.5).TextColor(theme.SailInkMuted).SingleLine()
		})
		ui.Row(c).FillWidth().Wrap().Gap(10).Children(func() {
			first := "—"
			if !turn.FirstSuccess.IsZero() {
				first = traceDuration(turn.FirstSuccess.Sub(turn.Start))
			}
			errors := i18n.T("ops.trace-no-errors")
			if turn.Errors > 0 {
				errors = i18n.T("ops.trace-errors-count", turn.Errors)
			}
			theme.LogsMetricTile(c, i18n.T("ops.trace-result-label"), traceStateLabel(turn.State), i18n.T("ops.trace-steps-count", len(turn.Requests)), false)
			theme.LogsMetricTile(c, i18n.T("ops.trace-first-success"), first, i18n.T("ops.trace-total", traceDuration(turn.End.Sub(turn.Start))), true)
			theme.LogsMetricTile(c, i18n.T("ops.trace-attempt-counts"), fmt.Sprintf("%d / %d / %d", turn.Discover, turn.Schema, turn.Invoke), errors, true)
		})
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			ui.Row(c).FillWidth().Wrap().Gap(6).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, i18n.T("ops.trace-timeline")).FontSize(13).FontWeight(600).TextColor(theme.SailInkStrong)
				ui.Text(c, i18n.T("ops.trace-visible-window")).FontSize(11).TextColor(theme.SailInkMuted)
			})
			ui.Row(c).FillWidth().Wrap().Gap(12).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					for _, item := range []struct {
						color ui.Color
						label string
					}{
						{traceOpColor("discover"), i18n.T("ops.verb-discover")},
						{traceOpColor("schema"), i18n.T("ops.verb-schema")},
						{traceOpColor("invoke"), i18n.T("ops.verb-invoke")},
						{theme.SailDangerInk, i18n.T("ops.status-error")},
					} {
						ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Width(8).Height(8).Radius(2).Background(item.color)
							ui.Text(c, item.label).FontSize(11.5).TextColor(theme.SailInkMuted).SingleLine()
						})
					}
				})
				ui.Checkbox(c.Key("trace-compress"), &st.compress, i18n.T("ops.trace-compress"))
			})
			renderTraceWaterfall(c, st, turn)
		})
		u.renderTraceStepDrawer(c, st, turn)
		renderTraceEnding(c, turn)
	})
}

func traceOpColor(op string) ui.Color {
	switch op {
	case "discover":
		return theme.SailAccent
	case "schema":
		return theme.SailInkFaint
	case "invoke":
		return theme.SailSuccessInk
	case "upstream.call":
		return theme.SailSuccessBorder
	default:
		return theme.SailAccentBorder
	}
}

// traceRow is one waterfall line: a request, one of its child spans, or the
// time outside the gateway between two requests.
type traceRow struct {
	req        *traceRequest
	span       TraceSpan
	depth      int
	Gap        bool
	Start, End time.Time
	children   int
}

const traceGapThreshold = 300 * time.Millisecond

func TraceRows(st *TracePageState, turn traceTurn) []traceRow {
	var rows []traceRow
	for i := range turn.Requests {
		req := &turn.Requests[i]
		root := req.Trace.Root
		if i > 0 {
			prevEnd := turn.Requests[i-1].Trace.Root.End
			if root.Start.Sub(prevEnd) >= traceGapThreshold {
				rows = append(rows, traceRow{Gap: true, Start: prevEnd, End: root.Start})
			}
		}
		children := slices.Clone(req.Trace.Steps)
		slices.SortStableFunc(children, func(a, b TraceSpan) int { return a.Start.Compare(b.Start) })
		rows = append(rows, traceRow{req: req, span: root, Start: root.Start, End: root.End, children: len(children)})
		if !st.Collapsed[root.ID] {
			for _, child := range children {
				rows = append(rows, traceRow{req: req, span: child, depth: 1, Start: child.Start, End: child.End})
			}
		}
	}
	return rows
}

// traceScale maps times to percent of the waterfall width. With compression
// each gap outside the gateway shrinks to 30% of the gateway's own working
// time, so short gateway steps stay readable next to long agent pauses.
type traceScale struct {
	start      time.Time
	shown      time.Duration
	gaps       []traceRow
	saved      []time.Duration
	Compressed bool
}

func NewTraceScale(turn traceTurn, rows []traceRow, compress bool) traceScale {
	sc := traceScale{start: turn.Start, shown: max(turn.End.Sub(turn.Start), time.Millisecond)}
	if !compress {
		return sc
	}
	var active time.Duration
	for _, req := range turn.Requests {
		active += req.Trace.Root.End.Sub(req.Trace.Root.Start)
	}
	limit := max(active*3/10, time.Millisecond)
	for _, row := range rows {
		if row.Gap && row.End.Sub(row.Start) > limit {
			saved := row.End.Sub(row.Start) - limit
			sc.gaps, sc.saved = append(sc.gaps, row), append(sc.saved, saved)
			sc.shown -= saved
			sc.Compressed = true
		}
	}
	sc.shown = max(sc.shown, time.Millisecond)
	return sc
}

func (sc traceScale) X(t time.Time) float32 {
	d := t.Sub(sc.start)
	for i, gap := range sc.gaps {
		length := gap.End.Sub(gap.Start)
		switch {
		case !t.Before(gap.End):
			d -= sc.saved[i]
		case t.After(gap.Start):
			d -= time.Duration(float64(sc.saved[i]) * float64(t.Sub(gap.Start)) / float64(length))
		}
	}
	return float32(100 * float64(d) / float64(sc.shown))
}

const traceLabelPercent = 46

func renderTraceWaterfall(c *ui.Context, st *TracePageState, turn traceTurn) {
	rows := TraceRows(st, turn)
	sc := NewTraceScale(turn, rows, st.compress)
	ui.Column(c.Key("trace-waterfall")).FillWidth().Radius(8).BorderWidth(1).BorderColor(theme.SailDivider).Clip().Children(func() {
		ui.Row(c).FillWidth().Height(26).AlignItems(ui.Center).Background(theme.SailBgSubtle).Children(func() {
			ui.Text(c, i18n.T("ops.trace-steps-column")).WidthPercent(traceLabelPercent).Shrink(0).Padding(0, 10).FontSize(10.5).TextColor(theme.SailInkFaint).SingleLine()
			ui.Row(c).Grow(1).MinWidth(0).Padding(0, 8).Justify(ui.SpaceBetween).Children(func() {
				total := turn.End.Sub(turn.Start)
				if sc.Compressed {
					ui.Text(c, "0").FontSize(10.5).TextColor(theme.SailInkFaint).SingleLine()
					ui.Text(c, i18n.T("ops.trace-compressed")).FontSize(10.5).TextColor(theme.SailInkFaint).SingleLine()
					ui.Text(c, traceDuration(total)).FontSize(10.5).TextColor(theme.SailInkFaint).SingleLine()
					return
				}
				for _, f := range []int64{0, 1, 2, 3, 4} {
					ui.Text(c, traceTick(total*time.Duration(f)/4)).FontSize(10.5).TextColor(theme.SailInkFaint).FontFeatures("tnum").SingleLine()
				}
			})
			ui.Box(c).Width(64).Shrink(0)
		})
		for _, row := range rows {
			renderTraceRow(c, st, sc, row)
		}
	})
}

func renderTraceRow(c *ui.Context, st *TracePageState, sc traceScale, row traceRow) {
	left := sc.X(row.Start)
	width := max(sc.X(row.End)-left, 0.4)
	track := func(color ui.Color, height float32) {
		ui.Row(c).Grow(1).MinWidth(0).Height(height).Padding(0, 8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).WidthPercent(left).Shrink(0)
			ui.Box(c).WidthPercent(width).MinWidth(3).FillHeight().Radius(3).Background(color)
		})
		ui.Text(c, traceDuration(row.End.Sub(row.Start))).Width(64).Shrink(0).Padding(0, 10, 0, 0).
			FontSize(11).TextColor(theme.SailInkMuted).FontFeatures("tnum").SingleLine()
	}
	line := ui.Row(c).FillWidth().Height(30).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider)
	if row.Gap {
		line.Children(func() {
			ui.Text(c, i18n.T("ops.trace-outside")).WidthPercent(traceLabelPercent).Shrink(0).Padding(0, 10, 0, 34).
				FontSize(11.5).TextColor(theme.SailInkFaint).SingleLine()
			track(theme.SailBorderStrong, 4)
		})
		return
	}
	root := row.req.Trace.Root
	if row.depth == 0 && st.SpanID == root.ID {
		line.Background(theme.SailAccentSoft)
	}
	line.Children(func() {
		ui.Row(c).WidthPercent(traceLabelPercent).Shrink(0).Height(30).Gap(6).AlignItems(ui.Center).
			Padding(0, 10, 0, float32(8+row.depth*18)).Children(func() {
			if row.depth == 0 && row.children > 0 {
				label := "▾"
				if st.Collapsed[root.ID] {
					label = "▸"
				}
				toggle := ui.ButtonBase(c.Key("trace-toggle-" + root.ID)).Width(16).Height(16).Shrink(0).
					AlignItems(ui.Center).Justify(ui.Center).Radius(4).Cursor(ui.CursorPointer).Label(i18n.T("ops.trace-expand"))
				if toggle.Hovered() {
					toggle.Background(theme.SailBgMuted)
				}
				toggle.Children(func() { ui.Text(c, label).FontSize(10).TextColor(theme.SailInkMuted) })
				if toggle.Clicked() {
					st.Collapsed[root.ID] = !st.Collapsed[root.ID]
				}
			} else {
				ui.Box(c).Width(16).Shrink(0)
			}
			pick := ui.ButtonBase(c.Key("trace-step-" + row.span.ID)).Grow(1).MinWidth(0).Height(30).Gap(6).
				AlignItems(ui.Center).Cursor(ui.CursorPointer)
			pick.Children(func() { renderTraceRowLabel(c, st, row) })
			if pick.Clicked() {
				st.SpanID = root.ID
			}
		})
		color := traceOpColor(row.req.Event.Kind)
		height := float32(12)
		if row.depth > 0 {
			color, height = traceOpColor(row.span.Name), 8
		}
		if row.span.Error || (row.depth == 0 && appstate.LogsIsErrorStatus(row.req.Event.Status)) {
			color = theme.SailDangerInk
		} else if row.depth == 0 && (appstate.LogsIsUnmatchedStatus(row.req.Event.Status) || row.req.Event.Status == "pending") {
			color = theme.SailWarningInk
		}
		track(color, height)
	})
}

func renderTraceRowLabel(c *ui.Context, st *TracePageState, row traceRow) {
	if row.depth > 0 {
		ui.Text(c, traceSpanName(row.span.Name)).Shrink(0).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
		if candidates, ok := row.span.Attributes["gateway.candidates"]; ok {
			value := fmt.Sprint(candidates)
			if selected, ok := row.span.Attributes["gateway.selected"]; ok {
				value += " → " + fmt.Sprint(selected)
			}
			ui.Text(c, value).MinWidth(0).FontSize(11.5).TextColor(theme.SailInkMuted).FontFeatures("tnum").SingleLine()
		} else if service, ok := row.span.Attributes["gateway.service"]; ok {
			ui.Text(c, fmt.Sprintf("%v · %v", service, row.span.Attributes["gateway.protocol"])).MinWidth(0).FontSize(11.5).TextColor(theme.SailInkMuted).SingleLine()
		}
		return
	}
	ev := row.req.Event
	ui.Text(c, TraceVerb(ev.Kind)).Shrink(0).FontSize(12).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
	desc, tone := row.req.result()
	color, mono := theme.SailInkMuted, false
	switch tone {
	case theme.ToneDanger:
		color = theme.SailDangerInk
	case theme.ToneWarning:
		color = theme.SailWarningInk
	default:
		desc, mono = ev.Title, ev.Kind != "discover"
	}
	text := ui.Text(c, desc).Grow(1).MinWidth(0).FontSize(11.5).TextColor(color).SingleLine().Tooltip(desc)
	if mono {
		text.Font("monospace")
	}
	if st.Collapsed[row.req.Trace.Root.ID] && row.children > 0 {
		ui.Textf(c, "%d", row.children).Shrink(0).Padding(0, 6).Radius(999).Background(theme.SailBgMuted).
			FontSize(10.5).TextColor(theme.SailInkFaint).SingleLine()
	}
}

func (u *Page) renderTraceStepDrawer(c *ui.Context, st *TracePageState, turn traceTurn) {
	i := slices.IndexFunc(turn.Requests, func(r traceRequest) bool { return r.Trace.Root.ID == st.SpanID })
	if i < 0 {
		ui.Text(c, i18n.T("ops.trace-select-step")).FontSize(12).TextColor(theme.SailInkFaint)
		return
	}
	req := turn.Requests[i]
	root, ev := req.Trace.Root, req.Event
	theme.SailSubtleCard(c.Key("trace-step-drawer"), func() {
		ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, TraceVerb(ev.Kind)+" · "+ev.Title).Grow(1).MinWidth(0).FontSize(13).FontWeight(600).TextColor(theme.SailInkStrong).Selectable()
			ui.Text(c, i18n.T("ops.trace-started-at", traceDuration(root.End.Sub(root.Start)), traceDuration(root.Start.Sub(turn.Start)))).
				Shrink(0).FontSize(11.5).TextColor(theme.SailInkFaint).FontFeatures("tnum").SingleLine()
		})
		result, tone := req.result()
		color := theme.SailInkBody
		switch tone {
		case theme.ToneDanger:
			color = theme.SailDangerInk
		case theme.ToneWarning:
			color = theme.SailWarningInk
		}
		ui.Text(c, result).FontSize(12.5).TextColor(color).Selectable()
		for _, span := range req.Trace.Steps {
			if strings.HasPrefix(span.Name, "routing.") {
				value := fmt.Sprintf("%v → %v · %s", span.Attributes["gateway.candidates"], span.Attributes["gateway.selected"], traceDuration(span.End.Sub(span.Start)))
				theme.SailKeyValueRow(c, traceSpanName(span.Name), value, true)
			}
		}
		if req.Model != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.routing-model"), req.Model, true)
		}
		if req.PromptTokens > 0 {
			theme.SailKeyValueRow(c, i18n.T("ops.trace-input-tokens"), fmt.Sprint(req.PromptTokens), true)
		}
		if ev.ServiceID != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.trace-service"), strings.TrimSpace(ev.ServiceID+" · "+ev.Protocol), true)
		}
		if ev.Decision != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.trace-decision"), i18n.T("ops.decision-"+ev.Decision), false)
		}
		if ev.RuleID != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.trace-rule"), ev.RuleID, true)
		}
		if ev.ApprovalID != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.trace-approval"), ev.ApprovalID, true)
		}
		if up, ok := req.upstream(); ok {
			theme.SailKeyValueRow(c, i18n.T("ops.trace-upstream"), traceDuration(up.End.Sub(up.Start)), true)
		}
		if id, ok := root.Attributes["gen_ai.tool.call.id"]; ok {
			theme.SailKeyValueRow(c, i18n.T("ops.trace-call-id"), fmt.Sprint(id), true)
		}
		if theme.SailSmallButton(c.Key("trace-open-event"), i18n.T("ops.trace-open-event")).Clicked() {
			u.OpenLogsEvent(ev.ID)
		}
	})
}

// renderTraceEnding states only what the gateway saw at the end of the turn.
func renderTraceEnding(c *ui.Context, turn traceTurn) {
	switch turn.State {
	case turnPending:
		approval := ""
		for _, req := range turn.Requests {
			if req.Event.Status == "pending" {
				approval = req.Event.ApprovalID
			}
		}
		theme.SailAlertBox(c, theme.ToneWarning, "", i18n.T("ops.trace-ending-pending", approval))
	case turnFailed:
		theme.SailAlertBox(c, theme.ToneDanger, "", i18n.T("ops.trace-ending-failed"))
	}
}
