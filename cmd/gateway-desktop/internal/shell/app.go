package shell

import (
	"fmt"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/clients"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/logs"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/market"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/overview"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/playground"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/repos"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/services"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/settings"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/traces"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

func viewTitle(v appstate.ViewID) string {
	switch v {
	case appstate.ViewOverview:
		return i18n.T("nav.overview")
	case appstate.ViewServices:
		return i18n.T("nav.services")
	case appstate.ViewRepos:
		return i18n.T("nav.repos")
	case appstate.ViewPlayground:
		return i18n.T("nav.playground")
	case appstate.ViewTraces:
		return i18n.T("nav.traces")
	case appstate.ViewLogs:
		return i18n.T("nav.logs")
	case appstate.ViewClients:
		return i18n.T("nav.clients")
	case appstate.ViewSettings:
		return i18n.T("nav.settings")
	default:
		return i18n.T("nav.overview")
	}
}

type DesktopUI struct {
	*appstate.Core
	overview          overview.Page
	services          services.Page
	market            market.Page
	repos             repos.Page
	playground        playground.Page
	logs              logs.Page
	traces            traces.Page
	Clients           clients.Page
	settings          settings.Page
	searchOpen        bool
	searchQuery       string
	detailScroll      ui.ScrollState
	scrolledServiceID string
}

func NewDesktopUI(core *appstate.Core) *DesktopUI {
	u := &DesktopUI{
		Core:       core,
		overview:   overview.Page{Core: core},
		services:   services.Page{Core: core},
		market:     market.Page{Core: core},
		repos:      repos.Page{Core: core},
		playground: playground.Page{Core: core},
		logs:       logs.Page{Core: core},
		traces:     traces.Page{Core: core},
		Clients:    clients.Page{Core: core},
		settings:   settings.Page{Core: core},
	}
	u.services.Market = &u.market
	u.repos.Market = &u.market
	u.logs.Traces = &u.traces
	return u
}

func (u *DesktopUI) OpenMarket() {
	u.Navigate(appstate.ViewServices)
	u.services.ServicesState().Subtab = 1
}

// View renders the entire native mygo/ui window.
func (u *DesktopUI) View(c *ui.Context) {
	defer u.EnterHeadlessFrame()()
	theme.ApplySailTheme(c)
	u.Window.SetHidden(c.WindowHidden())
	u.DrainToasts(c)

	if u.State == nil {
		u.renderBootView(c)
		u.DrainToasts(c)
		return
	}

	if u.ConsumeQuickSearch() || c.Shortcut(ui.Cmd, ui.KeyK) {
		u.openQuickSearch()
	}
	bar := c.TitleBar()

	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(theme.SailBgCanvas).Children(func() {
		u.renderSidebar(c, bar)
		u.renderMainWorkspace(c, bar)
	})

	u.renderQuickSearch(c)
	u.DrainToasts(c)
}

// renderBrandLogo renders the rounded full-color brand mark.
func renderBrandLogo(c *ui.Context, size, radius float32) {
	ui.Box(c).
		Size(size, size).
		Radius(radius).
		Border(1, theme.SailSurfaceBorder).
		Clip().
		Center().
		Shrink(0).
		Children(func() {
			ui.Image(c, theme.IconLogo).Size(size, size)
		})
}

func (u *DesktopUI) renderBootView(c *ui.Context) {
	bar := c.TitleBar()
	ui.Column(c).Fill().Background(theme.SailBgSidebar).Children(func() {
		if bar.Height > 0 {
			ui.Box(c).FillWidth().Height(bar.Height).DragWindow()
		}
		ui.Column(c).Grow(1).FillWidth().Center().Padding(24).Children(func() {
			ui.Column(c).
				Width(380).
				Padding(28).
				Gap(14).
				Radius(10).
				Background(theme.SailBgSurface).
				Border(1, theme.SailBorder).
				AlignItems(ui.Center).
				Children(func() {
					renderBrandLogo(c, 36, 8)
					if u.BootError != "" {
						ui.Text(c, i18n.T("app.connect.failed_title")).FontSize(15.5).Bold().TextColor(theme.SailInkStrong)
						ui.Text(c, u.BootError).FontSize(12.5).TextColor(theme.SailInkMuted).TextAlign(ui.Center)
						if theme.SailPrimaryButton(c, i18n.T("app.connect.retry")).Clicked() {
							u.Refresh()
						}
					} else {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Spinner(c).Label(i18n.T("app.connect.loading_label"))
							ui.Text(c, i18n.T("app.connect.loading")).FontSize(13.5).TextColor(theme.SailInkMuted)
						})
					}
				})
		})
	})
}

