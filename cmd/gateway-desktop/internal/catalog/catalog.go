package catalog

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/telemetry"
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"
	"gatewaylab/internal/uitext"

	"github.com/egoist/mygo/ui"
)

type Page struct {
	*appstate.Core
	local *catalogPageState
}

const catalogPageSize = 40

var catalogIconChevron = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`))

type catalogSelectOption struct {
	Value string
	Label string
}

type catalogEditFormState struct {
	loadedID       string
	loadedRev      string
	desc           string
	readOnly       bool
	tags           string
	savingContract bool
}

func (f *catalogEditFormState) sync(t apitypes.Tool) {
	sig := fmt.Sprintf("%s|%s|%t|%s", t.Revision, t.Description, t.ReadOnly, strings.Join(t.Tags, ","))
	if f.loadedID == t.ID && f.loadedRev == sig {
		return
	}
	f.loadedID = t.ID
	f.loadedRev = sig
	f.desc = t.Description
	f.readOnly = t.ReadOnly
	f.tags = strings.Join(t.Tags, ", ")
}

func (f *catalogEditFormState) reset(t apitypes.Tool) {
	f.loadedID = ""
	f.sync(t)
}

type catalogPageState struct {
	query          string
	serverFilter   string // "all" or server.ID
	statusIdx      int    // 0: 全部, 1: 已开放, 2: 已关闭
	accessIdx      int    // 0: 全部, 1: 只读 ro, 2: 写操作 rw
	sortIdx        int    // 0: 按近期命中, 1: 按名称 A–Z
	showDemo       bool
	page           int
	SelectedToolID string
	panelCollapsed bool
	lastFilterSig  string

	DetailTab   int // 0: 属性与 Schema, 1: 编辑契约, 2: 完整 JSON
	edit        catalogEditFormState
	togglingIDs map[string]bool
}

func (u *Page) CatalogState() *catalogPageState {
	if u.local == nil {
		u.local = &catalogPageState{
			serverFilter: "all",
			page:         1,
			togglingIDs:  make(map[string]bool),
		}
	}
	return u.local
}

func (st *catalogPageState) focusTool(toolID, serverID string, serverByID map[string]apitypes.Server) {
	st.query = ""
	st.statusIdx = 0
	st.accessIdx = 0
	st.page = 1
	if serverID != "" {
		st.serverFilter = serverID
		if srv, ok := serverByID[serverID]; ok && srv.Demo {
			st.showDemo = true
		}
	} else {
		st.serverFilter = "all"
	}
	if toolID != "" {
		st.SelectedToolID = toolID
		st.panelCollapsed = false
		st.DetailTab = 0
	}
}

func (st *catalogPageState) applyFilterIntent(filterServerID, filterAccess string, serverByID map[string]apitypes.Server) {
	if filterServerID != "" {
		st.serverFilter = filterServerID
		if srv, found := serverByID[filterServerID]; found && srv.Demo {
			st.showDemo = true
		}
		if filterAccess == "" {
			st.accessIdx = 0
		}
	}
	if filterAccess != "" {
		switch filterAccess {
		case "ro":
			st.accessIdx = 1
		case "rw":
			st.accessIdx = 2
		default:
			st.accessIdx = 0
		}
	}
	st.page = 1
}

func (st *catalogPageState) hasActiveFilters() bool {
	return strings.TrimSpace(st.query) != "" ||
		st.serverFilter != "all" ||
		st.statusIdx != 0 ||
		st.accessIdx != 0
}

func (st *catalogPageState) resetFilters() {
	st.query = ""
	st.serverFilter = "all"
	st.statusIdx = 0
	st.accessIdx = 0
	st.page = 1
}

type catalogGovernanceStats struct {
	realToolCount    int
	enabledRealCount int
	closedRealCount  int
	roEnabledCount   int
	rwEnabledCount   int
	hitRealToolCount int
}

type catalogViewModel struct {
	serverByID    map[string]apitypes.Server
	realServers   []apitypes.Server
	demoServers   []apitypes.Server
	stats         catalogGovernanceStats
	serverOptions []catalogSelectOption
	filtered      []apitypes.Tool
	pagedTools    []apitypes.Tool
	totalPages    int
	startIdx      int
	endIdx        int
	selectedTool  *apitypes.Tool
}

func catalogIndexServers(servers []apitypes.Server) (
	serverByID map[string]apitypes.Server,
	realServerIDs map[string]bool,
	realServers []apitypes.Server,
	demoServers []apitypes.Server,
) {
	serverByID = make(map[string]apitypes.Server, len(servers))
	realServerIDs = make(map[string]bool, len(servers))
	for _, s := range servers {
		serverByID[s.ID] = s
		if s.Demo {
			demoServers = append(demoServers, s)
		} else {
			realServerIDs[s.ID] = true
			realServers = append(realServers, s)
		}
	}
	return serverByID, realServerIDs, realServers, demoServers
}

func catalogCollectStats(
	tools []apitypes.Tool,
	realServerIDs map[string]bool,
	hitCounts map[string]int,
) catalogGovernanceStats {
	var stats catalogGovernanceStats

	for _, t := range tools {
		isReal := realServerIDs[t.ServerID]
		if isReal {
			stats.realToolCount++
			if t.Enabled {
				stats.enabledRealCount++
				if t.ReadOnly {
					stats.roEnabledCount++
				} else {
					stats.rwEnabledCount++
				}
			}
			if hitCounts[t.ID] > 0 {
				stats.hitRealToolCount++
			}
		}
	}
	stats.closedRealCount = max(0, stats.realToolCount-stats.enabledRealCount)

	return stats
}

func catalogBuildServerOptions(servers, realServers []apitypes.Server, showDemo bool) []catalogSelectOption {
	visibleServers := realServers
	if showDemo {
		visibleServers = servers
	}
	opts := make([]catalogSelectOption, 0, 1+len(visibleServers))
	opts = append(opts, catalogSelectOption{Value: "all", Label: i18n.T("ops.all-services")})
	for _, s := range visibleServers {
		lbl := s.Name
		if lbl == "" {
			lbl = s.ID
		}
		if s.Demo {
			lbl += " (DEMO)"
		}
		opts = append(opts, catalogSelectOption{Value: s.ID, Label: lbl})
	}
	return opts
}

func catalogMatchesTool(t apitypes.Tool, srv apitypes.Server, qLower string, st *catalogPageState) bool {
	if !st.showDemo && srv.Demo {
		return false
	}
	if st.serverFilter != "all" && t.ServerID != st.serverFilter {
		return false
	}
	if st.statusIdx == 1 && !t.Enabled {
		return false
	}
	if st.statusIdx == 2 && t.Enabled {
		return false
	}
	if st.accessIdx == 1 && !t.ReadOnly {
		return false
	}
	if st.accessIdx == 2 && t.ReadOnly {
		return false
	}
	if qLower == "" {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{
		t.ID,
		t.Name,
		t.Description,
		t.ServerID,
		srv.Name,
		strings.Join(t.Tags, " "),
		t.Method,
		t.Path,
	}, " "))
	return strings.Contains(haystack, qLower)
}

func catalogFilterAndSortTools(
	tools []apitypes.Tool,
	serverByID map[string]apitypes.Server,
	hitCounts map[string]int,
	st *catalogPageState,
) []apitypes.Tool {
	qLower := strings.ToLower(strings.TrimSpace(st.query))
	filtered := make([]apitypes.Tool, 0, len(tools))
	for _, t := range tools {
		if catalogMatchesTool(t, serverByID[t.ServerID], qLower, st) {
			filtered = append(filtered, t)
		}
	}

	sort.Slice(filtered, func(i, j int) bool {
		a, b := filtered[i], filtered[j]
		if st.sortIdx == 0 {
			ha, hb := hitCounts[a.ID], hitCounts[b.ID]
			if ha != hb {
				return ha > hb
			}
			if a.Enabled != b.Enabled {
				return a.Enabled
			}
		}
		if nameCmp := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); nameCmp != 0 {
			return nameCmp < 0
		}
		return a.ID < b.ID
	})
	return filtered
}

func catalogResolveSelectedTool(
	tools, filtered []apitypes.Tool,
	serverByID map[string]apitypes.Server,
	st *catalogPageState,
) *apitypes.Tool {
	if st.panelCollapsed || len(filtered) == 0 {
		return nil
	}
	for i := range filtered {
		if filtered[i].ID == st.SelectedToolID {
			return &filtered[i]
		}
	}
	// Also check full registry in case user toggled a status filter while inspecting a tool.
	for i := range tools {
		if tools[i].ID == st.SelectedToolID {
			srv := serverByID[tools[i].ServerID]
			if st.showDemo || !srv.Demo {
				return &tools[i]
			}
			break
		}
	}
	st.SelectedToolID = filtered[0].ID
	return &filtered[0]
}

func catalogPaginateTools(filtered []apitypes.Tool, page, pageSize int) (paged []apitypes.Tool, clampedPage, totalPages, startIdx, endIdx int) {
	if len(filtered) == 0 {
		return nil, 1, 1, 0, 0
	}
	totalPages = max(1, (len(filtered)+pageSize-1)/pageSize)
	clampedPage = max(1, min(page, totalPages))
	startIdx = (clampedPage - 1) * pageSize
	endIdx = min(len(filtered), startIdx+pageSize)
	return filtered[startIdx:endIdx], clampedPage, totalPages, startIdx, endIdx
}

func buildCatalogViewModel(
	servers []apitypes.Server,
	tools []apitypes.Tool,
	hitCounts map[string]int,
	st *catalogPageState,
) catalogViewModel {
	serverByID, realServerIDs, realServers, demoServers := catalogIndexServers(servers)

	// If showDemo was turned off while filtering on a demo server, reset serverFilter.
	if !st.showDemo && st.serverFilter != "all" {
		if srv, ok := serverByID[st.serverFilter]; !ok || srv.Demo {
			st.serverFilter = "all"
		}
	}

	stats := catalogCollectStats(tools, realServerIDs, hitCounts)

	serverOptions := catalogBuildServerOptions(servers, realServers, st.showDemo)

	// Reset pagination when any filter or sort parameter changes.
	filterSig := fmt.Sprintf("%s|%s|%d|%d|%d|%t",
		strings.TrimSpace(st.query), st.serverFilter, st.statusIdx, st.accessIdx, st.sortIdx, st.showDemo)
	if filterSig != st.lastFilterSig {
		st.lastFilterSig = filterSig
		st.page = 1
	}

	filtered := catalogFilterAndSortTools(tools, serverByID, hitCounts, st)
	selectedTool := catalogResolveSelectedTool(tools, filtered, serverByID, st)
	paged, clampedPage, totalPages, startIdx, endIdx := catalogPaginateTools(filtered, st.page, catalogPageSize)
	st.page = clampedPage

	return catalogViewModel{
		serverByID:    serverByID,
		realServers:   realServers,
		demoServers:   demoServers,
		stats:         stats,
		serverOptions: serverOptions,
		filtered:      filtered,
		pagedTools:    paged,
		totalPages:    totalPages,
		startIdx:      startIdx,
		endIdx:        endIdx,
		selectedTool:  selectedTool,
	}
}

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
		theme.SailKPICard(c.Key("cat-kpi-open"), theme.SailKPICardSpec{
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
		theme.SailKPICard(c.Key("cat-kpi-ro"), theme.SailKPICardSpec{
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
		theme.SailKPICard(c.Key("cat-kpi-rw"), theme.SailKPICardSpec{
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
		theme.SailKPICard(c.Key("cat-kpi-hits"), theme.SailKPICardSpec{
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

func (u *Page) renderCatalogDetailPanel(
	c *ui.Context,
	st *catalogPageState,
	tool apitypes.Tool,
	srv apitypes.Server,
	hits int,
) {
	st.edit.sync(tool)

	theme.ApplyCardElevation(
		ui.Column(c.Key("cat-detail-"+tool.ID)).
			Width(420).
			Shrink(0).
			Padding(20, 22).
			Gap(16).
			Radius(10).
			Background(theme.SailBgSurface),
	).Children(func() {
		// Top Status Row + Collapse Button (Badge Diet).
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			ui.Row(c).Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
				if tool.Enabled {
					theme.SailQuietStatus(c, i18n.T("ops.filter-enabled"), theme.SailSuccessInk, theme.SailInkStrong)
				} else {
					theme.SailQuietStatus(c, i18n.T("ops.filter-disabled"), theme.SailInkFaint, theme.SailInkMuted)
				}
				if tool.ReadOnly {
					ui.Text(c, i18n.T("ops.read-only")).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
				} else {
					theme.SailBadge(c, i18n.T("ops.write-access"), theme.ToneWarning)
				}
				if srv.Demo {
					ui.Text(c, i18n.T("ops.demo-badge")).FontSize(12).TextColor(theme.SailInkFaint).SingleLine()
				}
			})

			if theme.SailSmallButton(c.Key("cat-detail-close"), i18n.T("ops.collapse")).Clicked() {
				st.panelCollapsed = true
			}
		})

		// Tool Name & Copy ID.
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			ui.Text(c, tool.Name).
				Font("monospace").
				FontSize(16).
				Bold().
				TextColor(theme.SailInkStrong).
				Selectable()

			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, tool.ID).
					Grow(1).
					MinWidth(0).
					Font("monospace").
					FontSize(12).
					TextColor(theme.SailInkMuted).
					Selectable().
					SingleLine()

				if theme.SailSmallButton(c.Key("cat-copy-id-"+tool.ID), i18n.T("ops.copy-id")).Padding(2, 8).FontSize(11).Clicked() {
					c.WriteClipboard(tool.ID)
					u.Notify(i18n.T("ops.copied-tool-id", tool.ID))
				}
			})
		})

		// Borderless Quick Governance Switch + Sandbox Jump Surface.
		theme.SailSubtleCard(c, func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(10).Children(func() {
				ui.Text(c, i18n.T("ops.allowlist")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkStrong)
				enabledVal := tool.Enabled
				if ui.Switch(c.Key("cat-detail-sw-"+tool.ID), &enabledVal).
					Disabled(st.togglingIDs[tool.ID]).
					Label(i18n.T("ops.toggle-allowlist")).
					Changed() {
					u.catalogToggleToolWhitelist(st, tool)
				}
			})

			ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				if theme.SailSmallPrimaryButton(c.Key("cat-sandbox-jump-"+tool.ID), i18n.T("ops.sandbox-test")).Grow(1).Clicked() {
					intent := catalogBuildTestIntent(tool)
					u.OpenPlaygroundReplay(intent)
				}
				if theme.SailSmallButton(c.Key("cat-open-srv-"+tool.ID), i18n.T("ops.owning-service")).Clicked() {
					u.OpenServiceDetail(tool.ServerID)
				}
			})
		})

		// Detail Sub-tabs: 属性与 Schema | 编辑契约 | 完整 JSON.
		ui.Segmented(c.Key("cat-detail-tab"), &st.DetailTab, i18n.T("ops.props-schema"), i18n.T("ops.edit-contract"), i18n.T("ops.raw-json")).
			FillEqually().
			Label(i18n.T("ops.tool-detail-view"))

		switch st.DetailTab {
		case 1:
			if appstate.ServerIsCLI(srv) {
				ui.Text(c, i18n.T("ops.cli-contract-locked")).FontSize(12.5).LineHeight(1.5).TextColor(theme.SailInkMuted)
			} else {
				u.renderCatalogEditTab(c, st, tool)
			}
		case 2:
			theme.SailCodeBlock(c, "TOOL CONTRACT JSON", telemetry.PrettyJSON(tool), func() {
				u.Notify(i18n.T("ops.copied-contract-json"))
			})
		default:
			u.renderCatalogOverviewTab(c, tool, srv, hits)
		}
	})
}

func (u *Page) renderCatalogOverviewTab(c *ui.Context, tool apitypes.Tool, srv apitypes.Server, hits int) {
	srvDisplay := srv.Name
	if srvDisplay == "" {
		srvDisplay = tool.ServerID
	} else if srv.ID != "" && srv.Name != srv.ID {
		srvDisplay = fmt.Sprintf("%s (%s)", srv.Name, srv.ID)
	}

	accessDisplay := i18n.T("ops.access-rw")
	if tool.ReadOnly {
		accessDisplay = i18n.T("ops.access-ro")
	}

	// Structured Description Section (prominent lead + bullets + params + collapsible raw).
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, i18n.T("ops.description")).FontSize(12).FontWeight(600).TextColor(theme.SailInkMuted)
		theme.SailDescriptionDetail(c, "cat-desc-"+tool.ID, tool.Description)
	})

	ui.Box(c).FillWidth().Height(1).Background(theme.SailDivider)

	// Metadata rows (progressive disclosure of secondary fields).
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		theme.SailKeyValueRow(c, i18n.T("ops.full-tool-id"), tool.ID, true)
		theme.SailKeyValueRow(c, i18n.T("ops.owning-service"), srvDisplay, false)
		theme.SailKeyValueRow(c, i18n.T("ops.access-mode"), accessDisplay, false)
		theme.SailKeyValueRow(c, i18n.T("ops.recent-hits"), i18n.T("ops.hits-count", hits), false)
		if tool.Method != "" || tool.Path != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.http-mapping"), strings.TrimSpace(tool.Method+" "+tool.Path), true)
		}
		if appstate.ServerIsCLI(srv) {
			theme.SailKeyValueRow(c, i18n.T("ops.cli-subcommand"), appstate.CliCommandSummary(srv.ID, tool.ID), true)
		}
		if len(tool.Tags) > 0 {
			var cleanTags []string
			for _, tg := range tool.Tags {
				if v := strings.TrimSpace(tg); v != "" {
					cleanTags = append(cleanTags, "#"+v)
				}
			}
			if len(cleanTags) > 0 {
				theme.SailKeyValueRow(c, i18n.T("ops.tags"), strings.Join(cleanTags, "  "), true)
			}
		}
	})

	// input_schema formatted JSON preview with one-click copy.
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, i18n.T("ops.input-schema")).FontSize(12).FontWeight(600).TextColor(theme.SailInkMuted)
		schemaObj := any(tool.InputSchema)
		if len(tool.InputSchema) == 0 {
			schemaObj = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		theme.SailCodeBlock(c, "INPUT SCHEMA", telemetry.PrettyJSON(schemaObj), func() {
			u.Notify(i18n.T("ops.copied-input-schema"))
		})
	})

	if len(tool.Example) > 0 {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			ui.Text(c, i18n.T("ops.param-example")).FontSize(12).FontWeight(600).TextColor(theme.SailInkMuted)
			theme.SailCodeBlock(c, "EXAMPLE", telemetry.PrettyJSON(tool.Example), func() {
				u.Notify(i18n.T("ops.copied-example-args"))
			})
		})
	}
}

func (u *Page) renderCatalogEditTab(c *ui.Context, st *catalogPageState, tool apitypes.Tool) {
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, i18n.T("ops.read-only-mode")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkStrong)
			ui.Switch(c.Key("cat-edit-ro-"+tool.ID), &st.edit.readOnly).Label(i18n.T("ops.read-only-mode"))
		})

		ui.Column(c).FillWidth().Gap(5).Children(func() {
			ui.Text(c, i18n.T("ops.description")).FontSize(12).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextArea(c.Key("cat-edit-desc-"+tool.ID), &st.edit.desc).
				Lines(4, 8).
				FillWidth()
		})

		ui.Column(c).FillWidth().Gap(5).Children(func() {
			ui.Text(c, i18n.T("ops.tags-label")).FontSize(12).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextInput(c.Key("cat-edit-tags-"+tool.ID), &st.edit.tags).
				Placeholder("github, pr").
				FillWidth()
		})

		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.End).Gap(8).Children(func() {
			if theme.SailButton(c.Key("cat-edit-reset-"+tool.ID), i18n.T("ops.reset")).Disabled(st.edit.savingContract).Clicked() {
				st.edit.reset(tool)
			}
			saveLabel := i18n.T("ops.save-contract")
			if st.edit.savingContract {
				saveLabel = i18n.T("ops.saving")
			}
			if theme.SailPrimaryButton(c.Key("cat-edit-save-"+tool.ID), saveLabel).Disabled(st.edit.savingContract).Clicked() {
				u.catalogSaveToolMetadata(st, tool)
			}
		})
	})
}

// catalogToggleToolWhitelist toggles a single tool's enablement via POST /api/servers/{server_id}/tools.
func (u *Page) catalogToggleToolWhitelist(st *catalogPageState, target apitypes.Tool) {
	if u.Client == nil || u.State == nil || st.togglingIDs[target.ID] {
		return
	}
	wantEnabled := !target.Enabled
	nextIDs := make([]string, 0, 16)
	for _, t := range u.State.Registry.Tools {
		if t.ServerID != target.ServerID {
			continue
		}
		if t.ID == target.ID {
			if wantEnabled {
				nextIDs = append(nextIDs, t.ID)
			}
		} else if t.Enabled {
			nextIDs = append(nextIDs, t.ID)
		}
	}

	st.togglingIDs[target.ID] = true
	toolID := target.ID
	toolName := target.Name
	serverID := target.ServerID

	u.RunAsync(func() error {
		defer u.UpdateUI(func() {
			delete(st.togglingIDs, toolID)
		})
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := u.Client.EnableServerTools(ctx, serverID, nextIDs); err != nil {
			return err
		}
		if err := u.RefreshSync(); err != nil {
			return err
		}
		if wantEnabled {
			u.Notify(i18n.T("ops.tool-enabled-toast", toolName))
		} else {
			u.Notify(i18n.T("ops.tool-disabled-toast", toolName))
		}
		return nil
	})
}

func (u *Page) catalogSaveToolMetadata(st *catalogPageState, baseTool apitypes.Tool) {
	if u.Client == nil || st.edit.savingContract {
		return
	}
	updated := baseTool
	updated.Description = strings.TrimSpace(st.edit.desc)
	updated.ReadOnly = st.edit.readOnly
	updated.Tags = catalogSplitCSV(st.edit.tags)

	st.edit.savingContract = true
	u.RunAsync(func() error {
		defer u.UpdateUI(func() {
			st.edit.savingContract = false
		})
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := u.Client.SaveTool(ctx, updated); err != nil {
			return err
		}
		if err := u.RefreshSync(); err != nil {
			return err
		}
		u.UpdateUI(func() {
			st.DetailTab = 0
		})
		u.Notify(i18n.T("ops.contract-saved-toast", updated.Name))
		return nil
	})
}

func catalogSplitCSV(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，'
	})
	out := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, p := range parts {
		v := strings.TrimSpace(p)
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func catalogBuildTestIntent(tool apitypes.Tool) string {
	desc := uitext.CleanDescriptionSummary(tool.Description)
	if desc != "" {
		return i18n.T("ops.test-intent-with-desc", tool.Name, desc)
	}
	return i18n.T("ops.test-intent-call", tool.Name, tool.ID)
}

func catalogRenderSelect(c *ui.Context, key string, selected *string, options []catalogSelectOption, width float32) {
	currentLabel := *selected
	for _, opt := range options {
		if opt.Value == *selected {
			currentLabel = opt.Label
			break
		}
	}
	sel := ui.SelectBase(c.Key(key), selected)
	sel.Trigger.
		Width(width).
		Height(theme.SailControlHeightMd).
		Padding(0, 10).
		Gap(6).
		Radius(6).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Background(theme.SailBgSurface).
		Border(1, theme.SailBorder).
		Cursor(ui.CursorPointer)
	if sel.Trigger.Hovered() {
		sel.Trigger.Background(theme.SailBgHover).Border(1, theme.SailBorderStrong)
	}
	sel.Trigger.Children(func() {
		ui.Text(c, currentLabel).Grow(1).MinWidth(0).FontSize(12.5).TextColor(theme.SailInkStrong).SingleLine()
		ui.Icon(c, catalogIconChevron).Size(13, 13).TextColor(theme.SailInkMuted).Shrink(0)
	})
	sel.Popup(func(panel ui.Element) {
		panel.
			MinWidth(width).
			Margin(4, 0, 0, 0).
			Padding(4).
			Radius(8).
			Background(theme.SailBgSurface).
			Border(1, theme.SailBorder)
		theme.ApplyShadow(panel, theme.SailFloatingShadow)
		for _, opt := range options {
			o := opt
			item := sel.Item(o.Value).Padding(6, 10).Radius(5).Cursor(ui.CursorPointer)
			txtColor := theme.SailInkBody
			if item.Highlighted() {
				item.Background(theme.SailAccent)
				txtColor = theme.SailOnAccent
			} else if o.Value == *selected {
				item.Background(theme.SailAccentSoft)
				txtColor = theme.SailAccent
			}
			item.Children(func() {
				ui.Text(c, o.Label).FontSize(12.5).TextColor(txtColor).SingleLine()
			})
		}
	})
}
