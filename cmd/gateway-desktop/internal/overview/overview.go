package overview

import (
	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/telemetry"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

type Page struct {
	*appstate.Core
	local *overviewLocalState
}

// overviewLocalState holds UI-thread state local to the Overview page.
type overviewLocalState struct {
	bannerDismissed   bool
	rightTab          int // 0: 服务, 1: 高频工具
	hoveredPulseIdx   int
	drawerOpen        bool
	drawerType        string // "log", "service", "tool"
	drawerID          string
	drawerBindingRepo bool
}

var (
	ovIconClose = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>`))
	ovIconPlus  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14"/><path d="M12 5v14"/></svg>`))
)

func (u *Page) overviewState() *overviewLocalState {
	if u.local == nil {
		u.local = &overviewLocalState{hoveredPulseIdx: -1}
	}
	return u.local
}

func (st *overviewLocalState) openDrawer(kind, id string) {
	st.drawerType = kind
	st.drawerID = id
	st.drawerOpen = true
}

type overviewSnapshot struct {
	realServers          []apitypes.Server
	realTools            []apitypes.Tool
	toolsByServer        map[string][]apitypes.Tool
	toolByID             map[string]apitypes.Tool
	readyServerCount     int
	errServerCount       int
	pendingServerCount   int
	enabledRealToolCount int
	maxTopHits           int
}

func (u *Page) buildOverviewSnapshot(state *apitypes.Bootstrap, telemetry telemetry.GatewayTelemetry) overviewSnapshot {
	realServers := make([]apitypes.Server, 0, len(state.Registry.Servers))
	realServerMap := make(map[string]bool, len(state.Registry.Servers))
	for _, s := range state.Registry.Servers {
		if !s.Demo {
			realServers = append(realServers, s)
			realServerMap[s.ID] = true
		}
	}

	realTools := make([]apitypes.Tool, 0, len(state.Registry.Tools))
	toolsByServer := make(map[string][]apitypes.Tool, len(realServers))
	toolByID := make(map[string]apitypes.Tool, len(state.Registry.Tools))
	for _, t := range state.Registry.Tools {
		toolByID[t.ID] = t
		if realServerMap[t.ServerID] {
			realTools = append(realTools, t)
			toolsByServer[t.ServerID] = append(toolsByServer[t.ServerID], t)
		}
	}

	readyServerCount := 0
	readyServerMap := make(map[string]bool, len(realServers))
	errServerCount := 0
	pendingServerCount := 0
	for _, s := range realServers {
		r := u.ReadinessForServer(s)
		switch {
		case r.IsHealthyReady():
			readyServerCount++
			readyServerMap[s.ID] = true
		case r.HasError():
			errServerCount++
		case r.NeedsAttention():
			pendingServerCount++
		}
	}

	enabledRealToolCount := 0
	for _, t := range realTools {
		if t.Enabled && readyServerMap[t.ServerID] {
			enabledRealToolCount++
		}
	}

	maxTopHits := 1
	if len(telemetry.TopTools) > 0 && telemetry.TopTools[0].Hits > 0 {
		maxTopHits = telemetry.TopTools[0].Hits
	}

	return overviewSnapshot{
		realServers:          realServers,
		realTools:            realTools,
		toolsByServer:        toolsByServer,
		toolByID:             toolByID,
		readyServerCount:     readyServerCount,
		errServerCount:       errServerCount,
		pendingServerCount:   pendingServerCount,
		enabledRealToolCount: enabledRealToolCount,
		maxTopHits:           maxTopHits,
	}
}

