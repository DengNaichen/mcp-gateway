package logs

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/telemetry"
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/cmd/gateway-desktop/internal/traces"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

type Page struct {
	*appstate.Core
	local  *LogsPageState
	Traces *traces.Page
}

const logsDefaultTimelineLimit = 150

type LogsPageState struct {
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
	return strings.TrimSpace(st.Query) != "" || st.ProtocolIdx != 0 || st.DecisionIdx != 0 || st.RepoKey != "" || st.serviceID != ""
}

func (st *LogsPageState) resetFilters() {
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

func (u *Page) renderLogsInspectorPane(
	c *ui.Context,
	st *LogsPageState,
	ev apitypes.Event,
	toolByID map[string]apitypes.Tool,
) {
	parsed := appstate.LogsParseEventDetail(ev, toolByID)

	theme.ApplyCardElevation(
		ui.Column(c.Key("logs-inspector-"+ev.ID)).
			Grow(1).
			MinWidth(0).
			Padding(20, 22).
			Gap(18).
			Radius(10).
			Background(theme.SailBgSurface),
	).Children(func() {
		u.renderLogsInspectorHeader(c, ev, parsed, toolByID)
		renderLogsInspectorMetrics(c, ev, parsed)
		RenderLogsInspectorAuditCard(c, ev)
		u.renderLogsLinkedApproval(c, st, ev)
		renderLogsInspectorMetaCard(c, parsed)

		if sc := parsed.Scope; sc != nil {
			u.renderLogsScopeCard(c, st, ev.ID, *sc)
		}

		if parsed.Summary != "" {
			theme.SailSubtleCard(c, func() {
				ui.Text(c, parsed.Summary).FontSize(13).LineHeight(1.5).TextColor(theme.SailInkStrong).Selectable()
			})
		}
		if parsed.Question != "" {
			theme.SailAlertBox(c, theme.ToneWarning, i18n.T("ops.needs-context"), parsed.Question)
		}
		if parsed.Error != "" {
			theme.SailAlertBox(c, theme.ToneDanger, i18n.T("ops.execution-error"), parsed.Error)
		}

		u.renderLogsMatchedToolsCard(c, ev, parsed, toolByID)
		u.renderLogsPayloadViewer(c, st, parsed)
	})
}

func (u *Page) renderLogsInspectorHeader(
	c *ui.Context,
	ev apitypes.Event,
	parsed appstate.LogsParsedDetail,
	toolByID map[string]apitypes.Tool,
) {
	ui.Row(c).FillWidth().AlignItems(ui.Start).Justify(ui.SpaceBetween).Gap(12).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
			ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				if appstate.LogsIsErrorStatus(ev.Status) {
					theme.SailBadgeDot(c, ev.Status, theme.ToneDanger)
				} else if ev.Status == "needs_context" {
					theme.SailBadgeDot(c, ev.Status, theme.ToneWarning)
				} else {
					theme.SailQuietStatus(c, ev.Status, appstate.LogsStatusDotColor(ev.Status), theme.SailInkStrong)
				}
				ui.Text(c, traces.TraceVerb(ev.Kind)).
					FontSize(12).
					TextColor(theme.SailInkMuted).
					SingleLine()
				ui.Text(c, ev.ID).
					Font("monospace").
					FontSize(11.5).
					TextColor(theme.SailInkFaint).
					Selectable().
					SingleLine()
			})

			titleText := strings.TrimSpace(ev.Title)
			if titleText == "" {
				titleText = ev.ID
			}
			titleElem := ui.Text(c, titleText).
				FontSize(16.5).
				Bold().
				TextColor(theme.SailInkStrong).
				Selectable()
			if ev.Kind == "invoke" {
				titleElem.Font("monospace").FontSize(15.5)
			}
		})

		ui.Row(c).Shrink(0).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			if req, ok := traces.ReadTraceRequest(ev); ok && req.Trace.Group != "" {
				if theme.SailSmallButton(c.Key("logs-open-trace-"+ev.ID), i18n.T("ops.trace-open")).Clicked() {
					u.Traces.OpenTrace(req.Trace.Group, req.Trace.Root.ID)
				}
			}
			if ev.Kind == "discover" && strings.TrimSpace(ev.Title) != "" {
				if theme.SailSmallButton(c.Key("logs-replay-"+ev.ID), i18n.T("ops.replay-in-sandbox")).Clicked() {
					if parsed.Scope != nil {
						replayRepo := appstate.LogsResolveReplayRepoKey(u.State, *parsed.Scope)
						u.OpenPlaygroundReplay(ev.Title, replayRepo)
					} else {
						u.OpenPlaygroundReplay(ev.Title)
					}
				}
			}
			if ev.Kind == "invoke" {
				targetToolID := parsed.ToolID
				if targetToolID == "" {
					targetToolID = ev.Title
				}
				if regTool, ok := toolByID[targetToolID]; ok {
					if theme.SailSmallButton(c.Key("logs-jump-cat-"+ev.ID), i18n.T("ops.view-contract")).Clicked() {
						u.OpenCatalogTool(regTool.ID, regTool.ServerID)
					}
				}
			}
			if theme.SailSmallButton(c.Key("logs-copy-json-"+ev.ID), i18n.T("ops.copy-json")).Clicked() {
				c.WriteClipboard(parsed.FullEventJSON)
				u.Notify(i18n.T("ops.copied-event-json"))
			}
		})
	})
}