func countEnabledServices(servers []apitypes.Server) int {
	count := 0
	for _, server := range servers {
		if server.Enabled && !server.Demo {
			count++
		}
	}
	return count
}

func (u *DesktopUI) renderSidebar(c *ui.Context, bar ui.TitleBar) {
	state := u.State
	activeRealServers := countEnabledServices(state.Registry.Servers)

	topPad := bar.Bottom + 10
	if topPad < 16 {
		topPad = 16
	}

	ui.Column(c).
		Width(228).
		Shrink(0).
		FillHeight().
		Background(theme.SailBgSidebar).
		BorderWidth(0, 1, 0, 0).
		BorderColor(theme.SailBorder).
		Children(func() {
			// Top draggable brand header clearing macOS traffic lights.
			ui.Row(c).
				FillWidth().
				Padding(topPad, 16, 14, 16).
				Gap(9).
				AlignItems(ui.Center).
				DragWindow().
				Children(func() {
					renderBrandLogo(c, 24, 6)
					ui.Text(c, buildinfo.Current().Name).FontSize(13.5).Bold().TextColor(theme.SailInkStrong).SingleLine()
				})

			// Scrollable navigation sections.
			ui.Scroll(c).Grow(1).FillWidth().Padding(4, 10, 10, 10).Gap(18).Children(func() {
				u.renderNavGroup(c, i18n.T("nav.group.workspace"), []navItem{
					{id: appstate.ViewOverview, label: i18n.T("nav.overview"), icon: theme.IconHome},
					servicesNavItem(activeRealServers, u.ServicesNeedingAttention()),
					{id: appstate.ViewRepos, label: i18n.T("nav.repos"), icon: theme.IconFolderGit, badge: reposNavBadge(state.Scopes)},
					{id: appstate.ViewClients, label: i18n.T("nav.clients"), icon: theme.IconServer, badge: u.ClientsNavBadge()},
				})
				u.renderNavGroup(c, i18n.T("nav.group.observability"), []navItem{
					{id: appstate.ViewTraces, label: i18n.T("nav.traces"), icon: theme.IconGantt},
					logsNavItem(state.PendingApprovals),
					{id: appstate.ViewPlayground, label: i18n.T("nav.playground"), icon: theme.IconWaypoints},
				})
			})

			ui.Column(c).FillWidth().Padding(8, 10, 12, 10).BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider).Children(func() {
				u.renderNavItem(c, settingsNavItem(settings.ModelNeedsAttention(u.Core)))
			})

		})
}

type navItem struct {
	id    appstate.ViewID
	label string
	icon  *ui.SVG
	badge string
	// badgeDanger renders the badge in danger ink, e.g. services needing action.
	badgeDanger bool
	// badgeWarning renders the badge in warning ink, e.g. settings to revisit.
	badgeWarning bool
}

// servicesNavItem shows how many services need action when any do, otherwise
// how many are enabled, so the sidebar count never reads as "all healthy".
func servicesNavItem(enabled, attention int) navItem {
	item := navItem{id: appstate.ViewServices, label: i18n.T("nav.services"), icon: theme.IconServer, badge: appstate.CountBadge(enabled)}
	if attention > 0 {
		item.badge = appstate.CountBadge(attention)
		item.badgeDanger = true
	}
	return item
}

// logsNavItem badges the audit log only with pending approvals, the one
// count there that asks for action.
func logsNavItem(pendingApprovals int) navItem {
	item := navItem{id: appstate.ViewLogs, label: i18n.T("nav.logs"), icon: theme.IconActivity}
	if pendingApprovals > 0 {
		item.badge = appstate.CountBadge(pendingApprovals)
		item.badgeDanger = true
	}
	return item
}

