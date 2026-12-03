package shell

import (
	"testing"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/instance"
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

func TestDesktopUISetLanguagePersistsAndNotifies(t *testing.T) {
	dir := t.TempDir()
	i18n.WithLang(i18n.LangZH, func() {
		u := NewDesktopUI(appstate.NewCore(&instance.Connection{DataDir: dir}))
		var notified i18n.Lang
		u.OnLanguageChanged = func(lang i18n.Lang) {
			notified = lang
		}

		u.SetLanguage(i18n.LangEN)
		if i18n.Current() != i18n.LangEN {
			t.Fatalf("current lang = %q, want %q", i18n.Current(), i18n.LangEN)
		}
		if notified != i18n.LangEN {
			t.Fatalf("notified lang = %q, want %q", notified, i18n.LangEN)
		}
		if got := appstate.LoadDesktopPrefs(dir).Lang; got != string(i18n.LangEN) {
			t.Fatalf("persisted lang = %q, want %q", got, i18n.LangEN)
		}

		tester := ui.NewTester(func(c *ui.Context) {
			theme.ApplySailTheme(c)
			u.renderSidebarLanguageSwitcher(c)
		}, 240, 80)
		if !tester.HasText("Language") {
			t.Fatalf("expected English language switcher label")
		}
	})
}
