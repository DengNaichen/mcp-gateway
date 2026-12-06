package logs

import (
	"fmt"
	"strings"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/telemetry"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/traces"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

type Page struct {
	*appstate.Core
	local  *LogsPageState
	Traces *traces.Page
}

const logsDefaultTimelineLimit = 150

type LogsPageState struct {
	configOnly   bool
	Query        string
	ProtocolIdx  int // index into logsProtocolValues
	DecisionIdx  int // index into logsDecisionValues
	RepoLabel    string
	RepoKey      string // "": all, logsRepoUnbound, or Repository.ID
	serviceLabel string
	serviceID    string
	Remote       logsRemotePage
	SelectedID   string
	payloadTab   int // 0: 完整事件 JSON, 1: Detail 详情载荷
	showRaw      bool
	// showHandshakes reveals connection rows (initialize, tools/list), which
	// say a client connected rather than what it did.
	showHandshakes bool
	timelineLimit  int
	timelineScrl   ui.ScrollState
	bindingRepo    bool
	Approvals      approvalsState
}

func (u *Page) LogsState() *LogsPageState {
	if u.local == nil {
		u.local = &LogsPageState{
			timelineLimit: logsDefaultTimelineLimit,
		}
	}
	return u.local
}

func (st *LogsPageState) hasActiveFilters() bool {
	return st.configOnly || strings.TrimSpace(st.Query) != "" || st.ProtocolIdx != 0 || st.DecisionIdx != 0 || st.RepoKey != "" || st.serviceID != ""
}

func (st *LogsPageState) resetFilters() {
	st.configOnly = false
	st.Query = ""
	st.ProtocolIdx = 0
	st.DecisionIdx = 0
	st.RepoLabel, st.RepoKey = "", ""
	st.serviceLabel, st.serviceID = "", ""
	st.timelineLimit = logsDefaultTimelineLimit
}

func (u *Page) RenderLogs(c *ui.Context) {
	if u.State == nil {
		return
	}
	st := u.LogsState()
	opts := buildLogsFilterOptions(u.State)
	st.syncLabels(opts)
	toolByID := logsBuildToolIndex(u.State.Registry.Tools)

	// Consume cross-page navigation handoff (e.g. from Overview blind-spot row).
	if targetID := u.ConsumePendingEventID(); targetID != "" {
		logsApplyPendingEvent(u.State.Events, st, targetID)
		st.syncLabels(opts)
	}
	u.applyPendingApproval(st)
	events, remote := u.logsSourceEvents(st)

	filtered, errCount, activeEvent := logsPrepareEventsView(events, st)

	// 1. Page Header.
	theme.SailSectionHeader(
		c,
		i18n.T("ops.logs-title"),
		"",
		func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				theme.SailQuietStatus(c, i18n.T("ops.auto-sync"), theme.SailSuccessInk, theme.SailInkMuted)
				if errCount > 0 {
					theme.SailBadge(c, i18n.T("ops.error-count", errCount), theme.ToneDanger)
				}
				if theme.SailSmallButton(c.Key("logs-refresh-btn"), i18n.T("ops.refresh")).Disabled(u.Refreshing).Clicked() {
					u.Refresh()
				}
			})
		},
	)

	// 2. Pending approvals review queue (above the ledger, highest priority).
	u.renderLogsApprovalQueue(c, st)

	// 3. Compact Filter Bar.
	renderLogsFilterBar(c, st, opts, len(filtered), len(events), st.Remote.Loading)

	// 4. Empty State or Split Master-Detail Workbench.
	if len(filtered) == 0 {
		u.renderLogsEmptyState(c, st, len(events))
		return
	}

	ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(22).Children(func() {
		u.renderLogsTimelinePane(c, st, filtered, activeEvent, remote)
		if activeEvent != nil {
			u.renderLogsInspectorPane(c, st, *activeEvent, toolByID)
		}
	})
}

func logsBuildToolIndex(tools []apitypes.Tool) map[string]apitypes.Tool {
	toolByID := make(map[string]apitypes.Tool, len(tools))
	for _, t := range tools {
		toolByID[t.ID] = t
	}
	return toolByID
}

func logsApplyPendingEvent(events []apitypes.Event, st *LogsPageState, targetID string) {
	st.SelectedID = targetID
	for idx, ev := range events {
		if ev.ID != targetID {
			continue
		}
		if !LogsMatchesFilters(ev, st) {
			st.resetFilters()
		}
		if ev.Kind == "agent" {
			st.showHandshakes = true
		}
		if idx >= st.timelineLimit {
			st.timelineLimit = idx + 50
		}
		break
	}
}

func logsPrepareEventsView(events []apitypes.Event, st *LogsPageState) ([]apitypes.Event, int, *apitypes.Event) {
	var errCount int
	filtered := make([]apitypes.Event, 0, len(events))
	for _, ev := range events {
		if appstate.LogsIsErrorStatus(ev.Status) {
			errCount++
		}
		if LogsMatchesFilters(ev, st) {
			filtered = append(filtered, ev)
		}
	}

	var activeEvent *apitypes.Event
	if len(filtered) > 0 {
		for i := range filtered {
			if filtered[i].ID == st.SelectedID {
				activeEvent = &filtered[i]
				break
			}
		}
		if activeEvent == nil {
			activeEvent = &filtered[0]
			st.SelectedID = filtered[0].ID
		}
	}
	return filtered, errCount, activeEvent
}

