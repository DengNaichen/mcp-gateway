package tui

import (
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/DengNaichen/mcp-gateway/internal/sailpalette"
)

// Sail palette from internal/sailpalette. Light and dark values resolve
// through the program's own renderer, never the global lipgloss renderer.
var (
	sailInkStrong    = lipgloss.AdaptiveColor{Light: sailpalette.Light.InkStrong, Dark: sailpalette.Dark.InkStrong}
	sailInkBody      = lipgloss.AdaptiveColor{Light: sailpalette.Light.InkBody, Dark: sailpalette.Dark.InkBody}
	sailInkMuted     = lipgloss.AdaptiveColor{Light: sailpalette.Light.InkMuted, Dark: sailpalette.Dark.InkMuted}
	sailInkFaint     = lipgloss.AdaptiveColor{Light: sailpalette.Light.InkFaint, Dark: sailpalette.Dark.InkFaint}
	sailBorderStrong = lipgloss.AdaptiveColor{Light: sailpalette.Light.BorderStrong, Dark: sailpalette.Dark.BorderStrong}
	sailAccent       = lipgloss.AdaptiveColor{Light: sailpalette.Light.Accent, Dark: sailpalette.Dark.Accent}
	sailSuccessInk   = lipgloss.AdaptiveColor{Light: sailpalette.Light.SuccessInk, Dark: sailpalette.Dark.SuccessInk}
	sailWarningInk   = lipgloss.AdaptiveColor{Light: sailpalette.Light.WarningInk, Dark: sailpalette.Dark.WarningInk}
	sailWarningBg    = lipgloss.AdaptiveColor{Light: sailpalette.Light.WarningBg, Dark: sailpalette.Dark.WarningBg}
	sailDangerInk    = lipgloss.AdaptiveColor{Light: sailpalette.Light.DangerInk, Dark: sailpalette.Dark.DangerInk}
	sailDangerBg     = lipgloss.AdaptiveColor{Light: sailpalette.Light.DangerBg, Dark: sailpalette.Dark.DangerBg}
	// The terminal maps these roles to different palette fields than the
	// desktop: the light selected-row tint is the info fill, and code blocks
	// sit on the subtle canvas in light mode and on navy in dark mode.
	sailAccentSoft = lipgloss.AdaptiveColor{Light: sailpalette.Light.InfoBg, Dark: sailpalette.Dark.AccentSoft}
	sailCodeBg     = lipgloss.AdaptiveColor{Light: sailpalette.Light.BgSubtle, Dark: sailpalette.Dark.NavyBg}
	// Terminal-only values with no desktop counterpart: the dark divider and
	// the dark success pill outline.
	sailDivider       = lipgloss.AdaptiveColor{Light: sailpalette.Light.BorderStrong, Dark: "#3a3a42"}
	sailSuccessBorder = lipgloss.AdaptiveColor{Light: sailpalette.Light.SuccessDot, Dark: "#22c55e"}
)

// Theme holds the styles of one program. The canvas background is never
// set, so the terminal's own theme and transparency show through; fills are
// reserved for the selected row, pills, code blocks and modals.
type Theme struct {
	r    *lipgloss.Renderer
	Dark bool
	Mono bool

	Strong, Body, Muted, Faint      lipgloss.Style
	Accent, AccentBold, Success     lipgloss.Style
	SuccessDim                      lipgloss.Style
	Warning, Danger, Divider        lipgloss.Style
	Selected, TabActive, TabIdle    lipgloss.Style
	PillWarn, PillDanger, Code, Key lipgloss.Style
	ModalBorder                     lipgloss.Style
}

// NewTheme builds styles on r. mono drops every color (NO_COLOR); dark picks
// the adaptive palette half.
func NewTheme(r *lipgloss.Renderer, dark, mono bool) *Theme {
	t := &Theme{r: r, Mono: mono}
	if mono {
		r.SetColorProfile(termenv.Ascii)
	}
	t.setDark(dark)
	return t
}

// Toggle switches between the light and dark palette at runtime (T).
func (t *Theme) Toggle() { t.setDark(!t.Dark) }

