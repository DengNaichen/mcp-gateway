package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

type settingsState struct {
	loginPath   string
	cliLinkBusy bool

	guardrailBusy bool
}

func (u *DesktopUI) settingsState() *settingsState {
	if u.settings == nil {
		u.settings = &settingsState{}
	}
	return u.settings
}

func (u *DesktopUI) renderSettings(c *ui.Context) {
	state := u.State
	st := u.settingsState()

	SailSectionHeader(c, i18n.T("ops.settings-title"), "", nil)

	// Section 0: Read-only runtime trust mode.
	renderSettingsTrustModeCard(c, state)

	// Section 1: Actor & Read/Write Guardrail Matrix.
	u.renderSettingsGuardrailSection(c, st, state)

	u.renderCLISettings(c, st)

}

// renderSettingsTrustModeCard states the runtime trust boundary in one line;
// it is read-only because the mode is fixed by how the gateway was started.
func renderSettingsTrustModeCard(c *ui.Context, state *apitypes.Bootstrap) {
	mode := policySecurityMode(state)
	desc := i18n.T("policy.mode-local-desc")
	if mode == apitypes.SecurityModeSharedBoundary {
		desc = i18n.T("policy.mode-shared-desc")
	}
	SailCard(c.Key("settings-trust-mode"), func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).MinWidth(0).Children(func() {
				ui.Text(c, i18n.T("policy.trust-mode")).FontSize(12).FontWeight(500).TextColor(SailInkMuted).SingleLine()
				SailQuietStatus(c, policySecurityModeLabel(mode), SailSuccessInk, SailInkStrong)
			})
			ui.Text(c, "trust = "+policyExpectedTrust(mode)).Font("monospace").FontSize(11.5).TextColor(SailInkMuted).SingleLine()
		})
		ui.Text(c, desc).FontSize(12.5).LineHeight(1.5).TextColor(SailInkBody)
	})
}

