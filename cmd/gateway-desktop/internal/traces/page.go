package traces

import (
	"fmt"
	"slices"
	"strings"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/telemetry"
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

type TracePageState struct {
	source    *apitypes.Bootstrap
	turns     []traceTurn
	ungrouped int
	query     string
	clientIdx int
	TurnID    string
	SpanID    string
	scroll    ui.ScrollState
}

func (u *Page) TracesState() *TracePageState {
	if u.local == nil {
		u.local = &TracePageState{}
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
			if icon, ok := theme.ClientIcon(turn.Agent); ok {
				ui.Image(c, icon).Size(14, 14).Shrink(0).TextColor(theme.SailInkStrong)
			}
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
						{theme.SailSuccessBorder, i18n.T("ops.trace-legend-gateway")},
						{theme.SailWarningInk, i18n.T("ops.trace-legend-gateway-slow")},
						{theme.SailAccentBorder, i18n.T("ops.trace-legend-batch")},
					} {
						ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Width(8).Height(8).Radius(2).Background(item.color)
							ui.Text(c, item.label).FontSize(11.5).TextColor(theme.SailInkMuted).SingleLine()
						})
					}
				})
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
