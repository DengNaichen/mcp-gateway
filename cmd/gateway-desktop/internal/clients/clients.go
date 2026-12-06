package clients

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/clientconfig"
	"github.com/DengNaichen/mcp-gateway/internal/clientplugin"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

type Page struct {
	*appstate.Core
}

var openConfigLocation = appstate.RevealClientConfig

func (u *Page) checkClientPluginUpdates() {
	u.RunClientAction(true, func(string) error {
		lastSuccess, err := u.ClientPlugins.CheckUpdates(context.Background())
		if err != nil && !lastSuccess.IsZero() {
			return errors.New(i18n.T("ops.plugin-check-failed-last-success", err.Error(), lastSuccess.Local().Format(time.DateTime)))
		}
		return err
	}, "")
}

// changeClientConfig is shared by native actions and the local verification socket.
func (u *Page) ChangeClientConfig(id, action, endpoint string) error {
	if u.ClientConfigs == nil {
		return errors.New(i18n.T("ops.read-user-config-dir-failed"))
	}
	switch action {
	case "write":
		return u.ClientConfigs.Write(id, endpoint)
	case "update":
		return u.ClientConfigs.Update(id, endpoint)
	case "revoke":
		return u.ClientConfigs.Revoke(id)
	default:
		return errors.New(i18n.T("ops.unknown-config-action"))
	}
}

// changeClientPlugin is shared by native actions and the local verification socket.
func (u *Page) ChangeClientPlugin(id, action, endpoint string) error {
	if u.ClientPlugins == nil {
		return errors.New(i18n.T("ops.read-plugin-status-failed"))
	}
	switch action {
	case "install":
		return u.ClientPlugins.Install(id, endpoint)
	case "update":
		return u.ClientPlugins.Update(id, endpoint)
	case "remove":
		return u.ClientPlugins.Remove(id)
	default:
		return errors.New(i18n.T("ops.unknown-plugin-action"))
	}
}

func clientConfigSuccessToast(action string) string {
	switch action {
	case "write":
		return i18n.T("ops.config-written")
	case "update":
		return i18n.T("ops.config-updated")
	default:
		return i18n.T("ops.config-revoked")
	}
}

func clientPluginSuccessToast(action string) string {
	switch action {
	case "install":
		return i18n.T("ops.plugin-installed")
	case "update":
		return i18n.T("ops.plugin-updated")
	default:
		return i18n.T("ops.plugin-removed")
	}
}

func (u *Page) runClientConfig(id, action string) {
	u.RunClientAction(false, func(endpoint string) error {
		return u.ChangeClientConfig(id, action, endpoint)
	}, clientConfigSuccessToast(action))
}

func (u *Page) runClientPlugin(id, action string) {
	u.RunClientAction(true, func(endpoint string) error {
		return u.ChangeClientPlugin(id, action, endpoint)
	}, clientPluginSuccessToast(action))
}

