package services

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

type serviceListState struct {
	Subtab           int // 0=已接入, 1=市场
	ListQuery        string
	listStatusFilter int // 0=全部, else serviceTriageBucket+1
	bulkProbeBusy    bool
	demoExpanded     bool
	syncingServerID  string
	toggleBusyID     string
}

type serviceListRow struct {
	server    apitypes.Server
	readiness appstate.ServiceReadiness
	bucket    appstate.ServiceTriageBucket
}

type serviceListRowItem struct {
	row       serviceListRow
	tools     []apitypes.Tool
	noDivider bool
}

type serviceToolCounts struct {
	total    int
	enabled  int
	readOnly int
	writable int
}

type serviceListData struct {
	toolsByServer map[string][]apitypes.Tool
	rows          []serviceListRow
	demoServers   []apitypes.Server
	probeTargets  []apitypes.Server
	bucketCounts  [appstate.TriageBucketCount]int
}

func groupToolsByServer(tools []apitypes.Tool) map[string][]apitypes.Tool {
	grouped := make(map[string][]apitypes.Tool)
	for _, t := range tools {
		grouped[t.ServerID] = append(grouped[t.ServerID], t)
	}
	return grouped
}

func summarizeServiceTools(tools []apitypes.Tool) serviceToolCounts {
	counts := serviceToolCounts{total: len(tools)}
	for _, t := range tools {
		if !t.Enabled {
			continue
		}
		counts.enabled++
		if t.ReadOnly {
			counts.readOnly++
		}
	}
	counts.writable = counts.enabled - counts.readOnly
	return counts
}

func readOnlyToolIDs(srvTools []apitypes.Tool) []string {
	var ids []string
	for _, t := range srvTools {
		if t.ReadOnly {
			ids = append(ids, t.ID)
		}
	}
	return ids
}

func buildServiceListData(
	servers []apitypes.Server,
	tools []apitypes.Tool,
	readinessFn func(apitypes.Server) appstate.ServiceReadiness,
) serviceListData {
	data := serviceListData{
		toolsByServer: groupToolsByServer(tools),
	}
	for _, s := range servers {
		if s.Demo {
			data.demoServers = append(data.demoServers, s)
			continue
		}
		r := readinessFn(s)
		b := r.TriageBucket()
		data.rows = append(data.rows, serviceListRow{server: s, readiness: r, bucket: b})
		data.bucketCounts[b]++
		if r.Probeable() {
			data.probeTargets = append(data.probeTargets, s)
		}
	}
	// Stable sort keeps registry order inside each bucket.
	sort.SliceStable(data.rows, func(i, j int) bool { return data.rows[i].bucket < data.rows[j].bucket })
	return data
}

func filterServiceListRows(rows []serviceListRow, statusFilter int, query string) []serviceListRow {
	q := strings.ToLower(strings.TrimSpace(query))
	if statusFilter == 0 && q == "" {
		return rows
	}
	var filtered []serviceListRow
	for _, row := range rows {
		if statusFilter > 0 && int(row.bucket) != statusFilter-1 {
			continue
		}
		if q != "" && !serviceRowMatchesQuery(row, q) {
			continue
		}
		filtered = append(filtered, row)
	}
	return filtered
}

func serviceRowMatchesQuery(row serviceListRow, lowerQuery string) bool {
	s := row.server
	hay := strings.ToLower(strings.Join([]string{
		s.Name, s.ID, s.Description, ServerTargetText(s), ServiceProtocolTag(s),
		strings.Join(row.readiness.MissingVars, " "),
	}, " "))
	return strings.Contains(hay, lowerQuery)
}

func serviceListFilterLabels(bucketCounts [appstate.TriageBucketCount]int) []string {
	labels := make([]string, 0, int(appstate.TriageBucketCount)+1)
	labels = append(labels, i18n.T("common.all"))
	for b := appstate.ServiceTriageBucket(0); b < appstate.TriageBucketCount; b++ {
		labels = append(labels, fmt.Sprintf("%s %d", b.Label(), bucketCounts[b]))
	}
	return labels
}

