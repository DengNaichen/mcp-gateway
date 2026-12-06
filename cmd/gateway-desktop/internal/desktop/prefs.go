package desktop

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"

	"github.com/DengNaichen/mcp-gateway/internal/i18n"
)

const desktopPrefsFilename = "desktop-prefs.json"

// desktopPrefs are desktop-only preferences kept in the channel's data
// directory, so Dev and Stable never share them.
type desktopPrefs struct {
	Lang             string `json:"lang"`
	Theme            string `json:"theme,omitempty"`
	AlwaysShowInDock *bool  `json:"alwaysShowInDock,omitempty"`
}

func (p desktopPrefs) AlwaysShowInDockEnabled() bool {
	return p.AlwaysShowInDock == nil || *p.AlwaysShowInDock
}

func (p desktopPrefs) normalized() desktopPrefs {
	if norm, ok := i18n.NormalizeLang(p.Lang); ok {
		p.Lang = string(norm)
	} else {
		p.Lang = string(i18n.LangZH)
	}
	p.Theme = string(parseThemeSource(p.Theme))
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
func ApplyDesktopPrefs(dataDir string) (i18n.Lang, mygo.ThemeSource) {
	prefs := LoadDesktopPrefs(dataDir)
	lang, _ := i18n.NormalizeLang(prefs.Lang)
	i18n.Set(lang)
	return lang, mygo.ThemeSource(prefs.Theme)
}

func (u *localServices) updateDesktopPrefs(edit func(*desktopPrefs)) {
	u.prefsMu.Lock()
	defer u.prefsMu.Unlock()
	dir := u.Runtime.DataDir
	if dir == "" {
		return
	}
	prefs := LoadDesktopPrefs(dir)
	edit(&prefs)
	if err := saveDesktopPrefs(dir, prefs); err != nil {
		slog.Warn("save desktop preferences", "error", err)
	}
}

// SetLanguage saves the active language in the channel data directory.
func (u *localServices) SetLanguage(lang i18n.Lang) {
	norm, ok := i18n.NormalizeLang(string(lang))
	if !ok || norm == i18n.Current() {
		return
	}
	i18n.Set(norm)
	u.updateDesktopPrefs(func(p *desktopPrefs) { p.Lang = string(norm) })
}

// ThemeSource returns the saved appearance choice.
func (u *localServices) ThemeSource() mygo.ThemeSource {
	return mygo.ThemeSource(LoadDesktopPrefs(u.Runtime.DataDir).Theme)
}

// SetThemeSource persists the appearance choice.
func (u *localServices) SetThemeSource(src mygo.ThemeSource) {
	src = parseThemeSource(string(src))
	u.updateDesktopPrefs(func(p *desktopPrefs) { p.Theme = string(src) })
}

// AlwaysShowInDock returns whether the macOS Dock icon stays visible when the window is closed.
func (u *localServices) AlwaysShowInDock() bool {
	return LoadDesktopPrefs(u.Runtime.DataDir).AlwaysShowInDockEnabled()
}

// SetAlwaysShowInDock persists whether the macOS Dock icon stays visible when the window is closed.
func (u *localServices) SetAlwaysShowInDock(show bool) {
	u.updateDesktopPrefs(func(p *desktopPrefs) {
		v := show
		p.AlwaysShowInDock = &v
	})
}

func parseThemeSource(raw string) mygo.ThemeSource {
	switch mygo.ThemeSource(raw) {
	case mygo.ThemeLight, mygo.ThemeDark:
		return mygo.ThemeSource(raw)
	default:
		return mygo.ThemeSystem
	}
}
