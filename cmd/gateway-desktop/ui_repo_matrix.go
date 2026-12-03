package main

import (
	"context"
	"fmt"
	"slices"
	"time"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/market"
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

const (
	repoMatrixRepoWidth       float32 = 216
	repoMatrixMinServiceWidth float32 = 88
	repoMatrixAddColWidth     float32 = 38
	repoMatrixActionWidth     float32 = 104
	repoMatrixDetailsWidth    float32 = 54
	repoMatrixActionSlotWidth float32 = 24
	repoMatrixHeaderHeight    float32 = 40
	repoMatrixRowHeight       float32 = 48
)

var (
	iconMatrixDragGrip = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 12 12" fill="currentColor"><circle cx="4" cy="2.5" r="1"/><circle cx="8" cy="2.5" r="1"/><circle cx="4" cy="6" r="1"/><circle cx="8" cy="6" r="1"/><circle cx="4" cy="9.5" r="1"/><circle cx="8" cy="9.5" r="1"/></svg>`))
	iconMatrixColumns  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><rect x="2" y="2.5" width="12" height="11" rx="2"/><path d="M6.2 2.5v11M10 2.5v11"/></svg>`))
)

type matrixRepoDrag struct{ ID string }

type matrixServiceDrag struct{ ID string }

// Matrix cells resolve the effective repository rule (explicit repo rule or global default).
func repoMatrixGrants(scopes apitypes.ScopeOverview, repoKey string) []apitypes.ServiceGrant {
	grants, _, _ := appstate.ResolveEffectiveScopeRule(scopes, repoKey)
	return grants
}

func orderedMatrixServers(servers []apitypes.Server, layout apitypes.ScopeMatrixLayout) (allOrdered, visible []apitypes.Server) {
	real := make([]apitypes.Server, 0, len(servers))
	byID := make(map[string]apitypes.Server, len(servers))
	for _, s := range servers {
		if s.Demo {
			continue
		}
		real = append(real, s)
		byID[s.ID] = s
	}

	seen := make(map[string]bool, len(real))
	allOrdered = make([]apitypes.Server, 0, len(real))
	for _, id := range layout.ServiceOrder {
		if s, ok := byID[id]; ok && !seen[id] {
			seen[id] = true
			allOrdered = append(allOrdered, s)
		}
	}
	for _, s := range real {
		if !seen[s.ID] {
			seen[s.ID] = true
			allOrdered = append(allOrdered, s)
		}
	}

	hidden := make(map[string]bool, len(layout.HiddenServiceIDs))
	for _, id := range layout.HiddenServiceIDs {
		hidden[id] = true
	}
	visible = make([]apitypes.Server, 0, len(allOrdered))
	for _, s := range allOrdered {
		if !hidden[s.ID] {
			visible = append(visible, s)
		}
	}
	return allOrdered, visible
}

func matrixServerUsageCounts(scopes apitypes.ScopeOverview) map[string]int {
	counts := make(map[string]int)
	for _, rule := range scopes.Rules {
		seen := make(map[string]bool, len(rule.Grants))
		for _, g := range rule.Grants {
			if !seen[g.ServerID] {
				seen[g.ServerID] = true
				counts[g.ServerID]++
			}
		}
	}
	return counts
}

func currentRepoIDs(repos []apitypes.Repository) []string {
	out := make([]string, len(repos))
	for i, r := range repos {
		out[i] = r.ID
	}
	return out
}

func currentServerIDs(servers []apitypes.Server) []string {
	out := make([]string, len(servers))
	for i, s := range servers {
		out[i] = s.ID
	}
	return out
}

func reorderIDs(order []string, fromID, toID string) ([]string, bool) {
	if fromID == "" || toID == "" || fromID == toID {
		return nil, false
	}
	fromIdx := slices.Index(order, fromID)
	toIdx := slices.Index(order, toID)
	if fromIdx < 0 || toIdx < 0 || fromIdx == toIdx {
		return nil, false
	}
	next := slices.Clone(order)
	item := next[fromIdx]
	next = slices.Delete(next, fromIdx, fromIdx+1)
	next = slices.Insert(next, toIdx, item)
	return next, true
}

func shiftID(order []string, id string, delta int) ([]string, bool) {
	idx := slices.Index(order, id)
	target := idx + delta
	if idx < 0 || target < 0 || target >= len(order) || delta == 0 {
		return nil, false
	}
	next := slices.Clone(order)
	next[idx], next[target] = next[target], next[idx]
	return next, true
}

func (u *DesktopUI) renderRepoMatrixToolbar(c *ui.Context, st *reposPageState, state *apitypes.Bootstrap) {
	allOrdered, visible := orderedMatrixServers(state.Registry.Servers, state.Scopes.Matrix)
	if len(allOrdered) == 0 {
		return
	}
	label := i18n.T("ops.matrix-service-columns", len(visible), len(allOrdered))
	btn := ui.ButtonBase(c.Key("cols-btn")).
		Height(28).
		Padding(0, 10).
		Gap(6).
		Radius(6).
		AlignItems(ui.Center).
		Background(theme.SailBgControl).
		Border(1, theme.SailBorder).
		Cursor(ui.CursorPointer).
		Label(label)
	if st.columnsPopoverOpen {
		btn.Background(theme.SailAccentSoft).Border(1, theme.SailAccentBorder)
	} else if btn.Hovered() {
		btn.Background(theme.SailBgHover).Border(1, theme.SailBorderStrong)
	}
	btn.Children(func() {
		ink := theme.SailInkBody
		if st.columnsPopoverOpen {
			ink = theme.SailAccent
		}
		ui.Icon(c, iconMatrixColumns).Size(13, 13).TextColor(ink).Shrink(0)
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(ink).FontFeatures("tnum").SingleLine()
	})
	if btn.Clicked() {
		st.columnsPopoverOpen = !st.columnsPopoverOpen
	}

	u.renderRepoMatrixColumnsPopover(c.Key("cols-popover"), st, state, btn, allOrdered)
}

func (u *DesktopUI) renderRepoMatrixColumnsPopover(
	c *ui.Context,
	st *reposPageState,
	state *apitypes.Bootstrap,
	anchor ui.Element,
	allOrdered []apitypes.Server,
) {
	usage := matrixServerUsageCounts(state.Scopes)
	hidden := make(map[string]bool, len(state.Scopes.Matrix.HiddenServiceIDs))
	for _, id := range state.Scopes.Matrix.HiddenServiceIDs {
		hidden[id] = true
	}
	market := u.Market.MarketState()

	ui.Popover(c, anchor, &st.columnsPopoverOpen, func() {
		theme.ApplyShadow(ui.Column(c).
			Width(304).
			Radius(10).
			Background(theme.SailBgSurface).
			Border(1, theme.SailBorder), theme.SailFloatingShadow).
			Clip().
			Children(func() {
				// Popover header with quick actions.
				ui.Row(c).
					FillWidth().
					Padding(9, 12).
					Gap(8).
					Background(theme.SailBgSubtle).
					BorderWidth(0, 0, 1, 0).
					BorderColor(theme.SailDivider).
					AlignItems(ui.Center).
					Justify(ui.SpaceBetween).
					Children(func() {
						ui.Text(c, i18n.T("ops.matrix-customize-columns")).
							FontSize(12).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
						ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
							onlyUsedBtn := ui.ButtonBase(c.Key("only-used")).
								Padding(2, 4).Radius(4).Cursor(ui.CursorPointer).
								Disabled(st.matrixBusy || u.Client == nil)
							if onlyUsedBtn.Hovered() {
								onlyUsedBtn.Background(theme.SailBgHover)
							}
							onlyUsedBtn.Children(func() {
								ui.Text(c, i18n.T("ops.matrix-only-used")).FontSize(11.5).FontWeight(500).TextColor(theme.SailAccent).SingleLine()
							})
							if onlyUsedBtn.Clicked() {
								var nextHidden []string
								for _, s := range allOrdered {
									if usage[s.ID] == 0 {
										nextHidden = append(nextHidden, s.ID)
									}
								}
								u.updateMatrixLayout(st, state, nil, currentServerIDs(allOrdered), nextHidden, true)
							}

							showAllBtn := ui.ButtonBase(c.Key("show-all")).
								Padding(2, 4).Radius(4).Cursor(ui.CursorPointer).
								Disabled(st.matrixBusy || u.Client == nil)
							if showAllBtn.Hovered() {
								showAllBtn.Background(theme.SailBgHover)
							}
							showAllBtn.Children(func() {
								ui.Text(c, i18n.T("ops.matrix-show-all")).FontSize(11.5).FontWeight(500).TextColor(theme.SailAccent).SingleLine()
							})
							if showAllBtn.Clicked() {
								u.updateMatrixLayout(st, state, nil, currentServerIDs(allOrdered), []string{}, true)
							}
						})
					})

				// Service list with visibility toggle + drag & arrow reorder.
				ui.Scroll(c).FillWidth().MaxHeight(300).Padding(4).Children(func() {
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						for idx, s := range allOrdered {
							srv := s
							shown := !hidden[srv.ID]
							row := ui.Row(c.Key("pop-svc-"+srv.ID)).
								FillWidth().
								Padding(5, 8).
								Gap(7).
								Radius(6).
								AlignItems(ui.Center)
							if !st.matrixBusy && u.Client != nil {
								row.Drag(matrixServiceDrag{ID: srv.ID})
							}
							if drag, over := ui.DragOver[matrixServiceDrag](row); over && drag.ID != srv.ID {
								row.BorderWidth(2, 0, 0, 0).BorderColor(theme.SailAccent)
							} else if row.Hovered() {
								row.Background(theme.SailBgHover)
							}
							if drop, ok := ui.Drop[matrixServiceDrag](row); ok {
								if nextOrder, changed := reorderIDs(currentServerIDs(allOrdered), drop.ID, srv.ID); changed {
									u.updateMatrixLayout(st, state, nil, nextOrder, nil, false)
								}
							}
							row.Children(func() {
								ui.Icon(c, iconMatrixDragGrip).Size(11, 11).TextColor(theme.SailInkFaint).Shrink(0)
								chk := ui.Checkbox(c.Key("chk-"+srv.ID), &shown, "").
									Label(srv.Name).
									Disabled(st.matrixBusy || u.Client == nil)
								if chk.Changed() {
									nextHidden := slices.Clone(state.Scopes.Matrix.HiddenServiceIDs)
									nextHidden = slices.DeleteFunc(nextHidden, func(id string) bool { return id == srv.ID })
									if !shown {
										nextHidden = append(nextHidden, srv.ID)
									}
									u.updateMatrixLayout(st, state, nil, currentServerIDs(allOrdered), nextHidden, true)
								}
								u.renderRepoMatrixServiceIcon(c, market, srv)
								ui.Text(c, srv.Name).Grow(1).MinWidth(0).SingleLine().Tooltip(srv.Name).
									FontSize(12).FontWeight(500).TextColor(theme.SailInkStrong)
								usageText := i18n.T("ops.matrix-usage-unused")
								if count := usage[srv.ID]; count > 0 {
									usageText = i18n.T("ops.matrix-usage-repos", count)
								}
								ui.Text(c, usageText).FontSize(11).FontFeatures("tnum").TextColor(theme.SailInkFaint).Shrink(0).SingleLine()

								upBtn := matrixTinyIconButton(c.Key("up-"+srv.ID), "↑", i18n.T("ops.matrix-move-service-up", srv.Name), idx == 0 || st.matrixBusy || u.Client == nil)
								if upBtn.Clicked() {
									if nextOrder, changed := shiftID(currentServerIDs(allOrdered), srv.ID, -1); changed {
										u.updateMatrixLayout(st, state, nil, nextOrder, nil, false)
									}
								}
								dnBtn := matrixTinyIconButton(c.Key("dn-"+srv.ID), "↓", i18n.T("ops.matrix-move-service-down", srv.Name), idx == len(allOrdered)-1 || st.matrixBusy || u.Client == nil)
								if dnBtn.Clicked() {
									if nextOrder, changed := shiftID(currentServerIDs(allOrdered), srv.ID, 1); changed {
										u.updateMatrixLayout(st, state, nil, nextOrder, nil, false)
									}
								}
							})
						}
					})
				})
			})
	})
}

func matrixTinyIconButton(c *ui.Context, glyph, label string, disabled bool) ui.Element {
	btn := ui.ButtonBase(c).
		Size(20, 20).
		Radius(4).
		Center().
		Disabled(disabled).
		Label(label)
	if !disabled {
		btn.Cursor(ui.CursorPointer)
		if btn.Hovered() {
			btn.Background(theme.SailBgMuted)
		}
	}
	ink := theme.SailInkMuted
	if disabled {
		ink = theme.SailInkFaint
	}
	btn.Children(func() {
		ui.Text(c, glyph).FontSize(11).TextColor(ink).SingleLine()
	})
	return btn
}

func (u *DesktopUI) renderReposMatrix(c *ui.Context, st *reposPageState, state *apitypes.Bootstrap) {
	allServers, servers := orderedMatrixServers(state.Registry.Servers, state.Scopes.Matrix)
	hiddenCount := len(allServers) - len(servers)

	market := u.Market.MarketState()
	if len(allServers) > 0 && !market.Loaded && !market.Loading && u.Client != nil {
		u.Market.FetchMarket(market, "")
	}
	for i, obs := range state.Scopes.Observed {
		ui.Row(c.Key(fmt.Sprintf("observed-%d", i))).FillWidth().Padding(10, 16).Gap(12).
			AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider).Children(func() {
			ui.Text(c, i18n.T("ops.recent-request-unbound")).FontSize(12).TextColor(theme.SailInkMuted).Shrink(0)
			ui.Text(c, obs.Name).FontSize(13).TextColor(theme.SailInkStrong).Grow(1).MinWidth(0).SingleLine().Tooltip(obs.Root)
			if theme.SailSmallButton(c, i18n.T("ops.bind-and-add")).Disabled(st.repoBusy).Clicked() {
				u.bindObservedRepo(st, obs)
			}
		})
	}
	if len(allServers) == 0 {
		ui.Text(c, i18n.T("ops.no-mcp-services")).FontSize(13).TextColor(theme.SailInkMuted)
	}

	// Keep header and cells in one horizontal scroller so every column stays aligned,
	// with sticky left repo column and sticky right action column.
	theme.SailFlushCard(c, func() {
		scroll := ui.ScrollHorizontal(c.Key("scroll")).FillWidth()
		viewportWidth := scroll.Bounds().W
		if viewportWidth == 0 {
			c.Invalidate()
		}
		addColWidth := float32(0)
		if len(allServers) > 0 {
			addColWidth = repoMatrixAddColWidth
		}
		serviceWidth := repoMatrixMinServiceWidth
		if len(servers) > 0 && viewportWidth > 0 {
			avail := viewportWidth - repoMatrixRepoWidth - addColWidth - repoMatrixActionWidth
			if perCol := avail / float32(len(servers)); perCol > serviceWidth {
				serviceWidth = perCol
			}
		}
		width := repoMatrixRepoWidth + float32(len(servers))*serviceWidth + addColWidth + repoMatrixActionWidth
		width = max(width, viewportWidth)
		hasOverflow := viewportWidth > 0 && width > viewportWidth+1

		scroll.Children(func() {
			ui.Column(c).Width(width).Shrink(0).Children(func() {
				// Header row.
				ui.Row(c).FillWidth().Height(repoMatrixHeaderHeight).AlignItems(ui.Center).Background(theme.SailBgSubtle).
					BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider).Children(func() {
					repoHdr := ui.Row(c).
						Width(repoMatrixRepoWidth).
						FillHeight().
						Shrink(0).
						Padding(0, 10, 0, 28).
						AlignItems(ui.Center).
						Background(theme.SailBgSubtle).
						Sticky().Left(0)
					if hasOverflow {
						repoHdr.BorderWidth(0, 1, 0, 0).BorderColor(theme.SailDivider)
					}
					repoHdr.Children(func() {
						ui.Text(c, i18n.T("ops.repo-label")).FontSize(12).FontWeight(600).TextColor(theme.SailInkMuted).SingleLine()
					})

					for colIdx, srvItem := range servers {
						s := srvItem
						hdr := ui.Row(c.Key("header-"+s.ID)).
							Width(serviceWidth).
							FillHeight().
							Shrink(0).
							Padding(0, 6).
							Gap(5).
							AlignItems(ui.Center).
							Justify(ui.Center)
						if !st.matrixBusy && u.Client != nil {
							hdr.Drag(matrixServiceDrag{ID: s.ID})
						}
						if drag, over := ui.DragOver[matrixServiceDrag](hdr); over && drag.ID != s.ID {
							hdr.BorderWidth(0, 0, 0, 2).BorderColor(theme.SailAccent)
						} else if hdr.Hovered() {
							hdr.Background(theme.SailBgHover)
						}
						if drop, ok := ui.Drop[matrixServiceDrag](hdr); ok {
							if nextOrder, changed := reorderIDs(currentServerIDs(allServers), drop.ID, s.ID); changed {
								u.updateMatrixLayout(st, state, nil, nextOrder, nil, false)
							}
						}
						hdr.ContextMenu(func(menu *ui.Menu) {
							if colIdx > 0 {
								if menu.Item(i18n.T("ops.matrix-move-left")).Chosen() {
									if nextOrder, changed := shiftID(currentServerIDs(allServers), s.ID, -1); changed {
										u.updateMatrixLayout(st, state, nil, nextOrder, nil, false)
									}
								}
							}
							if colIdx < len(servers)-1 {
								if menu.Item(i18n.T("ops.matrix-move-right")).Chosen() {
									if nextOrder, changed := shiftID(currentServerIDs(allServers), s.ID, 1); changed {
										u.updateMatrixLayout(st, state, nil, nextOrder, nil, false)
									}
								}
							}
							if menu.Item(i18n.T("ops.matrix-hide-col", s.Name)).Chosen() {
								u.hideMatrixService(st, state, allServers, s.ID)
							}
						})
						hovered := hdr.Hovered()
						hdr.Children(func() {
							u.renderRepoMatrixServiceIcon(c, market, s)
							ui.Text(c, s.Name).Shrink(1).MinWidth(0).SingleLine().Tooltip(s.Name).
								FontSize(12).FontWeight(600).TextColor(theme.SailInkStrong)
							if hovered && u.Client != nil {
								hideBtn := ui.ButtonBase(c.Key("hide-"+s.ID)).
									Absolute().Top(2).Right(2).
									Size(16, 16).
									Radius(4).
									Center().
									Cursor(ui.CursorPointer).
									Disabled(st.matrixBusy).
									Label(i18n.T("ops.matrix-hide-col", s.Name)).
									Tooltip(i18n.T("ops.matrix-hide-col", s.Name))
								if hideBtn.Hovered() {
									hideBtn.Background(theme.SailBgMuted)
								}
								hideBtn.Children(func() {
									ui.Text(c, "×").FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
								})
								if hideBtn.Clicked() {
									u.hideMatrixService(st, state, allServers, s.ID)
								}
							}
						})
					}

					if len(allServers) > 0 {
						ui.Row(c).Width(repoMatrixAddColWidth).FillHeight().Shrink(0).Center().Children(func() {
							addColBtn := ui.ButtonBase(c.Key("add-col-btn")).
								Size(24, 24).
								Radius(6).
								Center().
								Border(1, theme.SailBorderStrong).
								Cursor(ui.CursorPointer).
								Label(i18n.T("ops.matrix-add-col")).
								Tooltip(i18n.T("ops.matrix-add-col"))
							if addColBtn.Hovered() {
								addColBtn.Background(theme.SailAccentSoft).Border(1, theme.SailAccent)
							}
							addColBtn.Children(func() {
								ui.Text(c, "+").FontSize(13).FontWeight(500).TextColor(theme.SailInkMuted).SingleLine()
							})
							if addColBtn.Clicked() {
								st.columnsPopoverOpen = !st.columnsPopoverOpen
							}
						})
					}

					actHdr := ui.Row(c).
						Grow(1).
						MinWidth(repoMatrixActionWidth).
						FillHeight().
						Shrink(0).
						Padding(0, 10, 0, 8).
						Gap(4).
						AlignItems(ui.Center).
						Justify(ui.End).
						Background(theme.SailBgSubtle).
						Sticky().Right(0)
					if hasOverflow {
						actHdr.BorderWidth(0, 0, 0, 1).BorderColor(theme.SailDivider)
					}
					actHdr.Children(func() {
						ui.Row(c).Width(repoMatrixDetailsWidth).Center().Shrink(0).Children(func() {
							ui.Text(c, i18n.T("ops.matrix-actions")).FontSize(12).FontWeight(600).TextColor(theme.SailInkMuted).SingleLine()
						})
						ui.Box(c).Size(repoMatrixActionSlotWidth, repoMatrixActionSlotWidth).Shrink(0)
					})
				})

				if len(allServers) > 0 && len(servers) == 0 {
					ui.Row(c).FillWidth().Padding(16, 16).Background(theme.SailBgSurface).Children(func() {
						ui.Text(c, i18n.T("ops.matrix-all-hidden")).FontSize(12.5).TextColor(theme.SailInkMuted)
					})
				}

				// Body rows.
				repos := state.Scopes.Repositories
				totalRows := 1 + len(repos)
				renderRow := func(rowIndex int, repoIdx int, repo *apitypes.Repository, repoKey, name, hint string) {
					draft := st.ensureDraft(state.Scopes.Rules, repoKey)
					grants := repoMatrixGrants(state.Scopes, repoKey)
					pinned := repoKey == "*"

					row := ui.Row(c.Key("row-" + repoKey)).FillWidth().Height(repoMatrixRowHeight).AlignItems(ui.Center)
					if !pinned && !st.matrixBusy && u.Client != nil {
						row.Drag(matrixRepoDrag{ID: repoKey})
					}
					dropHighlight := false
					if !pinned {
						if drag, over := ui.DragOver[matrixRepoDrag](row); over && drag.ID != repoKey {
							dropHighlight = true
						}
						if drop, ok := ui.Drop[matrixRepoDrag](row); ok {
							if nextOrder, changed := reorderIDs(currentRepoIDs(repos), drop.ID, repoKey); changed {
								u.updateMatrixLayout(st, state, nextOrder, nil, nil, false)
							}
						}
					}

					rowBg := theme.SailBgSurface
					if row.Hovered() {
						rowBg = theme.SailBgHover
					}
					row.Background(rowBg)
					switch {
					case dropHighlight && rowIndex < totalRows-1:
						row.BorderWidth(2, 0, 1, 0).BorderColor(theme.SailAccent)
					case dropHighlight:
						row.BorderWidth(2, 0, 0, 0).BorderColor(theme.SailAccent)
					case rowIndex < totalRows-1:
						row.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
					}

					row.Children(func() {
						// Sticky left repo cell.
						leftCell := ui.Row(c).
							Width(repoMatrixRepoWidth).
							FillHeight().
							Shrink(0).
							Padding(0, 10, 0, 8).
							Gap(4).
							AlignItems(ui.Center).
							Background(rowBg).
							Sticky().Left(0)
						if hasOverflow {
							leftCell.BorderWidth(0, 1, 0, 0).BorderColor(theme.SailDivider)
						}
						leftCell.Children(func() {
							ui.Row(c).Size(16, 20).Center().Shrink(0).Children(func() {
								if pinned {
									ui.Text(c, "★").FontSize(10).TextColor(theme.SailInkFaint).SingleLine()
								} else {
									gripCol := theme.SailInkFaint
									if row.Hovered() {
										gripCol = theme.SailInkMuted
									}
									ui.Icon(c, iconMatrixDragGrip).Size(11, 11).TextColor(gripCol)
								}
							})
							ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
								ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
									ui.Text(c, name).Shrink(1).MinWidth(0).FontSize(12.5).FontWeight(600).
										TextColor(theme.SailInkStrong).SingleLine().Tooltip(name)
									if len(grants) > 0 {
										ui.Textf(c, "%d", len(grants)).FontSize(10.5).FontFeatures("tnum").
											TextColor(theme.SailInkFaint).Shrink(0).SingleLine()
									}
								})
								ui.Text(c, hint).FontSize(11).TextColor(theme.SailInkMuted).SingleLine().Tooltip(hint)
							})
						})

						// Service checkbox cells (no RO/RW badge).
						for _, s := range servers {
							checked := slices.ContainsFunc(grants, func(g apitypes.ServiceGrant) bool { return g.ServerID == s.ID })
							ui.Row(c.Key("cell-" + s.ID)).Width(serviceWidth).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
								checkbox := ui.Checkbox(c, &checked, "").Label(name + " · " + s.Name).
									Disabled(u.Client == nil || draft.saving || draft.dirty)
								if draft.dirty {
									checkbox.Tooltip(i18n.T("ops.save-or-reset-pending"))
								}
								if checkbox.Changed() {
									u.toggleRepoMatrixGrant(st, repoKey, s.ID, checked)
								}
							})
						}

						if len(allServers) > 0 {
							ui.Row(c).Width(repoMatrixAddColWidth).Shrink(0)
						}

						// Sticky right action cell: Details + fixed 24px slot so every row stays aligned.
						rightCell := ui.Row(c).
							Grow(1).
							MinWidth(repoMatrixActionWidth).
							FillHeight().
							Shrink(0).
							Padding(0, 10, 0, 8).
							Gap(4).
							AlignItems(ui.Center).
							Justify(ui.End).
							Background(rowBg).
							Sticky().Right(0)
						if hasOverflow {
							rightCell.BorderWidth(0, 0, 0, 1).BorderColor(theme.SailDivider)
						}
						rightCell.Children(func() {
							detailBtn := ui.ButtonBase(c.Key("details-" + repoKey)).
								Width(repoMatrixDetailsWidth).
								Height(26).
								Radius(6).
								Center().
								Cursor(ui.CursorPointer).
								Label(i18n.T("ops.details-for", name))
							if detailBtn.Hovered() {
								detailBtn.Background(theme.SailBgMuted)
							}
							detailBtn.Children(func() {
								ui.Text(c, i18n.T("ops.details")).FontSize(12).FontWeight(500).TextColor(theme.SailInkBody).SingleLine()
							})
							if detailBtn.Clicked() {
								st.selectedRepoKey = repoKey
								st.viewMode = 1
							}

							if pinned || repo == nil {
								ui.Box(c).Size(repoMatrixActionSlotWidth, repoMatrixActionSlotWidth).Shrink(0)
								return
							}
							u.renderRepoMatrixMoreMenuButton(c.Key("more-"+repo.ID), st, state, repos, repoIdx, *repo)
						})
					})
				}

				renderRow(0, -1, nil, "*", i18n.T("ops.global-default-star"), i18n.T("ops.unbound-fallback"))
				for i := range repos {
					repo := repos[i]
					hint := shortRemoteHint(repo.RemoteHint)
					if _, ok := appstate.FindScopeRule(state.Scopes.Rules, repo.ID); !ok {
						hint += i18n.T("ops.inherits-global-default")
					}
					renderRow(i+1, i, &repo, repo.ID, repo.Name, hint)
				}
			})
		})

		// Inline footer bar for adding a local repository directly from the matrix.
		ui.Row(c).
			FillWidth().
			Padding(7, 12).
			Gap(12).
			Background(theme.SailBgSubtle).
			BorderWidth(1, 0, 0, 0).
			BorderColor(theme.SailDivider).
			AlignItems(ui.Center).
			Justify(ui.SpaceBetween).
			Children(func() {
				addBtn := ui.ButtonBase(c.Key("matrix-add-repo")).
					Padding(4, 8).
					Radius(6).
					Cursor(ui.CursorPointer).
					Disabled(st.repoBusy || u.Client == nil)
				if addBtn.Hovered() && !st.repoBusy {
					addBtn.Background(theme.SailBgHover)
				}
				addBtn.Children(func() {
					lbl := i18n.T("ops.matrix-add-repo-inline")
					if st.repoBusy {
						lbl = i18n.T("ops.adding")
					}
					ink := theme.SailInkBody
					if addBtn.Hovered() && !st.repoBusy {
						ink = theme.SailAccent
					}
					ui.Text(c, lbl).FontSize(12).FontWeight(500).TextColor(ink).SingleLine()
				})
				if addBtn.Clicked() {
					u.pickAndBindLocalRepo(st)
				}

				note := i18n.T("ops.matrix-drag-order-hint")
				if hiddenCount > 0 {
					note = i18n.T("ops.matrix-hidden-cols-note", hiddenCount) + " · " + note
				}
				ui.Text(c, note).FontSize(11.5).TextColor(theme.SailInkFaint).SingleLine()
			})
	})
}

func (u *DesktopUI) renderRepoMatrixMoreMenuButton(
	c *ui.Context,
	st *reposPageState,
	state *apitypes.Bootstrap,
	repos []apitypes.Repository,
	repoIdx int,
	repo apitypes.Repository,
) {
	moreBtn := ui.ButtonBase(c).
		Size(repoMatrixActionSlotWidth, repoMatrixActionSlotWidth).
		Radius(5).
		Center().
		Cursor(ui.CursorPointer).
		Label(i18n.T("ops.more-actions-for", repo.Name))
	if moreBtn.Hovered() {
		moreBtn.Background(theme.SailBgMuted)
	}
	moreBtn.Children(func() {
		ui.Text(c, "⋯").FontSize(15).TextColor(theme.SailInkMuted)
	})
	repoPath := primaryRepoPath(repo)
	moreBtn.PopoverMenuButton(func(menu *ui.Menu) {
		if repoIdx > 0 && u.Client != nil {
			if menu.Item(i18n.T("ops.matrix-move-up")).Chosen() {
				if nextOrder, changed := shiftID(currentRepoIDs(repos), repo.ID, -1); changed {
					u.updateMatrixLayout(st, state, nextOrder, nil, nil, false)
				}
			}
		}
		if repoIdx < len(repos)-1 && u.Client != nil {
			if menu.Item(i18n.T("ops.matrix-move-down")).Chosen() {
				if nextOrder, changed := shiftID(currentRepoIDs(repos), repo.ID, 1); changed {
					u.updateMatrixLayout(st, state, nextOrder, nil, nil, false)
				}
			}
		}
		if repoPath != "" {
			if menu.Item(i18n.T("ops.reveal-in-finder")).Chosen() {
				u.RunAsync(func() error { return appstate.RevealClientConfig(repoPath) })
			}
		}
		if menu.Item(i18n.T("ops.remove-repo-binding")).Chosen() {
			st.confirmDeleteRepoID = repo.ID
			st.confirmDeleteRepoName = repo.Name
			st.showDeleteConfirm = true
		}
	})
}

func (u *DesktopUI) renderRepoMatrixServiceIcon(c *ui.Context, st *market.MarketPageState, server apitypes.Server) {
	if icon, ok := serviceIcons[server.ID]; ok {
		ui.Image(c, icon).Size(15, 15).Shrink(0)
		return
	}
	for _, item := range st.Items {
		if item.ServerID != server.ID {
			continue
		}
		entry := u.Market.MarketIcon(st, item)
		if entry != nil && entry.Img != nil {
			ui.Image(c, entry.Img).Size(15, 15).Shrink(0)
			return
		}
		if entry != nil && entry.Svg != nil {
			ui.Icon(c, entry.Svg).Size(15, 15).Shrink(0)
			return
		}
		break
	}
	ui.Icon(c, theme.IconServer).Size(15, 15).Shrink(0).TextColor(theme.SailInkMuted)
}

func (u *DesktopUI) hideMatrixService(st *reposPageState, state *apitypes.Bootstrap, allServers []apitypes.Server, serverID string) {
	nextHidden := slices.Clone(state.Scopes.Matrix.HiddenServiceIDs)
	if !slices.Contains(nextHidden, serverID) {
		nextHidden = append(nextHidden, serverID)
	}
	u.updateMatrixLayout(st, state, nil, currentServerIDs(allServers), nextHidden, true)
}

func (u *DesktopUI) updateMatrixLayout(
	st *reposPageState,
	state *apitypes.Bootstrap,
	repoOrder []string,
	serviceOrder []string,
	hiddenServiceIDs []string,
	replaceHidden bool,
) {
	if st.matrixBusy || u.Client == nil || state == nil {
		return
	}
	next := apitypes.ScopeMatrixLayout{
		RepoOrder:        slices.Clone(state.Scopes.Matrix.RepoOrder),
		ServiceOrder:     slices.Clone(state.Scopes.Matrix.ServiceOrder),
		HiddenServiceIDs: slices.Clone(state.Scopes.Matrix.HiddenServiceIDs),
	}
	if repoOrder != nil {
		next.RepoOrder = slices.Clone(repoOrder)
	}
	if serviceOrder != nil {
		next.ServiceOrder = slices.Clone(serviceOrder)
	}
	if replaceHidden {
		next.HiddenServiceIDs = slices.Clone(hiddenServiceIDs)
	}
	if next.RepoOrder == nil {
		next.RepoOrder = []string{}
	}
	if next.ServiceOrder == nil {
		next.ServiceOrder = []string{}
	}
	if next.HiddenServiceIDs == nil {
		next.HiddenServiceIDs = []string{}
	}

	st.matrixBusy = true
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, err := u.Client.SetScopeMatrixLayout(ctx, next)
		if err == nil {
			err = u.RefreshSync()
		}
		u.UpdateUI(func() { st.matrixBusy = false })
		return err
	})
}

func (u *DesktopUI) toggleRepoMatrixGrant(st *reposPageState, repoKey, serverID string, enabled bool) {
	if u.Client == nil || u.State == nil {
		return
	}
	draft := st.ensureDraft(u.State.Scopes.Rules, repoKey)
	if draft.saving || draft.dirty {
		return
	}
	// Materialize inherited defaults before editing a single cell. An empty rule
	// must remain explicit so disabling the last service cannot restore inheritance.
	grants := cloneGrants(repoMatrixGrants(u.State.Scopes, repoKey))
	grants = slices.DeleteFunc(grants, func(g apitypes.ServiceGrant) bool { return g.ServerID == serverID })
	if enabled {
		grants = append(grants, apitypes.ServiceGrant{ServerID: serverID, Access: "ro"})
	}
	draft.saving = true
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, err := u.Client.SaveScopeRule(ctx, apitypes.ScopeRule{RepoKey: repoKey, Grants: grants})
		if err == nil {
			err = u.RefreshSync()
		}
		u.UpdateUI(func() { draft.saving = false })
		return err
	})
}
