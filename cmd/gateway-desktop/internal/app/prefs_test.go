package app

import (
	"testing"

	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/instance"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"
)

func TestDesktopPrefsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if got := LoadDesktopPrefs(dir); got.Lang != string(i18n.LangZH) || got.Theme != string(ThemeSystem) {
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
		if lang != i18n.LangEN || i18n.Current() != i18n.LangEN || src != ThemeDark {
			t.Fatalf("ApplyDesktopPrefs = %q, %q (current %q), want en, dark", lang, src, i18n.Current())
		}
	})
}

type fakePlatform struct {
	Platform
	theme ThemeSource
}

func (f *fakePlatform) SetThemeSource(s ThemeSource) { f.theme = s }

func TestThemeAndLanguagePrefsDoNotOverwriteEachOther(t *testing.T) {
	dir := t.TempDir()
	i18n.WithLang(i18n.LangZH, func() {
		plat := &fakePlatform{}
		u := NewCore(&instance.Connection{DataDir: dir})
		u.Platform = plat

		u.SetThemeSource(ThemeDark)
		u.SetLanguage(i18n.LangEN)
		u.SetThemeSource("bogus")

		got := LoadDesktopPrefs(dir)
		if got.Lang != string(i18n.LangEN) || got.Theme != string(ThemeSystem) {
			t.Fatalf("prefs = %+v, want en and system", got)
		}
		if plat.theme != ThemeSystem || u.ThemeSource() != ThemeSystem {
			t.Fatalf("applied %q, saved %q, want system", plat.theme, u.ThemeSource())
		}
	})
}
