package overview

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/telemetry"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"
	"github.com/DengNaichen/mcp-gateway/internal/uitext"

	"github.com/egoist/mygo/ui"
)

func (u *Page) renderOverviewRecentLogsCard(
	c *ui.Context,
	ov *overviewLocalState,
	events []apitypes.Event,
	toolByID map[string]apitypes.Tool,
) {
	theme.SailFlushCard(c, func() {
		theme.SailListCardHeader(c, i18n.T("overview.recent.title"), "", func() {
			if ovRenderArrowLinkBtn(c, "ov-all-logs-link", i18n.T("overview.recent.all_logs")) {
				u.OpenLogsEvent("")
			}
		})

		if len(events) == 0 {
			ui.Box(c).Padding(18, 20).FillWidth().Children(func() {
				theme.SailEmptyState(c, i18n.T("overview.recent.empty"), "", "", nil)
			})
			return
		}

		limit := min(len(events), 7)
		for idx := 0; idx < limit; idx++ {
			ev := events[idx]
			isLast := idx == limit-1
			parsed := appstate.LogsParseEventDetail(ev, toolByID)

			titleText := strings.TrimSpace(ev.Title)
			if titleText == "" {
				titleText = ev.ID
			}
			row := ui.ButtonBase(c.Key("ov-recent-log-"+ev.ID)).
				FillWidth().
				Padding(13, 20).
				Gap(14).
				AlignItems(ui.Center).
				Justify(ui.SpaceBetween).
				Cursor(ui.CursorPointer).
				Label(titleText)
			if !isLast {
				row.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
			}
			hovered := row.Hovered()
			if hovered {
				row.Background(theme.SailBgHover)
			}

			row.Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						theme.SailStatusDot(c, appstate.LogsStatusDotColor(ev.Status))
						tEl := ui.Text(c, titleText).
							Grow(1).
							MinWidth(0).
							FontSize(13).
							FontWeight(600).
							TextColor(theme.SailInkStrong).
							SingleLine()
						if ev.Kind != "discover" {
							tEl.Font("monospace")
						}
					})

					ui.Text(c, ovFormatLogSummary(ev, parsed)).
						FontSize(12).
						TextColor(theme.SailInkMuted).
						SingleLine()
				})

				ui.Row(c).Shrink(0).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Textf(c, "%d ms", ev.DurationMS).
						Font("monospace").
						FontSize(12).
						TextColor(theme.SailInkMuted).
						FontFeatures("tnum").
						SingleLine()
					ui.Text(c, telemetry.FormatTime(ev.Time)).
						FontSize(12).
						TextColor(theme.SailInkMuted).
						FontFeatures("tnum").
						SingleLine()
					arrowCol := theme.SailInkFaint
					if hovered {
						arrowCol = theme.SailAccent
					}
					ui.Icon(c, theme.IconChevronRight).Size(14, 14).TextColor(arrowCol).Shrink(0)
				})
			})

			if row.Clicked() {
				ov.openDrawer("log", ev.ID)
			}
		}
	}).FillHeight()
}

func ovFormatLogSummary(ev apitypes.Event, parsed appstate.LogsParsedDetail) string {
	var src string
	if sc := parsed.Scope; sc != nil {
		agentLbl := appstate.AgentDisplayName(sc.Agent)
		if agentLbl == "" {
			agentLbl = i18n.T("overview.detail.client")
		}
		repoLbl := sc.RepoName
		if repoLbl == "" && sc.Root != "" {
			repoLbl = filepath.Base(sc.Root)
		}
		if repoLbl != "" {
			src = agentLbl + " · " + repoLbl
		} else {
			src = agentLbl
		}
	}

	var outcome string
	switch {
	case appstate.LogsIsErrorStatus(ev.Status):
		if parsed.Error != "" {
			outcome = uitext.CleanDescriptionSummary(parsed.Error)
		}
		if outcome == "" {
			outcome = i18n.T("overview.event.call_failed")
		}
	case ev.Status == "selected":
		if ev.Kind == "discover" {
			outcome = fmt.Sprintf(i18n.T("overview.event.tools_matched"), len(parsed.Tools))
		} else {
			outcome = i18n.T("overview.event.executed")
		}
	case ev.Status == "needs_context":
		outcome = i18n.T("overview.event.needs_context")
	case ev.Status == "no_match":
		outcome = i18n.T("overview.event.no_match")
	default:
		outcome = ev.Status
	}

	if src != "" {
		return src + " · " + outcome
	}
	return outcome
}