func (u *Page) RenderClients(c *ui.Context) {
	// Client state labels are localized when the rows are built, so rebuild the
	// cached rows when the active language changed under them.
	if appstate.StaleClientStatusLang() && !u.ClientsBusy && !u.PluginsBusy {
		u.RefreshClientConfigs()
	}
	st := u.ClientsState()
	u.RenderHookSnippetModal(c)
	u.renderClientVerifyModal(c, st)
	u.renderGeminiGuide(c, st)

	note := ""
	installedCount := st.InstalledPluginCount()
	busy := st.IsBusy()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Row(c).Gap(12).AlignItems(ui.Baseline).Children(func() {
				ui.Text(c, i18n.T("ops.clients-title")).FontSize(21).Bold().LetterSpacing(-0.2).TextColor(theme.SailInkStrong)
				if u.ClientPlugins != nil && len(st.PluginStatuses) > 0 {
					ui.Text(c, i18n.T("ops.plugins-installed-count", installedCount, len(st.PluginStatuses))).
						FontSize(12).
						TextColor(theme.SailInkMuted).
						FontFeatures("tnum").
						SingleLine()
				}
			})
			if note != "" {
				ui.Text(c, note).FontSize(12.5).TextColor(theme.SailInkMuted)
			}
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, buildinfo.Current().Slug+" · "+u.ClientEndpoint()).Font("monospace").FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
			switch {
			case u.ClientPlugins != nil && u.ClientPlugins.SupportsReleaseUpdates():
				if theme.SailSmallButton(c.Key("clients-check-updates"), i18n.T("ops.check-plugin-updates")).Disabled(busy).Clicked() {
					u.checkClientPluginUpdates()
				}
			case theme.SailSmallButton(c.Key("clients-refresh"), i18n.T("ops.refresh-status")).Disabled(busy).Clicked():
				u.RefreshClientConfigs()
			}
		})
	})
	if st.PluginError != "" {
		theme.SailAlertBox(c, theme.ToneDanger, i18n.T("ops.plugin-action-failed"), st.PluginError)
	}
	if st.ClientConfigError != "" {
		theme.SailAlertBox(c, theme.ToneDanger, i18n.T("ops.config-action-failed"), st.ClientConfigError)
	}

	theme.SailFlushCard(c.Key("client-list"), func() {
		if u.ClientPlugins != nil {
			legacyMap := make(map[string]clientconfig.Status, len(st.ClientStatuses))
			for _, cfg := range st.ClientStatuses {
				legacyMap[cfg.ID] = cfg
			}
			for i, row := range st.PluginStatuses {
				legacy, hasLegacy := legacyMap[row.ID]
				u.renderPluginRow(c.Key("client-"+row.ID), st, row, legacy, hasLegacy, i > 0)
			}
		} else {
			for i, row := range st.ClientStatuses {
				u.renderClientRow(c.Key("client-"+row.ID), row, i > 0)
			}
		}
		if runtime.GOOS == "darwin" {
			u.renderGeminiRow(c.Key("client-gemini"), st)
		}
	})

	u.RenderClientCLI(c, st)
}

func (u *Page) renderClientRowIdentity(c *ui.Context, id, name, path string, extra func()) {
	ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
		if icon, ok := theme.ClientIcon(id); ok {
			ui.Image(c, icon).Size(26, 26).TextColor(theme.SailInkStrong)
		}
		ui.Text(c, name).FontSize(14).Bold().TextColor(theme.SailInkStrong).SingleLine()
		reveal := ui.ButtonBase(c.Key("reveal-path")).Size(28, 28).Radius(6).Center().Cursor(ui.CursorPointer).
			Label(i18n.T("ops.open-config-location-for", name)).Tooltip(path)
		if reveal.Hovered() {
			reveal.Background(theme.SailBgMuted)
		}
		reveal.Children(func() { ui.Icon(c, theme.ClientPathArrow).Size(17, 17).TextColor(theme.SailInkMuted) })
		if reveal.Clicked() {
			u.RunAsync(func() error { return openConfigLocation(path) })
		}
		if extra != nil {
			extra()
		}
	})
}

func renderMoreOverflowMenu(c *ui.Context, label string, disabled bool, build func(menu *ui.Menu)) {
	more := ui.ButtonBase(c.Key("more")).Size(28, 28).Radius(6).Center().Label(label).Disabled(disabled)
	if more.Hovered() {
		more.Background(theme.SailBgMuted)
	}
	more.Children(func() { ui.Text(c, "⋯").FontSize(18).TextColor(theme.SailInkMuted) })
	more.PopoverMenuButton(build)
}

