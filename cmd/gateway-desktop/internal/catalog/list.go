package catalog

import (
	"fmt"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

func (u *Page) RenderCatalog(c *ui.Context) {
	if u.State == nil {
		return
	}
	st := u.CatalogState()
	servers := u.State.Registry.Servers
	tools := u.State.Registry.Tools
	hitCounts := u.Telemetry.ToolHitCounts

	serverByID, _, _, _ := catalogIndexServers(servers)
	if toolID, serverID, ok := u.ConsumePendingCatalogTool(); ok {
		st.focusTool(toolID, serverID, serverByID)
	}
	if filterServerID, filterAccess, ok := u.ConsumePendingCatalogFilter(); ok {
		st.applyFilterIntent(filterServerID, filterAccess, serverByID)
	}

	vm := buildCatalogViewModel(servers, tools, hitCounts, st)

	// 1. Page Header.
	theme.SailSectionHeader(c, i18n.T("ops.catalog-title"), "", func() {
		if theme.SailSmallButton(c.Key("cat-nav-services"), i18n.T("ops.services")).Clicked() {
			u.Navigate(appstate.ViewServices)
		}
		if theme.SailSmallButton(c.Key("cat-nav-playground"), i18n.T("ops.playground")).Clicked() {
			u.Navigate(appstate.ViewPlayground)
		}
	})

	// 2. Interactive Governance KPI Cards.
	renderCatalogKPIRow(c, st, vm.stats)

	// 3. Compact Filter Bar.
	renderCatalogFilterBar(c, st, vm)

	// 4. Empty State or Master-Detail Workbench.
	if len(vm.filtered) == 0 {
		renderCatalogEmptyState(c, st, len(tools), vm.stats.realToolCount)
		return
	}

	ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(22).Children(func() {
		u.renderCatalogTableCard(c, st, vm, hitCounts)
		if vm.selectedTool != nil {
			u.renderCatalogDetailPanel(c, st, *vm.selectedTool, vm.serverByID[vm.selectedTool.ServerID], hitCounts[vm.selectedTool.ID])
		}
	})
}

func renderCatalogKPIRow(c *ui.Context, st *catalogPageState, stats catalogGovernanceStats) {
	rwTone := theme.ToneNeutral
	if stats.rwEnabledCount > 0 {
		rwTone = theme.ToneWarning
	}
	ui.Row(c).FillWidth().Wrap().Gap(16).AlignItems(ui.Stretch).Children(func() {
		sailKPICard(c.Key("cat-kpi-open"), sailKPICardSpec{
			Label: i18n.T("ops.enabled-over-total"),
			Value: fmt.Sprintf("%d / %d", stats.enabledRealCount, stats.realToolCount),
			Hint:  i18n.T("ops.disabled-count", stats.closedRealCount),
			Tone:  theme.ToneNeutral,
			OnClick: func() {
				if st.statusIdx == 1 {
					st.statusIdx = 0
				} else {
					st.statusIdx = 1
				}
			},
		})
		sailKPICard(c.Key("cat-kpi-ro"), sailKPICardSpec{
			Label: i18n.T("ops.read-only-tools"),
			Value: fmt.Sprintf("%d", stats.roEnabledCount),
			Tone:  theme.ToneNeutral,
			OnClick: func() {
				if st.accessIdx == 1 {
					st.accessIdx = 0
				} else {
					st.accessIdx = 1
				}
			},
		})
		sailKPICard(c.Key("cat-kpi-rw"), sailKPICardSpec{
			Label: i18n.T("ops.write-tools"),
			Value: fmt.Sprintf("%d", stats.rwEnabledCount),
			Tone:  rwTone,
			OnClick: func() {
				if st.accessIdx == 2 {
					st.accessIdx = 0
				} else {
					st.accessIdx = 2
				}
			},
		})
		sailKPICard(c.Key("cat-kpi-hits"), sailKPICardSpec{
			Label: i18n.T("ops.recent-hits"),
			Value: fmt.Sprintf("%d", stats.hitRealToolCount),
			Tone:  theme.ToneNeutral,
			OnClick: func() {
				st.sortIdx = 0
			},
		})
	})
}

func renderCatalogFilterBar(c *ui.Context, st *catalogPageState, vm catalogViewModel) {
	theme.SailCard(c.Key("cat-filter-card"), func() {
		ui.Row(c).FillWidth().Wrap().Gap(10).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Row(c).Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
				theme.SailSearchField(c.Key("cat-search"), &st.query).
					Placeholder(i18n.T("ops.search-tools-placeholder")).
					Label(i18n.T("ops.search-catalog")).
					Width(230)

				catalogRenderSelect(c, "cat-srv-select", &st.serverFilter, vm.serverOptions, 156)

				theme.SailSegmented(c.Key("cat-status-seg"), &st.statusIdx, i18n.T("ops.filter-all"), i18n.T("ops.filter-enabled"), i18n.T("ops.filter-disabled")).
					Label(i18n.T("ops.enabled-filter"))

				theme.SailSegmented(c.Key("cat-access-seg"), &st.accessIdx, i18n.T("ops.filter-all"), i18n.T("ops.read-only"), i18n.T("ops.write-access")).
					Label(i18n.T("ops.access-filter"))
			})

			ui.Row(c).Wrap().Gap(10).AlignItems(ui.Center).Children(func() {

				theme.SailSegmented(c.Key("cat-sort-seg"), &st.sortIdx, i18n.T("ops.sort-by-hits"), i18n.T("ops.sort-by-name")).
					Label(i18n.T("ops.sort-mode"))

				if len(vm.demoServers) > 0 {
					ui.Checkbox(c.Key("cat-show-demo"), &st.showDemo, i18n.T("ops.demo-tools"))
				}

				if st.hasActiveFilters() {
					if theme.SailButton(c.Key("cat-reset-filters"), i18n.T("ops.reset")).Clicked() {
						st.resetFilters()
					}
				}
				if st.panelCollapsed && len(vm.filtered) > 0 {
					if theme.SailButton(c.Key("cat-reopen-panel"), i18n.T("ops.expand-details")).Clicked() {
						st.panelCollapsed = false
					}
				}
			})
		})
	})
}

