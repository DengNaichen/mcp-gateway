package app

import (
	"testing"

	"gatewaylab/internal/i18n"
)

func TestDesktopPrefsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if got := LoadDesktopPrefs(dir).Lang; got != string(i18n.LangZH) {
		t.Fatalf("default lang = %q, want %q", got, i18n.LangZH)
	}
	if err := saveDesktopPrefs(dir, desktopPrefs{Lang: "en-US"}); err != nil {
		t.Fatalf("saveDesktopPrefs: %v", err)
	}
	if got := LoadDesktopPrefs(dir).Lang; got != string(i18n.LangEN) {
		t.Fatalf("loaded lang = %q, want %q", got, i18n.LangEN)
	}
	i18n.WithLang(i18n.LangZH, func() {
		if got := ApplyDesktopPrefs(dir); got != i18n.LangEN || i18n.Current() != i18n.LangEN {
			t.Fatalf("applyDesktopPrefs = %q (current %q), want %q", got, i18n.Current(), i18n.LangEN)
		}
	})
}
