package services

import (
	"context"
	"strings"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/telemetry"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

func (u *Page) renderServiceConnectionTab(c *ui.Context, st *ServicesPageState, server apitypes.Server) {
	if st.connHydratedID != server.ID {
		st.HydrateConnForm(server)
	}
	u.RenderServerCredentials(c, st, server)
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		sectionLabel(c, i18n.T("services.conn.sync_title"))
		theme.SailFlushCard(c, func() {
			u.renderServiceConnectionForm(c, st, server)
		})
	})
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		caret := "▸"
		if st.connAdvanced {
			caret = "▾"
		}
		toggle := ui.ButtonBase(c.Key("conn-advanced")).
			FillWidth().
			Padding(11, 14).
			Radius(8).
			Background(theme.SailBgSubtle).
			Border(1, theme.SailBorder).
			AlignItems(ui.Center).
			Justify(ui.SpaceBetween).
			Cursor(ui.CursorPointer)
		ink := theme.SailInkMuted
		if toggle.Hovered() {
			toggle.Background(theme.SailBgHover)
			ink = theme.SailInkStrong
		}
		toggle.Children(func() {
			ui.Text(c, i18n.T("services.conn.advanced_summary")).FontSize(13).FontWeight(500).TextColor(ink)
			ui.Text(c, caret).FontSize(13).TextColor(ink).Shrink(0)
		})
		if toggle.Clicked() {
			st.connAdvanced = !st.connAdvanced
		}
		if st.connAdvanced {
			theme.SailFlushCard(c, func() {
				u.renderConnectionAdvanced(c, st, server)
			})
		}
	})
	if st.connError != "" {
		theme.SailAlertBox(c, theme.ToneDanger, i18n.T("services.conn.error_title"), st.connError)
	}
	if st.pendingTargetChange(server) {
		theme.SailAlertBox(c, theme.ToneWarning, i18n.T("services.conn.target_change_title"), i18n.T("services.conn.target_change_body"))
	}
}

// pendingTargetChange reports whether saving the edited connection would
// change the server's upstream target, so the user sees before saving that
// the gateway clears its saved credentials and OAuth session.
func (st *ServicesPageState) pendingTargetChange(server apitypes.Server) bool {

	edited, err := st.BuildServerFromConnForm(server)
	return err == nil && apiclient.UpstreamTargetChanged(server, edited)
}

// savedMessage appends the credentials a save cleared to its toast.
func savedMessage(msg string, saved apitypes.SavedServer) string {
	if len(saved.ClearedCredentials) == 0 && !saved.OAuthCleared {
		return msg
	}
	names := strings.Join(saved.ClearedCredentials, ", ")
	if saved.OAuthCleared {
		names = strings.TrimPrefix(names+", OAuth", ", ")
	}
	return i18n.T("services.toast.credentials_cleared", msg, names)
}

func sectionLabel(c *ui.Context, label string) {
	ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(theme.SailInkMuted)
}

func configLabel(c *ui.Context, label string) {
	ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(theme.SailInkStrong)
}

func configSwitchRow(c *ui.Context, label, hint string, value *bool, disabled bool, divider bool) {
	row := ui.Row(c).FillWidth().Padding(13, 16).Gap(16).AlignItems(ui.Center).Justify(ui.SpaceBetween)
	if divider {
		row.BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider)
	}
	row.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(theme.SailInkStrong)
			if hint != "" {
				ui.Text(c, hint).FontSize(12).TextColor(theme.SailInkMuted)
			}
		})
		ui.Switch(c, value).Label(label).Disabled(disabled)
	})
}

func dangerGhostButton(c *ui.Context, label string, disabled bool) ui.Element {
	btn := ui.ButtonBase(c).
		Height(theme.SailControlHeightSm).
		Padding(0, 10).
		Radius(6).
		AlignItems(ui.Center).
		Disabled(disabled)
	if !disabled {
		btn.Cursor(ui.CursorPointer)
		if btn.Hovered() {
			btn.Background(theme.SailDangerBg)
		}
	}
	ink := theme.SailDangerInk
	if disabled {
		ink = theme.SailInkFaint
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(ink).SingleLine()
	})
	return btn
}

