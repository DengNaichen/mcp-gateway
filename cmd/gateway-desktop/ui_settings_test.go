package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"
)

func TestSettingsTrustModeCard(t *testing.T) {
	cases := []struct {
		name   string
		access apitypes.AccessInfo
		label  string
		trust  string
	}{
		{"local", apitypes.AccessInfo{SecurityMode: apitypes.SecurityModeLocalGuardrail}, "Local Guardrail", "trust = declared"},
		{"shared", apitypes.AccessInfo{Shared: true, SecurityMode: apitypes.SecurityModeSharedBoundary, Actor: "alice"}, "Shared Boundary", "trust = authenticated"},
		// Older backends omit security_mode: infer from the access shape.
		{"legacyShared", apitypes.AccessInfo{Shared: true, Actor: "alice"}, "Shared Boundary", "trust = authenticated"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			i18n.WithLang(i18n.LangEN, func() {
				boot := apitypes.Bootstrap{Access: tc.access}
				u := NewDesktopUI(&gatewayRuntime{UIURL: "http://127.0.0.1:1", Mode: modeAttached})
				u.State = &boot
				u.Loading = false
				tester := ui.NewTester(func(c *ui.Context) {
					defer u.enterHeadlessFrame()()
					u.renderSettings(c)
				}, 1400, 1600)
				if !tester.HasText("Runtime trust mode") || !tester.HasText(tc.label) || !tester.HasText(tc.trust) {
					t.Fatalf("trust card missing %q / %q: %v", tc.label, tc.trust, tester.Texts())
				}
			})
		})
	}
}
