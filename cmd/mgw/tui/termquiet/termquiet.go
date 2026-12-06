// Package termquiet keeps Bubble Tea from querying the terminal when
// mgw starts.
//
// bubbletea v1's package initializer calls lipgloss.HasDarkBackground,
// which sends an OSC 11 background query on a terminal stdout and waits up
// to termenv's fixed five-second timeout for an answer, consuming any keys
// typed meanwhile. That would stall every mgw command over SSH, not
// only the TUI. Marking the default renderer's background as explicit
// makes that call return at once. The TUI resolves the real palette
// itself, with an 80 ms bound (see tui.ResolveTheme).
//
// Go initializes packages in import-path order once their imports are
// initialized, so this package (github.com/DengNaichen/mcp-gateway/...) runs before
// github.com/charmbracelet/bubbletea, which also waits for lipgloss.
// TestNoTerminalQueryAtStartup in cmd/mgw pins the behavior.
package termquiet

import "github.com/charmbracelet/lipgloss"

func init() { lipgloss.SetHasDarkBackground(true) }
