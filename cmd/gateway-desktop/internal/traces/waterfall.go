package traces

import (
	"fmt"
	"slices"
	"strings"
	"time"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

// traceRow is one waterfall line: a single gateway request. Time outside the
// gateway is not drawn; the row records how long the agent paused before it.
type traceRow struct {
	req        *traceRequest
	Start, End time.Time
	// After is the pause since the previous request, zero inside a batch.
	After time.Duration
	// Batch marks the row's place in a run of requests the agent sent together.
	Batch traceBatchPos
}

type traceBatchPos int

const (
	batchNone traceBatchPos = iota
	batchFirst
	batchMiddle
	batchLast
)

// traceGapThreshold separates agent rounds: requests closer than this arrived
// back to back, so the agent sent them in one round.
const traceGapThreshold = 300 * time.Millisecond

// traceSlowGateway is the gateway's own time (outside the upstream call) worth
// calling out on a run row.
const traceSlowGateway = 300 * time.Millisecond

func TraceRows(turn traceTurn) []traceRow {
	rows := make([]traceRow, 0, len(turn.Requests))
	var lastEnd time.Time
	for i := range turn.Requests {
		req := &turn.Requests[i]
		root := req.Trace.Root
		row := traceRow{req: req, Start: root.Start, End: root.End}
		if i > 0 {
			if gap := root.Start.Sub(lastEnd); gap >= traceGapThreshold {
				row.After = gap
			}
		}
		if root.End.After(lastEnd) {
			lastEnd = root.End
		}
		rows = append(rows, row)
	}
	for i := 0; i < len(rows); {
		j := i + 1
		for j < len(rows) && rows[j].After == 0 {
			j++
		}
		if j-i > 1 {
			rows[i].Batch, rows[j-1].Batch = batchFirst, batchLast
			for k := i + 1; k < j-1; k++ {
				rows[k].Batch = batchMiddle
			}
		}
		i = j
	}
	return rows
}

// traceScale maps times to percent of the waterfall width with every pause
// outside the gateway cut out, so requests sit end to end.
type traceScale struct {
	start time.Time
	shown time.Duration
	cuts  []traceRow
}

func NewTraceScale(turn traceTurn, rows []traceRow) traceScale {
	sc := traceScale{start: turn.Start, shown: turn.End.Sub(turn.Start)}
	for _, row := range rows {
		if row.After > 0 {
			sc.cuts = append(sc.cuts, row)
			sc.shown -= row.After
		}
	}
	sc.shown = max(sc.shown, time.Millisecond)
	return sc
}

// Shown is the time drawn on the ruler: the turn minus the cut pauses.
func (sc traceScale) Shown() time.Duration { return sc.shown }

func (sc traceScale) X(t time.Time) float32 {
	d := t.Sub(sc.start)
	for _, cut := range sc.cuts {
		gapStart := cut.Start.Add(-cut.After)
		switch {
		case !t.Before(cut.Start):
			d -= cut.After
		case t.After(gapStart):
			d -= t.Sub(gapStart)
		}
	}
	return float32(100 * float64(d) / float64(sc.shown))
}

// gatewayOwn is the request time not spent in the upstream call.
func (r traceRequest) gatewayOwn() (TraceSpan, time.Duration, bool) {
	up, ok := r.upstream()
	if !ok {
		return TraceSpan{}, 0, false
	}
	root := r.Trace.Root
	return up, root.End.Sub(root.Start) - up.End.Sub(up.Start), true
}

const traceLabelPercent = 46

func renderTraceWaterfall(c *ui.Context, st *TracePageState, turn traceTurn) {
	rows := TraceRows(turn)
	sc := NewTraceScale(turn, rows)
	ui.Column(c.Key("trace-waterfall")).FillWidth().Radius(8).BorderWidth(1).BorderColor(theme.SailDivider).Clip().Children(func() {
		ui.Row(c).FillWidth().Height(26).AlignItems(ui.Center).Background(theme.SailBgSubtle).Children(func() {
			ui.Text(c, i18n.T("ops.trace-steps-column")).WidthPercent(traceLabelPercent).Shrink(0).Padding(0, 10).FontSize(10.5).TextColor(theme.SailInkFaint).SingleLine()
			ui.Row(c).Grow(1).MinWidth(0).Padding(0, 8).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, "0").FontSize(10.5).TextColor(theme.SailInkFaint).SingleLine()
				ui.Text(c, i18n.T("ops.trace-gateway-total", traceDuration(sc.Shown()))).FontSize(10.5).TextColor(theme.SailInkFaint).FontFeatures("tnum").SingleLine()
			})
			ui.Box(c).Width(64).Shrink(0)
		})
		for _, row := range rows {
			renderTraceRow(c, st, sc, row)
		}
	})
}

