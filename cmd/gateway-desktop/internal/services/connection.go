package services

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/telemetry"
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/internal/apiclient"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

func (u *Page) renderServiceConnectionTab(c *ui.Context, st *ServicesPageState, server apitypes.Server) {
	if st.connHydratedID != server.ID {
		st.HydrateConnForm(server)
	}
	cachedCreds := u.CachedServerCredentials(server)
	credsFirst := len(appstate.ServerReferencedEnvVars(server)) > 0 || appstate.ServerUsesOAuth(server) || (cachedCreds != nil && cachedCreds.OAuthUpgrade != nil)
	if credsFirst {
		u.RenderServerCredentials(c, st, server)
	}

	theme.SailCard(c, func() {
		theme.SailCardTitle(
			c,
			i18n.T("services.tabs.connection"),
			i18n.T("services.conn.subtitle"),
			func() {
				if ui.Segmented(c.Key("conn-mode-seg"), &st.connMode, i18n.T("services.conn.mode_form"), i18n.T("services.conn.mode_json")).Changed() && st.connMode == 1 {
					if built, err := st.BuildServerFromConnForm(server); err == nil {
						st.connRawJSON = telemetry.PrettyJSON(built)
					} else {
						st.connRawJSON = telemetry.PrettyJSON(server)
					}
				}
			},
		)

		if st.connError != "" {
			theme.SailAlertBox(c, theme.ToneDanger, i18n.T("services.conn.error_title"), st.connError)
		}

		if st.connMode == 1 {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Text(c, i18n.T("services.conn.json_section")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
				ui.TextArea(c.Key("conn-raw-json-"+server.ID), &st.connRawJSON).
					Font("monospace").
					FontSize(12).
					Height(300).
					FillWidth()
			})
		} else {
			u.renderServiceConnectionForm(c, st, server)
		}

		if st.pendingTargetChange(server) {
			theme.SailAlertBox(c, theme.ToneWarning, i18n.T("services.conn.target_change_title"), i18n.T("services.conn.target_change_body"))
		}

		u.renderServiceConnectionFooter(c, st, server)
	})

	if !credsFirst {
		u.RenderServerCredentials(c, st, server)
	}
}

// pendingTargetChange reports whether saving the edited connection would
// change the server's upstream target, so the user sees before saving that
// the gateway clears its saved credentials and OAuth session.
func (st *ServicesPageState) pendingTargetChange(server apitypes.Server) bool {
	if st.connMode == 1 {
		var edited apitypes.Server
		if json.Unmarshal([]byte(st.connRawJSON), &edited) != nil {
			return false
		}
		return apiclient.UpstreamTargetChanged(server, edited)
	}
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

func (u *Page) renderServiceConnectionForm(c *ui.Context, st *ServicesPageState, server apitypes.Server) {
	ui.Row(c).FillWidth().Gap(14).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.field.display_name")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextInput(c.Key("conn-name-"+server.ID), &st.ConnName).FillWidth()
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.field.description")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextInput(c.Key("conn-desc-"+server.ID), &st.connDesc).FillWidth()
		})
	})

	switch {
	case appstate.ServerIsCLI(server):
		u.renderServiceConnectionCLIFields(c, server)
	case server.Kind == "mcp" && server.Transport == "stdio":
		renderServiceConnectionStdioFields(c, st, server.ID)
	default:
		renderServiceConnectionHTTPFields(c, st, server)
	}

	// Redaction controls
	ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
		ui.Checkbox(c.Key("conn-redact-emails-"+server.ID), &st.connRedactEmails, i18n.T("services.conn.redact_emails"))
		ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, i18n.T("services.conn.redact_fields")).FontSize(12).TextColor(theme.SailInkMuted).Shrink(0)
			ui.TextInput(c.Key("conn-redact-fields-"+server.ID), &st.connRedactFieldsText).
				Placeholder("user.ssn, token").
				Font("monospace").
				Grow(1).
				MinWidth(0)
		})
	})
}

