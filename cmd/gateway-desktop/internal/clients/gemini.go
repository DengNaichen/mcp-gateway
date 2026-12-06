package clients

import (
	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/clientplugin"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

func (u *Page) renderGeminiRow(c *ui.Context, st *appstate.ClientsPageState) {
	row := ui.Row(c).FillWidth().Padding(14, 18).Gap(12).AlignItems(ui.Center).Justify(ui.SpaceBetween)
	if len(st.PluginStatuses) > 0 || len(st.ClientStatuses) > 0 {
		row.BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider)
	}
	row.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			icon, _ := theme.ClientIcon(clientplugin.GeminiAgent)
			ui.Image(c, icon).Size(26, 26).TextColor(theme.SailInkStrong)
			ui.Text(c, appstate.AgentDisplayName(clientplugin.GeminiAgent)).FontSize(14).Bold().TextColor(theme.SailInkStrong).SingleLine()
		})
		ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
			if theme.SailSmallButton(c.Key("setup"), i18n.T("ops.gemini-setup")).Clicked() {
				st.ShowGeminiGuide = true
			}
			if u.ClientPlugins != nil {
				ui.Box(c).Size(28, 28).Shrink(0)
			}
		})
	})
}

func (u *Page) renderGeminiGuide(c *ui.Context, st *appstate.ClientsPageState) {
	if !st.ShowGeminiGuide {
		return
	}
	name := buildinfo.Current().Name
	command := clientplugin.GeminiSetupCommand(u.ClientEndpoint())
	ui.DialogBase(c.Key("gemini-setup-dialog"), &st.ShowGeminiGuide, func(backdrop, panel ui.Element) {
		backdrop.Background(theme.SailModalBackdrop).Padding(24)
		panel.Width(600).MaxWidthPercent(94)
		theme.ApplyModalSurface(panel).Clip()

		ui.Row(c).FillWidth().Padding(16, 20).BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider).
			AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, i18n.T("ops.gemini-setup-title")).FontSize(15).Bold().TextColor(theme.SailInkStrong)
			if theme.SailSmallButton(c.Key("close"), i18n.T("ops.close")).Clicked() {
				st.ShowGeminiGuide = false
			}
		})
		ui.Column(c).FillWidth().Padding(18, 20).Gap(12).Children(func() {
			ui.Text(c, i18n.T("ops.gemini-open-local-mcp")).FontSize(13).LineHeight(1.5).TextColor(theme.SailInkStrong)
			ui.Text(c, i18n.T("ops.gemini-paste-command", name)).FontSize(13).LineHeight(1.5).TextColor(theme.SailInkStrong)
			if command != "" {
				theme.SailCodeBlock(c, i18n.T("ops.gemini-command"), command, nil)
			}
			ui.Text(c, i18n.T("ops.gemini-test-connection", name)).FontSize(13).LineHeight(1.5).TextColor(theme.SailInkStrong)
			ui.Text(c, i18n.T("ops.gemini-scope-note")).FontSize(12.5).LineHeight(1.5).TextColor(theme.SailInkMuted)
		})
	})
}
