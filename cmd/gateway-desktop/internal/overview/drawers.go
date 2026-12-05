package overview

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/telemetry"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

func (u *Page) renderOverviewDrawer(
	c *ui.Context,
	ov *overviewLocalState,
	state *apitypes.Bootstrap,
	snap overviewSnapshot,
	telemetry telemetry.GatewayTelemetry,
) {
	switch ov.drawerType {
	case "log":
		var target *apitypes.Event
		for i := range state.Events {
			if state.Events[i].ID == ov.drawerID {
				target = &state.Events[i]
				break
			}
		}
		if target == nil {
			ov.drawerOpen = false
			return
		}
		u.renderOverviewLogDrawer(c, ov, state, *target, snap.toolByID)
	case "service":
		var target *apitypes.Server
		for i := range state.Registry.Servers {
			if state.Registry.Servers[i].ID == ov.drawerID {
				target = &state.Registry.Servers[i]
				break
			}
		}
		if target == nil {
			ov.drawerOpen = false
			return
		}
		u.renderOverviewServiceDrawer(c, ov, state, *target, snap.realTools)
	case "tool":
		t, ok := snap.toolByID[ov.drawerID]
		if !ok {
			ov.drawerOpen = false
			return
		}
		serverName := t.ServerID
		for _, s := range state.Registry.Servers {
			if s.ID == t.ServerID {
				serverName = s.Name
				break
			}
		}
		u.renderOverviewToolDrawer(c, ov, t, serverName, telemetry.ToolHitCounts[t.ID])
	default:
		ov.drawerOpen = false
	}
}

func ovRenderSlideDrawerShell(
	c *ui.Context,
	ov *overviewLocalState,
	header func(),
	body func(),
	footerActions func(),
) {
	ui.DialogBase(c.Key("ov-slide-drawer"), &ov.drawerOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(theme.SailDrawerBackdrop).
			Padding(12).
			AlignItems(ui.End).
			Justify(ui.Start)

		panel.Width(460).
			MaxWidthPercent(100).
			FillHeight()
		theme.ApplyModalSurface(panel).Clip()

		// Header
		ui.Row(c).
			FillWidth().
			Padding(16, 20).
			Gap(12).
			BorderWidth(0, 0, 1, 0).
			BorderColor(theme.SailDivider).
			AlignItems(ui.Center).
			Justify(ui.SpaceBetween).
			Children(func() {
				ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(header)
				if theme.SailSmallButton(c.Key("ov-drawer-close"), i18n.T("common.close")).Clicked() {
					ov.drawerOpen = false
				}
			})

		// Body
		ui.Scroll(c.Key("ov-drawer-scroll-"+ov.drawerType+"-"+ov.drawerID)).
			Grow(1).
			FillWidth().
			Padding(18, 20).
			Gap(16).
			Children(body)

		// Footer
		ui.Row(c).
			FillWidth().
			Padding(12, 20).
			Gap(10).
			BorderWidth(1, 0, 0, 0).
			BorderColor(theme.SailDivider).
			Background(theme.SailBgSubtle).
			AlignItems(ui.Center).
			Justify(ui.SpaceBetween).
			Children(func() {
				ui.Text(c, i18n.T("overview.drawer.esc_hint")).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
				if footerActions != nil {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(footerActions)
				}
			})
	})
}

func ovLogStatusAndKindLabels(ev apitypes.Event) (stText, kindText string) {
	stText = i18n.T("overview.detail.status_matched")
	if appstate.LogsIsErrorStatus(ev.Status) {
		stText = i18n.T("overview.event.call_failed")
	} else if appstate.LogsIsUnmatchedStatus(ev.Status) {
		stText = i18n.T("overview.event.no_match")
	}
	kindText = i18n.T("overview.detail.kind_tool")
	if ev.Kind == "discover" {
		kindText = i18n.T("overview.detail.kind_discover")
	} else if ev.Kind == "agent" || ev.Kind == "agent_tool" {
		kindText = i18n.T("overview.detail.kind_agent")
	}
	return stText, kindText
}

type ovLogDrawerView struct {
	ev       apitypes.Event
	parsed   appstate.LogsParsedDetail
	stText   string
	kindText string
	canBind  bool
}