func (u *Page) renderOverviewRightSwitchCard(
	c *ui.Context,
	ov *overviewLocalState,
	snap overviewSnapshot,
	telemetry telemetry.GatewayTelemetry,
) {
	theme.SailFlushCard(c, func() {
		ui.Row(c).
			FillWidth().
			Padding(12, 20).
			Gap(10).
			BorderWidth(0, 0, 1, 0).
			BorderColor(theme.SailDivider).
			AlignItems(ui.Center).
			Justify(ui.SpaceBetween).
			Children(func() {
				ui.Segmented(c.Key("ov-right-tab"), &ov.rightTab, i18n.T("overview.right_tab.services"), i18n.T("overview.right_tab.top_tools")).
					Label(i18n.T("overview.right_tab.switch"))

				if ov.rightTab == 0 {
					if ovRenderArrowLinkBtn(c, "ov-manage-upstreams", i18n.T("overview.right.manage")) {
						u.Navigate(appstate.ViewServices)
					}
				} else {
					if ovRenderArrowLinkBtn(c, "ov-top-search-tools", i18n.T("overview.right.search_tools")) {
						u.OpenQuickSearch()
					}
				}
			})

		if ov.rightTab == 0 {
			u.ovRenderServicesSwitchList(c, ov, snap)
			return
		}
		ovRenderTopToolsSwitchList(c, ov, telemetry.TopTools, snap.maxTopHits)
	}).FillHeight()
}

func (u *Page) ovRenderServicesSwitchList(c *ui.Context, ov *overviewLocalState, snap overviewSnapshot) {
	if len(snap.realServers) == 0 {
		ui.Box(c).Padding(18, 20).FillWidth().Children(func() {
			theme.SailEmptyState(c, i18n.T("overview.services.empty"), "", i18n.T("overview.action.add_service"), func() { u.OpenAddServiceModal() })
		})
		return
	}
	for idx, srv := range snap.realServers {
		u.ovRenderServiceSwitchRow(c, ov, srv, snap, idx == len(snap.realServers)-1)
	}
}

func (u *Page) ovRenderServiceSwitchRow(
	c *ui.Context,
	ov *overviewLocalState,
	s apitypes.Server,
	snap overviewSnapshot,
	isLast bool,
) {
	srvTools := snap.toolsByServer[s.ID]
	srvToolTotal, openTotal, openWrite := countServerTools(s.ID, srvTools)
	readiness := u.ReadinessForServer(s)

	row := ui.ButtonBase(c.Key("ov-srv-row-"+s.ID)).
		FillWidth().
		Padding(13, 20).
		Gap(12).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Cursor(ui.CursorPointer).
		Label(s.Name)
	if !isLast {
		row.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
	}
	hovered := row.Hovered()
	if hovered {
		row.Background(theme.SailBgHover)
	}

	row.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				theme.SailStatusDot(c, readiness.DotColor)
				ui.Text(c, s.Name).FontSize(13.5).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
				if readiness.BadgeLabel != "" {
					theme.SailBadge(c, readiness.BadgeLabel, readiness.BadgeTone)
				} else if !s.Enabled {
					ui.Text(c, i18n.T("common.disabled")).FontSize(11.5).TextColor(theme.SailInkFaint).SingleLine()
				}
				if s.Enabled && openWrite > 0 {
					theme.SailBadge(c, fmt.Sprintf(i18n.T("common.write_badge"), openWrite), theme.ToneWarning)
				}
			})

			if readiness.RowSummary != "" {
				sumColor := theme.SailInkMuted
				if readiness.HasError() {
					sumColor = theme.SailDangerInk
				}
				ui.Text(c, uitext.CleanDescriptionSummary(readiness.RowSummary)).FontSize(12).TextColor(sumColor).SingleLine()
			} else {
				ui.Textf(c, i18n.T("overview.services.protocol_tools"), serverProtocolLabel(s), openTotal, srvToolTotal).
					FontSize(12).
					TextColor(theme.SailInkMuted).
					FontFeatures("tnum").
					SingleLine()
			}
		})

		arrowColor := theme.SailInkFaint
		if hovered {
			arrowColor = theme.SailAccent
		}
		ui.Icon(c, theme.IconChevronRight).Size(15, 15).TextColor(arrowColor).Shrink(0)
	})

	if row.Clicked() {
		ov.openDrawer("service", s.ID)
	}
}

