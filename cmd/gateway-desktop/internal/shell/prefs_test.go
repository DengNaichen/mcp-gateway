package shell

import (
	"testing"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/instance"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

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

		u.Navigate(appstate.ViewSettings)
		tester := ui.NewTester(func(c *ui.Context) {
			theme.ApplySailTheme(c)
			u.settings.RenderSettings(c)
		}, 900, 500)
		if err := tester.Click("General"); err != nil {
			t.Fatalf("open general tab: %v", err)
		}
		for _, want := range []string{"Settings", "Theme", "Language", "English"} {
			if !tester.HasText(want) {
				t.Fatalf("expected %q on the English general tab, texts=%v", want, tester.Texts())
			}
		}
	})
}