func (u *Page) renderOverviewLogDrawer(
	c *ui.Context,
	ov *overviewLocalState,
	state *apitypes.Bootstrap,
	ev apitypes.Event,
	toolByID map[string]apitypes.Tool,
) {
	parsed := appstate.LogsParseEventDetail(ev, toolByID)
	stText, kindText := ovLogStatusAndKindLabels(ev)

	var canBind bool
	if sc := parsed.Scope; sc != nil {
		bound := appstate.LogsMatchedBoundRepo(state, *sc)
		canBind = bound == nil && (sc.RepoID == "" || sc.RepoID == "*") && (sc.Root != "" || sc.GitCommonDir != "")
	}
	view := ovLogDrawerView{
		ev:       ev,
		parsed:   parsed,
		stText:   stText,
		kindText: kindText,
		canBind:  canBind,
	}

	ovRenderSlideDrawerShell(
		c,
		ov,
		func() {
			theme.SailStatusDot(c, appstate.LogsStatusDotColor(ev.Status))
			ui.Text(c, i18n.T("overview.detail.title")).FontSize(14).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
		},
		func() {
			ovRenderLogDrawerBody(c, view)
		},
		func() {
			u.ovRenderLogDrawerFooter(c, ov, state, view)
		},
	)
}

func ovRenderLogDrawerBody(c *ui.Context, view ovLogDrawerView) {
	ev, parsed := view.ev, view.parsed
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		titleText := strings.TrimSpace(ev.Title)
		if titleText == "" {
			titleText = ev.ID
		}
		ui.Text(c, titleText).FontSize(15).FontWeight(600).LineHeight(1.4).TextColor(theme.SailInkStrong).Selectable()
		ui.Textf(c, "%s · %s · %d ms · %s", view.kindText, view.stText, ev.DurationMS, telemetry.FormatTime(ev.Time)).
			FontSize(12).
			TextColor(theme.SailInkMuted).
			FontFeatures("tnum")
	})

	ovRenderLogDrawerMetaCard(c, parsed, view.stText)

	if parsed.Error != "" {
		theme.SailAlertBox(c, theme.ToneDanger, "", parsed.Error)
	}
	if parsed.Summary != "" {
		theme.SailAlertBox(c, theme.ToneInfo, "", parsed.Summary)
	}
	if parsed.Question != "" {
		theme.SailAlertBox(c, theme.ToneWarning, "", parsed.Question)
	}

	if len(parsed.Tools) > 0 {
		ovRenderLogDrawerTools(c, ev.ID, parsed.Tools)
	}
}

func ovRenderLogDrawerMetaCard(c *ui.Context, parsed appstate.LogsParsedDetail, stText string) {
	theme.SailSubtleCard(c, func() {
		theme.SailKeyValueRow(c, i18n.T("overview.detail.status"), stText, false)
		if sc := parsed.Scope; sc != nil {
			if sc.Agent != "" {
				theme.SailKeyValueRow(c, i18n.T("overview.detail.client"), appstate.AgentDisplayName(sc.Agent), false)
			}
			repoLbl := sc.RepoName
			if repoLbl == "" {
				repoLbl = sc.Root
			}
			if repoLbl != "" {
				theme.SailKeyValueRow(c, i18n.T("overview.detail.repo"), repoLbl, true)
			}
		}
		if parsed.PromptTokens != nil || parsed.OutputTokens != nil {
			pt, ot := 0, 0
			if parsed.PromptTokens != nil {
				pt = *parsed.PromptTokens
			}
			if parsed.OutputTokens != nil {
				ot = *parsed.OutputTokens
			}
			theme.SailKeyValueRow(c, i18n.T("overview.detail.tokens"), fmt.Sprintf("%d tok (%d in · %d out)", pt+ot, pt, ot), true)
		} else if parsed.Model != "" {
			theme.SailKeyValueRow(c, i18n.T("overview.detail.model"), parsed.Model, true)
		}
	})
}

func ovRenderLogDrawerTools(c *ui.Context, evID string, tools []appstate.LogsMatchedTool) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, i18n.T("overview.detail.matched_tools")).FontSize(12).FontWeight(600).TextColor(theme.SailInkMuted)
		theme.SailFlushCard(c, func() {
			for idx, mt := range tools {
				r := ui.Column(c.Key(fmt.Sprintf("ov-drawer-hit-%s-%d", evID, idx))).
					FillWidth().
					Padding(11, 14).
					Gap(3)
				if idx < len(tools)-1 {
					r.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
				}
				r.Children(func() {
					displayID := mt.ID
					if displayID == "" {
						displayID = mt.Name
					}
					ui.Text(c, displayID).Font("monospace").FontSize(12.5).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
					if mt.Reason != "" {
						ui.Text(c, mt.Reason).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
					}
				})
			}
		})
	})
}