func ovRenderTopToolsSwitchList(c *ui.Context, ov *overviewLocalState, topTools []telemetry.TopToolItem, maxTopHits int) {
	if len(topTools) == 0 {
		ui.Box(c).Padding(18, 20).FillWidth().Children(func() {
			theme.SailEmptyState(c, i18n.T("overview.top_tools.empty"), "", "", nil)
		})
		return
	}
	for idx, t := range topTools {
		ovRenderTopToolRow(c, ov, t, maxTopHits, idx == len(topTools)-1)
	}
}

func ovRenderTopToolRow(c *ui.Context, ov *overviewLocalState, t telemetry.TopToolItem, maxTopHits int, isLast bool) {
	row := ui.ButtonBase(c.Key("ov-toptool-"+t.ID)).
		FillWidth().
		Padding(12, 20).
		Gap(12).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Cursor(ui.CursorPointer).
		Label(t.Name)
	if !isLast {
		row.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
	}
	hovered := row.Hovered()
	if hovered {
		row.Background(theme.SailBgHover)
	}

	row.Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, t.Name).Font("monospace").FontSize(13).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
			ui.Text(c, t.ServerName).FontSize(12).TextColor(theme.SailInkFaint).SingleLine()
			if !t.ReadOnly {
				theme.SailBadge(c, i18n.T("overview.badge.write"), theme.ToneWarning)
			}
		})

		pct := max(float32(8), min(float32(100), float32(math.Round((float64(t.Hits)/float64(maxTopHits))*100))))
		ui.Row(c).Shrink(0).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Width(54).Height(5).Radius(999).Background(theme.SailBgMuted).Clip().Children(func() {
				ui.Box(c).WidthPercent(pct).FillHeight().Radius(999).Background(theme.SailInkBody)
			})
			ui.Textf(c, i18n.T("overview.top_tools.hits"), t.Hits).
				Width(40).
				Font("monospace").
				FontSize(12).
				FontWeight(600).
				TextColor(theme.SailInkStrong).
				FontFeatures("tnum").
				TextAlign(ui.End).
				SingleLine()
			arrowCol := theme.SailInkFaint
			if hovered {
				arrowCol = theme.SailAccent
			}
			ui.Icon(c, theme.IconChevronRight).Size(14, 14).TextColor(arrowCol).Shrink(0)
		})
	})

	if row.Clicked() {
		ov.openDrawer("tool", t.ID)
	}
}

func countServerTools(serverID string, realTools []apitypes.Tool) (total, open, openWrite int) {
	for _, t := range realTools {
		if t.ServerID != serverID {
			continue
		}
		total++
		if t.Enabled {
			open++
			if !t.ReadOnly {
				openWrite++
			}
		}
	}
	return total, open, openWrite
}