func (u *Page) renderLogsEmptyState(c *ui.Context, st *LogsPageState, totalCount int) {
	if totalCount == 0 {
		theme.SailEmptyState(
			c,
			i18n.T("ops.no-requests"),
			"",
			i18n.T("ops.goto-playground"),
			func() {
				u.Navigate(appstate.ViewPlayground)
			},
		)
		return
	}
	var resetFn func()
	resetLbl := ""
	if st.hasActiveFilters() {
		resetLbl = i18n.T("ops.clear-filters")
		resetFn = st.resetFilters
	}
	theme.SailEmptyState(c, i18n.T("ops.no-matching-logs"), "", resetLbl, resetFn)
}

type logsTimelineRowProps struct {
	rowKey   string
	ev       apitypes.Event
	selected bool
	isLast   bool
}

func (u *Page) renderLogsTimelinePane(
	c *ui.Context,
	st *LogsPageState,
	filtered []apitypes.Event,
	activeEvent *apitypes.Event,
	remote bool,
) {
	visibleCount := len(filtered)
	if st.timelineLimit <= 0 {
		st.timelineLimit = logsDefaultTimelineLimit
	}
	hasMore := visibleCount > st.timelineLimit
	if hasMore {
		visibleCount = st.timelineLimit
	}

	theme.ApplyCardElevation(
		ui.Column(c.Key("logs-timeline-card")).
			Width(376).
			Shrink(0).
			Radius(10).
			Background(theme.SailBgSurface),
	).Clip().Children(func() {
		theme.SailListCardHeader(c, i18n.T("ops.timeline"), i18n.T("ops.entries-count", len(filtered)), nil)

		// Scrollable Hairline Timeline Rows (max 3 anchors per row, zero per-row borders).
		ui.Scroll(c.Key("logs-timeline-scroll")).
			TrackScroll(&st.timelineScrl).
			FillWidth().
			MaxHeight(660).
			Children(func() {
				seenRowKeys := make(map[string]int, visibleCount)
				for i := 0; i < visibleCount; i++ {
					ev := filtered[i]
					rowKey := ev.ID
					if rowKey == "" || seenRowKeys[rowKey] > 0 {
						rowKey = fmt.Sprintf("%s#%d", ev.ID, i)
					}
					seenRowKeys[ev.ID]++
					renderLogsTimelineRow(c, st, logsTimelineRowProps{
						rowKey:   rowKey,
						ev:       ev,
						selected: activeEvent != nil && activeEvent.ID == ev.ID,
						isLast:   i == visibleCount-1 && !hasMore,
					})
				}

				if hasMore {
					ui.Row(c).FillWidth().Padding(10, 16).Justify(ui.Center).Children(func() {
						if theme.SailSmallButton(c.Key("logs-load-more"), i18n.T("ops.load-more", len(filtered)-visibleCount)).Clicked() {
							st.timelineLimit += logsDefaultTimelineLimit
						}
					})
				} else if remote && st.Remote.hasMore {
					ui.Row(c).FillWidth().Padding(10, 16).Justify(ui.Center).Children(func() {
						if theme.SailSmallButton(c.Key("logs-load-older"), i18n.T("policy.load-older")).Disabled(st.Remote.Loading).Clicked() {
							filter, _ := logsServerFilter(st)
							u.fetchLogsPage(st, filter, st.Remote.key, true)
						}
					})
				}
			})
	})
}

func renderLogsTimelineRow(c *ui.Context, st *LogsPageState, p logsTimelineRowProps) {
	ev := p.ev
	rowBg := theme.SailBgSurface
	if p.selected {
		rowBg = theme.SailAccentSoft
	}

	rowBtn := ui.ButtonBase(c.Key("logs-item-"+p.rowKey)).
		Column().
		FillWidth().
		Padding(12, 18).
		Gap(5).
		AlignItems(ui.Stretch).
		Background(rowBg).
		Cursor(ui.CursorPointer)
	if !p.isLast {
		rowBtn.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
	}
	if rowBtn.Hovered() && !p.selected {
		rowBtn.Background(theme.SailBgHover)
	}

	rowBtn.Children(func() {
		// Anchor 1 & 3: Status dot + quiet kind (+ Error badge if error) on left; latency + time on right.
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
				theme.SailStatusDot(c, logsRowDotColor(ev))
				ui.Text(c, traces.TraceVerb(ev.Kind)).
					FontSize(12).
					TextColor(theme.SailInkMuted).
					SingleLine()
				if ev.SkillID != "" {
					ui.Text(c, "skill:"+ev.SkillID).
						Font("monospace").
						FontSize(11).
						TextColor(theme.SailInkFaint).
						SingleLine().
						MinWidth(0)
				}
				if ev.Decision == "deny" || ev.Decision == "approve" {
					theme.PolicyEffectBadge(c, ev.Decision)
				} else if appstate.LogsIsErrorStatus(ev.Status) {
					theme.SailBadge(c, i18n.T("ops.status-error"), theme.ToneDanger)
				}
			})

			ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Textf(c, "%d ms", ev.DurationMS).
					Font("monospace").
					FontSize(11).
					TextColor(theme.SailInkMuted).
					FontFeatures("tnum").
					SingleLine()
				ui.Text(c, telemetry.FormatTime(ev.Time)).
					FontSize(11).
					TextColor(theme.SailInkFaint).
					FontFeatures("tnum").
					SingleLine()
			})
		})

		// Anchor 2: Primary Intent or Tool ID.
		titleText := strings.TrimSpace(ev.Title)
		if titleText == "" {
			titleText = ev.ID
		}
		titleColor := theme.SailInkStrong
		if p.selected {
			titleColor = theme.SailAccent
		}
		titleElem := ui.Text(c, titleText).
			FontSize(13).
			FontWeight(500).
			TextColor(titleColor).
			SingleLine()
		if ev.Kind != "discover" {
			titleElem.Font("monospace").FontSize(12.5)
		}
	})

	if rowBtn.Clicked() {
		st.SelectedID = ev.ID
	}
}
