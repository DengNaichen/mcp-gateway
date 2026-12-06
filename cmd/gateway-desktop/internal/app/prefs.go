package app

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/DengNaichen/mcp-gateway/internal/i18n"
)

const desktopPrefsFilename = "desktop-prefs.json"

// desktopPrefs are desktop-only preferences kept in the channel's data
// directory, so Dev and Stable never share them.
type desktopPrefs struct {
	Lang  string `json:"lang"`
	Theme string `json:"theme,omitempty"`
}

func (p desktopPrefs) normalized() desktopPrefs {
	if norm, ok := i18n.NormalizeLang(p.Lang); ok {
		p.Lang = string(norm)
	} else {
		p.Lang = string(i18n.LangZH)
	}
	p.Theme = string(ParseThemeSource(p.Theme))
	return p
}

func desktopPrefsPath(dataDir string) string {
	dir := strings.TrimSpace(dataDir)
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, desktopPrefsFilename)
}

func LoadDesktopPrefs(dataDir string) desktopPrefs {
	var prefs desktopPrefs
	if path := desktopPrefsPath(dataDir); path != "" {
		if raw, err := os.ReadFile(path); err == nil { //nolint:gosec // G304: path is resolved inside the user's local desktop data directory
			if err := json.Unmarshal(raw, &prefs); err != nil {
				prefs = desktopPrefs{}
			}
		}
	}
	return prefs.normalized()
}

func saveDesktopPrefs(dataDir string, prefs desktopPrefs) error {
	path := desktopPrefsPath(dataDir)
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(prefs.normalized(), "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o600)
}

// ApplyDesktopPrefs activates the saved language and returns the saved
// appearance for the caller to hand to the platform before the first window.
func ApplyDesktopPrefs(dataDir string) (i18n.Lang, ThemeSource) {
	prefs := LoadDesktopPrefs(dataDir)
	lang, _ := i18n.NormalizeLang(prefs.Lang)
	i18n.Set(lang)
	return lang, ThemeSource(prefs.Theme)
}

func (u *Core) dataDir() string {
	if u.Runtime == nil {
		return ""
	}
	return strings.TrimSpace(u.Runtime.DataDir)
}

func (u *Core) updateDesktopPrefs(edit func(*desktopPrefs)) {
	dir := u.dataDir()
	if dir == "" {
		return
	}
	prefs := LoadDesktopPrefs(dir)
	edit(&prefs)
	if err := saveDesktopPrefs(dir, prefs); err != nil {
		slog.Warn("save desktop preferences", "error", err)
	}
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
	u.updateDesktopPrefs(func(p *desktopPrefs) { p.Lang = string(norm) })
	if u.OnLanguageChanged != nil {
		u.OnLanguageChanged(norm)
	}
	u.UpdateUI(func() {})
}

// ThemeSource returns the saved appearance choice.
func (u *Core) ThemeSource() ThemeSource {
	return ThemeSource(LoadDesktopPrefs(u.dataDir()).Theme)
}

// SetThemeSource persists the appearance choice and applies it.
func (u *Core) SetThemeSource(src ThemeSource) {
	src = ParseThemeSource(string(src))
	u.updateDesktopPrefs(func(p *desktopPrefs) { p.Theme = string(src) })
	if u.Platform != nil {
		u.Platform.SetThemeSource(src)
	}
	u.UpdateUI(func() {})
}