func renderLogsInspectorMetrics(c *ui.Context, ev apitypes.Event, parsed appstate.LogsParsedDetail) {
	ui.Row(c).FillWidth().Wrap().Gap(12).Children(func() {
		theme.LogsMetricTile(c, i18n.T("ops.duration"), fmt.Sprintf("%d ms", ev.DurationMS), "", true)

		tokMain := "—"
		tokSub := ""
		if parsed.PromptTokens != nil || parsed.OutputTokens != nil {
			pt, ot := 0, 0
			if parsed.PromptTokens != nil {
				pt = *parsed.PromptTokens
			}
			if parsed.OutputTokens != nil {
				ot = *parsed.OutputTokens
			}
			tokMain = fmt.Sprintf("%d tok", pt+ot)
			tokSub = fmt.Sprintf("%d in · %d out", pt, ot)
		}
		theme.LogsMetricTile(c, "Token", tokMain, tokSub, true)

		theme.LogsMetricTile(c, i18n.T("ops.time"), telemetry.FormatTime(ev.Time), ev.Time.Local().Format("2006-01-02"), true)
	})
}

func renderLogsInspectorMetaCard(c *ui.Context, parsed appstate.LogsParsedDetail) {
	hasExtraMeta := parsed.Model != "" ||
		parsed.Eligible != nil ||
		len(parsed.Servers) > 0 ||
		parsed.Client != "" ||
		parsed.Method != "" ||
		len(parsed.Fields) > 0
	if !hasExtraMeta {
		return
	}
	theme.SailSubtleCard(c, func() {
		if parsed.Model != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.routing-model"), parsed.Model, true)
		}
		if parsed.Eligible != nil {
			theme.SailKeyValueRow(c, i18n.T("ops.candidate-narrowing"), fmt.Sprintf("%d → %d", *parsed.Eligible, len(parsed.Tools)), true)
		}
		if len(parsed.Servers) > 0 {
			theme.SailKeyValueRow(c, i18n.T("ops.matched-services"), strings.Join(parsed.Servers, ", "), true)
		}
		if parsed.Method != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.protocol-method"), parsed.Method, true)
		}
		if parsed.AgentToolName != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.meta-tool"), parsed.AgentToolName, true)
		}
		if parsed.Client != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.client-label"), parsed.Client, true)
		}
		if len(parsed.Fields) > 0 {
			theme.SailKeyValueRow(c, i18n.T("ops.trimmed-fields"), strings.Join(parsed.Fields, ", "), true)
		}
	})
}

type logsMatchedToolRowProps struct {
	evID           string
	idx            int
	item           appstate.LogsMatchedTool
	isLast         bool
	hasCatalogTool bool
}