func renderServiceConnectionStdioFields(c *ui.Context, st *ServicesPageState, serverID string) {
	ui.Row(c).FillWidth().Gap(14).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.field.command")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextInput(c.Key("conn-cmd-"+serverID), &st.connCommand).
				Font("monospace").
				FillWidth()
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.field.workdir")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextInput(c.Key("conn-cwd-"+serverID), &st.connWorkDir).
				Font("monospace").
				FillWidth()
		})
	})

	ui.Row(c).FillWidth().Gap(14).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.field.args")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextArea(c.Key("conn-args-"+serverID), &st.connArgsText).
				Font("monospace").
				FontSize(12).
				Height(104).
				FillWidth()
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.field.env")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextArea(c.Key("conn-env-"+serverID), &st.connEnvText).
				Font("monospace").
				FontSize(12).
				Height(104).
				FillWidth()
		})
	})
}

func renderServiceConnectionHTTPFields(c *ui.Context, st *ServicesPageState, server apitypes.Server) {
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		lbl := "Base URL"
		if server.Kind == "mcp" {
			lbl = "Endpoint URL"
		}
		ui.Text(c, lbl).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
		ui.TextInput(c.Key("conn-ep-"+server.ID), &st.ConnEndpoint).
			Font("monospace").
			FillWidth()
	})

	ui.Column(c).FillWidth().Gap(5).Children(func() {
		ui.Text(c, i18n.T("services.field.headers")).
			FontSize(12.5).
			FontWeight(600).
			TextColor(theme.SailInkBody)
		ui.TextArea(c.Key("conn-hdrs-"+server.ID), &st.ConnHeadersText).
			Font("monospace").
			FontSize(12).
			Height(104).
			FillWidth()
	})

	if server.Kind == "mcp" {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Checkbox(c.Key("conn-oauth-"+server.ID), &st.connOAuth, i18n.T("services.conn.oauth_checkbox"))
			if st.connOAuth {
				ui.Text(c, i18n.T("services.conn.oauth_header_hint")).FontSize(11.5).TextColor(theme.SailInkMuted)
			}
		})
	}
}

func (u *Page) renderServiceConnectionFooter(c *ui.Context, st *ServicesPageState, server apitypes.Server) {
	ui.Row(c).FillWidth().Padding(6, 0, 0, 0).AlignItems(ui.Center).Justify(ui.End).Gap(8).Children(func() {
		if theme.SailButton(c.Key("conn-reset-"+server.ID), i18n.T("common.reset")).
			Disabled(st.connBusy).
			Clicked() {
			st.HydrateConnForm(server)
		}
		if st.connMode == 1 {
			if theme.SailPrimaryButton(c.Key("conn-save-json-"+server.ID), i18n.T("services.conn.save_json")).
				Disabled(st.connBusy).
				Clicked() {
				u.saveConnJSON(st, server)
			}
			return
		}
		if theme.SailButton(c.Key("conn-save-only-"+server.ID), i18n.T("services.conn.save_only")).
			Disabled(st.connBusy).
			Clicked() {
			u.saveConnForm(st, server, connSaveOnly)
		}
		btnLabel := i18n.T("services.conn.save_and_test")
		if st.connBusy {
			btnLabel = i18n.T("services.conn.testing")
		}
		if theme.SailPrimaryButton(c.Key("conn-save-test-"+server.ID), btnLabel).
			Disabled(st.connBusy).
			Clicked() {
			u.saveConnForm(st, server, connSaveAndTest)
		}
	})
}