func (u *Page) renderPluginRow(c *ui.Context, st *appstate.ClientsPageState, row clientplugin.Status, legacy clientconfig.Status, hasLegacy, divider bool) {
	line := ui.Row(c).FillWidth().Padding(14, 18).Gap(12).AlignItems(ui.Center).Justify(ui.SpaceBetween)
	if divider {
		line.BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider)
	}
	busy := st.IsBusy()
	fullDetail := buildPluginTooltip(row)

	line.Children(func() {
		u.renderClientRowIdentity(c, row.ID, row.Name, row.Path, func() {
			if sub, warnTone := pluginRowSubtitle(row); sub != "" {
				col := theme.SailInkMuted
				if warnTone {
					col = theme.SailWarningInk
				}
				txt := ui.Text(c, sub).FontSize(12).TextColor(col).SingleLine()
				if fullDetail != "" {
					txt.Tooltip(fullDetail)
				}
			}
		})

		ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
			u.renderPluginPrimaryAction(c, st, row, busy, fullDetail)
			renderMoreOverflowMenu(c, i18n.T("ops.more-actions-for", row.Name), busy, func(menu *ui.Menu) {
				u.populatePluginOverflowMenu(c, menu, row, legacy, hasLegacy)
			})
		})
	})
}

func (u *Page) populatePluginOverflowMenu(c *ui.Context, menu *ui.Menu, row clientplugin.Status, legacy clientconfig.Status, hasLegacy bool) {
	if menu.Item(i18n.T("ops.copy-verify-prompt")).Chosen() {
		c.WriteClipboard(u.ClientPlugins.VerificationPrompt(row.ID, u.ClientEndpoint()))
		u.Notify(i18n.T("ops.copied-verify-prompt-for", row.Name))
	}
	if menu.Item(i18n.T("ops.view-hook-config")).Chosen() {
		u.OpenHookSnippetModal(row.ID)
	}
	if hasLegacy {
		switch {
		case legacy.CanUpdate:
			if menu.Item(i18n.T("ops.update-mcp-config")).Chosen() {
				u.runClientConfig(row.ID, "update")
			}
		case legacy.CanWrite:
			if menu.Item(i18n.T("ops.write-mcp-config")).Chosen() {
				u.runClientConfig(row.ID, "write")
			}
		case legacy.CanRevoke:
			if menu.Item(i18n.T("ops.revoke-mcp-config")).Chosen() {
				u.runClientConfig(row.ID, "revoke")
			}
		}
	}
	if row.CanRemove {
		if menu.Item(i18n.T("ops.remove-plugin")).Chosen() {
			u.runClientPlugin(row.ID, "remove")
		}
	}
}

func (u *Page) renderPluginPrimaryAction(c *ui.Context, st *appstate.ClientsPageState, row clientplugin.Status, busy bool, fullDetail string) {
	switch {
	case row.CanUpdate:
		btn := theme.SailSmallPrimaryButton(c.Key("update-plugin"), i18n.T("ops.update-plugin")).
			Background(ui.Hex("#b45309")).TextColor(ui.Hex("#ffffff")).
			Label(i18n.T("ops.update-plugin-for", row.Name)).
			Disabled(busy)
		if btn.Pressed() {
			btn.Background(ui.Hex("#78350f"))
		} else if btn.Hovered() {
			btn.Background(ui.Hex("#92400e"))
		}
		if fullDetail != "" {
			btn.Tooltip(fullDetail)
		}
		if btn.Clicked() {
			u.runClientPlugin(row.ID, "update")
		}
	case row.CanInstall && row.HasLegacyMCP:
		btn := theme.SailSmallPrimaryButton(c.Key("upgrade-plugin"), i18n.T("ops.upgrade-to-plugin")).
			Label(i18n.T("ops.upgrade-to-plugin-for", row.Name)).
			Disabled(busy)
		if fullDetail != "" {
			btn.Tooltip(fullDetail)
		}
		if btn.Clicked() {
			u.runClientPlugin(row.ID, "install")
		}
	case row.CanInstall:
		btn := theme.SailSmallPrimaryButton(c.Key("install-plugin"), i18n.T("ops.install-plugin")).
			Label(i18n.T("ops.install-plugin-for", row.Name)).
			Disabled(busy)
		if fullDetail != "" {
			btn.Tooltip(fullDetail)
		}
		if btn.Clicked() {
			u.runClientPlugin(row.ID, "install")
		}
	case row.State == i18n.T("client.state.installed"):
		tip := i18n.T("ops.verify-tip")
		if fullDetail != "" {
			tip = fullDetail + "\n" + tip
		}
		btn := theme.SailSmallButton(c.Key("verified-btn"), i18n.T("ops.installed-check")).
			Label(i18n.T("ops.installed-check-for", row.Name)).
			Tooltip(tip)
		if btn.Clicked() && u.ClientPlugins != nil {
			st.VerifyClientID = row.ID
			st.ShowVerifyModal = true
		}
	case !row.CLIAvailable && (row.State == i18n.T("client.state.not-installed") || row.State == i18n.T("client.state.upgradable")):
		label := i18n.T("ops.install-plugin")
		if row.HasLegacyMCP {
			label = i18n.T("ops.upgrade-to-plugin")
		}
		btn := theme.SailSmallButton(c.Key("install-disabled"), label).Label(row.Name + " " + label).Disabled(true)
		if fullDetail != "" {
			btn.Tooltip(fullDetail)
		}
	default:
		if theme.SailSmallButton(c.Key("inspect"), i18n.T("ops.inspect-config")).Label(i18n.T("ops.inspect-config-for", row.Name)).Tooltip(fullDetail).Disabled(busy).Clicked() {
			u.PluginError = i18n.T("ops.client-error-detail", row.Name, row.Detail)
			u.RunAsync(func() error { return openConfigLocation(row.Path) })
		}
	}
}

