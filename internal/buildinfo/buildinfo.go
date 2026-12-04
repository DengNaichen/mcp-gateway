// Package buildinfo defines compile-time identity. Unconfigured Go builds are Dev.
package buildinfo

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime/debug"
	"strings"
)

// Set only by the build entry point using linker flags, never runtime environment.
var channel = "dev"
var revision = ""

//go:embed profiles.json
var profilesJSON []byte

type Profile struct {
	Name       string `json:"name"`
	Identifier string `json:"identifier"`
	Slug       string `json:"slug"`
	CLI        string `json:"cli"`
	CLIAlias   string `json:"cliAlias"`
	Port       int    `json:"port"`
}
type Identity struct {
	Profile
	Channel string `json:"channel"`
	Version string `json:"version"`
}

// PluginAPI is the app-to-plugin contract this build speaks: the MCP tool
// schemas, the Gateway HTTP endpoints the Hook calls, the gatewayctl commands
// the skills use, and the installer's template variables. Level is raised on
// any change to that contract; MinLevel is raised when the app stops serving
// plugins built against an older level.
type PluginAPI struct {
	Level    int `json:"level"`
	MinLevel int `json:"minLevel"`
}

// Supports reports whether a plugin built against level works with this app.
func (a PluginAPI) Supports(level int) bool { return level >= a.MinLevel && level <= a.Level }

var current, pluginVersion, pluginAPI = resolve()

func Current() Identity         { return current }
func PluginVersion() string     { return pluginVersion }
func PluginAPIRange() PluginAPI { return pluginAPI }

func resolve() (Identity, string, PluginAPI) {
	var profiles struct {
		Version       string    `json:"version"`
		PluginVersion string    `json:"pluginVersion"`
		PluginAPI     PluginAPI `json:"pluginApi"`
		Stable, Dev   Profile
	}
	if err := json.Unmarshal(profilesJSON, &profiles); err != nil {
		panic(err)
	}
	api := profiles.PluginAPI
	if api.MinLevel < 1 || api.MinLevel > api.Level {
		panic(fmt.Sprintf("invalid pluginApi levels: %+v", api))
	}
	switch channel {
	case "stable":
		return Identity{profiles.Stable, channel, profiles.Version}, profiles.PluginVersion, api
	case "dev":
		rev := revision
		if rev == "" {
			if info, ok := debug.ReadBuildInfo(); ok {
				dirty := false
				for _, s := range info.Settings {
					if s.Key == "vcs.revision" {
						rev = s.Value
						if len(rev) > 8 {
							rev = rev[:8]
						}
					}
					if s.Key == "vcs.modified" && s.Value == "true" {
						dirty = true
					}
				}
				if dirty && rev != "" {
					rev += ".dirty"
				}
			}
		}
		if rev == "" {
			rev = "local"
		}
		suffix := "-dev." + rev
		return Identity{profiles.Dev, channel, profiles.Version + suffix}, profiles.PluginVersion + suffix, api
	default:
		panic("unknown build channel: " + channel)
	}
}
func DefaultAddr() string { return fmt.Sprintf("127.0.0.1:%d", current.Port) }

// DataIdentity avoids advertising a user's filesystem path in health responses.
func DataIdentity(path string) string {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	if real, e := filepath.EvalSymlinks(absolute); e == nil {
		absolute = real
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(absolute)))
}

// EnvironmentKey keeps production data/endpoint overrides out of Dev launches.
func EnvironmentKey(key string) string {
	if current.Channel == "dev" {
		return "GATEWAY_DEV_" + strings.TrimPrefix(key, "GATEWAY_")
	}
	return key
}
