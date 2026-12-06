package desktop

import (
	"testing"

	"github.com/egoist/mygo"

	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/instance"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"
)

func TestDesktopPrefsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if got := LoadDesktopPrefs(dir); got.Lang != string(i18n.LangZH) || got.Theme != string(mygo.ThemeSystem) {
		t.Fatalf("defaults = %+v, want zh-CN and system", got)
	}
	if err := saveDesktopPrefs(dir, desktopPrefs{Lang: "en-US", Theme: "dark"}); err != nil {
		t.Fatalf("saveDesktopPrefs: %v", err)
	}
	if got := LoadDesktopPrefs(dir).Lang; got != string(i18n.LangEN) {
		t.Fatalf("loaded lang = %q, want %q", got, i18n.LangEN)
	}
	i18n.WithLang(i18n.LangZH, func() {
		lang, src := ApplyDesktopPrefs(dir)
		if lang != i18n.LangEN || i18n.Current() != i18n.LangEN || src != mygo.ThemeDark {
			t.Fatalf("ApplyDesktopPrefs = %q, %q (current %q), want en, dark", lang, src, i18n.Current())
		}
	})
}

func TestThemeAndLanguagePrefsDoNotOverwriteEachOther(t *testing.T) {
	dir := t.TempDir()
	i18n.WithLang(i18n.LangZH, func() {
		u := &localServices{Runtime: &instance.Connection{DataDir: dir}}

		u.SetThemeSource(mygo.ThemeDark)
		u.SetLanguage(i18n.LangEN)
		u.SetThemeSource("bogus")

		got := LoadDesktopPrefs(dir)
		if got.Lang != string(i18n.LangEN) || got.Theme != string(mygo.ThemeSystem) {
			t.Fatalf("prefs = %+v, want en and system", got)
		}
		if u.ThemeSource() != mygo.ThemeSystem {
			t.Fatalf("saved %q, want system", u.ThemeSource())
		}
	})
}

func TestAlwaysShowInDockPref(t *testing.T) {
	dir := t.TempDir()
	u := &localServices{Runtime: &instance.Connection{DataDir: dir}}

	if !u.AlwaysShowInDock() {
		t.Fatal("default AlwaysShowInDock = false, want true")
	}
	u.SetThemeSource(mygo.ThemeDark)
	u.SetAlwaysShowInDock(false)

	got := LoadDesktopPrefs(dir)
	if got.AlwaysShowInDockEnabled() {
		t.Fatal("AlwaysShowInDockEnabled = true after setting false, want false")
	}
	if got.Theme != string(mygo.ThemeDark) {
		t.Fatalf("Theme = %q after updating dock pref, want dark", got.Theme)
	}
	if u.AlwaysShowInDock() {
		t.Fatal("u.AlwaysShowInDock() = true, want false")
	}

	u.SetAlwaysShowInDock(true)
	if !u.AlwaysShowInDock() {
		t.Fatal("u.AlwaysShowInDock() = false after restoring true, want true")
	}
}