func (u *Page) RenderOverview(c *ui.Context) {
	if u.State == nil {
		return
	}
	state := u.State
	ov := u.overviewState()
	telemetry := u.Telemetry
	snap := u.buildOverviewSnapshot(state, telemetry)

	if ov.drawerOpen {
		u.renderOverviewDrawer(c, ov, state, snap, telemetry)
	}

	// 1. Clean Page Header (pure runtime gateway actions).
	theme.SailSectionHeader(c, i18n.T("overview.header"), "", func() {
		sandboxBtn := theme.SailButton(c.Key("ov-hdr-sandbox"), "").Padding(5, 11).FontSize(12.5)
		sandboxBtn.Children(func() {
			ui.Icon(c, theme.IconWaypoints).Size(13.5, 13.5)
			ui.Text(c, i18n.T("overview.action.sandbox")).SingleLine()
		})
		if sandboxBtn.Clicked() {
			u.OpenPlaygroundReplay("", "")
		}

		addSvcBtn := theme.SailPrimaryButton(c.Key("ov-hdr-add-svc"), "").Padding(5, 12).FontSize(12.5)
		addSvcBtn.Children(func() {
			ui.Icon(c, ovIconPlus).Size(13.5, 13.5)
			ui.Text(c, i18n.T("overview.action.add_service")).SingleLine()
		})
		if addSvcBtn.Clicked() {
			u.OpenAddServiceModal()
		}
	})

	// 2. Pending approvals inbox strip (absent when nothing waits).
	u.renderOverviewApprovalStrip(c)

	// 3. Day-0 / Unverified Setup Banner (native safety guard).
	if !ov.bannerDismissed && (!state.Setup.ToolsReady || state.Setup.AgentLastRequest == nil) {
		u.renderOverviewSetupBanner(c, ov, state, snap.realServers)
	}

	// 3. 4-Column Runtime Signal KPI Grid.
	u.renderOverviewKPIGrid(c, state, telemetry, snap)

	// 4. 12-Hour Request Pulse Strip (48 x 15-min buckets).
	u.renderOverviewPulseCard(c, ov, telemetry.PulseBuckets)

	// 5. 1:1 Equal-Height Two-Column Operational Split.
	ui.Grid(c).
		FillWidth().
		ColumnTracks(ui.Fr(1.35).Min(0), ui.Fr(1.0).Min(300)).
		Gap(20).
		AlignItems(ui.Stretch).
		Children(func() {
			u.renderOverviewRecentLogsCard(c, ov, state.Events, snap.toolByID)
			u.renderOverviewRightSwitchCard(c, ov, snap, telemetry)
		})
}

func (u *Page) renderOverviewSetupBanner(
	c *ui.Context,
	ov *overviewLocalState,
	state *apitypes.Bootstrap,
	realServers []apitypes.Server,
) {
	setup := state.Setup
	title := i18n.T("overview.banner.no_tools")
	if setup.ToolsReady {
		title = i18n.T("overview.banner.await_client")
	}

	ui.Row(c).
		FillWidth().
		Padding(12, 16).
		Gap(12).
		Radius(8).
		Background(theme.SailWarningBg).
		Border(1, theme.SailWarningBorder).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Children(func() {
			ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
				theme.SailStatusDot(c, theme.SailWarningInk)
				ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(theme.SailWarningInk).SingleLine()
			})

			ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
				if !setup.ToolsReady {
					label := i18n.T("overview.banner.enable_tools")
					if len(realServers) == 0 {
						label = i18n.T("overview.banner.connect_service")
					}
					if theme.SailSmallButton(c.Key("ov-banner-tools-btn"), label).Clicked() {
						if len(realServers) == 0 {
							u.OpenAddServiceModal()
						} else {
							u.Navigate(appstate.ViewServices)
						}
					}
				} else if theme.SailSmallButton(c.Key("ov-banner-clients"), i18n.T("nav.clients")).Clicked() {
					u.Navigate(appstate.ViewClients)
				}

				dismissBtn := ui.ButtonBase(c.Key("ov-banner-dismiss-btn")).
					Size(24, 24).
					Radius(5).
					Center().
					Cursor(ui.CursorPointer).
					Label(i18n.T("overview.banner.dismiss"))
				if dismissBtn.Hovered() {
					dismissBtn.Background(theme.SailWarningHover)
				}
				dismissBtn.Children(func() {
					ui.Icon(c, ovIconClose).Size(13, 13).TextColor(theme.SailWarningInk)
				})
				if dismissBtn.Clicked() {
					ov.bannerDismissed = true
				}
			})
		})
}
