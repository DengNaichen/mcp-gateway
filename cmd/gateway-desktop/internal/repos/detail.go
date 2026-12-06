package repos

import (
	"fmt"
	"slices"
	"strings"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

const (
	repoGrantNarrowBreakpoint     float32 = 570
	repoGrantActualMinWidth       float32 = 124
	repoGrantActualNarrowMinWidth float32 = 114
	repoGrantRuleColWidth         float32 = 270
)

func (u *Page) renderReposRightColumn(
	c *ui.Context,
	st *reposPageState,
	state *apitypes.Bootstrap,
	selectedRepo *apitypes.Repository,
) {
	repoKey := st.SelectedRepoKey

	col := ui.Column(c.Key("repos-right-" + repoKey)).Grow(1).MinWidth(0).Gap(20)
	rightWidth := col.Bounds().W
	if rightWidth == 0 {
		c.Invalidate()
	}
	col.Children(func() {
		// 1. Detail Header Card
		u.renderRepoDetailHeaderCard(c, st, state, selectedRepo)

		// 2. Default Services Card (repoKey)
		u.renderRepoDefaultServicesCard(c, st, state, repoKey, rightWidth)
	})
}

func (u *Page) renderRepoDetailHeaderCard(
	c *ui.Context,
	st *reposPageState,
	state *apitypes.Bootstrap,
	selectedRepo *apitypes.Repository,
) {
	theme.SailCard(c, func() {
		if selectedRepo == nil {
			theme.SailCardTitle(c, i18n.T("ops.global-default"), i18n.T("ops.global-default-detail"), func() {
				if state.Scopes.Enforce {
					theme.SailQuietStatus(c, i18n.T("ops.isolation-enforced"), theme.SailSuccessInk, theme.SailInkStrong)
				} else {
					theme.SailQuietStatus(c, i18n.T("ops.compat-mode"), theme.SailInkFaint, theme.SailInkMuted)
				}
			})
			return
		}

		repo := *selectedRepo
		repoPath := PrimaryRepoPath(repo)

		theme.SailCardTitle(c, repo.Name, repo.RemoteHint, func() {
			if repoPath != "" {
				if theme.SailSmallButton(c.Key("detail-reveal-"+repo.ID), i18n.T("ops.reveal-in-finder-arrow")).Clicked() {
					u.RunAsync(func() error { return appstate.RevealClientConfig(repoPath) })
				}
			}
			if theme.SailDangerButton(c.Key("detail-del-"+repo.ID), i18n.T("ops.remove-binding")).Clicked() {
				st.confirmDeleteRepoID = repo.ID
				st.confirmDeleteRepoName = repo.Name
				st.showDeleteConfirm = true
			}
		})

		if len(repo.GitCommonDirs) > 0 || len(repo.RootPaths) > 0 {
			theme.SailSubtleCard(c, func() {
				if len(repo.GitCommonDirs) > 0 {
					theme.SailKeyValueRow(c, "CommonDir", strings.Join(repo.GitCommonDirs, "\n"), true)
				}
				if len(repo.RootPaths) > 0 {
					theme.SailKeyValueRow(c, i18n.T("ops.workdir"), strings.Join(repo.RootPaths, "\n"), true)
				}
			})
		}
	})
}

func enabledRealServers(state *apitypes.Bootstrap) []apitypes.Server {
	var out []apitypes.Server
	for _, s := range state.Registry.Servers {
		if s.Enabled && !s.Demo {
			out = append(out, s)
		}
	}
	return out
}

func enabledToolsByServer(state *apitypes.Bootstrap) map[string][]apitypes.Tool {
	m := make(map[string][]apitypes.Tool)
	for _, t := range state.Registry.Tools {
		if t.Enabled {
			m[t.ServerID] = append(m[t.ServerID], t)
		}
	}
	return m
}

func (u *Page) renderRepoDefaultServicesCard(
	c *ui.Context,
	st *reposPageState,
	state *apitypes.Bootstrap,
	repoKey string,
	containerWidth float32,
) {
	draft := st.EnsureDraft(state.Scopes.Rules, repoKey)
	_, hasSavedRule := appstate.FindScopeRule(state.Scopes.Rules, repoKey)
	inherited := repoKey != "*" && !hasSavedRule && !draft.Dirty
	effective, _, _ := appstate.ResolveEffectiveScopeRule(state.Scopes, repoKey)
	grants := draft.grants
	if inherited {
		grants = effective
	}
	servers := enabledRealServers(state)
	toolsBySrv := enabledToolsByServer(state)

	title := i18n.T("ops.repo-default-services")
	if repoKey == "*" {
		title = i18n.T("ops.global-default-services")
	}
	note := i18n.T("ops.no-default-service")
	if inherited {
		note = i18n.T("ops.not-set-inherits-global")
	} else if len(grants) > 0 {
		note = i18n.T("ops.services-count", len(grants))
	}

	theme.SailFlushCard(c, func() {
		theme.SailListCardHeader(c, title, note, func() {
			u.renderAddServiceToDraftMenu(c.Key("def-add-svc-"+repoKey), draft, servers)

			if repoKey != "*" && hasSavedRule && !draft.Dirty {
				if theme.SailSmallButton(c.Key("def-inherit-"+repoKey), i18n.T("ops.restore-inherit-global")).Disabled(draft.Saving).Clicked() {
					u.deleteScopeRuleAsync(st, repoKey, i18n.T("ops.inherit-restored"))
				}
			}
			if draft.Dirty {
				if theme.SailSmallButton(c.Key("def-reset-"+repoKey), i18n.T("ops.reset")).Disabled(draft.Saving).Clicked() {
					u.resetDraft(state.Scopes.Rules, draft, repoKey)
				}
			}
			saveLbl := i18n.T("ops.save")
			if draft.Saving {
				saveLbl = i18n.T("ops.saving")
			}
			canSave := draft.Dirty || (repoKey != "*" && !hasSavedRule)
			if theme.SailSmallPrimaryButton(c.Key("def-save-"+repoKey), saveLbl).Disabled(!canSave || draft.Saving).Clicked() {
				u.saveDraftRuleAsync(st, draft, repoKey)
			}
		})

		u.renderServiceGrantList(c.Key("def-grants-"+repoKey), repoKey, inherited, grants, effective, draft, state, toolsBySrv, containerWidth)
	})
}

func (u *Page) renderAddServiceToDraftMenu(
	c *ui.Context,
	draft *ruleDraft,
	servers []apitypes.Server,
) {
	added := make(map[string]bool, len(draft.grants))
	for _, g := range draft.grants {
		added[g.ServerID] = true
	}
	var available []apitypes.Server
	for _, s := range servers {
		if !added[s.ID] {
			available = append(available, s)
		}
	}

	addBtn := theme.SailSmallButton(c.Key("add-svc-menu"), i18n.T("ops.add-service")).Disabled(len(available) == 0 || draft.Saving)
	if len(available) > 0 {
		addBtn.PopoverMenuButton(func(menu *ui.Menu) {
			for _, srvItem := range available {
				srv := srvItem
				if menu.Item(fmt.Sprintf("%s (%s)", srv.Name, srv.ID)).Chosen() {
					draft.grants = append(draft.grants, apitypes.ServiceGrant{
						ServerID: srv.ID,
						Access:   "ro",
					})
					draft.Dirty = true
				}
			}
		})
	}
}

func (u *Page) renderServiceGrantList(
	c *ui.Context,
	repoKey string,
	inherited bool,
	grants []apitypes.ServiceGrant,
	effective []apitypes.ServiceGrant,
	draft *ruleDraft,
	state *apitypes.Bootstrap,
	toolsBySrv map[string][]apitypes.Tool,
	containerWidth float32,
) {
	if len(grants) == 0 {
		ui.Row(c).FillWidth().Padding(18, 20).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, i18n.T("ops.no-services-granted")).FontSize(12.5).TextColor(theme.SailInkMuted)
		})
		return
	}

	narrow := containerWidth > 0 && containerWidth <= repoGrantNarrowBreakpoint
	actualMinW := repoGrantActualMinWidth
	if narrow {
		actualMinW = repoGrantActualNarrowMinWidth
	}

	ruleColLabel := i18n.T("ops.repo-access-rule")
	if repoKey == "*" {
		ruleColLabel = i18n.T("ops.global-default")
	}
	ui.Row(c.Key("grant-labels")).
		FillWidth().
		Padding(7, 20).
		Gap(12).
		AlignItems(ui.Center).
		Background(theme.SailBgSubtle).
		Children(func() {
			ui.Text(c, i18n.T("ops.trace-service")).Grow(1).MinWidth(0).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
			ui.Text(c, i18n.T("ops.repo-access-actual")).Grow(0.85).MinWidth(actualMinW).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
			if !narrow {
				ui.Text(c, ruleColLabel).Width(repoGrantRuleColWidth).Shrink(0).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
			}
		})

	serverByID := make(map[string]apitypes.Server, len(state.Registry.Servers))
	for _, s := range state.Registry.Servers {
		serverByID[s.ID] = s
	}
	effectiveByService := make(map[string]apitypes.ServiceGrant, len(effective))
	for _, g := range effective {
		effectiveByService[g.ServerID] = g
	}

	for idx := range grants {
		i := idx
		if i >= len(grants) {
			break
		}
		g := grants[i]
		srv, hasSrv := serverByID[g.ServerID]
		srvName := g.ServerID
		if hasSrv && srv.Name != "" {
			srvName = srv.Name
		}
		srvTools := toolsBySrv[g.ServerID]
		isExpanded := !inherited && draft.expandedServerID == g.ServerID
		isLast := i == len(grants)-1 && !isExpanded
		rw := strings.EqualFold(g.Access, "rw")

		modeLabel := i18n.T("ops.repo-access-pending")
		detailLabel := i18n.T("ops.repo-access-save-to-apply")
		statusColor := theme.SailInkMuted
		dotColor := theme.SailInkFaint
		if active, ok := effectiveByService[g.ServerID]; ok {
			actual := computeToolAccess(active, hasSrv && srv.Enabled, srvTools)
			modeLabel = actual.Mode
			detailLabel = actual.Detail
			if actual.Writes > 0 {
				statusColor = theme.SailWarningInk
				dotColor = theme.SailWarningInk
			}
		}

		var removeClicked bool
		renderServiceCell := func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, srvName).FontSize(13.5).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine().Tooltip(srvName)
				if !strings.EqualFold(srvName, g.ServerID) {
					ui.Text(c, g.ServerID).Font("monospace").FontSize(11.5).TextColor(theme.SailInkFaint).SingleLine().Tooltip(g.ServerID)
				}
			})
		}
		renderCapabilityCell := func() {
			ui.Column(c).Grow(0.85).MinWidth(actualMinW).Gap(2).Children(func() {
				theme.SailQuietStatus(c, modeLabel, dotColor, statusColor)
				ui.Text(c, detailLabel).FontSize(12).TextColor(theme.SailInkMuted).SingleLine().Tooltip(detailLabel)
			})
		}
		renderRuleControls := func(container ui.Element) {
			container.Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				if inherited {
					mode := i18n.T("ops.read-only")
					if rw {
						mode = i18n.T("ops.read-write")
					}
					ui.Text(c, mode).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
					return
				}

				subsetLabel := i18n.T("ops.all-tools-count", len(srvTools))
				if len(g.ToolIDs) > 0 {
					subsetLabel = i18n.T("ops.tool-subset-count", len(g.ToolIDs), len(srvTools))
				}
				if theme.SailSmallButton(c.Key("subset-btn-"+g.ServerID), subsetLabel).Clicked() {
					if isExpanded {
						draft.expandedServerID = ""
					} else {
						draft.expandedServerID = g.ServerID
					}
				}

				accIdx := 0
				if rw {
					accIdx = 1
				}
				if sailSmallSegmented(c.Key("acc-seg-"+g.ServerID), &accIdx, i18n.T("ops.read-only"), i18n.T("ops.read-write")).
					Label(i18n.T("ops.access-mode-for", srvName)).
					Changed() {
					if accIdx == 1 {
						draft.grants[i].Access = "rw"
					} else {
						draft.grants[i].Access = "ro"
					}
					draft.Dirty = true
				}

				if theme.SailSmallButton(c.Key("rm-srv-"+g.ServerID), i18n.T("ops.remove")).Disabled(draft.Saving).Clicked() {
					removeClicked = true
				}
			})
		}

		if narrow {
			row := ui.Column(c.Key("grant-row-"+g.ServerID)).
				FillWidth().
				Padding(10, 20).
				Gap(10)
			if !isLast {
				row.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
			}
			row.Children(func() {
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
					renderServiceCell()
					renderCapabilityCell()
				})
				renderRuleControls(ui.Row(c).FillWidth())
			})
		} else {
			row := ui.Row(c.Key("grant-row-"+g.ServerID)).
				FillWidth().
				Padding(10, 20).
				Gap(12).
				AlignItems(ui.Center)
			if !isLast {
				row.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
			}
			row.Children(func() {
				renderServiceCell()
				renderCapabilityCell()
				renderRuleControls(ui.Row(c).Width(repoGrantRuleColWidth).Shrink(0))
			})
		}

		if removeClicked {
			if draft.expandedServerID == g.ServerID {
				draft.expandedServerID = ""
			}
			draft.grants = append(draft.grants[:i], draft.grants[i+1:]...)
			draft.Dirty = true
			return
		}

		if isExpanded {
			srvDesc := ""
			if hasSrv {
				srvDesc = srv.Description
			}
			u.renderGrantToolSubsetDrawer(c.Key("subset-drawer-"+g.ServerID), draft, i, srvDesc, srvTools, i == len(grants)-1)
		}
	}
}

