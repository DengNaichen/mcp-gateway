package overview

import (
	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

func (u *Page) renderOverviewApprovalStrip(c *ui.Context) {
	pending := appstate.PendingApprovals(u.State)
	if u.State.PendingApprovals <= 0 || len(pending) == 0 {
		return
	}
	latest := pending[0]
	now := appstate.ApprovalNow()
	theme.ApplyCardElevation(
		ui.Row(c.Key("ov-approval-strip")).
			FillWidth().
			Padding(12, 16).
			Gap(12).
			AlignItems(ui.Center).
			Radius(10).
			Background(theme.SailBgSurface),
	).Children(func() {
		theme.SailStatusDot(c, theme.SailWarningInk)
		ui.Text(c, i18n.T("approval.strip-title", u.State.PendingApprovals)).
			FontSize(13).
			FontWeight(600).
			TextColor(theme.SailInkStrong).
			Shrink(0).
			SingleLine()
		ui.Text(c, appstate.ApprovalSourceLine(latest)).
			Grow(1).
			MinWidth(0).
			Font("monospace").
			FontSize(12).
			TextColor(theme.SailInkBody).
			SingleLine()
		ui.Text(c, appstate.ApprovalTTLLabel(latest, now)).
			FontSize(12).
			FontFeatures("tnum").
			TextColor(theme.SailWarningInk).
			Shrink(0).
			SingleLine()
		if theme.SailSmallPrimaryButton(c.Key("ov-approval-go"), i18n.T("approval.strip-go")).Clicked() {
			u.OpenLogsApproval(latest.ID)
		}
	})
}
