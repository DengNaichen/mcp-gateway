package repos

import (
	"slices"

	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

func (u *Page) renderRepoMatrixToolbar(c *ui.Context, st *reposPageState, state *apitypes.Bootstrap) {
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

func (u *Page) renderRepoMatrixColumnsPopover(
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
