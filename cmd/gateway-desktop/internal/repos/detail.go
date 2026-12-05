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

func (u *Page) renderReposRightColumn(
	c *ui.Context,
	st *reposPageState,
	state *apitypes.Bootstrap,
	selectedRepo *apitypes.Repository,
) {
	repoKey := st.SelectedRepoKey

	ui.Column(c.Key("repos-right-" + repoKey)).Grow(1).MinWidth(0).Gap(20).Children(func() {
		// 1. Detail Header Card
		u.renderRepoDetailHeaderCard(c, st, state, selectedRepo)

		// 2. Default Services Card (repoKey)
		u.renderRepoDefaultServicesCard(c, st, state, repoKey)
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
) {
	draft := st.EnsureDraft(state.Scopes.Rules, repoKey)
	_, hasSavedRule := appstate.FindScopeRule(state.Scopes.Rules, repoKey)
	servers := enabledRealServers(state)
	toolsBySrv := enabledToolsByServer(state)

	title := i18n.T("ops.repo-default-services")
	if repoKey == "*" {
		title = i18n.T("ops.global-default-services")
	}
	note := i18n.T("ops.no-default-service")
	if len(draft.grants) > 0 {
		note = i18n.T("ops.services-count", len(draft.grants))
	} else if repoKey != "*" && !hasSavedRule && !draft.Dirty {
		note = i18n.T("ops.not-set-inherits-global")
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

		u.renderServiceGrantList(c.Key("def-grants-"+repoKey), draft, state, toolsBySrv)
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
	draft *ruleDraft,
	state *apitypes.Bootstrap,
	toolsBySrv map[string][]apitypes.Tool,
) {
	if len(draft.grants) == 0 {
		ui.Row(c).FillWidth().Padding(18, 20).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, i18n.T("ops.no-services-granted")).FontSize(12.5).TextColor(theme.SailInkMuted)
		})
		return
	}

	serverByID := make(map[string]apitypes.Server, len(state.Registry.Servers))
	for _, s := range state.Registry.Servers {
		serverByID[s.ID] = s
	}

	for idx := range draft.grants {
		i := idx
		if i >= len(draft.grants) {
			break
		}
		g := draft.grants[i]
		srv, hasSrv := serverByID[g.ServerID]
		srvName := g.ServerID
		if hasSrv && srv.Name != "" {
			srvName = srv.Name
		}
		srvTools := toolsBySrv[g.ServerID]
		isExpanded := draft.expandedServerID == g.ServerID
		isLast := i == len(draft.grants)-1 && !isExpanded

		row := ui.Row(c.Key("grant-row-"+g.ServerID)).
			FillWidth().
			Padding(12, 20).
			Gap(14).
			AlignItems(ui.Center).
			Justify(ui.SpaceBetween)
		if !isLast {
			row.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
		}

		var removeClicked bool
		row.Children(func() {
			// Anchor 1: Service Name + ID + Cleaned Description Summary
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, srvName).FontSize(13.5).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
					ui.Text(c, g.ServerID).Font("monospace").FontSize(11.5).TextColor(theme.SailInkFaint).SingleLine()
					if strings.EqualFold(g.Access, "rw") {
						theme.SailBadge(c, "RW", theme.ToneWarning)
					}
				})
				if hasSrv && strings.TrimSpace(srv.Description) != "" {
					theme.SailDescSummary(c, srv.Description, "", 1)
				}
			})

			// Anchor 2 & 3: Tool Subset Expander + RO/RW Toggle + Remove
			ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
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
				if strings.EqualFold(g.Access, "rw") {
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
		})

		if removeClicked {
			if draft.expandedServerID == g.ServerID {
				draft.expandedServerID = ""
			}
			draft.grants = append(draft.grants[:i], draft.grants[i+1:]...)
			draft.Dirty = true
			return
		}

		if isExpanded {
			u.renderGrantToolSubsetDrawer(c.Key("subset-drawer-"+g.ServerID), draft, i, srvTools, i == len(draft.grants)-1)
		}
	}
}

func (u *Page) renderGrantToolSubsetDrawer(
	c *ui.Context,
	draft *ruleDraft,
	grantIdx int,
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