func (u *Page) renderClientVerifyModal(c *ui.Context, st *appstate.ClientsPageState) {
	if !st.ShowVerifyModal || u.ClientPlugins == nil || st.VerifyClientID == "" {
		return
	}
	clientName := appstate.AgentDisplayName(st.VerifyClientID)
	promptText := u.ClientPlugins.VerificationPrompt(st.VerifyClientID, u.ClientEndpoint())

	ui.DialogBase(c.Key("client-verify-dialog"), &st.ShowVerifyModal, func(backdrop, panel ui.Element) {
		backdrop.Background(theme.SailModalBackdrop).Padding(24)
		panel.Width(560).
			MaxWidthPercent(94)
		theme.ApplyModalSurface(panel).Clip()

		ui.Row(c).
			FillWidth().
			Padding(16, 20).
			BorderWidth(0, 0, 1, 0).
			BorderColor(theme.SailDivider).
			AlignItems(ui.Center).
			Justify(ui.SpaceBetween).
			Children(func() {
				ui.Text(c, i18n.T("ops.verify-prompt-title", clientName)).FontSize(15).Bold().TextColor(theme.SailInkStrong)
				if theme.SailSmallButton(c.Key("verify-modal-close"), i18n.T("ops.close")).Clicked() {
					st.ShowVerifyModal = false
				}
			})

		ui.Column(c).FillWidth().Padding(18, 20).Gap(12).Children(func() {
			ui.Text(c, i18n.T("ops.verify-prompt-body")).
				FontSize(12.5).
				LineHeight(1.5).
				TextColor(theme.SailInkMuted)

			theme.SailCodeBlock(c, "VERIFICATION PROMPT", promptText, func() {
				u.Notify(i18n.T("ops.copied-verify-prompt-for", clientName))
			})

			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.End).Gap(8).Children(func() {
				if theme.SailButton(c.Key("verify-modal-cancel"), i18n.T("ops.close")).Clicked() {
					st.ShowVerifyModal = false
				}
				if theme.SailPrimaryButton(c.Key("verify-modal-copy-close"), i18n.T("ops.copy-and-close")).Clicked() {
					c.WriteClipboard(promptText)
					u.Notify(i18n.T("ops.copied-verify-prompt-for", clientName))
					st.ShowVerifyModal = false
				}
			})
		})
	})
}

