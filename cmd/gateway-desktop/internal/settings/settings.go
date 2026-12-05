// Package settings renders the desktop settings page: routing model
// profiles, appearance and startup, the local gateway's addresses, and
// version and updates.
package settings

import (
	"fmt"
	"runtime"
	"strings"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

const (
	tabModel = iota
	tabGeneral
	tabGateway
	tabAbout
)

// contentWidth keeps label/control rows readable on wide windows.
const contentWidth = 760

type Page struct {
	*appstate.Core

	tab   int
	model modelState

	// OS-backed values are read once per tab visit, not every frame.
	osLoaded    bool
	openAtLogin bool
	autoUpdate  bool
}

func (u *Page) loadOSValues() {
	if u.osLoaded || u.Platform == nil {
		return
	}
	u.osLoaded = true
	u.openAtLogin = u.Platform.OpenAtLogin()
	if u.Platform.UpdatesSupported() {
		u.autoUpdate = u.Platform.AutomaticUpdateChecks()
	}
}

// RenderSettings draws the page for the active tab.
func (u *Page) RenderSettings(c *ui.Context) {
	ui.Column(c).FillWidth().MaxWidth(contentWidth).Gap(24).Children(func() {
		theme.SailSectionHeader(c, i18n.T("settings.title"), "", nil)
		prev := u.tab
		ui.Row(c).FillWidth().Children(func() {
			theme.SailSegmented(c.Key("settings-tab"), &u.tab,
				i18n.T("settings.tab.model"),
				i18n.T("settings.tab.general"),
				i18n.T("settings.tab.gateway"),
				i18n.T("settings.tab.about"),
			)
		})
		if u.tab != prev {
			u.osLoaded = false
		}
		u.loadOSValues()
		switch u.tab {
		case tabGeneral:
			u.renderGeneral(c)
		case tabGateway:
			u.renderGateway(c)
		case tabAbout:
			u.renderAbout(c)
		default:
			u.renderModel(c)
		}
	})
	u.renderProfileDialog(c)
}

// ModelNeedsAttention reports whether the sidebar should flag settings:
// no routing model, or a key that will not survive a restart.
func ModelNeedsAttention(core *appstate.Core) bool {
	if core.State == nil {
		return false
	}
	if len(core.State.Profiles) == 0 {
		return true
	}
	return !core.State.CredentialsPersistent && anyKeyConfigured(core)
}

func anyKeyConfigured(core *appstate.Core) bool {
	for _, p := range core.State.Profiles {
		if p.KeyConfigured {
			return true
		}
	}
	return false
}

// group draws an optional section title over a hairline-divided card.
func group(c *ui.Context, title string, right func(), rows func()) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		if title != "" || right != nil {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
				if right != nil {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(right)
				}
			})
		}
		theme.SailFlushCard(c, rows)
	})
}

// row draws one label/control line; every row but the first gets a hairline.
func row(c *ui.Context, first bool, label, hint string, right func()) {
	r := ui.Row(c).FillWidth().MinHeight(52).Padding(10, 16).Gap(16).AlignItems(ui.Center)
	if !first {
		r.BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider)
	}
	r.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, label).FontSize(13).TextColor(theme.SailInkStrong).SingleLine()
			if hint != "" {
				ui.Text(c, hint).FontSize(12).TextColor(theme.SailInkMuted)
			}
		})
		if right != nil {
			ui.Row(c).Shrink(0).MaxWidthPercent(60).Gap(8).AlignItems(ui.Center).Children(right)
		}
	})
}

func monoValue(c *ui.Context, value string) {
	ui.Text(c, value).Font("monospace").FontSize(12).TextColor(theme.SailInkBody).SingleLine().Selectable().Tooltip(value)
}

func themeIndex(src appstate.ThemeSource) int {
	switch src {
	case appstate.ThemeLight:
		return 1
	case appstate.ThemeDark:
		return 2
	default:
		return 0
	}
}

var themeByIndex = []appstate.ThemeSource{appstate.ThemeSystem, appstate.ThemeLight, appstate.ThemeDark}

func (u *Page) renderGeneral(c *ui.Context) {
	group(c, i18n.T("settings.general.appearance"), nil, func() {
		row(c, true, i18n.T("settings.general.theme"), "", func() {
			idx := themeIndex(u.ThemeSource())
			if theme.SailSegmented(c.Key("settings-theme"), &idx,
				i18n.T("settings.general.theme_system"),
				i18n.T("settings.general.theme_light"),
				i18n.T("settings.general.theme_dark"),
			).Changed() {
				u.SetThemeSource(themeByIndex[idx])
			}
		})
		row(c, false, i18n.T("settings.general.language"), "", func() {
			idx := 0
			if i18n.Current() == i18n.LangEN {
				idx = 1
			}
			if theme.SailSegmented(c.Key("settings-lang"), &idx, i18n.T("settings.general.lang_zh"), i18n.T("settings.general.lang_en")).Changed() {
				lang := i18n.LangZH
				if idx == 1 {
					lang = i18n.LangEN
				}
				u.SetLanguage(lang)
			}
		})
	})

	if u.Platform == nil {
		return
	}
	group(c, i18n.T("settings.general.startup"), nil, func() {
		row(c, true, i18n.T("settings.general.open_at_login"), "", func() {
			on := u.openAtLogin
			if ui.Switch(c.Key("settings-open-at-login"), &on).Label(i18n.T("settings.general.open_at_login")).Changed() {
				if err := u.Platform.SetOpenAtLogin(on); err != nil {
					u.Notify(i18n.T("settings.general.open_at_login_failed", err.Error()))
				}
				u.openAtLogin = u.Platform.OpenAtLogin()
			}
		})
	})
}

