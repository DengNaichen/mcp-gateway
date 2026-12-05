package shell

import (
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

func (u *DesktopUI) openQuickSearch() {
	u.searchQuery = ""
	u.searchOpen = true
}

func (u *DesktopUI) renderQuickSearch(c *ui.Context) {
	ui.DialogBase(c.Key("quick-search"), &u.searchOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(theme.SailModalBackdrop).Justify(ui.Start).Padding(84, 16, 16, 16)
		theme.ApplyModalSurface(panel.Width(600).MaxWidthPercent(100).MaxHeightPercent(85)).Clip()
		theme.SailSearchField(c.Key("quick-search-input"), &u.searchQuery).
			Placeholder(i18n.T("services.search.placeholder")).FillWidth().Height(48).AutoFocus()
		ui.Scroll(c.Key("quick-search-results")).FillWidth().MaxHeight(420).Padding(4, 0).Children(func() {
			if !u.services.SearchRegistry(c, u.searchQuery, true, 10, func() { u.searchOpen = false }) {
				ui.Text(c, i18n.T("services.search.no_match")).Padding(20).TextColor(theme.SailInkMuted)
			}
		})
	})
}