func pluginRowSubtitle(row clientplugin.Status) (string, bool) {
	if row.AvailableVersion != "" {
		return i18n.T("ops.plugin-update-available", row.AvailableVersion), false
	}
	switch row.State {
	case i18n.T("client.state.existing-plugin"), i18n.T("client.state.config-changed"), i18n.T("client.state.config-error"), i18n.T("client.state.record-error"):
		return row.State, true
	case i18n.T("client.state.upgradable"):
		if !row.CLIAvailable {
			return i18n.T("ops.legacy-mcp-no-cli"), true
		}
		return i18n.T("ops.legacy-global-mcp"), true
	case i18n.T("client.state.not-installed"):
		if !row.CLIAvailable {
			return i18n.T("ops.cli-not-detected"), false
		}
		return "", false
	case i18n.T("client.state.update-required"), i18n.T("client.state.disabled"):
		return row.State, true
	case i18n.T("client.state.installed"):
		ver := ""
		if row.InstalledVersion != "" {
			ver = "v" + row.InstalledVersion
		}
		if len(row.Warnings) > 0 {
			if ver != "" {
				return ver + " · " + row.Warnings[0], true
			}
			return row.Warnings[0], true
		}
		return ver, false
	default:
		return "", false
	}
}

func buildPluginTooltip(row clientplugin.Status) string {
	var parts []string
	if row.Detail != "" {
		parts = append(parts, row.Detail)
	}
	parts = append(parts, row.Warnings...)
	return strings.Join(parts, "\n")
}

func (u *Page) renderClientRow(c *ui.Context, row clientconfig.Status, divider bool) {
	line := ui.Row(c).FillWidth().Padding(14, 18).Gap(12).AlignItems(ui.Center).Justify(ui.SpaceBetween)
	if divider {
		line.BorderWidth(1, 0, 0, 0).BorderColor(theme.SailBorder)
	}
	line.Children(func() {
		u.renderClientRowIdentity(c, row.ID, row.Name, row.Path, nil)
		ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
			if theme.SailSmallButton(c.Key("hook-snippet"), i18n.T("ops.hook-config")).
				Label(i18n.T("ops.hook-config-for", row.Name)).
				Tooltip(i18n.T("ops.view-copy-hook-snippet-for", row.Name)).
				Clicked() {
				u.OpenHookSnippetModal(row.ID)
			}
			switch {
			case row.CanUpdate:
				if theme.SailSmallButton(c.Key("update"), i18n.T("ops.update-config")).Disabled(u.ClientsBusy).Clicked() {
					u.runClientConfig(row.ID, "update")
				}
			case row.CanWrite:
				if theme.SailSmallButton(c.Key("write"), i18n.T("ops.write-config")).Disabled(u.ClientsBusy).Clicked() {
					u.runClientConfig(row.ID, "write")
				}
			case row.CanRevoke:
				ui.Text(c, i18n.T("ops.configured-check")).FontSize(12).TextColor(theme.SailInkMuted).Tooltip(i18n.T("ops.config-up-to-date"))
			default:
				if theme.SailSmallButton(c.Key("inspect"), i18n.T("ops.inspect-config")).Tooltip(row.Detail).Disabled(u.ClientsBusy).Clicked() {
					u.ClientConfigError = i18n.T("ops.client-error-detail", row.Name, row.Detail)
					u.RunAsync(func() error { return appstate.RevealClientConfig(row.Path) })
				}
			}
			if row.CanRevoke {
				renderMoreOverflowMenu(c, i18n.T("ops.more-actions-for", row.Name), u.ClientsBusy, func(menu *ui.Menu) {
					if menu.Item(i18n.T("ops.view-hook-config")).Chosen() {
						u.OpenHookSnippetModal(row.ID)
					}
					if menu.Item(i18n.T("ops.revoke-config")).Chosen() {
						u.runClientConfig(row.ID, "revoke")
					}
				})
			}
		})
	})
}