func renderCatalogEmptyState(c *ui.Context, st *catalogPageState, totalTools, realToolCount int) {
	if !st.showDemo && realToolCount == 0 && totalTools > 0 {
		theme.SailEmptyState(c, i18n.T("ops.no-real-upstream-tools"), "", i18n.T("ops.show-demo-tools"), func() {
			st.showDemo = true
		})
		return
	}
	actionLbl := ""
	var actionFn func()
	if st.hasActiveFilters() {
		actionLbl = i18n.T("ops.clear-filters")
		actionFn = st.resetFilters
	}
	theme.SailEmptyState(c, i18n.T("ops.no-matching-tools"), "", actionLbl, actionFn)
}

type catalogToolRowProps struct {
	rowKey       string
	tool         apitypes.Tool
	srv          apitypes.Server
	hits         int
	maxDescLines int
	isSelected   bool
	isLast       bool
}

func (u *Page) renderCatalogTableCard(
	c *ui.Context,
	st *catalogPageState,
	vm catalogViewModel,
	hitCounts map[string]int,
) {
	theme.ApplyCardElevation(
		ui.Column(c.Key("cat-table-card")).
			Grow(1).
			MinWidth(0).
			Radius(10).
			Background(theme.SailBgSurface),
	).Clip().Children(func() {
		theme.SailListCardHeader(c, i18n.T("ops.tool-list"), i18n.T("ops.items-count", len(vm.filtered)), nil)

		maxDescLines := 1
		if vm.selectedTool == nil {
			maxDescLines = 2
		}

		seenRowKeys := make(map[string]int, len(vm.pagedTools))
		for idx, tool := range vm.pagedTools {
			rowKey := tool.ID
			if rowKey == "" || seenRowKeys[rowKey] > 0 {
				rowKey = fmt.Sprintf("%s#%d", tool.ID, idx)
			}
			seenRowKeys[tool.ID]++
			u.renderCatalogToolRow(c, st, catalogToolRowProps{
				rowKey:       rowKey,
				tool:         tool,
				srv:          vm.serverByID[tool.ServerID],
				hits:         hitCounts[tool.ID],
				maxDescLines: maxDescLines,
				isSelected:   vm.selectedTool != nil && vm.selectedTool.ID == tool.ID,
				isLast:       idx == len(vm.pagedTools)-1 && vm.totalPages <= 1,
			})
		}

		if vm.totalPages > 1 {
			renderCatalogPagination(c, st, vm)
		}
	})
}

