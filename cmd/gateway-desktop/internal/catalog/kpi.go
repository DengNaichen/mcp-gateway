package catalog

import (
	"gatewaylab/cmd/gateway-desktop/internal/theme"

	"github.com/egoist/mygo/ui"
)

// sailKPICardSpec configures a sailKPICard metric card.
type sailKPICardSpec struct {
	Label   string
	Value   string
	Hint    string
	Tone    theme.BadgeTone
	OnClick func()
}

// sailKPICard renders a clean metric card with generous padding and optional click-to-filter state.
func sailKPICard(c *ui.Context, spec sailKPICardSpec) {
	tc := theme.ColorsForTone(spec.Tone)
	card := theme.ApplyCardElevation(
		ui.Column(c).
			Grow(1).
			FillHeight().
			MinWidth(176).
			Padding(18, 20).
			Gap(6).
			Radius(10).
			Background(theme.SailBgSurface),
	)
	if spec.OnClick != nil {
		card.Cursor(ui.CursorPointer)
		if card.Hovered() {
			card.Background(theme.SailBgHover).Border(1, theme.SailBorderStrong)
		}
		card.OnClick(spec.OnClick)
	}
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, spec.Label).FontSize(12).FontWeight(500).TextColor(theme.SailInkMuted).SingleLine()
			if spec.Tone == theme.ToneWarning || spec.Tone == theme.ToneDanger {
				theme.SailStatusDot(c, tc.Ink)
			}
		})
		ui.Text(c, spec.Value).FontSize(24).Bold().TextColor(theme.SailInkStrong).FontFeatures("tnum")
		if spec.Hint != "" {
			ui.Text(c, spec.Hint).FontSize(11.5).TextColor(theme.SailInkFaint).SingleLine()
		}
	})
}
