package theme

import (
	_ "embed"

	"gatewaylab/internal/sailpalette"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/mcp.svg
var mcpLogoSVG []byte

// Stripe Sail / Linear design tokens, parsed from internal/sailpalette.
// setSailPalette assigns every token for the light or dark palette;
// applySailTheme refreshes them each frame from the system appearance.
var (
	SailBgCanvas, SailBgSurface, SailBgControl, SailBgSidebar ui.Color
	SailBgSubtle, SailBgMuted, SailBgHover                    ui.Color

	SailNavyBg, SailNavyHeader, SailNavyBorder, SailNavyText, SailNavyMuted ui.Color
	SailNavyControl, SailNavyControlHover                                   ui.Color

	SailInkStrong, SailInkBody, SailInkMuted, SailInkFaint ui.Color
	SailBorder, SailDivider, SailBorderStrong              ui.Color

	SailAccent, SailAccentHover, SailAccentPressed, SailAccentSoft, SailAccentBorder ui.Color
	SailOnAccent                                                                     ui.Color

	SailSuccessBg, SailSuccessBorder, SailSuccessInk ui.Color
	SailWarningBg, SailWarningBorder, SailWarningInk ui.Color
	SailWarningHover                                 ui.Color
	SailDangerBg, SailDangerBorder, SailDangerInk    ui.Color
	SailInfoBg, SailInfoBorder, SailInfoInk          ui.Color
	SailNeutralBg, SailNeutralBorder, SailNeutralInk ui.Color

	SailSurfaceBorder                                                   ui.Color
	SailElevationBorderWidth                                            float32
	SailDarkElevationRim                                                bool
	SailCardBorderTop, SailCardBorderMid, SailCardBorderBottom          ui.Color
	SailControlBorderTop, SailControlBorderMid, SailControlBorderBottom ui.Color

	SailControlShadow, SailCardShadow, SailFloatingShadow, SailModalShadow []sailpalette.Shadow
	SailModalBackdrop, SailDrawerBackdrop                                  ui.Color
)

func init() { setSailPalette(false) }

// setSailPalette swaps the Sail tokens for the light or dark palette.
func setSailPalette(dark bool) {
	p := sailpalette.For(dark)
	SailBgCanvas, SailBgSurface, SailBgControl, SailBgSidebar = ui.Hex(p.BgCanvas), ui.Hex(p.BgSurface), ui.Hex(p.BgControl), ui.Hex(p.BgSidebar)
	SailBgSubtle, SailBgMuted, SailBgHover = ui.Hex(p.BgSubtle), ui.Hex(p.BgMuted), ui.Hex(p.BgHover)
	SailNavyBg, SailNavyHeader, SailNavyBorder = ui.Hex(p.NavyBg), ui.Hex(p.NavyHeader), ui.Hex(p.NavyBorder)
	SailNavyText, SailNavyMuted = ui.Hex(p.NavyText), ui.Hex(p.NavyMuted)
	SailNavyControl, SailNavyControlHover = ui.Hex(p.NavyControl), ui.Hex(p.NavyControlHover)
	SailInkStrong, SailInkBody, SailInkMuted, SailInkFaint = ui.Hex(p.InkStrong), ui.Hex(p.InkBody), ui.Hex(p.InkMuted), ui.Hex(p.InkFaint)
	SailBorder, SailDivider, SailBorderStrong = ui.Hex(p.Border), ui.Hex(p.Divider), ui.Hex(p.BorderStrong)
	SailAccent, SailAccentHover, SailAccentPressed = ui.Hex(p.Accent), ui.Hex(p.AccentHover), ui.Hex(p.AccentPressed)
	SailAccentSoft, SailAccentBorder, SailOnAccent = ui.Hex(p.AccentSoft), ui.Hex(p.AccentBorder), ui.Hex(p.OnAccent)
	SailSuccessBg, SailSuccessBorder, SailSuccessInk = ui.Hex(p.SuccessBg), ui.Hex(p.SuccessBorder), ui.Hex(p.SuccessInk)
	SailWarningBg, SailWarningBorder, SailWarningInk = ui.Hex(p.WarningBg), ui.Hex(p.WarningBorder), ui.Hex(p.WarningInk)
	SailWarningHover = ui.Hex(p.WarningHover)
	SailDangerBg, SailDangerBorder, SailDangerInk = ui.Hex(p.DangerBg), ui.Hex(p.DangerBorder), ui.Hex(p.DangerInk)
	SailInfoBg, SailInfoBorder, SailInfoInk = ui.Hex(p.InfoBg), ui.Hex(p.InfoBorder), ui.Hex(p.InfoInk)
	SailNeutralBg, SailNeutralBorder, SailNeutralInk = ui.Hex(p.NeutralBg), ui.Hex(p.NeutralBorder), ui.Hex(p.NeutralInk)
	SailSurfaceBorder = ui.Hex(p.SurfaceBorder)
	SailElevationBorderWidth = p.ElevationBorderWidth
	SailDarkElevationRim = p.Rimmed
	SailCardBorderTop, SailCardBorderMid, SailCardBorderBottom = ui.Hex(p.CardRim.Top), ui.Hex(p.CardRim.Mid), ui.Hex(p.CardRim.Bottom)
	SailControlBorderTop, SailControlBorderMid, SailControlBorderBottom = ui.Hex(p.ControlRim.Top), ui.Hex(p.ControlRim.Mid), ui.Hex(p.ControlRim.Bottom)
	SailControlShadow, SailCardShadow, SailFloatingShadow, SailModalShadow = p.ControlShadow, p.CardShadow, p.FloatingShadow, p.ModalShadow
	SailModalBackdrop, SailDrawerBackdrop = ui.Hex(p.ModalBackdrop), ui.Hex(p.DrawerBackdrop)
}

// applyModalSurface styles a dialog or drawer panel: rounded surface, hairline
// border and the modal shadow.
func ApplyModalSurface(panel ui.Element) ui.Element {
	return ApplyShadow(panel.Radius(10).Background(SailBgSurface).Border(1, SailBorder), SailModalShadow)
}

// applyShadow adds the outer shadow layers of an elevation token.
func ApplyShadow(el ui.Element, layers []sailpalette.Shadow) ui.Element {
	for _, l := range layers {
		el.Shadow(0, l.Y, l.Blur, 0, ui.Hex(l.Color))
	}
	return el
}

// BadgeTone identifies semantic status styling for high-signal pills and alerts.
type BadgeTone uint8

const (
	ToneNeutral BadgeTone = iota
	ToneSuccess
	ToneWarning
	ToneDanger
	ToneInfo
	ToneAccent
)

type toneColors struct {
	Bg     ui.Color
	Border ui.Color
	Ink    ui.Color
}

func ColorsForTone(tone BadgeTone) toneColors {
	switch tone {
	case ToneSuccess:
		return toneColors{Bg: SailSuccessBg, Border: SailSuccessBorder, Ink: SailSuccessInk}
	case ToneWarning:
		return toneColors{Bg: SailWarningBg, Border: SailWarningBorder, Ink: SailWarningInk}
	case ToneDanger:
		return toneColors{Bg: SailDangerBg, Border: SailDangerBorder, Ink: SailDangerInk}
	case ToneInfo:
		return toneColors{Bg: SailInfoBg, Border: SailInfoBorder, Ink: SailInfoInk}
	case ToneAccent:
		return toneColors{Bg: SailAccentSoft, Border: SailAccentBorder, Ink: SailAccent}
	default:
		return toneColors{Bg: SailNeutralBg, Border: SailNeutralBorder, Ink: SailNeutralInk}
	}
}

// Crisp Lucide-style SVG icons for navigation and actions.
var (
	IconLogo = ui.MustParseSVG(mcpLogoSVG)

	IconHome = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M15 21v-8a1 1 0 0 0-1-1h-4a1 1 0 0 0-1 1v8"/><path d="M3 10a2 2 0 0 1 .709-1.528l7-5.999a2 2 0 0 1 2.582 0l7 5.999A2 2 0 0 1 21 10v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>`))

	IconServer = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect width="20" height="8" x="2" y="2" rx="2" ry="2"/><rect width="20" height="8" x="2" y="14" rx="2" ry="2"/><line x1="6" x2="6.01" y1="6" y2="6"/><line x1="6" x2="6.01" y1="18" y2="18"/></svg>`))

	IconMarket = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect width="7" height="7" x="3" y="3" rx="1.5"/><rect width="7" height="7" x="14" y="3" rx="1.5"/><rect width="7" height="7" x="3" y="14" rx="1.5"/><rect width="7" height="7" x="14" y="14" rx="1.5"/></svg>`))

	IconLayers = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m12.83 2.18a2 2 0 0 0-1.66 0L2.6 6.08a1 1 0 0 0 0 1.83l8.58 3.91a2 2 0 0 0 1.66 0l8.58-3.9a1 1 0 0 0 0-1.83Z"/><path d="m22 17.65-9.17 4.16a2 2 0 0 1-1.66 0L2 17.65"/><path d="m22 12.65-9.17 4.16a2 2 0 0 1-1.66 0L2 12.65"/></svg>`))

	IconFolderGit = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M9 20H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H20a2 2 0 0 1 2 2v5"/><circle cx="13" cy="12" r="2"/><path d="M18 19c-2.8 0-5-2.2-5-5v8"/><circle cx="20" cy="19" r="2"/></svg>`))

	IconShield = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/></svg>`))

	IconActivity = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M22 12h-2.48a2 2 0 0 0-1.93 1.46l-2.35 8.36a.25.25 0 0 1-.48 0L9.24 2.18a.25.25 0 0 0-.48 0l-2.35 8.36A2 2 0 0 1 4.49 12H2"/></svg>`))

	IconWaypoints = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="4.5" r="2.5"/><path d="m10.2 6.3-3.9 3.9"/><circle cx="4.5" cy="12" r="2.5"/><path d="M7 12h10"/><circle cx="19.5" cy="12" r="2.5"/><path d="m13.8 17.7 3.9-3.9"/><circle cx="12" cy="19.5" r="2.5"/></svg>`))

	IconGantt = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M10 6h8"/><path d="M12 16h6"/><path d="M3 3v16a2 2 0 0 0 2 2h16"/><path d="M8 11h7"/></svg>`))

	IconRefresh = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/></svg>`))

	IconSettings = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M9.671 4.136a2.34 2.34 0 0 1 4.659 0 2.34 2.34 0 0 0 3.319 1.915 2.34 2.34 0 0 1 2.33 4.033 2.34 2.34 0 0 0 0 3.831 2.34 2.34 0 0 1-2.33 4.033 2.34 2.34 0 0 0-3.319 1.915 2.34 2.34 0 0 1-4.659 0 2.34 2.34 0 0 0-3.32-1.915 2.34 2.34 0 0 1-2.33-4.033 2.34 2.34 0 0 0 0-3.831A2.34 2.34 0 0 1 6.35 6.051a2.34 2.34 0 0 0 3.319-1.915"/><circle cx="12" cy="12" r="3"/></svg>`))

	IconChevronRight = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m9 18 6-6-6-6"/></svg>`))

	IconArrowUpRight = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M7 17 17 7M7 7h10v10"/></svg>`))
)