func (u *Page) renderCatalogToolRow(c *ui.Context, st *catalogPageState, p catalogToolRowProps) {
	t := p.tool
	rowBg := theme.SailBgSurface
	if p.isSelected {
		rowBg = theme.SailAccentSoft
	}

	row := ui.Row(c.Key("cat-row-"+p.rowKey)).
		FillWidth().
		Padding(13, 20).
		Gap(14).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Background(rowBg)
	if !p.isLast {
		row.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
	}
	if row.Hovered() && !p.isSelected {
		row.Background(theme.SailBgHover)
	}

	row.Children(func() {
		infoBtn := ui.ButtonBase(c.Key("cat-info-" + p.rowKey)).
			Column().
			Grow(1).
			MinWidth(0).
			Gap(4).
			AlignItems(ui.Start).
			Cursor(ui.CursorPointer)
		infoBtn.Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				nameColor := theme.SailInkStrong
				if p.isSelected {
					nameColor = theme.SailAccent
				}
				ui.Text(c, t.Name).
					Font("monospace").
					FontSize(13).
					FontWeight(600).
					TextColor(nameColor).
					SingleLine()

				srvName := p.srv.Name
				if srvName == "" {
					srvName = t.ServerID
				}
				ui.Text(c, srvName).
					FontSize(11.5).
					TextColor(theme.SailInkFaint).
					SingleLine()

				if !t.ReadOnly {
					theme.SailBadge(c, i18n.T("ops.write-access"), theme.ToneWarning)
				}
				if u.State != nil && appstate.ToolMatchesApproveRule(t, u.State.Policies.Rules) {
					theme.SailBadge(c, i18n.T("policy.needs-approval"), theme.ToneWarning)
				}
			})

			theme.SailDescSummary(c, t.Description, i18n.T("ops.no-description"), p.maxDescLines).FillWidth()
		})
		if infoBtn.Clicked() {
			st.SelectedToolID = t.ID
			st.panelCollapsed = false
		}

		ui.Row(c).Shrink(0).Gap(12).AlignItems(ui.Center).Children(func() {
			if p.hits > 0 {
				ui.Text(c, i18n.T("ops.hits-count", p.hits)).
					FontSize(12).
					TextColor(theme.SailInkMuted).
					FontFeatures("tnum").
					SingleLine()
			}

			enabledVal := t.Enabled
			if ui.Switch(c.Key("cat-sw-"+p.rowKey), &enabledVal).
				Disabled(st.togglingIDs[t.ID]).
				Label(i18n.T("ops.open-state-for", t.Name)).
				Changed() {
				u.catalogToggleToolWhitelist(st, t)
			}

			btnLabel := i18n.T("ops.details")
			if p.isSelected {
				btnLabel = i18n.T("ops.collapse")
			}
			if theme.SailSmallButton(c.Key("cat-inspect-"+p.rowKey), btnLabel).Clicked() {
				if p.isSelected {
					st.panelCollapsed = true
				} else {
					st.SelectedToolID = t.ID
					st.panelCollapsed = false
				}
			}
		})
	})
}

func renderCatalogPagination(c *ui.Context, st *catalogPageState, vm catalogViewModel) {
	ui.Row(c).
		FillWidth().
		Padding(12, 20).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Children(func() {
			ui.Textf(c, "%d–%d / %d", vm.startIdx+1, vm.endIdx, len(vm.filtered)).
				FontSize(12).
				TextColor(theme.SailInkMuted).
				FontFeatures("tnum")

			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, i18n.T("ops.page-indicator", st.page, vm.totalPages)).
					FontSize(12).
					TextColor(theme.SailInkMuted).
					FontFeatures("tnum")
				if theme.SailSmallButton(c.Key("cat-prev-page"), i18n.T("ops.prev-page")).Disabled(st.page <= 1).Clicked() {
					st.page--
				}
				if theme.SailSmallButton(c.Key("cat-next-page"), i18n.T("ops.next-page")).Disabled(st.page >= vm.totalPages).Clicked() {
					st.page++
				}
			})
		})
}