func serviceListEmptyTitle(statusFilter int, query string) string {
	if strings.TrimSpace(query) == "" && statusFilter == int(appstate.TriageAttention)+1 {
		return i18n.T("services.list.nothing_to_fix")
	}
	return i18n.T("services.list.no_match")
}

func (u *Page) RenderServiceList(c *ui.Context, st *ServicesPageState) {
	data := buildServiceListData(u.State.Registry.Servers, u.State.Registry.Tools, u.ReadinessForServer)

	u.renderServiceListHeader(c, st, data)
	if st.Subtab == 1 {
		u.Market.RenderMarketContent(c)
		return
	}

	if len(data.rows) > 0 {
		u.ensureMarketLoaded()
	}

	searching := strings.TrimSpace(st.ListQuery) != ""
	hasMultipleBuckets := len(data.rows) > 0 && data.bucketCounts[appstate.TriageReady] < len(data.rows)
	u.renderServiceListSearchBar(c, st, searching)
	if !searching && (hasMultipleBuckets || st.listStatusFilter != 0) {
		u.renderServiceListToolbar(c, st, data)
	}
	filtered := filterServiceListRows(data.rows, st.listStatusFilter, st.ListQuery)
	if searching {
		if len(filtered) > 0 {
			u.renderServiceListCard(c, st, data, filtered, false)
		}
		if !u.SearchRegistry(c, st.ListQuery, false, false, 0, nil) && len(filtered) == 0 {
			theme.SailEmptyState(c, i18n.T("services.search.no_match"), "", "", nil)
		}
		return
	}
	u.renderServiceListCard(c, st, data, filtered, hasMultipleBuckets)
	if len(data.demoServers) > 0 {
		u.renderDemoServicesCard(c, st, data.demoServers, data.toolsByServer)
	}
	u.RenderSkillAllowlistSection(c, st)
}

func (u *Page) renderServiceListHeader(c *ui.Context, st *ServicesPageState, data serviceListData) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, i18n.T("services.page.title")).FontSize(21).Bold().LetterSpacing(-0.2).TextColor(theme.SailInkStrong)
			ui.Segmented(c.Key("svc-subtab"), &st.Subtab, i18n.T("common.connected"), i18n.T("services.tab.market")).
				Label(i18n.T("services.tab.switch"))
			if st.Subtab == 0 {
				enabled, total := 0, 0
				for _, row := range data.rows {
					counts := summarizeServiceTools(data.toolsByServer[row.server.ID])
					enabled += counts.enabled
					total += counts.total
				}
				ui.Text(c, i18n.T("services.summary.installed", len(data.rows), enabled, total)).
					FontSize(12.5).FontFeatures("tnum").TextColor(theme.SailInkMuted).SingleLine()
			} else {
				ui.Text(c, i18n.T("services.summary.market_hint")).FontSize(12.5).TextColor(theme.SailInkMuted).SingleLine()
			}
		})
		u.renderServiceAddDropdown(c, st)
	})
}

func (u *Page) renderServiceAddDropdown(c *ui.Context, st *ServicesPageState) {
	ui.Row(c).Gap(1).AlignItems(ui.Center).Shrink(0).Children(func() {
		if theme.SailButton(c.Key("svc-btn-add"), i18n.T("services.action.add")).Clicked() {
			st.Add.Open(0)
		}
		theme.SailButton(c.Key("svc-btn-add-more"), "▾").
			Padding(0, 8).
			Label(i18n.T("services.action.more_add")).
			PopoverMenuButton(func(menu *ui.Menu) {
				if menu.Item(i18n.T("services.add.menu.manual")).Chosen() {
					st.Add.Open(0)
				}
				if menu.Item(i18n.T("services.add.menu.paste_json")).Chosen() {
					st.Add.Open(3)
				}
				if menu.Item(i18n.T("services.add.menu.openapi")).Chosen() {
					st.Add.Open(2)
				}
				if menu.Item(i18n.T("services.add.menu.gh_cli")).Chosen() {
					st.Add.Open(ServiceAddTabCLI)
					st.Add.ApplyGHPreset()
				}
				if st.Subtab == 0 && menu.Item(i18n.T("services.add.menu.market")).Chosen() {
					st.Subtab = 1
				}
			})
	})
}