// settingsNavItem shows the ⌘, shortcut, or a warning dot when the routing
// model is missing or its key will not survive a restart.
func settingsNavItem(attention bool) navItem {
	item := navItem{id: appstate.ViewSettings, label: i18n.T("nav.settings"), icon: theme.IconSettings, badge: "⌘,"}
	if attention {
		item.badge = "●"
		item.badgeWarning = true
	}
	return item
}

func reposNavBadge(scopes apitypes.ScopeOverview) string {
	if len(scopes.Repositories) > 0 {
		return appstate.CountBadge(len(scopes.Repositories))
	}
	if len(scopes.Observed) > 0 {
		return fmt.Sprintf("+%d", len(scopes.Observed))
	}
	return ""
}

func (u *DesktopUI) renderNavGroup(c *ui.Context, heading string, items []navItem) {
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		ui.Text(c, heading).
			Padding(2, 10).
			FontSize(11).
			FontWeight(600).
			TextColor(theme.SailInkFaint)
		for _, item := range items {
			u.renderNavItem(c, item)
		}
	})
}

func (u *DesktopUI) renderNavItem(c *ui.Context, item navItem) {
	active := u.ViewMode == item.id
	btn := ui.ButtonBase(c.Key("nav-"+string(item.id))).
		FillWidth().
		Padding(7, 10).
		Radius(6).
		Gap(9).
		AlignItems(ui.Center).
		Cursor(ui.CursorPointer)
	if active {
		theme.ApplyControlElevation(
			btn.Background(theme.SailBgSurface).
				Border(theme.SailElevationBorderWidth, theme.SailSurfaceBorder),
			true,
		)
	} else if btn.Hovered() {
		btn.Background(theme.SailBgMuted)
	}

	iconColor, textColor := theme.SailInkMuted, theme.SailInkBody
	lblWeight := 500
	if active {
		iconColor, textColor = theme.SailAccent, theme.SailInkStrong
		lblWeight = 600
	}

	btn.Children(func() {
		ui.Icon(c, item.icon).Size(15, 15).TextColor(iconColor).Shrink(0)
		ui.Text(c, item.label).Grow(1).FontSize(13).FontWeight(lblWeight).TextColor(textColor).SingleLine()
		if item.badge != "" {
			badgeInk, badgeWeight := theme.SailInkFaint, 500
			if active {
				badgeInk = theme.SailAccent
			}
			if item.badgeDanger {
				badgeInk, badgeWeight = theme.SailDangerInk, 600
			}
			if item.badgeWarning {
				badgeInk, badgeWeight = theme.SailWarningInk, 600
			}
			ui.Text(c, item.badge).
				FontSize(11.5).
				FontWeight(badgeWeight).
				FontFeatures("tnum").
				TextColor(badgeInk).
				SingleLine()
		}
	})

	if btn.Clicked() {
		u.Navigate(item.id)
	}
}

func (u *DesktopUI) activeBreadcrumbServerName(state *apitypes.Bootstrap) string {
	if u.ViewMode != appstate.ViewServices || u.Nav.ServiceID == "" {
		return ""
	}
	for _, s := range state.Registry.Servers {
		if s.ID == u.Nav.ServiceID {
			return s.Name
		}
	}
	return ""
}

func (u *DesktopUI) renderMainWorkspace(c *ui.Context, bar ui.TitleBar) {
	ui.Column(c).Grow(1).MinWidth(0).FillHeight().Background(theme.SailBgCanvas).Children(func() {
		u.renderTopBar(c, bar)

		// Main scrollable page viewport with generous breathing room.
		scroll := u.ScrollState(u.ViewMode)
		if id := u.ActiveServiceID(); u.ViewMode == appstate.ViewServices && id != "" {
			if id != u.scrolledServiceID {
				u.detailScroll = ui.ScrollState{}
				u.scrolledServiceID = id
			}
			scroll = &u.detailScroll
		} else {
			u.scrolledServiceID = ""
		}
		gap := float32(24)
		if u.ViewMode == appstate.ViewServices {
			gap = 14
		}
		ui.Scroll(c.Key("main-scroll-"+string(u.ViewMode)+"-"+u.ActiveServiceID())).
			TrackScroll(scroll).
			Grow(1).
			FillWidth().
			Padding(28, 32).
			Children(func() {
				ui.Column(c).FillWidth().MaxWidth(1200).Gap(gap).Children(func() {
					u.renderActivePage(c)
				})
			})
		if u.ViewMode == appstate.ViewServices {
			u.services.RenderConfigSaveBar(c)
		}
	})
}