func (u *Page) deactivateService(st *ServicesPageState, server apitypes.Server) {
	if u.Client == nil || st.deactivateBusy {
		return
	}
	st.deactivateBusy = true
	updated := server
	updated.Enabled = false
	u.RunAsync(func() error {
		defer u.UpdateUI(func() { st.deactivateBusy = false })
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := u.Client.EnableServerTools(ctx, server.ID, []string{}); err != nil {
			return err
		}
		if _, err := u.Client.SaveServer(ctx, updated); err != nil {
			return err
		}
		if err := u.RefreshSync(); err != nil {
			return err
		}
		u.UpdateUI(func() {
			u.ClearActiveService()
			st.detailServerID = ""
		})
		u.Notify(i18n.T("services.toast.service_deactivated", server.Name))
		return nil
	})
}

func (u *Page) saveConnForm(st *ServicesPageState, orig apitypes.Server, mode connSaveMode) {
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
		timeout := 35 * time.Second
		if mode == connSaveAndTest && payload.OAuth {
			timeout = 305 * time.Second
			u.Notify(i18n.T("services.toast.oauth_opened", payload.Name))
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		msg, callErr := u.persistConnPayload(ctx, payload, mode)
		if callErr != nil {
			return u.handleConnSaveError(st, callErr)
		}
		if err := u.RefreshSync(); err != nil {
			u.UpdateUI(func() { st.connBusy = false })
			if apiclient.IsUnauthorized(err) {
				return err
			}
		}
		u.UpdateUI(func() {
			st.connBusy = false
			st.connHydratedID = ""
			st.CredentialServerID = ""
		})
		u.Notify(msg)
		return nil
	})
}

func (u *Page) persistConnPayload(ctx context.Context, payload apitypes.Server, mode connSaveMode) (string, error) {
	if mode == connSaveAndTest {
		check, err := u.Client.TestSource(ctx, payload)
		if err != nil {
			return "", err
		}
		if check.Message != "" {
			return check.Message, nil
		}
		return i18n.T("services.toast.conn_saved_tested"), nil
	}
	saved, err := u.Client.SaveServer(ctx, payload)
	if err != nil {
		return "", err
	}
	return savedMessage(i18n.T("services.toast.conn_saved"), saved), nil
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

func (u *Page) saveConnJSON(st *ServicesPageState, orig apitypes.Server) {
	if u.Client == nil || st.connBusy {
		return
	}
	st.connError = ""
	var payload apitypes.Server
	if err := json.Unmarshal([]byte(st.connRawJSON), &payload); err != nil {
		st.connError = i18n.T("services.err.json_invalid", err.Error())
		return
	}
	if payload.ID == "" {
		payload.ID = orig.ID
	}
	st.connBusy = true
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		saved, err := u.Client.SaveServer(ctx, payload)
		if err != nil {
			return u.handleConnSaveError(st, err)
		}
		if err := u.RefreshSync(); err != nil {
			u.UpdateUI(func() { st.connBusy = false })
			if apiclient.IsUnauthorized(err) {
				return err
			}
		}
		u.UpdateUI(func() {
			st.connBusy = false
			st.connHydratedID = ""
			st.CredentialServerID = ""
		})
		u.Notify(savedMessage(i18n.T("services.toast.json_saved"), saved))
		return nil
	})
}

func (u *Page) probeServerConnection(st *ServicesPageState, server apitypes.Server) {
	if u.Client == nil || st.connBusy || (u.Market.Local != nil && u.Market.Local.InstallingID == server.ID) {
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
		if err != nil {
			u.UpdateUI(func() { st.connBusy = false })
			if apiclient.IsUnauthorized(err) {
				return err
			}
			_ = u.RefreshSync()
			u.Notify(i18n.T("services.err.probe_failed", formatAPIError(err)))
			return nil
		}
		if syncErr := u.RefreshSync(); syncErr != nil && apiclient.IsUnauthorized(syncErr) {
			u.UpdateUI(func() { st.connBusy = false })
			return syncErr
		}
		u.UpdateUI(func() {
			st.connBusy = false
		})
		msg := check.Message
		if msg == "" {
			msg = i18n.T("services.toast.probe_passed")
		}
		u.Notify(msg)
		return nil
	})
}