func (u *Page) renderServiceListCard(c *ui.Context, st *ServicesPageState, data serviceListData, filtered []serviceListRow, hasMultipleBuckets bool) {
	// Hairline-divided service list card, triaged by readiness.
	if strings.TrimSpace(st.ListQuery) != "" {
		sectionLabel(c, i18n.T("services.search.matched_services", len(filtered)))
	}
	theme.SailFlushCard(c, func() {
		if len(data.rows) == 0 {
			ui.Column(c).FillWidth().Padding(20).Children(func() {
				theme.SailEmptyState(c, i18n.T("services.empty.title"), "", i18n.T("services.action.add"), func() { st.Add.Open(0) })
			})
			return
		}

		if len(filtered) == 0 {
			title := serviceListEmptyTitle(st.listStatusFilter, st.ListQuery)
			ui.Column(c).FillWidth().Padding(20).Children(func() {
				theme.SailEmptyState(c, title, "", i18n.T("services.list.view_all"), func() {
					st.ListQuery = ""
					st.listStatusFilter = 0
				})
			})
			return
		}

		showGroups := st.listStatusFilter == 0 && hasMultipleBuckets
		for idx, item := range filtered {
			if showGroups && (idx == 0 || filtered[idx-1].bucket != item.bucket) {
				theme.SailGroupHeader(c, item.bucket.Label(), data.bucketCounts[item.bucket], 16, idx == 0)
			}
			// No divider under the last row of a group: whitespace + the next header separate groups.
			endsGroup := idx == len(filtered)-1 || (showGroups && filtered[idx+1].bucket != item.bucket)
			u.renderServiceListRow(c, st, serviceListRowItem{
				row:       item,
				tools:     data.toolsByServer[item.server.ID],
				noDivider: endsGroup,
			})
		}
	})
}

func (u *Page) renderServiceListSearchBar(c *ui.Context, st *ServicesPageState, searching bool) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		theme.SailSearchField(c.Key("svc-list-search"), &st.ListQuery).
			Placeholder(i18n.T("services.search.placeholder")).Height(38).FillWidth().MinWidth(220)
		if !searching {
			ui.Row(c).Absolute().Top(8).Right(10).Padding(2, 7).Radius(4).Background(theme.SailBgSubtle).Border(1, theme.SailBorder).Children(func() {
				ui.Text(c, i18n.T("services.search.cross_service_hint")).Font("monospace").FontSize(11).TextColor(theme.SailInkFaint).SingleLine()
			})
		}
	})
}

func (u *Page) renderServiceListToolbar(c *ui.Context, st *ServicesPageState, data serviceListData) {
	ui.Row(c).
		FillWidth().
		Gap(10).
		Wrap().
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Children(func() {
			theme.SailSegmented(c.Key("svc-status-filter"), &st.listStatusFilter, serviceListFilterLabels(data.bucketCounts)...)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1).MinWidth(0).Justify(ui.End).Children(func() {
				if len(data.probeTargets) > 1 {
					label := fmt.Sprintf(i18n.T("services.action.test_all"), len(data.probeTargets))
					if st.bulkProbeBusy {
						label = i18n.T("common.testing")
					}
					if theme.SailSmallButton(c.Key("svc-probe-all"), label).Disabled(st.bulkProbeBusy || st.connBusy).Clicked() {
						u.probeServersBulk(st, data.probeTargets)
					}
				}

				if strings.TrimSpace(st.ListQuery) != "" || st.listStatusFilter != 0 {
					if theme.SailSmallButton(c.Key("svc-filter-reset"), i18n.T("common.reset")).Clicked() {
						st.ListQuery = ""
						st.listStatusFilter = 0
					}
				}
			})
		})
}