func (u *DesktopUI) renderTopBar(c *ui.Context, bar ui.TitleBar) {
	state := u.State
	topH := bar.Height
	if topH < 50 {
		topH = 50
	}
	activeServerName := u.activeBreadcrumbServerName(state)

	// Top Breadcrumb & Status Bar (draggable in empty spaces).
	ui.Row(c).
		FillWidth().
		Height(topH).
		Padding(0, max(32, bar.Right+12), 0, 32).
		Gap(12).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Background(theme.SailBgCanvas).
		BorderWidth(0, 0, 1, 0).
		BorderColor(theme.SailDivider).
		DragWindow().
		Children(func() {
			u.renderBreadcrumbs(c, activeServerName)
			u.renderQuickSearchTrigger(c)
		})
}

func (u *DesktopUI) renderBreadcrumbs(c *ui.Context, activeServerName string) {
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		if activeServerName == "" {
			ui.Text(c, viewTitle(u.ViewMode)).FontSize(13).FontWeight(500).TextColor(theme.SailInkMuted).SingleLine()
			return
		}
		svcLink := ui.ButtonBase(c.Key("bc-services")).Padding(2, 4).Radius(4).Cursor(ui.CursorPointer)
		if svcLink.Hovered() {
			svcLink.Background(theme.SailBgHover)
		}
		svcLink.Children(func() {
			ui.Text(c, i18n.T("app.topbar.services")).FontSize(13).TextColor(theme.SailInkMuted).SingleLine()
		})
		if svcLink.Clicked() {
			u.ClearActiveService()
			u.services.ServicesState().Subtab = 0
		}
		ui.Text(c, "/").FontSize(13).TextColor(theme.SailInkFaint)
		ui.Text(c, activeServerName).FontSize(13).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
	})
}

func (u *DesktopUI) renderQuickSearchTrigger(c *ui.Context) {
	button := ui.ButtonBase(c.Key("quick-search-trigger")).Height(28).Padding(0, 10).Gap(8).Radius(6).
		AlignItems(ui.Center).Background(theme.SailBgSubtle).Border(1, theme.SailBorder).Cursor(ui.CursorPointer)
	ink := theme.SailInkMuted
	if button.Hovered() {
		button.Background(theme.SailBgHover)
		ink = theme.SailInkStrong
	}
	button.Children(func() {
		ui.Icon(c, iconQuickSearch).Size(13, 13).TextColor(ink).Shrink(0)
		ui.Text(c, i18n.T("services.search.trigger")).FontSize(12).TextColor(ink).SingleLine()
		ui.Text(c, "⌘K").Font("monospace").FontSize(11).TextColor(theme.SailInkFaint)
	})
	if button.Clicked() {
		u.openQuickSearch()
	}
}

func (u *DesktopUI) renderActivePage(c *ui.Context) {
	switch u.ViewMode {
	case appstate.ViewOverview:
		u.overview.RenderOverview(c)
	case appstate.ViewServices:
		u.services.RenderServices(c)
	case appstate.ViewRepos:
		u.repos.RenderRepos(c)
	case appstate.ViewPlayground:
		u.playground.RenderPlayground(c)
	case appstate.ViewTraces:
		u.traces.RenderTraces(c)
	case appstate.ViewLogs:
		u.logs.RenderLogs(c)
	case appstate.ViewClients:
		u.Clients.RenderClients(c)
	case appstate.ViewSettings:
		u.settings.RenderSettings(c)
	default:
		u.overview.RenderOverview(c)
	}
}
