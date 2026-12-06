package shell

import (
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

var iconQuickSearch = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg>`))

func (u *DesktopUI) openQuickSearch() {
	u.searchQuery = ""
	u.searchOpen = true
}

func (u *DesktopUI) renderQuickSearch(c *ui.Context) {
	ui.DialogBase(c.Key("quick-search"), &u.searchOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(theme.SailModalBackdrop).Justify(ui.Start).Padding(84, 16, 16, 16)
		theme.ApplyModalSurface(panel.Width(560).MaxWidthPercent(100).MaxHeightPercent(85).Radius(12)).Clip()
		ui.Row(c).FillWidth().Padding(8, 14).Gap(8).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider).Children(func() {
			theme.SailSearchField(c.Key("quick-search-input"), &u.searchQuery).
				Placeholder(i18n.T("services.search.placeholder")).Grow(1).MinWidth(0).Height(34).AutoFocus()
			ui.Text(c, "ESC").Font("monospace").FontSize(11).TextColor(theme.SailInkFaint).Shrink(0)
		})
		ui.Scroll(c.Key("quick-search-results")).FillWidth().MaxHeight(360).Padding(6).Children(func() {
			if !u.services.SearchRegistry(c, u.searchQuery, true, true, 10, func() { u.searchOpen = false }) {
				ui.Text(c, i18n.T("services.search.no_match")).Padding(28).TextColor(theme.SailInkMuted)
			}
		})
	})
}
