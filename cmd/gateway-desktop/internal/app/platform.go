package app

// ThemeSource is the saved appearance choice: follow the system, or force
// light or dark.
type ThemeSource string

const (
	ThemeSystem ThemeSource = "system"
	ThemeLight  ThemeSource = "light"
	ThemeDark   ThemeSource = "dark"
)

// ParseThemeSource maps a stored value to a ThemeSource, defaulting to
// ThemeSystem for empty or unknown values.
func ParseThemeSource(raw string) ThemeSource {
	switch ThemeSource(raw) {
	case ThemeLight, ThemeDark:
		return ThemeSource(raw)
	default:
		return ThemeSystem
	}
}

// Platform is the slice of OS integration the settings page drives. The
// desktop package implements it with mygo; tests leave Core.Platform nil.
type Platform interface {
	SetThemeSource(ThemeSource)

	OpenAtLogin() bool
	SetOpenAtLogin(bool) error

	// UpdatesSupported is false for builds without an updater (Dev).
	UpdatesSupported() bool
	CheckForUpdates()
	AutomaticUpdateChecks() bool
	SetAutomaticUpdateChecks(bool)

	ShowInFolder(path string)
}