func (u *Page) ovRenderLogDrawerFooter(
	c *ui.Context,
	ov *overviewLocalState,
	state *apitypes.Bootstrap,
	view ovLogDrawerView,
) {
	ev, parsed := view.ev, view.parsed
	if view.canBind && parsed.Scope != nil {
		lbl := i18n.T("overview.detail.bind_repo")
		if ov.drawerBindingRepo {
			lbl = i18n.T("overview.detail.binding")
		}
		if theme.SailSmallButton(c.Key("ov-drawer-bind-repo"), lbl).Disabled(ov.drawerBindingRepo).Clicked() {
			u.bindRepoFromOverviewDrawer(ov, *parsed.Scope)
		}
	}
	if ev.Kind == "discover" && strings.TrimSpace(ev.Title) != "" {
		if theme.SailSmallButton(c.Key("ov-drawer-replay"), i18n.T("overview.detail.replay")).Clicked() {
			ov.drawerOpen = false
			if parsed.Scope != nil {
				replayRepo := appstate.LogsResolveReplayRepoKey(state, *parsed.Scope)
				u.OpenPlaygroundReplay(ev.Title, replayRepo)
			} else {
				u.OpenPlaygroundReplay(ev.Title)
			}
		}
	}
	if ovRenderDrawerArrowBtn(c, "ov-drawer-open-logs", i18n.T("overview.detail.log_details")) {
		ov.drawerOpen = false
		u.OpenLogsEvent(ev.ID)
	}
}

func (u *Page) bindRepoFromOverviewDrawer(ov *overviewLocalState, sc appstate.LogsParsedScope) {
	if ov.drawerBindingRepo || u.Client == nil {
		return
	}
	ov.drawerBindingRepo = true
	name := strings.TrimSpace(sc.RepoName)
	if name == "" && sc.Root != "" {
		name = filepath.Base(sc.Root)
	}
	in := apitypes.SaveRepositoryRequest{Name: name}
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
			u.UpdateUI(func() { ov.drawerBindingRepo = false })
			return err
		}
		_ = u.RefreshSync()
		u.UpdateUI(func() {
			ov.drawerBindingRepo = false
			ov.drawerOpen = false
		})
		u.Notify(i18n.T("overview.toast.repo_bound", saved.Name))
		return nil
	})
}

func (u *Page) renderOverviewServiceDrawer(
	c *ui.Context,
	ov *overviewLocalState,
	state *apitypes.Bootstrap,
	srv apitypes.Server,
	realTools []apitypes.Tool,
) {
	total, open, _ := countServerTools(srv.ID, realTools)
	var srvTools []apitypes.Tool
	for _, t := range realTools {
		if t.ServerID == srv.ID {
			srvTools = append(srvTools, t)
		}
	}
	readiness := u.ReadinessForServer(srv)
	enableLabel := i18n.T("common.disabled")
	if srv.Enabled {
		enableLabel = i18n.T("common.enabled")
	}

	ovRenderSlideDrawerShell(
		c,
		ov,
		func() {
			theme.SailStatusDot(c, readiness.DotColor)
			ui.Text(c, srv.Name).FontSize(14).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
		},
		func() {
			if readiness.AlertTitle != "" || readiness.AlertDetail != "" {
				theme.SailAlertBox(c, readiness.AlertTone, readiness.AlertTitle, readiness.AlertDetail)
			}

			theme.SailSubtleCard(c, func() {
				theme.SailKeyValueRow(c, i18n.T("common.protocol"), serverProtocolLabel(srv), false)
				theme.SailKeyValueRow(c, i18n.T("overview.drawer.current_status"), readiness.StatusLabel, false)
				theme.SailKeyValueRow(c, i18n.T("overview.drawer.enable_switch"), enableLabel, false)
				if readiness.CheckLabel != "" {
					theme.SailKeyValueRow(c, i18n.T("common.last_check"), readiness.CheckLabel, true)
				}
				theme.SailKeyValueRow(c, i18n.T("overview.drawer.open_tools"), fmt.Sprintf("%d/%d", open, total), true)
			})

			theme.SailDescriptionDetail(c, "ov-srv-"+srv.ID, srv.Description)

			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Text(c, i18n.T("overview.drawer.tools")).FontSize(12).FontWeight(600).TextColor(theme.SailInkMuted)
				if len(srvTools) == 0 {
					ui.Text(c, i18n.T("overview.drawer.no_tools")).FontSize(12.5).TextColor(theme.SailInkFaint)
					return
				}
				theme.SailFlushCard(c, func() {
					limit := min(len(srvTools), 8)
					for idx := 0; idx < limit; idx++ {
						t := srvTools[idx]
						isLast := idx == limit-1
						r := ui.Row(c.Key("ov-drawer-srv-tool-"+t.ID)).
							FillWidth().
							Padding(10, 14).
							Gap(10).
							AlignItems(ui.Center).
							Justify(ui.SpaceBetween)
						if !isLast {
							r.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
						}
						r.Children(func() {
							ui.Text(c, t.Name).Font("monospace").FontSize(12.5).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
							if !t.ReadOnly {
								theme.SailBadge(c, i18n.T("overview.badge.write"), theme.ToneWarning)
							}
						})
					}
				})
			})
		},
		func() {
			if ovRenderDrawerArrowBtn(c, "ov-drawer-open-srv", i18n.T("overview.drawer.manage_service")) {
				ov.drawerOpen = false
				u.OpenServiceDetail(srv.ID)
			}
		},
	)
}

