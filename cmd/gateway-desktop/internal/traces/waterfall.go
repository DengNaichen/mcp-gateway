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