func (t *Theme) setDark(dark bool) {
	t.Dark = dark
	t.r.SetHasDarkBackground(dark)
	s := func() lipgloss.Style { return t.r.NewStyle() }
	t.Strong = s().Foreground(sailInkStrong).Bold(true)
	t.Body = s().Foreground(sailInkBody)
	t.Muted = s().Foreground(sailInkMuted)
	t.Faint = s().Foreground(sailInkFaint)
	t.Accent = s().Foreground(sailAccent)
	t.AccentBold = s().Foreground(sailAccent).Bold(true)
	t.Success = s().Foreground(sailSuccessInk)
	t.SuccessDim = s().Foreground(sailSuccessBorder)
	t.Warning = s().Foreground(sailWarningInk)
	t.Danger = s().Foreground(sailDangerInk)
	t.Divider = s().Foreground(sailDivider)
	t.Selected = s().Background(sailAccentSoft).Foreground(sailInkStrong)
	t.TabActive = s().Foreground(sailAccent).Bold(true).Underline(true)
	t.TabIdle = s().Foreground(sailInkMuted)
	t.PillWarn = s().Foreground(sailWarningInk).Background(sailWarningBg).Bold(true)
	t.PillDanger = s().Foreground(sailDangerInk).Background(sailDangerBg).Bold(true)
	t.Code = s().Foreground(sailInkBody).Background(sailCodeBg)
	t.Key = s().Foreground(sailAccent)
	t.ModalBorder = s().Foreground(sailBorderStrong)
}

// Status glyphs. In monochrome an error keeps a distinct shape.
func (t *Theme) dotReady() string   { return t.Success.Render("●") }
func (t *Theme) dotPending() string { return t.Warning.Render("◐") }
func (t *Theme) dotOff() string     { return t.Faint.Render("○") }
func (t *Theme) dotError() string {
	if t.Mono {
		return "✕"
	}
	return t.Danger.Render("●")
}

// pill renders a loud label; colored pills are reserved for RW, APPROVE,
// DENY and ERR. Monochrome keeps the brackets.
func (t *Theme) pill(label string, danger bool) string {
	if t.Mono {
		return "[" + label + "]"
	}
	if danger {
		return t.PillDanger.Render(" " + label + " ")
	}
	return t.PillWarn.Render(" " + label + " ")
}

// ThemeOptions selects the palette at startup.
type ThemeOptions struct {
	Mode    string // auto, dark or light
	NoColor bool
	Getenv  func(string) string
	Output  io.Writer
}

// ResolveTheme picks the palette without stalling over SSH:
//  1. NO_COLOR, TERM=dumb or -no-color: monochrome, no terminal query.
//  2. -theme dark|light or GATEWAY_TUI_THEME: that palette, no query.
//  3. auto: an OSC 11 background query bounded to 80 ms, else dark.
func ResolveTheme(opts ThemeOptions) (dark, mono bool) {
	getenv := opts.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	if opts.NoColor || getenv("NO_COLOR") != "" || getenv("TERM") == "dumb" {
		return true, true
	}
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" || mode == "auto" {
		mode = strings.ToLower(strings.TrimSpace(getenv("GATEWAY_TUI_THEME")))
	}
	switch mode {
	case "dark":
		return true, false
	case "light":
		return false, false
	}
	if f, ok := opts.Output.(*os.File); ok {
		return detectDarkBackground(f), false
	}
	return true, false
}

// parseBackgroundReply reads an OSC 11 answer such as
// "\x1b]11;rgb:1a1a/1a1a/1e1e\x07" and reports whether the color is dark.
func parseBackgroundReply(reply string) (dark, ok bool) {
	i := strings.Index(reply, "]11;rgb:")
	if i < 0 {
		return false, false
	}
	rest := reply[i+len("]11;rgb:"):]
	if end := strings.IndexAny(rest, "\x07\x1b"); end >= 0 {
		rest = rest[:end]
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 3 {
		return false, false
	}
	var rgb [3]float64
	for j, p := range parts {
		if len(p) == 0 || len(p) > 4 {
			return false, false
		}
		v, err := strconv.ParseUint(p, 16, 16)
		if err != nil {
			return false, false
		}
		rgb[j] = float64(v) / float64(uint64(1)<<(4*len(p))-1)
	}
	return 0.2126*rgb[0]+0.7152*rgb[1]+0.0722*rgb[2] < 0.5, true
}