func (u *Page) renderLogsMatchedToolsCard(
	c *ui.Context,
	ev apitypes.Event,
	parsed appstate.LogsParsedDetail,
	toolByID map[string]apitypes.Tool,
) {
	if len(parsed.Tools) == 0 {
		if ev.Kind == "discover" && parsed.Error == "" {
			theme.SailSubtleCard(c, func() {
				ui.Text(c, i18n.T("ops.no-candidate-tools")).FontSize(12.5).TextColor(theme.SailInkMuted)
			})
		}
		return
	}

	theme.SailSubtleCard(c, func() {
		ui.Text(c, i18n.T("ops.matched-tools-count", len(parsed.Tools))).
			FontSize(12).
			FontWeight(600).
			TextColor(theme.SailInkMuted)

		ui.Column(c).FillWidth().Children(func() {
			for idx, mt := range parsed.Tools {
				_, exists := toolByID[mt.ID]
				u.renderLogsMatchedToolRow(c, logsMatchedToolRowProps{
					evID:           ev.ID,
					idx:            idx,
					item:           mt,
					isLast:         idx == len(parsed.Tools)-1,
					hasCatalogTool: mt.ID != "" && exists,
				})
			}
		})
	})
}

func (u *Page) renderLogsMatchedToolRow(c *ui.Context, p logsMatchedToolRowProps) {
	item := p.item
	r := ui.Column(c.Key(fmt.Sprintf("logs-hit-%s-%d", p.evID, p.idx))).
		FillWidth().
		Padding(10, 0).
		Gap(4)
	if !p.isLast {
		r.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
	}
	r.Children(func() {
		ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				displayID := item.ID
				if displayID == "" {
					displayID = item.Name
				}
				ui.Text(c, displayID).
					Font("monospace").
					FontSize(12.5).
					FontWeight(600).
					TextColor(theme.SailInkStrong).
					Selectable()

				if item.HasReadOnly && !item.ReadOnly {
					theme.SailBadge(c, i18n.T("ops.write-access"), theme.ToneWarning)
				}
			})

			if p.hasCatalogTool {
				if theme.SailSmallButton(c.Key(fmt.Sprintf("logs-open-tool-%s-%d", p.evID, p.idx)), i18n.T("ops.catalog-detail")).Clicked() {
					u.OpenCatalogTool(item.ID, item.ServerID)
				}
			}
		})

		if item.Reason != "" {
			ui.Text(c, item.Reason).
				FontSize(12.5).
				LineHeight(1.48).
				TextColor(theme.SailInkBody).
				Selectable()
		} else if item.Description != "" {
			theme.SailDescSummary(c, item.Description, "", 2)
		}
	})
}

func (u *Page) renderLogsPayloadViewer(c *ui.Context, st *LogsPageState, parsed appstate.LogsParsedDetail) {
	label := i18n.T("ops.raw-show")
	if st.showRaw {
		label = i18n.T("ops.raw-hide")
	}
	if theme.SailSmallButton(c.Key("logs-raw-toggle"), label).Clicked() {
		st.showRaw = !st.showRaw
	}
	if !st.showRaw {
		return
	}
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.Start).Children(func() {
			ui.Segmented(c.Key("logs-payload-tab"), &st.payloadTab, i18n.T("ops.raw-event-json"), i18n.T("ops.detail-payload")).
				Label(i18n.T("ops.payload-view"))
		})

		if st.payloadTab == 1 {
			theme.SailCodeBlock(c, "DETAIL PAYLOAD", parsed.DetailJSON, func() {
				u.Notify(i18n.T("ops.copied-detail-payload"))
			})
		} else {
			theme.SailCodeBlock(c, "EVENT TRACE", parsed.FullEventJSON, func() {
				u.Notify(i18n.T("ops.copied-full-event-json"))
			})
		}
	})
}

func logsScopeIsErrorStatus(status string) bool {
	switch status {
	case "scope_required", "scope_invalid", "ambiguous_workspace", "denied", "error":
		return true
	default:
		return false
	}
}