func (u *Page) renderDemoServicesCard(c *ui.Context, st *ServicesPageState, demoServers []apitypes.Server, toolsByServer map[string][]apitypes.Tool) {
	theme.SailCard(c, func() {
		ui.Collapsible(
			c.Key("svc-demo-collapsible"),
			fmt.Sprintf(i18n.T("services.demo.section"), len(demoServers)),
			&st.demoExpanded,
			func() {
				ui.Column(c).FillWidth().Padding(6, 0, 0, 0).Children(func() {
					for idx, dsrv := range demoServers {
						u.renderDemoServiceRow(c, st, dsrv, toolsByServer[dsrv.ID], idx == len(demoServers)-1)
					}
				})
			},
		)
	})
}

func (u *Page) renderDemoServiceRow(c *ui.Context, st *ServicesPageState, s apitypes.Server, srvTools []apitypes.Tool, isLast bool) {
	r := ui.Row(c.Key("demo-row-"+s.ID)).
		FillWidth().
		Padding(11, 4).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Gap(12)
	if !isLast {
		r.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
	}
	r.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, s.Name).FontSize(13.5).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
				ui.Text(c, fmt.Sprintf(i18n.T("services.row.tool_count"), len(srvTools))).FontSize(11.5).TextColor(theme.SailInkFaint).FontFeatures("tnum")
			})
			theme.SailDescSummary(c, s.Description, ServerTargetText(s), 1)
		})
		if theme.SailSmallButton(c.Key("demo-view-"+s.ID), i18n.T("services.row.view_tools")).Clicked() {
			st.EnterDetail(s.ID)
			u.OpenServiceDetail(s.ID)
		}
	})
}

// renderServiceListRow renders one triaged service row: brand icon with status
// dot, identity + readiness line, aligned tool count and access pill, optional
// state-specific fix action, and a whole-row detail link.
func (u *Page) renderServiceListRow(c *ui.Context, st *ServicesPageState, item serviceListRowItem) {
	s := item.row.server
	readiness := item.row.readiness
	counts := summarizeServiceTools(item.tools)
	live := readiness.Kind == appstate.ReadinessReady || readiness.Kind == appstate.ReadinessNoOpenTools

	row := ui.Row(c.Key("svc-card-"+s.ID)).
		FillWidth().
		Padding(13, 16).
		Gap(16).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Cursor(ui.CursorPointer).
		Label(i18n.T("services.row.open_detail", s.Name))
	if !item.noDivider {
		row.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
	}
	hovered := row.Hovered()
	if hovered {
		row.Background(theme.SailBgHover)
	}
	nameInk, bodyInk := theme.SailInkStrong, theme.SailInkMuted
	if !s.Enabled {
		nameInk, bodyInk = theme.SailInkFaint, theme.SailInkFaint
	}

	row.Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Gap(12).AlignItems(ui.Center).Children(func() {
			u.renderServiceRowIcon(c, s, readiness.DotColor)
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, s.Name).FontSize(14).FontWeight(600).TextColor(nameInk).SingleLine()
					if appstate.ServerIsCLI(s) && s.CommandSHA256 != "" {
						ui.Text(c, "sha256:"+cliDigestShort(s.CommandSHA256)).Font("monospace").FontSize(11).TextColor(theme.SailInkFaint).SingleLine().Tooltip(strings.ToLower(s.CommandSHA256))
					}
				})
				ui.Row(c).Gap(6).AlignItems(ui.Baseline).MinWidth(0).Children(func() {
					renderServiceRowStatusLine(c, s, readiness, bodyInk)
				})
			})
		})

		u.renderServiceRowTrailing(c, st, item, counts, live, hovered)
	})

	if row.Clicked() {
		st.EnterDetail(s.ID)
		u.OpenServiceDetail(s.ID)
	}
}

func (u *Page) renderServiceRowIcon(c *ui.Context, server apitypes.Server, dotColor ui.Color) {
	ui.Box(c).Size(32, 32).Shrink(0).Children(func() {
		ui.Row(c).Size(32, 32).Radius(8).Background(theme.SailBgSubtle).Border(1, theme.SailBorder).Center().Clip().Children(func() {
			if icon, ok := theme.ServiceIcon(server.ID); ok {
				ui.Image(c, icon).Size(18, 18).Shrink(0)
				return
			}
			if u.renderMarketServiceIcon(c, server.ID) {
				return
			}
			iconInk := theme.SailInkMuted
			if !server.Enabled {
				iconInk = theme.SailInkFaint
			}
			ui.Icon(c, theme.IconServer).Size(15, 15).Shrink(0).TextColor(iconInk)
		})
		ui.Box(c).Absolute().Top(25).Right(-2).Size(9, 9).Radius(999).Background(dotColor).Border(2, theme.SailBgSurface)
	})
}