func (u *Page) renderOverviewToolDrawer(
	c *ui.Context,
	ov *overviewLocalState,
	t apitypes.Tool,
	serverName string,
	hits int,
) {
	stateStr := i18n.T("overview.tool.disabled")
	if t.Enabled {
		stateStr = i18n.T("overview.tool.open")
	}

	ovRenderSlideDrawerShell(
		c,
		ov,
		func() {
			ui.Text(c, i18n.T("overview.tool.title")).FontSize(14).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
		},
		func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, t.Name).Font("monospace").FontSize(15).FontWeight(600).TextColor(theme.SailInkStrong)
					if !t.ReadOnly {
						theme.SailBadge(c, i18n.T("common.write_operation"), theme.ToneWarning)
					} else {
						ui.Text(c, i18n.T("overview.tool.read_only")).FontSize(12).TextColor(theme.SailInkMuted)
					}
				})
				ui.Textf(c, i18n.T("overview.tool.meta"), serverName, hits, stateStr).
					FontSize(12).
					TextColor(theme.SailInkMuted).
					FontFeatures("tnum")
			})

			theme.SailDescriptionDetail(c, "ov-tool-"+t.ID, t.Description)

			theme.SailCodeBlock(c, "INPUT SCHEMA", telemetry.PrettyJSON(t.InputSchema), func() {
				u.Notify(i18n.T("overview.tool.schema_copied"))
			})
		},
		func() {
			if theme.SailSmallButton(c.Key("ov-drawer-tool-pg"), i18n.T("overview.tool.sandbox")).Clicked() {
				ov.drawerOpen = false
				u.OpenPlaygroundReplay(i18n.T("overview.tool.replay_with", t.Name))
			}
			if ovRenderDrawerArrowBtn(c, "ov-drawer-open-tool", i18n.T("services.search.open_tool")) {
				ov.drawerOpen = false
				u.OpenServiceTool(t.ID, t.ServerID)
			}
		},
	)
}

func ovRenderArrowLinkBtn(c *ui.Context, key, label string) bool {
	btn := ui.ButtonBase(c.Key(key)).
		Padding(2, 6).
		Radius(4).
		Gap(4).
		AlignItems(ui.Center).
		Cursor(ui.CursorPointer)
	hovered := btn.Hovered()
	if hovered {
		btn.Background(theme.SailAccentSoft)
	}
	btn.Children(func() {
		col := theme.SailInkMuted
		if hovered {
			col = theme.SailAccent
		}
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(col).SingleLine()
		ui.Icon(c, theme.IconArrowUpRight).Size(12, 12).TextColor(col).Shrink(0)
	})
	return btn.Clicked()
}

func ovRenderDrawerArrowBtn(c *ui.Context, key, label string) bool {
	btn := theme.SailButton(c.Key(key), "").Padding(5, 11).FontSize(12.5)
	btn.Children(func() {
		ui.Text(c, label).SingleLine()
		ui.Icon(c, theme.IconArrowUpRight).Size(12, 12).Shrink(0)
	})
	return btn.Clicked()
}