func (u *Page) renderLogsScopeCard(c *ui.Context, st *LogsPageState, evID string, sc appstate.LogsParsedScope) {
	boundRepo := appstate.LogsMatchedBoundRepo(u.State, sc)
	canBind := boundRepo == nil && (sc.RepoID == "" || sc.RepoID == "*") && (sc.Root != "" || sc.GitCommonDir != "")

	theme.SailSubtleCard(c, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, i18n.T("ops.repo-scope")).FontSize(12).FontWeight(600).TextColor(theme.SailInkMuted).SingleLine()
				if sc.Status != "" {
					if logsScopeIsErrorStatus(sc.Status) {
						theme.SailBadge(c, sc.Status, theme.ToneDanger)
					} else {
						theme.SailQuietStatus(c, sc.Status, theme.SailSuccessInk, theme.SailInkStrong)
					}
				}
			})

			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				if boundRepo != nil {
					if theme.SailSmallButton(c.Key("logs-open-repo-"+evID), i18n.T("ops.repo-rule")).Clicked() {
						u.OpenRepos(boundRepo.ID)
					}
				} else if canBind {
					bindLbl := i18n.T("ops.bind-this-repo")
					if st.bindingRepo {
						bindLbl = i18n.T("ops.binding")
					}
					if theme.SailSmallButton(c.Key("logs-bind-repo-"+evID), bindLbl).Disabled(st.bindingRepo).Clicked() {
						u.bindRepoFromLogScope(st, sc)
					}
				}
			})
		})

		if sc.Agent != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.calling-client"), fmt.Sprintf("%s (%s)", appstate.AgentDisplayName(sc.Agent), sc.Agent), false)
		}
		repoDisplay := sc.RepoName
		if boundRepo != nil && boundRepo.Name != "" {
			repoDisplay = boundRepo.Name
		}
		if repoDisplay == "" && sc.Root != "" {
			repoDisplay = filepath.Base(sc.Root)
		}
		if repoDisplay != "" {
			if boundRepo == nil && (sc.RepoID == "" || sc.RepoID == "*") {
				repoDisplay += i18n.T("ops.unbound-suffix")
			}
			theme.SailKeyValueRow(c, i18n.T("ops.repo-label"), repoDisplay, false)
		}
		if sc.Root != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.workdir"), sc.Root, true)
		}
		if sc.MatchedRule != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.matched-rule"), sc.MatchedRule, true)
		}
	})
}

func (u *Page) bindRepoFromLogScope(st *LogsPageState, sc appstate.LogsParsedScope) {
	if st.bindingRepo || u.Client == nil {
		return
	}
	st.bindingRepo = true

	name := strings.TrimSpace(sc.RepoName)
	if name == "" && sc.Root != "" {
		name = filepath.Base(sc.Root)
	}
	in := apitypes.SaveRepositoryRequest{
		Name: name,
	}
	// Check if this repo is in state.Scopes.Observed to reuse verified GitCommonDir & RemoteHint.
	if u.State != nil {
		for _, obs := range u.State.Scopes.Observed {
			if (sc.Root != "" && obs.Root == sc.Root) || (sc.GitCommonDir != "" && obs.GitCommonDir == sc.GitCommonDir) {
				if obs.GitCommonDir != "" {
					in.GitCommonDirs = []string{obs.GitCommonDir}
				}
				if obs.RemoteHint != "" {
					in.RemoteHint = obs.RemoteHint
				}
				break
			}
		}
	}
	if len(in.GitCommonDirs) == 0 && sc.GitCommonDir != "" {
		in.GitCommonDirs = []string{sc.GitCommonDir}
	}
	if in.RemoteHint == "" && sc.RemoteHint != "" {
		in.RemoteHint = sc.RemoteHint
	}
	if len(in.GitCommonDirs) == 0 && sc.Root != "" {
		in.Path = sc.Root
	}

	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		saved, err := u.Client.SaveRepository(ctx, in)
		if err != nil {
			u.UpdateUI(func() { st.bindingRepo = false })
			return err
		}
		_ = u.RefreshSync()
		u.UpdateUI(func() {
			st.bindingRepo = false
		})
		u.Notify(i18n.T("ops.repo-bound-toast", saved.Name))
		return nil
	})
}