func (u *Page) renderServiceRowTrailing(
	c *ui.Context,
	st *ServicesPageState,
	item serviceListRowItem,
	counts serviceToolCounts,
	live, hovered bool,
) {
	s := item.row.server
	readiness := item.row.readiness
	ui.Row(c).Gap(12).AlignItems(ui.Center).Shrink(0).Children(func() {
		if action, label := readiness.RowAction(); action != appstate.ReadinessActionNone {
			busy := st.connBusy || st.toolBatchBusy || st.bulkProbeBusy
			if theme.SailSmallButton(c.Key("svc-act-"+s.ID), label).Disabled(busy).Clicked() {
				u.runServiceRowAction(st, s, item.tools, action)
			}
		}

		countText := fmt.Sprintf(i18n.T("services.row.tools_open"), counts.enabled, counts.total)
		countInk, countTip := theme.SailInkMuted, i18n.T("services.row.count_tooltip_open")
		if !live {
			countInk, countTip = theme.SailInkFaint, i18n.T("services.row.count_tooltip_stale")
		}
		ui.Row(c).Width(92).Shrink(0).AlignItems(ui.Center).Justify(ui.End).Children(func() {
			ui.Text(c, countText).FontSize(12.5).FontFeatures("tnum").TextColor(countInk).SingleLine().Tooltip(countTip)
		})

		ui.Row(c).Width(64).Shrink(0).AlignItems(ui.Center).Justify(ui.End).Children(func() {
			switch {
			case s.Enabled && counts.writable > 0:
				theme.SailBadge(c, i18n.T("common.write_badge", counts.writable), theme.ToneWarning)
			case s.Enabled && counts.enabled > 0:
				theme.SailBadge(c, i18n.T("services.tools.filter_read_only"), theme.ToneNeutral)
			case !s.Enabled:
				theme.SailBadge(c, i18n.T("common.disabled"), theme.ToneNeutral)
			}
		})

		chevronInk := theme.SailInkFaint
		if hovered {
			chevronInk = theme.SailInkMuted
		}
		ui.Icon(c, theme.IconChevronRight).Size(14, 14).TextColor(chevronInk).Shrink(0)
	})
}

