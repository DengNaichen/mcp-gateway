package theme

import (
	"github.com/egoist/mygo/ui"
)

func LogsMetricTile(c *ui.Context, label, value, sub string, mono bool) {
	ui.Column(c).
		Grow(1).
		MinWidth(136).
		Padding(12, 14).
		Gap(4).
		Radius(8).
		Background(SailBgSubtle).
		Children(func() {
			ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(SailInkMuted).SingleLine()
			valElem := ui.Text(c, value).
				FontSize(15).
				Bold().
				TextColor(SailInkStrong).
				FontFeatures("tnum").
				SingleLine()
			if mono {
				valElem.Font("monospace")
			}
			if sub != "" {
				ui.Text(c, sub).FontSize(11).TextColor(SailInkFaint).SingleLine()
			}
		})
}
