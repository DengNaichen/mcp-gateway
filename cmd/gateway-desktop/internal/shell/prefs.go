package shell

import (
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

func (u *DesktopUI) renderSidebarLanguageSwitcher(c *ui.Context) {
	activeLang := i18n.Current()
	ui.Column(c).FillWidth().Padding(8, 12, 12, 12).Gap(6).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, i18n.T("app.lang.label")).
				Grow(1).
				FontSize(11.5).
				FontWeight(500).
				TextColor(theme.SailInkMuted).
				SingleLine()

			ui.Row(c).
				Background(theme.SailBgMuted).
				Border(1, theme.SailBorder).
				Radius(6).
				Padding(2).
				Gap(2).
				Children(func() {
					renderLangPill := func(lang i18n.Lang, labelKey string) {
						selected := activeLang == lang
						btn := ui.ButtonBase(c.Key("lang-"+string(lang))).
							Padding(3, 8).
							Radius(4).
							Cursor(ui.CursorPointer)
						textColor := theme.SailInkMuted
						weight := 500
						if selected {
							theme.ApplyControlElevation(
								btn.Background(theme.SailBgSurface).
									Border(theme.SailElevationBorderWidth, theme.SailSurfaceBorder),
								true,
							)
							textColor = theme.SailInkStrong
							weight = 600
						} else if btn.Hovered() {
							btn.Background(theme.SailBgHover)
							textColor = theme.SailInkBody
						}
						btn.Children(func() {
							ui.Text(c, i18n.T(labelKey)).
								FontSize(11).
								FontWeight(weight).
								TextColor(textColor).
								SingleLine()
						})
						if btn.Clicked() {
							u.SetLanguage(lang)
						}
					}
					renderLangPill(i18n.LangZH, "app.lang.zh")
					renderLangPill(i18n.LangEN, "app.lang.en")
				})
		})
	})
}