// renderServiceRowStatusLine expresses readiness once: a colored status word
// plus the missing variables or failure reason, instead of dot + badge + red text.
func renderServiceRowStatusLine(c *ui.Context, s apitypes.Server, r appstate.ServiceReadiness, bodyInk ui.Color) {
	statusWord := func(label string, ink ui.Color) {
		ui.Text(c, label).FontSize(12.5).FontWeight(600).TextColor(ink).SingleLine().Shrink(0)
	}
	detail := func(text string, mono bool) {
		t := ui.Text(c, text).FontSize(12.5).LineHeight(1.42).TextColor(bodyInk).SingleLine().Grow(1).MinWidth(0)
		if mono {
			t.Font("monospace").FontSize(12).TextColor(theme.SailInkStrong)
		}
	}
	switch r.Kind {
	case appstate.ReadinessMissingCreds:
		statusWord(i18n.T("common.missing_credentials"), theme.SailDangerInk)
		ui.Text(c, strings.Join(r.MissingVars, ", ")).Font("monospace").FontSize(12).TextColor(theme.SailInkStrong).SingleLine().Shrink(0)
		if r.OAuthUpgrade != nil {
			ui.Text(c, i18n.T("services.row.supports_oauth")).FontSize(12.5).TextColor(theme.SailInkMuted).SingleLine().MinWidth(0)
		} else {
			ui.Text(c, i18n.T("services.row.agent_will_fail")).FontSize(12.5).TextColor(theme.SailInkFaint).SingleLine().MinWidth(0)
		}
	case appstate.ReadinessOAuthRequired:
		ink := theme.SailWarningInk
		if r.BadgeTone == theme.ToneDanger {
			ink = theme.SailDangerInk
		}
		statusWord(r.BadgeLabel, ink)
		detail(r.RowSummary, false)
	case appstate.ReadinessConnError, appstate.ReadinessInvokeError:
		statusWord(r.BadgeLabel, theme.SailDangerInk)
		detail(r.RowSummary, false)
	case appstate.ReadinessUnverified:
		statusWord(r.BadgeLabel, theme.SailWarningInk)
		if strings.HasPrefix(r.RowSummary, i18n.T("readiness.unverified.row_prefix")) {
			detail(i18n.T("readiness.unverified.row_prefix"), false)
		} else {
			detail(r.RowSummary, false)
		}
	case appstate.ReadinessNoOpenTools:
		statusWord(r.BadgeLabel, theme.SailWarningInk)
		detail(r.RowSummary, false)
	case appstate.ReadinessDisabled:
		if len(r.MissingVars) > 0 {
			ui.Text(c, i18n.T("services.row.missing_creds_hint")).FontSize(12.5).TextColor(theme.SailInkFaint).SingleLine().Shrink(0)
			ui.Text(c, strings.Join(r.MissingVars, ", ")).Font("monospace").FontSize(12).TextColor(theme.SailInkFaint).SingleLine().MinWidth(0)
			return
		}
		theme.SailDescSummary(c, s.Description, ServerTargetText(s), 1).Grow(1).MinWidth(0)
	default:
		if appstate.ServerIsCLI(s) {
			ui.Text(c, ServerTargetText(s)).Font("monospace").FontSize(12).TextColor(bodyInk).SingleLine().TruncateMiddle().Grow(1).MinWidth(0).Tooltip(ServerTargetText(s))
			return
		}
		theme.SailDescSummary(c, s.Description, ServerTargetText(s), 1).Grow(1).MinWidth(0)
	}
}

func (u *Page) runServiceRowAction(st *ServicesPageState, s apitypes.Server, srvTools []apitypes.Tool, action appstate.ReadinessActionKind) {
	switch action {
	case appstate.ReadinessActionFillCreds:
		st.EnterDetail(s.ID)
		u.OpenServiceDetail(s.ID)
		st.DetailSubtab = 1
	case appstate.ReadinessActionOAuthSignIn, appstate.ReadinessActionProbe:
		u.probeServerConnection(st, s)
	case appstate.ReadinessActionEnableReadOnly:
		u.applyServerToolWhitelist(st, s.ID, readOnlyToolIDs(srvTools), i18n.T("services.toast.opened_read_only"))
	}
}

// probeServersBulk tests every given service sequentially, refreshes once,
// and reports a single summary instead of one notification per service.
func (u *Page) probeServersBulk(st *ServicesPageState, targets []apitypes.Server) {
	if u.Client == nil || st.bulkProbeBusy || len(targets) == 0 {
		return
	}
	st.bulkProbeBusy = true
	u.RunAsync(func() error {
		passed := 0
		for _, s := range targets {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			check, err := u.Client.TestSource(ctx, s)
			cancel()
			if err == nil && check.Status != "error" {
				passed++
			}
		}
		_ = u.RefreshSync()
		u.UpdateUI(func() { st.bulkProbeBusy = false })
		u.Notify(fmt.Sprintf(i18n.T("services.toast.bulk_test"), len(targets), passed, len(targets)-passed))
		return nil
	})
}

func (u *Page) toggleServerEnabled(st *ServicesPageState, server apitypes.Server, enabled bool) {
	if u.Client == nil {
		return
	}
	st.toggleBusyID = server.ID
	updated := server
	updated.Enabled = enabled
	u.RunAsync(func() error {
		defer u.UpdateUI(func() { st.toggleBusyID = "" })
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := u.Client.SaveServer(ctx, updated); err != nil {
			return err
		}
		if err := u.RefreshSync(); err != nil {
			return err
		}
		if enabled {
			u.Notify(i18n.T("services.toast.server_enabled", server.Name))
		} else {
			u.Notify(i18n.T("services.toast.server_disabled", server.Name))
		}
		return nil
	})
}