func (u *DesktopUI) renderSettingsGuardrailSection(c *ui.Context, st *settingsState, state *apitypes.Bootstrap) {
	sharedActor := ""
	if state.Access.Shared {
		sharedActor = state.Access.Actor
	}
	actorRows := ComputeActorMatrix(state.Registry.Servers, state.Registry.Tools, sharedActor)

	realActiveServers := make(map[string]bool)
	for _, s := range state.Registry.Servers {
		if !s.Demo && s.Enabled {
			realActiveServers[s.ID] = true
		}
	}
	var enabledWriteTools []apitypes.Tool
	for _, t := range state.Registry.Tools {
		if t.Enabled && !t.ReadOnly && realActiveServers[t.ServerID] {
			enabledWriteTools = append(enabledWriteTools, t)
		}
	}

	SailFlushCard(c, func() {
		accessDesc := i18n.T("ops.local-direct-developer")
		if state.Access.Shared {
			accessDesc = i18n.T("ops.shared-auth", state.Access.Actor)
		}

		SailListCardHeader(c, i18n.T("ops.actor-write-matrix"), accessDesc, func() {
			if len(enabledWriteTools) == 0 {
				SailQuietStatus(c, i18n.T("ops.all-read-only"), SailSuccessInk, SailInkStrong)
			} else {
				SailBadgeDot(c, i18n.T("ops.write-tools-count", len(enabledWriteTools)), ToneWarning)
			}
			if SailSmallButton(c.Key("set-review-rw"), i18n.T("ops.review-writes")).Clicked() {
				u.OpenCatalogFilter("", "rw")
			}
			if len(enabledWriteTools) > 0 {
				lbl := i18n.T("ops.enforce-read-only")
				if st.guardrailBusy {
					lbl = i18n.T("ops.enforcing")
				}
				if SailDangerButton(c.Key("set-enforce-ro"), lbl).Disabled(st.guardrailBusy).Clicked() {
					u.enforceSettingsReadOnlyGuardrail(st, state, enabledWriteTools)
				}
			}
		})

		// Hairline Actor Matrix Table (no nested inner box border).
		ui.Row(c).
			FillWidth().
			Padding(10, 20).
			Gap(12).
			Background(SailBgSubtle).
			BorderWidth(0, 0, 1, 0).
			BorderColor(SailDivider).
			AlignItems(ui.Center).
			Children(func() {
				ui.Text(c, i18n.T("ops.actor")).Width(120).Shrink(0).FontSize(11.5).FontWeight(600).TextColor(SailInkMuted)
				ui.Text(c, i18n.T("ops.services")).Width(72).Shrink(0).FontSize(11.5).FontWeight(600).TextColor(SailInkMuted)
				ui.Text(c, i18n.T("ops.exposed-tools")).Width(72).Shrink(0).FontSize(11.5).FontWeight(600).TextColor(SailInkMuted)
				ui.Text(c, i18n.T("ops.read-only")).Width(64).Shrink(0).FontSize(11.5).FontWeight(600).TextColor(SailInkMuted)
				ui.Text(c, i18n.T("ops.write-access")).Width(68).Shrink(0).FontSize(11.5).FontWeight(600).TextColor(SailInkMuted)
				ui.Text(c, i18n.T("ops.service-distribution")).Grow(1).MinWidth(0).FontSize(11.5).FontWeight(600).TextColor(SailInkMuted)
			})

		for i, row := range actorRows {
			borderBottom := float32(1)
			if i == len(actorRows)-1 {
				borderBottom = 0
			}
			ui.Row(c.Key("set-actor-"+row.Actor)).
				FillWidth().
				Padding(13, 20).
				Gap(12).
				Background(SailBgSurface).
				BorderWidth(0, 0, borderBottom, 0).
				BorderColor(SailDivider).
				AlignItems(ui.Center).
				Children(func() {
					ui.Text(c, row.Actor).Width(120).Shrink(0).Font("monospace").FontSize(13).FontWeight(600).TextColor(SailInkStrong).SingleLine()
					ui.Textf(c, "%d", row.ReachableServers).Width(72).Shrink(0).FontSize(12.5).FontFeatures("tnum").TextColor(SailInkBody).SingleLine()
					ui.Textf(c, "%d", row.TotalEnabledTools).Width(72).Shrink(0).FontSize(12.5).FontFeatures("tnum").TextColor(SailInkStrong).SingleLine()
					ui.Textf(c, "%d", row.ReadOnlyTools).Width(64).Shrink(0).FontSize(12.5).FontFeatures("tnum").TextColor(SailInkBody).SingleLine()

					writeColor := SailInkMuted
					writeWeight := 400
					if row.WriteTools > 0 {
						writeColor = SailWarningInk
						writeWeight = 600
					}
					ui.Textf(c, "%d", row.WriteTools).Width(68).Shrink(0).FontSize(12.5).FontWeight(writeWeight).FontFeatures("tnum").TextColor(writeColor).SingleLine()

					if len(row.ByServer) == 0 {
						ui.Text(c, "—").Grow(1).MinWidth(0).FontSize(12.5).TextColor(SailInkFaint)
					} else {
						parts := make([]string, 0, len(row.ByServer))
						for _, srv := range row.ByServer {
							seg := fmt.Sprintf("%s %d", srv.ServerName, srv.ReadOnly+srv.Write)
							if srv.Write > 0 {
								seg += i18n.T("ops.write-count-suffix", srv.Write)
							}
							parts = append(parts, seg)
						}
						ui.Text(c, strings.Join(parts, " · ")).Grow(1).MinWidth(0).FontSize(12.5).FontFeatures("tnum").TextColor(SailInkMuted)
					}
				})
		}
	})
}

func (u *DesktopUI) enforceSettingsReadOnlyGuardrail(st *settingsState, state *apitypes.Bootstrap, enabledWriteTools []apitypes.Tool) {
	if len(enabledWriteTools) == 0 || st.guardrailBusy || u.Client == nil {
		return
	}
	st.guardrailBusy = true

	affected := make([]string, 0)
	seen := make(map[string]bool)
	for _, t := range enabledWriteTools {
		if !seen[t.ServerID] {
			seen[t.ServerID] = true
			affected = append(affected, t.ServerID)
		}
	}

	keepByServer := make(map[string][]string, len(affected))
	for _, srvID := range affected {
		var keep []string
		for _, t := range state.Registry.Tools {
			if t.ServerID == srvID && t.Enabled && t.ReadOnly {
				keep = append(keep, t.ID)
			}
		}
		keepByServer[srvID] = keep
	}
	closedCount := len(enabledWriteTools)

	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		for _, srvID := range affected {
			if err := u.Client.EnableServerTools(ctx, srvID, keepByServer[srvID]); err != nil {
				u.updateUI(func() { st.guardrailBusy = false })
				return err
			}
		}
		if err := u.RefreshSync(); err != nil {
			u.updateUI(func() { st.guardrailBusy = false })
			return err
		}
		u.updateUI(func() { st.guardrailBusy = false })
		u.Notify(i18n.T("ops.guardrail-applied", closedCount))
		return nil
	})
}
