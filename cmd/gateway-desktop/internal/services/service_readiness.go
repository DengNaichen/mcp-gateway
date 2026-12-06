package services

import (
	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

func renderReadinessActionBanner(c *ui.Context, keyPrefix string, r appstate.ServiceReadiness, busy bool, onAction func(), onSwitchOAuth func(apitypes.OAuthUpgradeInfo)) {
	if r.AlertTitle == "" && r.AlertDetail == "" {
		return
	}
	tc := theme.ColorsForTone(r.AlertTone)
	ui.Row(c).
		FillWidth().
		Padding(12, 16).
		Gap(14).
		Radius(8).
		Background(tc.Bg).
		Border(1, tc.Border).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				if r.AlertTitle != "" {
					ui.Text(c, r.AlertTitle).FontSize(12.5).FontWeight(600).TextColor(tc.Ink).Selectable()
				}
				if r.AlertDetail != "" {
					ui.Text(c, r.AlertDetail).FontSize(12).LineHeight(1.45).TextColor(tc.Ink).Selectable()
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
				if r.OAuthUpgrade != nil && onSwitchOAuth != nil {
					if theme.SailPrimaryButton(c.Key(keyPrefix+"-oauth-switch"), i18n.T("readiness.action.switch_oauth")).
						Padding(5, 11).
						FontSize(12).
						Disabled(busy).
						Shrink(0).
						Clicked() {
						onSwitchOAuth(*r.OAuthUpgrade)
					}
				}
				if r.AlertAction != appstate.ReadinessActionNone && r.AlertActionLabel != "" && onAction != nil {
					if r.AlertTone == theme.ToneDanger && r.OAuthUpgrade == nil {
						if theme.SailPrimaryButton(c.Key(keyPrefix+"-act"), r.AlertActionLabel).
							Padding(5, 11).
							FontSize(12).
							Disabled(busy).
							Shrink(0).
							Clicked() {
							onAction()
						}
					} else {
						if theme.SailSmallButton(c.Key(keyPrefix+"-act"), r.AlertActionLabel).
							Disabled(busy).
							Shrink(0).
							Clicked() {
							onAction()
						}
					}
				}
			})
		})
}