// renderBatchGutter draws the rounded bracket joining requests sent in one round.
func renderBatchGutter(c *ui.Context, pos traceBatchPos) {
	ui.Column(c).Width(16).Shrink(0).FillHeight().Padding(0, 0, 0, 6).Children(func() {
		arm := func() ui.Element { return ui.Box(c).Width(7).Grow(1).BorderColor(theme.SailAccentBorder) }
		switch pos {
		case batchFirst:
			ui.Box(c).Grow(1)
			arm().BorderWidth(2, 0, 0, 2).Radius(5, 0, 0, 0)
		case batchMiddle:
			arm().BorderWidth(0, 0, 0, 2)
		case batchLast:
			arm().BorderWidth(0, 0, 2, 2).Radius(0, 0, 0, 5)
			ui.Box(c).Grow(1)
		}
	})
}

func renderTraceRow(c *ui.Context, st *TracePageState, sc traceScale, row traceRow) {
	left := sc.X(row.Start)
	width := max(sc.X(row.End)-left, 0.4)
	root, ev := row.req.Trace.Root, row.req.Event
	failed := root.Error || appstate.LogsIsErrorStatus(ev.Status)
	line := ui.Row(c).FillWidth().Height(30).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider)
	if st.SpanID == root.ID {
		line.Background(theme.SailAccentSoft)
	}
	line.Children(func() {
		ui.Row(c).WidthPercent(traceLabelPercent).Shrink(0).Height(30).AlignItems(ui.Center).Padding(0, 10, 0, 2).Children(func() {
			renderBatchGutter(c, row.Batch)
			pick := ui.ButtonBase(c.Key("trace-step-" + root.ID)).Grow(1).MinWidth(0).Height(30).Gap(6).
				AlignItems(ui.Center).Cursor(ui.CursorPointer)
			pick.Children(func() { renderTraceRowLabel(c, row) })
			if pick.Clicked() {
				st.SpanID = root.ID
			}
		})
		ui.Row(c).Grow(1).MinWidth(0).Height(12).Padding(0, 8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).WidthPercent(left).Shrink(0)
			renderTraceBar(c, row, failed, width)
		})
		ui.Text(c, traceDuration(row.End.Sub(row.Start))).Width(64).Shrink(0).Padding(0, 10, 0, 0).
			FontSize(11).TextColor(theme.SailInkMuted).FontFeatures("tnum").SingleLine()
	})
}

// renderTraceBar draws one request. A run that reached the upstream is split
// by colour: the upstream call is solid, the gateway's own time is light, or
// amber once it passes traceSlowGateway.
func renderTraceBar(c *ui.Context, row traceRow, failed bool, width float32) {
	ev := row.req.Event
	up, own, ok := row.req.gatewayOwn()
	if ev.Kind != "invoke" || !ok {
		color := traceOpColor(ev.Kind)
		switch {
		case failed:
			color = theme.SailDangerInk
		case appstate.LogsIsUnmatchedStatus(ev.Status) || ev.Status == "pending":
			color = theme.SailWarningInk
		}
		ui.Box(c).WidthPercent(width).MinWidth(3).FillHeight().Radius(3).Background(color)
		return
	}
	base, solid := theme.SailSuccessBorder, theme.SailSuccessInk
	switch {
	case failed:
		base, solid = theme.SailDangerBorder, theme.SailDangerInk
	case own >= traceSlowGateway:
		base = theme.SailWarningInk
	}
	total := float64(row.End.Sub(row.Start))
	offset := float32(100 * float64(up.Start.Sub(row.Start)) / total)
	span := float32(100 * float64(up.End.Sub(up.Start)) / total)
	ui.Row(c).WidthPercent(width).MinWidth(3).FillHeight().Radius(3).Background(base).Clip().Children(func() {
		ui.Box(c).WidthPercent(max(offset, 0)).Shrink(0)
		ui.Box(c).WidthPercent(span).FillHeight().Background(solid)
	})
}

func renderTraceRowLabel(c *ui.Context, row traceRow) {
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
	if _, own, ok := row.req.gatewayOwn(); ok && own >= traceSlowGateway {
		ui.Text(c, i18n.T("ops.trace-gateway-own", traceDuration(own))).Shrink(0).FontSize(11).FontWeight(500).
			TextColor(theme.SailWarningInk).FontFeatures("tnum").SingleLine()
	}
	if row.After > 0 {
		ui.Text(c, "+"+traceDuration(row.After)).Shrink(0).FontSize(11).TextColor(theme.SailInkFaint).
			FontFeatures("tnum").SingleLine().Tooltip(i18n.T("ops.trace-gap-before"))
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