// applySailTheme follows the system appearance while preserving the decluttered palette.
func ApplySailTheme(c *ui.Context) {
	dark := c.Theme().Dark
	setSailPalette(dark)
	base := ui.LightTheme()
	if dark {
		base = ui.DarkTheme()
	}
	t := *base.WithAccent(SailAccent)
	t.Background = SailBgCanvas
	t.Surface = SailBgSubtle
	t.SurfaceHover = SailBgHover
	t.SurfacePressed = SailBgMuted
	t.Border = SailBorder
	t.Text = SailInkBody
	t.TextMuted = SailInkMuted
	t.Accent = SailAccent
	t.AccentHover = SailAccentHover
	t.AccentPressed = SailAccentPressed
	t.AccentText = SailOnAccent
	t.InactiveAccent = SailAccent
	t.Danger = SailDangerInk
	t.Warning = SailWarningInk
	t.Success = SailSuccessInk
	t.Focus = SailAccent
	t.Inverse = SailNavyBg
	t.InverseText = SailNavyText
	if dark {
		t.Inverse = SailBgMuted
		t.InverseText = SailInkStrong
	}
	t.Radius = 6
	t.Spacing = 4
	t.FontSize = 13.5
	c.SetTheme(&t)
}

// applyCardElevation adds the surface border and outer shadow (with a top-lit border gradient in dark mode).
func ApplyCardElevation(el ui.Element) ui.Element {
	ApplyShadow(el.Border(SailElevationBorderWidth, SailSurfaceBorder), SailCardShadow)
	if SailDarkElevationRim {
		el.BorderLinearGradient(ui.LinearGradient{
			Angle: 180,
			Stops: []ui.GradientStop{
				{Color: SailCardBorderTop, At: 0},
				{Color: SailCardBorderMid, At: 0.14},
				{Color: SailCardBorderBottom, At: 0.36},
				{Color: SailCardBorderBottom, At: 1},
			},
		})
	}
	return el
}

// applyControlElevation adds the raised control outer shadow (with a top-lit border gradient in dark mode).
func ApplyControlElevation(el ui.Element, withRim bool) ui.Element {
	ApplyShadow(el, SailControlShadow)
	if withRim && SailDarkElevationRim {
		el.Border(SailElevationBorderWidth, SailSurfaceBorder).BorderLinearGradient(ui.LinearGradient{
			Angle: 180,
			Stops: []ui.GradientStop{
				{Color: SailControlBorderTop, At: 0},
				{Color: SailControlBorderMid, At: 0.14},
				{Color: SailControlBorderBottom, At: 0.36},
				{Color: SailControlBorderBottom, At: 1},
			},
		})
	}
	return el
}
