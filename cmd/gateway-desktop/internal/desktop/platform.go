package desktop

import (
	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

// mygoPlatform implements appstate.Platform with mygo.
type mygoPlatform struct{}

var _ appstate.Platform = mygoPlatform{}

func themeSource(src appstate.ThemeSource) mygo.ThemeSource {
	switch src {
	case appstate.ThemeLight:
		return mygo.ThemeLight
	case appstate.ThemeDark:
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

func (mygoPlatform) SetThemeSource(src appstate.ThemeSource) { mygo.Theme.SetSource(themeSource(src)) }

func (mygoPlatform) OpenAtLogin() bool              { return mygo.App.OpenAtLogin() }
func (mygoPlatform) SetOpenAtLogin(open bool) error { return mygo.App.SetOpenAtLogin(open) }

// UpdatesSupported matches setup in Run: only Stable registers the updater.
func (mygoPlatform) UpdatesSupported() bool { return buildinfo.Current().Channel == "stable" }

func (mygoPlatform) CheckForUpdates()                 { updater.CheckForUpdates() }
func (mygoPlatform) AutomaticUpdateChecks() bool      { return updater.AutomaticChecks() }
func (mygoPlatform) SetAutomaticUpdateChecks(on bool) { updater.SetAutomaticChecks(on) }

func (mygoPlatform) ShowInFolder(path string) { mygo.Shell.ShowItemInFolder(path) }
