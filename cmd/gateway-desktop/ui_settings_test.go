package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"
)

func TestSettingsTrustModeCard(t *testing.T) {
	i18n.WithLang(i18n.LangEN, func() {
		boot := apitypes.Bootstrap{}
		u := NewDesktopUI(&gatewayRuntime{UIURL: "http://127.0.0.1:1", Mode: modeAttached})
		u.State = &boot
		u.Loading = false
		tester := ui.NewTester(func(c *ui.Context) {
			defer u.enterHeadlessFrame()()
			u.renderSettings(c)
		}, 1400, 1600)
		if !tester.HasText("Runtime trust mode") || !tester.HasText("Local Guardrail") || !tester.HasText("trust = declared") {
			t.Fatalf("trust card missing local guardrail text: %v", tester.Texts())
		}
	})
}
