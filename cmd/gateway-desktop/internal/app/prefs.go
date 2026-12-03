package app

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"gatewaylab/internal/i18n"
)

const desktopPrefsFilename = "desktop-prefs.json"

type desktopPrefs struct {
	Lang string `json:"lang"`
}

func desktopPrefsPath(dataDir string) string {
	dir := strings.TrimSpace(dataDir)
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, desktopPrefsFilename)
}

func LoadDesktopPrefs(dataDir string) desktopPrefs {
	path := desktopPrefsPath(dataDir)
	if path == "" {
		return desktopPrefs{Lang: string(i18n.LangZH)}
	}
	raw, err := os.ReadFile(path) //nolint:gosec // G304: path is resolved inside the user's local desktop data directory
	if err != nil {
		return desktopPrefs{Lang: string(i18n.LangZH)}
	}
	var prefs desktopPrefs
	if err := json.Unmarshal(raw, &prefs); err != nil {
		return desktopPrefs{Lang: string(i18n.LangZH)}
	}
	if norm, ok := i18n.NormalizeLang(prefs.Lang); ok {
		prefs.Lang = string(norm)
	} else {
		prefs.Lang = string(i18n.LangZH)
	}
	return prefs
}

func saveDesktopPrefs(dataDir string, prefs desktopPrefs) error {
	path := desktopPrefsPath(dataDir)
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if norm, ok := i18n.NormalizeLang(prefs.Lang); ok {
		prefs.Lang = string(norm)
	} else {
		prefs.Lang = string(i18n.LangZH)
	}
	raw, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o600)
}

func ApplyDesktopPrefs(dataDir string) i18n.Lang {
	prefs := LoadDesktopPrefs(dataDir)
	lang, ok := i18n.NormalizeLang(prefs.Lang)
	if !ok {
		lang = i18n.LangZH
	}
	i18n.Set(lang)
	return lang
}

// SetLanguage updates the active UI language, persists it to desktop-prefs.json
// when a runtime data directory is available, notifies listeners (such as menus),
// and requests a UI re-render.
func (u *Core) SetLanguage(lang i18n.Lang) {
	norm, ok := i18n.NormalizeLang(string(lang))
	if !ok || norm == i18n.Current() {
		return
	}
	i18n.Set(norm)
	if u.Runtime != nil && strings.TrimSpace(u.Runtime.DataDir) != "" {
		if err := saveDesktopPrefs(u.Runtime.DataDir, desktopPrefs{Lang: string(norm)}); err != nil {
			slog.Warn("save desktop language preference", "error", err)
		}
	}
	if u.OnLanguageChanged != nil {
		u.OnLanguageChanged(norm)
	}
	u.UpdateUI(func() {})
}
