package main

import (
	"context"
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

func (u *DesktopUI) loadServerCredentials(st *servicesPageState, id string) {
	st.CredentialServerID = id
	st.CredentialState = apitypes.ServerCredentials{}
	st.credentialValues = map[string]string{}
	st.credentialError = ""
	st.credentialBusy = true
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		defer cancel()
		state, err := u.Client.ServerCredentials(ctx, id)
		if err != nil && apiclient.IsUnauthorized(err) {
			u.UpdateUI(func() { st.credentialBusy = false })
			return err
		}
		u.UpdateUI(func() {
			if st.CredentialServerID != id {
				return
			}
			st.credentialBusy = false
			if err != nil {
				st.credentialError = telemetry.FormatAPIError(err)
			} else {
				st.CredentialState = state
				if u.State != nil {
					for _, s := range u.State.Registry.Servers {
						if s.ID == id {
							u.ApplyServerCredentialsSnapshot(u.State.Registry.Servers, map[string]apitypes.ServerCredentials{id: state})
							break
						}
					}
				}
			}
		})
		return nil
	})
}

// credentialEntryStatus labels one credential. Controlled CLI sources only read
// the gateway credential store, so their host environment is never a source.
func credentialEntryStatus(entry apitypes.CredentialStatus, persistent, gatewayStoreOnly bool) (label string, dotCol, txtCol ui.Color) {
	if gatewayStoreOnly {
		switch {
		case entry.Saved && !persistent:
			return i18n.T("ops.credential-session-only"), theme.SailWarningInk, theme.SailInkMuted
		case entry.Saved:
			return i18n.T("ops.credential-keychain-managed"), theme.SailSuccessInk, theme.SailInkMuted
		case entry.Environment:
			return i18n.T("ops.credential-env-ignored"), theme.SailDangerInk, theme.SailDangerInk
		default:
			return i18n.T("client.state.not-configured"), theme.SailDangerInk, theme.SailDangerInk
		}
	}
	switch {
	case entry.Environment:
		return i18n.T("ops.credential-from-env"), theme.SailSuccessInk, theme.SailInkMuted
	case entry.Saved && !persistent:
		return i18n.T("ops.credential-session-only"), theme.SailWarningInk, theme.SailInkMuted
	case entry.Saved:
		return i18n.T("ops.credential-saved"), theme.SailSuccessInk, theme.SailInkMuted
	case entry.Configured:
		return i18n.T("ops.credential-from-env"), theme.SailSuccessInk, theme.SailInkMuted
	default:
		return i18n.T("client.state.not-configured"), theme.SailDangerInk, theme.SailDangerInk
	}
}

func collectPendingCredentialValues(values map[string]string) map[string]string {
	out := map[string]string{}
	for name, value := range values {
		if value != "" {
			out[name] = value
		}
	}
	return out
}

func (u *DesktopUI) renderServerCredentials(c *ui.Context, st *servicesPageState, server apitypes.Server) {
	if u.Client == nil {
		return
	}
	if st.CredentialServerID != server.ID {
		if cached := u.CachedServerCredentials(server); cached != nil {
			st.CredentialServerID = server.ID
			st.CredentialState = *cached
			st.credentialValues = map[string]string{}
			st.credentialError = ""
		} else {
			u.loadServerCredentials(st, server.ID)
		}
	}
	theme.SailCard(c, func() {
		subtitle := i18n.T("ops.credentials-ephemeral-note")
		switch {
		case appstate.ServerIsCLI(server):
			subtitle = i18n.T("ops.credentials-cli-note")
		case st.CredentialState.Persistent:
			subtitle = i18n.T("ops.credentials-keychain-note")
		}
		theme.SailCardTitle(c, i18n.T("ops.service-credentials"), subtitle, nil)
		if st.credentialError != "" {
			theme.SailAlertBox(c, theme.ToneDanger, i18n.T("ops.credential-action-failed"), st.credentialError)
		}
		isOAuthServer := server.Kind == "mcp" && server.Transport != "stdio" && server.OAuth
		if upg := st.CredentialState.OAuthUpgrade; upg != nil {
			u.renderOAuthUpgradeBanner(c, st, server, *upg)
		}
		if isOAuthServer {
			u.renderOAuthCredentialRow(c, st, server)
		}
		if len(st.CredentialState.Credentials) == 0 && !st.credentialBusy && !isOAuthServer && st.CredentialState.OAuthUpgrade == nil {
			ui.Text(c, i18n.T("ops.credentials-not-referenced")).FontSize(12).TextColor(theme.SailInkMuted)
		}
		for _, entry := range st.CredentialState.Credentials {
			u.renderCredentialRow(c, st, server, entry)
		}
		u.renderCredentialActions(c, st, server)
	})
}