func (u *Page) renderServiceConnectionForm(c *ui.Context, st *ServicesPageState, server apitypes.Server) {
	formDisabled := st.connBusy
	remote := !appstate.ServerIsCLI(server) && server.Transport != "stdio"
	ui.Column(c).FillWidth().Padding(13, 16).Gap(6).Children(func() {
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			nameCol := ui.Column(c).MinWidth(0).Gap(6)
			if remote {
				nameCol.Width(220).Shrink(0)
			} else {
				nameCol.Grow(1)
			}
			nameCol.Children(func() {
				configLabel(c, i18n.T("services.field.display_name"))
				ui.TextInput(c.Key("conn-name-"+server.ID), &st.ConnName).FillWidth().Disabled(formDisabled)
			})
			if remote {
				ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
					configLabel(c, "Endpoint URL")
					ui.TextInput(c.Key("conn-ep-"+server.ID), &st.ConnEndpoint).
						Font("monospace").FillWidth().Disabled(formDisabled)
				})
			}
		})
	})
	ui.Column(c).FillWidth().Padding(13, 16).Gap(6).BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider).Children(func() {
		configLabel(c, i18n.T("services.field.description"))
		ui.TextArea(c.Key("conn-desc-"+server.ID), &st.connDesc).Height(58).FillWidth().Disabled(formDisabled)
	})
	switch {
	case appstate.ServerIsCLI(server):
		ui.Column(c).FillWidth().Padding(13, 16).BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider).Children(func() {
			u.renderServiceConnectionCLIFields(c, server)
		})
	case server.Transport == "stdio":
		renderServiceConnectionStdioFields(c, st, server.ID)
	case server.Kind == "mcp":
		configSwitchRow(c.Key("conn-oauth-"+server.ID), i18n.T("services.conn.oauth_checkbox"), "", &st.connOAuth, formDisabled, true)
	}
	if server.Kind == "mcp" {
		configSwitchRow(c.Key("conn-auto-sync-"+server.ID), i18n.T("services.conn.auto_sync"), i18n.T("services.conn.auto_sync_hint"), &st.connAutoSync, formDisabled, true)
	}
}

func (u *Page) renderConnectionAdvanced(c *ui.Context, st *ServicesPageState, server apitypes.Server) {
	first := true
	if !appstate.ServerIsCLI(server) && server.Transport != "stdio" {
		ui.Column(c).FillWidth().Padding(13, 16).Gap(6).Children(func() {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				configLabel(c, i18n.T("services.field.headers"))
				ui.Text(c, i18n.T("services.conn.headers_hint")).FontSize(12).TextColor(theme.SailInkMuted)
			})
			ui.TextArea(c.Key("conn-hdrs-"+server.ID), &st.ConnHeadersText).Font("monospace").
				FontSize(12).Height(76).FillWidth().Disabled(st.connBusy)
		})
		first = false
	}
	configSwitchRow(c.Key("conn-redact-emails-"+server.ID), i18n.T("services.conn.redact_emails"), "", &st.connRedactEmails, st.connBusy, !first)
	ui.Column(c).FillWidth().Padding(13, 16).Gap(6).BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider).Children(func() {
		configLabel(c, i18n.T("services.conn.redact_fields"))
		ui.TextInput(c.Key("conn-redact-fields-"+server.ID), &st.connRedactFieldsText).
			Placeholder("user.ssn, token").Font("monospace").FillWidth().Disabled(st.connBusy)
	})
	ui.Row(c).FillWidth().Padding(13, 16).Gap(12).AlignItems(ui.Center).Justify(ui.SpaceBetween).
		BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			configLabel(c, i18n.T("services.conn.raw_json"))
			ui.Text(c, i18n.T("services.conn.raw_json_meta", server.ID, ServiceProtocolTag(server))).
				Font("monospace").FontSize(12).TextColor(theme.SailInkMuted)
		})
		if theme.SailSmallButton(c.Key("conn-copy-json-"+server.ID), i18n.T("services.conn.copy_json")).Clicked() {
			c.WriteClipboard(telemetry.PrettyJSON(server))
			u.Notify(i18n.T("services.conn.json_copied"))
		}
	})
}

func renderServiceConnectionStdioFields(c *ui.Context, st *ServicesPageState, serverID string) {
	ui.Row(c).FillWidth().Padding(13, 16).Gap(12).BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
			configLabel(c, i18n.T("services.field.command"))
			ui.TextInput(c.Key("conn-cmd-"+serverID), &st.connCommand).
				Font("monospace").
				FillWidth().Disabled(st.connBusy)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
			configLabel(c, i18n.T("services.field.workdir"))
			ui.TextInput(c.Key("conn-cwd-"+serverID), &st.connWorkDir).
				Font("monospace").
				FillWidth().Disabled(st.connBusy)
		})
	})

	ui.Row(c).FillWidth().Padding(13, 16).Gap(12).BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
			configLabel(c, i18n.T("services.field.args"))
			ui.TextArea(c.Key("conn-args-"+serverID), &st.connArgsText).
				Font("monospace").
				FontSize(12).
				Height(92).
				FillWidth().Disabled(st.connBusy)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
			configLabel(c, i18n.T("services.field.env"))
			ui.TextArea(c.Key("conn-env-"+serverID), &st.connEnvText).
				Font("monospace").
				FontSize(12).
				Height(92).
				FillWidth().Disabled(st.connBusy)
		})
	})
}

