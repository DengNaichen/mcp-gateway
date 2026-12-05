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
	theme.SailCard(c, func() {
		theme.SailCardTitle(c, i18n.T("services.conn.sync_title"), "", nil)
		u.renderServiceConnectionForm(c, st, server)
	})
	theme.SailCard(c, func() {
		indicator := "›"
		if st.connAdvanced {
			indicator = "⌄"
		}
		if theme.SailSmallButton(c.Key("conn-advanced"), indicator+"  "+i18n.T("services.conn.advanced")).Clicked() {
			st.connAdvanced = !st.connAdvanced
		}
		if st.connAdvanced {
			u.renderConnectionAdvanced(c, st, server)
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

func configLabel(c *ui.Context, label string) {
	ui.Text(c, label).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
}

func configSwitch(c *ui.Context, label string, value *bool, disabled bool) {
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).Grow(1).FontSize(12.5).TextColor(theme.SailInkBody)
		ui.Switch(c, value).Label(label).Disabled(disabled)
	})
}

func (u *Page) renderServiceConnectionForm(c *ui.Context, st *ServicesPageState, server apitypes.Server) {
	formDisabled := st.connBusy
	remote := !appstate.ServerIsCLI(server) && server.Transport != "stdio"
	ui.Row(c).FillWidth().Gap(14).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			configLabel(c, i18n.T("services.field.display_name"))
			ui.TextInput(c.Key("conn-name-"+server.ID), &st.ConnName).FillWidth().Disabled(formDisabled)
		})
		if remote {
			ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
				configLabel(c, "Endpoint URL")
				ui.TextInput(c.Key("conn-ep-"+server.ID), &st.ConnEndpoint).
					Font("monospace").FillWidth().Disabled(formDisabled)
			})
		}
	})
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		configLabel(c, i18n.T("services.field.description"))
		ui.TextArea(c.Key("conn-desc-"+server.ID), &st.connDesc).Height(54).FillWidth().Disabled(formDisabled)
	})
	switch {
	case appstate.ServerIsCLI(server):
		u.renderServiceConnectionCLIFields(c, server)
	case server.Transport == "stdio":
		renderServiceConnectionStdioFields(c, st, server.ID)
	case server.Kind == "mcp":
		configSwitch(c.Key("conn-oauth-"+server.ID), i18n.T("services.conn.oauth_checkbox"), &st.connOAuth, formDisabled)
	}
	if server.Kind == "mcp" {
		configSwitch(c.Key("conn-auto-sync-"+server.ID), i18n.T("services.conn.auto_sync"), &st.connAutoSync, formDisabled)
	}
}

func (u *Page) renderConnectionAdvanced(c *ui.Context, st *ServicesPageState, server apitypes.Server) {

	if !appstate.ServerIsCLI(server) && server.Transport != "stdio" {
		configLabel(c, i18n.T("services.field.headers"))
		ui.TextArea(c.Key("conn-hdrs-"+server.ID), &st.ConnHeadersText).Font("monospace").
			FontSize(12).Height(76).FillWidth().Disabled(st.connBusy)
	}
	configSwitch(c.Key("conn-redact-emails-"+server.ID), i18n.T("services.conn.redact_emails"), &st.connRedactEmails, st.connBusy)
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		configLabel(c, i18n.T("services.conn.redact_fields"))
		ui.TextInput(c.Key("conn-redact-fields-"+server.ID), &st.connRedactFieldsText).
			Placeholder("user.ssn, token").Font("monospace").FillWidth().Disabled(st.connBusy)
	})
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, i18n.T("services.conn.raw_json")).Grow(1).FontSize(12.5).TextColor(theme.SailInkBody)
		if theme.SailSmallButton(c.Key("conn-copy-json-"+server.ID), i18n.T("services.conn.copy_json")).Clicked() {
			c.WriteClipboard(telemetry.PrettyJSON(server))
			u.Notify(i18n.T("services.conn.json_copied"))
		}
	})
}

func renderServiceConnectionStdioFields(c *ui.Context, st *ServicesPageState, serverID string) {
	ui.Row(c).FillWidth().Gap(14).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.field.command")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextInput(c.Key("conn-cmd-"+serverID), &st.connCommand).
				Font("monospace").
				FillWidth().Disabled(st.connBusy)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.field.workdir")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextInput(c.Key("conn-cwd-"+serverID), &st.connWorkDir).
				Font("monospace").
				FillWidth().Disabled(st.connBusy)
		})
	})

	ui.Row(c).FillWidth().Gap(14).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.field.args")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextArea(c.Key("conn-args-"+serverID), &st.connArgsText).
				Font("monospace").
				FontSize(12).
				Height(104).
				FillWidth().Disabled(st.connBusy)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.field.env")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextArea(c.Key("conn-env-"+serverID), &st.connEnvText).
				Font("monospace").
				FontSize(12).
				Height(104).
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
	ui.Row(c).FillWidth().Padding(10, 24).Gap(8).AlignItems(ui.Center).Background(theme.SailBgSurface).
		BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider).Children(func() {
		ui.Text(c, i18n.T("services.conn.unsaved")).Grow(1).FontSize(12).TextColor(theme.SailInkMuted)
		if theme.SailButton(c.Key("conn-reset-"+server.ID), i18n.T("services.conn.discard")).Disabled(st.connBusy).Clicked() {
			st.HydrateConnForm(server)
		}
		if theme.SailPrimaryButton(c.Key("conn-save-"+server.ID), i18n.T("services.tool.save")).
			Disabled(st.connBusy).Clicked() {
			u.saveConnection(st, server)
		}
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