func (u *DesktopUI) renderOAuthUpgradeBanner(c *ui.Context, st *servicesPageState, server apitypes.Server, upg apitypes.OAuthUpgradeInfo) {
	ui.Row(c).
		FillWidth().
		Padding(10, 12).
		Gap(12).
		Radius(7).
		Background(theme.SailBgSubtle).
		Border(1, theme.SailBorder).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, i18n.T("ops.oauth-switch-title", upg.Title)).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkStrong)
				ui.Text(c, i18n.T("ops.oauth-switch-desc", upg.Endpoint)).FontSize(11.5).TextColor(theme.SailInkMuted)
			})
			btnLabel := i18n.T("ops.oauth-switch-btn")
			if st.connBusy {
				btnLabel = i18n.T("ops.oauth-switch-busy")
			}
			if theme.SailPrimaryButton(c.Key("credential-oauth-upgrade-"+server.ID), btnLabel).
				Padding(5, 11).
				FontSize(12).
				Disabled(st.credentialBusy || st.connBusy).
				Shrink(0).
				Clicked() {
				u.switchServerToOAuth(st, server, upg)
			}
		})
}

func (u *DesktopUI) renderOAuthCredentialRow(c *ui.Context, st *servicesPageState, server apitypes.Server) {
	hasAuthHeader := strings.TrimSpace(server.Headers["Authorization"]) != ""
	oauthAuthorized := st.CredentialState.OAuth != nil && st.CredentialState.OAuth.Authorized
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "OAuth 2.0").Font("monospace").FontSize(12).FontWeight(600).TextColor(theme.SailInkStrong).Width(220).SingleLine()
		ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Children(func() {
			switch {
			case hasAuthHeader:
				theme.SailQuietStatus(c, i18n.T("ops.oauth-header-override"), theme.SailWarningInk, theme.SailInkMuted)
			case oauthAuthorized:
				theme.SailQuietStatus(c, i18n.T("ops.oauth-authorized"), theme.SailSuccessInk, theme.SailInkMuted)
			default:
				theme.SailQuietStatus(c, i18n.T("ops.oauth-unauthorized"), theme.SailDangerInk, theme.SailDangerInk)
			}
		})
		if hasAuthHeader {
			return
		}
		if oauthAuthorized {
			if theme.SailButton(c.Key("oauth-reauth-"+server.ID), i18n.T("ops.oauth-reauth")).Disabled(st.credentialBusy || st.connBusy).Clicked() {
				u.clearServerOAuth(st, server, true)
			}
			if theme.SailButton(c.Key("oauth-clear-"+server.ID), i18n.T("ops.oauth-clear")).Disabled(st.credentialBusy || st.connBusy).Clicked() {
				u.clearServerOAuth(st, server, false)
			}
			return
		}
		loginLabel := i18n.T("ops.oauth-login")
		if st.connBusy {
			loginLabel = i18n.T("ops.oauth-waiting")
		}
		if theme.SailPrimaryButton(c.Key("oauth-login-"+server.ID), loginLabel).Disabled(st.credentialBusy || st.connBusy).Clicked() {
			u.probeServerConnection(st, server)
		}
	})
}

func (u *DesktopUI) renderCredentialRow(c *ui.Context, st *servicesPageState, server apitypes.Server, entry apitypes.CredentialStatus) {
	status, dotCol, txtCol := credentialEntryStatus(entry, st.CredentialState.Persistent, appstate.ServerIsCLI(server))
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, entry.Name).Font("monospace").FontSize(12).FontWeight(600).TextColor(theme.SailInkStrong).Width(220).SingleLine()
		value := st.credentialValues[entry.Name]
		if theme.SailTextInput(c.Key("credential-"+server.ID+"-"+entry.Name), &value).Password().Disabled(st.credentialBusy).Placeholder(i18n.T("ops.credential-placeholder")).Grow(1).Changed() {
			st.credentialValues[entry.Name] = value
		}
		theme.SailQuietStatus(c, status, dotCol, txtCol)
		if theme.SailButton(c.Key("credential-clear-"+server.ID+"-"+entry.Name), i18n.T("ops.clear")).Disabled(st.credentialBusy || !entry.Saved).Clicked() {
			u.saveServerCredentialValues(st, server, map[string]string{entry.Name: ""}, false)
		}
	})
}