func (u *Page) mcpURL() string {
	if u.State != nil && u.State.MCPURL != "" {
		return u.State.MCPURL
	}
	if u.Runtime != nil {
		return u.Runtime.MCPURL
	}
	return ""
}

func (u *Page) renderGateway(c *ui.Context) {
	var listen, dataDir string
	if u.Runtime != nil {
		listen, dataDir = u.Runtime.ListenAddr, u.Runtime.DataDir
	}
	mcp := u.mcpURL()
	group(c, i18n.T("settings.gateway.section"), nil, func() {
		row(c, true, i18n.T("settings.gateway.mcp_url"), "", func() {
			monoValue(c, mcp)
			if theme.SailSmallButton(c.Key("settings-copy-mcp"), i18n.T("settings.gateway.copy")).Clicked() {
				c.WriteClipboard(mcp)
				u.Notify(i18n.T("app.toast.mcp_endpoint_copied"))
			}
		})
		if listen != "" {
			row(c, false, i18n.T("settings.gateway.listen"), i18n.T("settings.gateway.listen_hint"), func() {
				monoValue(c, listen)
			})
		}
		if dataDir != "" {
			row(c, false, i18n.T("settings.gateway.data_dir"), i18n.T("settings.gateway.data_dir_hint"), func() {
				monoValue(c, dataDir)
				if u.Platform != nil && theme.SailSmallButton(c.Key("settings-reveal-data"), i18n.T("settings.gateway.reveal")).Clicked() {
					u.Platform.ShowInFolder(dataDir)
				}
			})
		}
		row(c, false, i18n.T("settings.gateway.cli"), "", func() {
			monoValue(c, buildinfo.Current().CLI)
		})
	})
}

func (u *Page) renderAbout(c *ui.Context) {
	id := buildinfo.Current()
	updates := u.Platform != nil && u.Platform.UpdatesSupported()
	group(c, "", nil, func() {
		row(c, true, id.Name, i18n.T("settings.about.version", id.Version, buildinfo.PluginVersion()), func() {
			tone := theme.ToneNeutral
			if id.Channel == "dev" {
				tone = theme.ToneInfo
			}
			theme.SailBadge(c, channelLabel(id.Channel), tone)
		})
		hint := ""
		if !updates {
			hint = i18n.T("settings.about.auto_update_dev")
		}
		row(c, false, i18n.T("settings.about.auto_update"), hint, func() {
			if !updates {
				return
			}
			if theme.SailSmallButton(c.Key("settings-check-update"), i18n.T("settings.about.check_update")).Clicked() {
				u.Platform.CheckForUpdates()
			}
			if ui.Switch(c.Key("settings-auto-update"), &u.autoUpdate).Label(i18n.T("settings.about.auto_update")).Changed() {
				u.Platform.SetAutomaticUpdateChecks(u.autoUpdate)
			}
		})
		row(c, false, i18n.T("settings.about.diagnostics"), i18n.T("settings.about.diagnostics_hint"), func() {
			if theme.SailSmallButton(c.Key("settings-copy-diag"), i18n.T("settings.about.copy")).Clicked() {
				c.WriteClipboard(u.diagnostics())
				u.Notify(i18n.T("settings.about.diagnostics_copied"))
			}
		})
	})
}

func channelLabel(channel string) string {
	if channel == "dev" {
		return "Dev"
	}
	return "Stable"
}

// diagnostics is a plain-text support summary. It must never carry
// credentials, model endpoints or upstream URLs.
func (u *Page) diagnostics() string {
	id := buildinfo.Current()
	lines := []string{
		fmt.Sprintf("%s %s (%s)", id.Name, id.Version, channelLabel(id.Channel)),
		"plugin " + buildinfo.PluginVersion(),
		"os " + runtime.GOOS + "/" + runtime.GOARCH,
		"mcp " + u.mcpURL(),
	}
	if u.Runtime != nil {
		lines = append(lines, "listen "+u.Runtime.ListenAddr)
	}
	if u.State != nil {
		services, enabled := 0, 0
		for _, s := range u.State.Registry.Servers {
			if s.Demo {
				continue
			}
			services++
			if s.Enabled {
				enabled++
			}
		}
		lines = append(lines,
			fmt.Sprintf("services %d (%d enabled)", services, enabled),
			fmt.Sprintf("tools %d enabled", u.State.Setup.EnabledTools),
			fmt.Sprintf("model profiles %d, configured %t, ready %t", len(u.State.Profiles), u.State.Setup.ModelConfigured, u.State.Setup.ModelReady),
			fmt.Sprintf("credentials persistent %t", u.State.CredentialsPersistent),
		)
	}
	return strings.Join(lines, "\n")
}