func (u *Page) RenderConfigSaveBar(c *ui.Context) {
	st := u.ServicesState()
	if st.DetailSubtab != 1 || st.connHydratedID == "" || st.connHydratedID != u.ActiveServiceID() {
		return
	}
	for _, server := range u.State.Registry.Servers {
		if server.ID == st.connHydratedID && st.connectionDirty() {
			u.renderConfigSaveBar(c, st, server)
			return
		}
	}
}

func (u *Page) renderConfigSaveBar(c *ui.Context, st *ServicesPageState, server apitypes.Server) {
	ui.Row(c).FillWidth().Padding(12, 32).Justify(ui.Start).Children(func() {
		bar := theme.ApplyShadow(
			ui.Row(c).FillWidth().MaxWidth(1200).Padding(10, 14).Gap(12).Radius(10).
				AlignItems(ui.Center).Background(theme.SailBgSurface).Border(1, theme.SailSurfaceBorder),
			theme.SailFloatingShadow,
		)
		bar.Children(func() {
			ui.Text(c, i18n.T("services.conn.unsaved")).Grow(1).FontSize(13).FontWeight(500).TextColor(theme.SailInkStrong)
			if theme.SailSmallButton(c.Key("conn-reset-"+server.ID), i18n.T("services.conn.discard")).Disabled(st.connBusy).Clicked() {
				st.HydrateConnForm(server)
			}
			if theme.SailSmallPrimaryButton(c.Key("conn-save-"+server.ID), i18n.T("services.tool.save")).
				Disabled(st.connBusy).Clicked() {
				u.saveConnection(st, server)
			}
		})
	})
}

func (u *Page) saveConnection(st *ServicesPageState, orig apitypes.Server) {
	if u.Client == nil || st.connBusy {
		return
	}
	st.connError = ""
	payload, err := st.BuildServerFromConnForm(orig)
	if err != nil {
		st.connError = err.Error()
		return
	}
	st.connBusy = true
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		saved, err := u.Client.SaveServer(ctx, payload)
		if err != nil {
			return u.handleConnSaveError(st, err)
		}
		refreshErr := u.RefreshSync()
		u.UpdateUI(func() {
			st.connBusy = false
			if st.connHydratedID == orig.ID {
				st.HydrateConnForm(saved.Server)
				st.CredentialServerID = ""
			}
		})
		u.Notify(savedMessage(i18n.T("services.toast.conn_saved"), saved))
		return refreshErr
	})
}

func (u *Page) handleConnSaveError(st *ServicesPageState, callErr error) error {
	if apiclient.IsUnauthorized(callErr) {
		u.UpdateUI(func() { st.connBusy = false })
		return callErr
	}
	u.UpdateUI(func() {
		st.connBusy = false
		st.connError = formatAPIError(callErr)
	})
	return nil
}

func (u *Page) probeServerConnection(st *ServicesPageState, server apitypes.Server) {
	if u.Client == nil || st.connBusy || (u.Market != nil && u.Market.Local != nil && u.Market.Local.InstallingID == server.ID) {
		return
	}
	st.connBusy = true
	u.RunAsync(func() error {
		timeout := 30 * time.Second
		if server.OAuth {
			timeout = 305 * time.Second
			u.Notify(i18n.T("services.toast.oauth_opened", server.Name))
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		check, err := u.Client.TestSource(ctx, server)
		if apiclient.IsUnauthorized(err) {
			u.UpdateUI(func() { st.connBusy = false })
			return err
		}
		refreshErr := u.RefreshSync()
		u.UpdateUI(func() {
			st.connBusy = false
			if st.CredentialServerID == server.ID {
				st.CredentialServerID = ""
			}
		})
		if err != nil {
			u.Notify(i18n.T("services.err.probe_failed", formatAPIError(err)))
			return nil
		}
		if refreshErr != nil {
			return refreshErr
		}
		msg := check.Message
		if msg == "" {
			msg = i18n.T("services.toast.probe_passed")
		}
		u.Notify(msg)
		return nil
	})
}