func (u *DesktopUI) renderCredentialActions(c *ui.Context, st *servicesPageState, server apitypes.Server) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.End).Gap(8).Children(func() {
		if theme.SailButton(c.Key("credential-refresh-"+server.ID), i18n.T("ops.refresh")).Disabled(st.credentialBusy).Clicked() {
			u.loadServerCredentials(st, server.ID)
		}
		if len(st.CredentialState.Credentials) == 0 {
			return
		}
		values := collectPendingCredentialValues(st.credentialValues)
		if theme.SailButton(c.Key("credential-save-"+server.ID), i18n.T("ops.save-credentials")).Disabled(st.credentialBusy || len(values) == 0).Clicked() {
			u.saveServerCredentialValues(st, server, values, false)
		}
		testBtnLabel := i18n.T("ops.save-and-test")
		if st.credentialBusy && st.connBusy {
			testBtnLabel = i18n.T("ops.verifying-connection")
		}
		if theme.SailPrimaryButton(c.Key("credential-save-test-"+server.ID), testBtnLabel).Disabled(st.credentialBusy || st.connBusy || len(values) == 0).Clicked() {
			u.saveServerCredentialValues(st, server, values, true)
		}
	})
}

func (u *DesktopUI) latestServerSnapshot(server apitypes.Server) apitypes.Server {
	if u.State == nil {
		return server
	}
	for _, latest := range u.State.Registry.Servers {
		if latest.ID == server.ID {
			return latest
		}
	}
	return server
}

func (u *DesktopUI) notifyCredentialSaveResult(values map[string]string, testAfter bool, probeCheck apitypes.ConnectionCheck, probeErr error) {
	if testAfter {
		if probeErr != nil {
			return
		}
		msg := probeCheck.Message
		if msg == "" {
			msg = i18n.T("ops.credentials-saved-probe-passed")
		}
		u.Notify(msg)
		return
	}
	isClear := len(values) == 1
	for _, v := range values {
		if v != "" {
			isClear = false
			break
		}
	}
	if isClear {
		u.Notify(i18n.T("ops.credentials-cleared"))
	} else {
		u.Notify(i18n.T("ops.service-credentials-saved"))
	}
}

func (u *DesktopUI) saveServerCredentialValues(st *servicesPageState, server apitypes.Server, values map[string]string, testAfter bool) {
	id := server.ID
	st.credentialBusy = true
	if testAfter {
		st.connBusy = true
	}
	st.credentialError = ""
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		err := u.Client.SaveServerCredentials(ctx, id, values)
		var state apitypes.ServerCredentials
		if err == nil {
			state, err = u.Client.ServerCredentials(ctx, id)
		}
		var probeCheck apitypes.ConnectionCheck
		var probeErr error
		if err == nil && testAfter {
			probeCheck, probeErr = u.Client.TestSource(ctx, u.latestServerSnapshot(server))
			if probeErr != nil && apiclient.IsUnauthorized(probeErr) {
				u.UpdateUI(func() {
					st.credentialBusy = false
					st.connBusy = false
				})
				return probeErr
			}
		}
		if err == nil {
			err = u.RefreshSync()
		}
		if err != nil && apiclient.IsUnauthorized(err) {
			u.UpdateUI(func() {
				st.credentialBusy = false
				st.connBusy = false
			})
			return err
		}
		u.UpdateUI(func() {
			st.connBusy = false
			if st.CredentialServerID != id {
				return
			}
			st.credentialBusy = false
			if err != nil {
				st.credentialError = telemetry.FormatAPIError(err)
				return
			}
			st.CredentialState = state
			st.credentialValues = map[string]string{}
			if probeErr != nil {
				st.credentialError = i18n.T("ops.credentials-saved-probe-failed", telemetry.FormatAPIError(probeErr))
			}
		})
		if err == nil {
			u.notifyCredentialSaveResult(values, testAfter, probeCheck, probeErr)
		}
		return nil
	})
}

