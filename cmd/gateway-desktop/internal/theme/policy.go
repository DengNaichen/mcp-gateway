package theme

import (
	"github.com/egoist/mygo/ui"
)

// policyEffectBadge renders a decision with the noise-reduced palette:
// allow stays a quiet dot, approve is warm, deny is red.
func PolicyEffectBadge(c *ui.Context, effect string) {
	switch effect {
	case "deny":
		SailBadge(c, "deny", ToneDanger)
	case "approve":
		SailBadge(c, "approve", ToneWarning)
	case "allow":
		SailQuietStatus(c, "allow", SailSuccessInk, SailInkStrong)
	case "":
	default:
		SailBadge(c, effect, ToneNeutral)
	}
}

func PolicyFormField(c *ui.Context, label string, fn func()) {
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(SailInkMuted).SingleLine()
		fn()
	})
}