func (u *Page) renderGrantToolSubsetDrawer(
	c *ui.Context,
	draft *ruleDraft,
	grantIdx int,
	srvDesc string,
	srvTools []apitypes.Tool,
	isLastGrant bool,
) {
	g := &draft.grants[grantIdx]
	drawer := ui.Column(c).
		FillWidth().
		Padding(12, 20).
		Gap(10).
		Background(theme.SailBgSubtle)
	if !isLastGrant {
		drawer.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
	}

	drawer.Children(func() {
		if strings.TrimSpace(srvDesc) != "" {
			theme.SailDescSummary(c, srvDesc, "", 1)
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			modeNote := i18n.T("ops.service-all-tools-open")
			if len(g.ToolIDs) > 0 {
				modeNote = i18n.T("ops.only-selected-tools-open", len(g.ToolIDs))
			}
			ui.Text(c, modeNote).FontSize(12).FontWeight(500).TextColor(theme.SailInkMuted)

			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				if len(g.ToolIDs) > 0 {
					if theme.SailSmallButton(c.Key("subset-all"), i18n.T("ops.restore-all-tools")).Clicked() {
						g.ToolIDs = nil
						draft.Dirty = true
					}
				}
				if len(srvTools) > 0 {
					if theme.SailSmallButton(c.Key("subset-ro"), i18n.T("ops.select-read-only-tools")).Clicked() {
						var roIDs []string
						for _, t := range srvTools {
							if t.ReadOnly {
								roIDs = append(roIDs, t.ID)
							}
						}
						g.ToolIDs = roIDs
						draft.Dirty = true
					}
				}
			})
		})

		if len(srvTools) == 0 {
			ui.Text(c, i18n.T("ops.service-has-no-tools")).FontSize(12).TextColor(theme.SailInkFaint)
			return
		}

		for tIdx, toolItem := range srvTools {
			t := toolItem
			checked := len(g.ToolIDs) == 0 || slices.Contains(g.ToolIDs, t.ID)
			tRow := ui.Row(c.Key("subset-tool-"+t.ID)).
				FillWidth().
				Padding(6, 0).
				Gap(10).
				AlignItems(ui.Center).
				Justify(ui.SpaceBetween)
			if tIdx < len(srvTools)-1 {
				tRow.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
			}
			tRow.Children(func() {
				ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
					if ui.Checkbox(c.Key("chk-"+t.ID), &checked, "").Label(t.Name).Changed() {
						if len(g.ToolIDs) == 0 {
							// Transition from implicit all -> explicit all minus unchecked tool.
							next := make([]string, 0, len(srvTools))
							for _, item := range srvTools {
								if item.ID != t.ID {
									next = append(next, item.ID)
								}
							}
							g.ToolIDs = next
						} else if checked {
							if !slices.Contains(g.ToolIDs, t.ID) {
								g.ToolIDs = append(g.ToolIDs, t.ID)
							}
						} else {
							g.ToolIDs = slices.DeleteFunc(g.ToolIDs, func(id string) bool { return id == t.ID })
						}
						draft.Dirty = true
					}
					ui.Text(c, t.Name).Font("monospace").FontSize(12.5).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
					theme.SailDescSummary(c, t.Description, "", 1)
				})

				if !t.ReadOnly {
					ui.Row(c).Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
						if !strings.EqualFold(g.Access, "rw") {
							ui.Text(c, i18n.T("ops.read-only-blocked")).FontSize(11).TextColor(theme.SailInkFaint).SingleLine()
						}
						theme.SailBadge(c, "RW", theme.ToneWarning)
					})
				}
			})
		}
	})
}