func (u *DesktopUI) clearServerOAuth(st *servicesPageState, server apitypes.Server, reauthorizeAfter bool) {
	if u.Client == nil || st.credentialBusy || st.connBusy {
		return
	}
	id := server.ID
	st.credentialBusy = true
	if reauthorizeAfter {
		st.connBusy = true
	}
	st.credentialError = ""
	u.RunAsync(func() error {
		timeout := 20 * time.Second
		if reauthorizeAfter {
			timeout = 305 * time.Second
			u.Notify(i18n.T("services.toast.oauth_opened", server.Name))
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		err := u.Client.ClearServerOAuth(ctx, id)
		var probeCheck apitypes.ConnectionCheck
		var probeErr error
		if err == nil && reauthorizeAfter {
			probeCheck, probeErr = u.Client.TestSource(ctx, server)
			if probeErr != nil && apiclient.IsUnauthorized(probeErr) {
				u.UpdateUI(func() {
					st.credentialBusy = false
					st.connBusy = false
				})
				return probeErr
			}
		}
		var state apitypes.ServerCredentials
		if err == nil {
			state, _ = u.Client.ServerCredentials(ctx, id)
			if syncErr := u.RefreshSync(); syncErr != nil && apiclient.IsUnauthorized(syncErr) {
				u.UpdateUI(func() {
					st.credentialBusy = false
					st.connBusy = false
				})
				return syncErr
			}
		}
		if err != nil && apiclient.IsUnauthorized(err) {
			u.UpdateUI(func() {
				st.credentialBusy = false
				st.connBusy = false
			})
			return err
		}
		u.UpdateUI(func() {
			st.connBusy = false
			if st.CredentialServerID != id {
				return
			}
			st.credentialBusy = false
			if err != nil {
				st.credentialError = telemetry.FormatAPIError(err)
				return
			}
			st.CredentialState = state
			if probeErr != nil {
				st.credentialError = i18n.T("ops.oauth-reauth-incomplete", telemetry.FormatAPIError(probeErr))
			}
		})
		if err == nil {
			if reauthorizeAfter {
				if probeErr == nil {
					msg := probeCheck.Message
					if msg == "" {
						msg = i18n.T("ops.oauth-reauth-ok")
					}
					u.Notify(msg)
				} else {
					u.Notify(i18n.T("ops.oauth-incomplete", telemetry.FormatAPIError(probeErr)))
				}
			} else {
				u.Notify(i18n.T("ops.oauth-cleared"))
			}
		}
		return nil
	})
}

func (u *DesktopUI) switchServerToOAuth(st *servicesPageState, server apitypes.Server, upg apitypes.OAuthUpgradeInfo) {
	if u.Client == nil || st.connBusy || st.credentialBusy {
		return
	}
	updated := server
	updated.Kind = "mcp"
	updated.Transport = "http"
	updated.Endpoint = upg.Endpoint
	updated.OAuth = true
	updated.Enabled = true
	updated.Command = ""
	updated.Args = nil
	updated.Env = nil
	updated.WorkDir = ""
	updated.Headers = nil

	st.connBusy = true
	st.credentialBusy = true
	st.connError = ""
	st.credentialError = ""
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 305*time.Second)
		defer cancel()
		u.Notify(i18n.T("ops.oauth-switch-started", upg.Title))
		check, err := u.Client.TestSource(ctx, updated)
		if err != nil && apiclient.IsUnauthorized(err) {
			u.UpdateUI(func() {
				st.connBusy = false
				st.credentialBusy = false
			})
			return err
		}
		if syncErr := u.RefreshSync(); syncErr != nil && apiclient.IsUnauthorized(syncErr) {
			u.UpdateUI(func() {
				st.connBusy = false
				st.credentialBusy = false
			})
			return syncErr
		}
		u.UpdateUI(func() {
			st.connBusy = false
			st.credentialBusy = false
			st.connHydratedID = ""
			st.CredentialServerID = ""
			if err != nil {
				st.connError = telemetry.FormatAPIError(err)
			}
		})
		if err != nil {
			u.Notify(i18n.T("ops.oauth-switch-failed", telemetry.FormatAPIError(err)))
			return nil
		}
		msg := check.Message
		if msg == "" {
			msg = i18n.T("ops.oauth-switch-ok", upg.Title)
		}
		u.Notify(msg)
		return nil
	})
}
