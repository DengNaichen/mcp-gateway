package main

import (
	_ "embed"
	"regexp"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"

	"gatewaylab/internal/i18n"
)

//go:embed assets/mcp.svg
var mcpLogoSVG []byte

// Stripe Sail / Linear design tokens; refreshed from the system appearance each frame.
var (
	SailBgCanvas  = ui.Hex("#ffffff")
	SailBgSurface = ui.Hex("#ffffff")
	SailBgControl = ui.Hex("#ffffff")
	SailBgSidebar = ui.Hex("#f8fafc")
	SailBgSubtle  = ui.Hex("#f7f9fc")
	SailBgMuted   = ui.Hex("#eef2f6")
	SailBgHover   = ui.Hex("#f3f6fa")

	SailNavyBg     = ui.Hex("#0a2540")
	SailNavyHeader = ui.Hex("#0d2e4d")
	SailNavyBorder = ui.RGBA(255, 255, 255, 0.14)
	SailNavyText   = ui.Hex("#e6edf5")
	SailNavyMuted  = ui.Hex("#93a7be")

	SailInkStrong = ui.Hex("#111827")
	SailInkBody   = ui.Hex("#374151")
	SailInkMuted  = ui.Hex("#6b7280")
	SailInkFaint  = ui.Hex("#9ca3af")

	SailBorder       = ui.Hex("#e5e9f0")
	SailDivider      = ui.Hex("#edf1f6")
	SailBorderStrong = ui.Hex("#cbd5e1")

	SailAccent        = ui.Hex("#635bff")
	SailAccentHover   = ui.Hex("#5248f5")
	SailAccentPressed = ui.Hex("#4338ca")
	SailAccentSoft    = ui.Hex("#f5f6ff")
	SailAccentBorder  = ui.Hex("#d5d2ff")

	SailSuccessBg     = ui.Hex("#dcfce7")
	SailSuccessBorder = ui.Hex("#bbf7d0")
	SailSuccessInk    = ui.Hex("#15803d")

	SailWarningBg     = ui.Hex("#fef3c7")
	SailWarningBorder = ui.Hex("#fde68a")
	SailWarningInk    = ui.Hex("#b45309")

	SailDangerBg     = ui.Hex("#fee2e2")
	SailDangerBorder = ui.Hex("#fecaca")
	SailDangerInk    = ui.Hex("#b91c1c")

	SailInfoBg     = ui.Hex("#e0e7ff")
	SailInfoBorder = ui.Hex("#c7d2fe")
	SailInfoInk    = ui.Hex("#3730a3")

	SailNeutralBg     = ui.Hex("#f1f5f9")
	SailNeutralBorder = ui.Hex("#e2e8f0")
	SailNeutralInk    = ui.Hex("#475569")

	SailSurfaceBorder                = ui.RGBA(15, 23, 42, 0.065)
	SailElevationBorderWidth float32 = 1
	SailDarkElevationRim             = false
	SailCardBorderTop                = ui.Transparent
	SailCardBorderMid                = ui.Transparent
	SailCardBorderBottom             = ui.Transparent
	SailControlBorderTop             = ui.Transparent
	SailControlBorderMid             = ui.Transparent
	SailControlBorderBottom          = ui.Transparent
	SailControlShadow                = ui.RGBA(15, 23, 42, 0.07)
	SailCardShadow                   = ui.RGBA(15, 23, 42, 0.04)
	SailFloatingShadow               = ui.RGBA(15, 23, 42, 0.12)
	SailModalShadow                  = ui.RGBA(10, 37, 64, 0.25)
	SailModalBackdrop                = ui.RGBA(10, 37, 64, 0.42)
	SailDrawerBackdrop               = ui.RGBA(10, 37, 64, 0.22)
)

// setSailPalette swaps the Sail tokens for the light or dark palette.
func setSailPalette(dark bool) {
	if !dark {
		SailBgCanvas = ui.Hex("#ffffff")
		SailBgSurface = ui.Hex("#ffffff")
		SailBgControl = ui.Hex("#ffffff")
		SailBgSidebar = ui.Hex("#f8fafc")
		SailBgSubtle = ui.Hex("#f7f9fc")
		SailBgMuted = ui.Hex("#eef2f6")
		SailBgHover = ui.Hex("#f3f6fa")
		SailNavyBg = ui.Hex("#0a2540")
		SailNavyHeader = ui.Hex("#0d2e4d")
		SailNavyBorder = ui.RGBA(255, 255, 255, 0.14)
		SailNavyText = ui.Hex("#e6edf5")
		SailNavyMuted = ui.Hex("#93a7be")
		SailInkStrong = ui.Hex("#111827")
		SailInkBody = ui.Hex("#374151")
		SailInkMuted = ui.Hex("#6b7280")
		SailInkFaint = ui.Hex("#9ca3af")
		SailBorder = ui.Hex("#e5e9f0")
		SailDivider = ui.Hex("#edf1f6")
		SailBorderStrong = ui.Hex("#cbd5e1")
		SailAccent = ui.Hex("#635bff")
		SailAccentHover = ui.Hex("#5248f5")
		SailAccentPressed = ui.Hex("#4338ca")
		SailAccentSoft = ui.Hex("#f5f6ff")
		SailAccentBorder = ui.Hex("#d5d2ff")
		SailSuccessBg = ui.Hex("#dcfce7")
		SailSuccessBorder = ui.Hex("#bbf7d0")
		SailSuccessInk = ui.Hex("#15803d")
		SailWarningBg = ui.Hex("#fef3c7")
		SailWarningBorder = ui.Hex("#fde68a")
		SailWarningInk = ui.Hex("#b45309")
		SailDangerBg = ui.Hex("#fee2e2")
		SailDangerBorder = ui.Hex("#fecaca")
		SailDangerInk = ui.Hex("#b91c1c")
		SailInfoBg = ui.Hex("#e0e7ff")
		SailInfoBorder = ui.Hex("#c7d2fe")
		SailInfoInk = ui.Hex("#3730a3")
		SailNeutralBg = ui.Hex("#f1f5f9")
		SailNeutralBorder = ui.Hex("#e2e8f0")
		SailNeutralInk = ui.Hex("#475569")
		SailSurfaceBorder = ui.RGBA(15, 23, 42, 0.065)
		SailElevationBorderWidth = 1
		SailDarkElevationRim = false
		SailCardBorderTop = ui.Transparent
		SailCardBorderMid = ui.Transparent
		SailCardBorderBottom = ui.Transparent
		SailControlBorderTop = ui.Transparent
		SailControlBorderMid = ui.Transparent
		SailControlBorderBottom = ui.Transparent
		SailControlShadow = ui.RGBA(15, 23, 42, 0.07)
		SailCardShadow = ui.RGBA(15, 23, 42, 0.04)
		SailFloatingShadow = ui.RGBA(15, 23, 42, 0.12)
		SailModalShadow = ui.RGBA(10, 37, 64, 0.25)
		SailModalBackdrop = ui.RGBA(10, 37, 64, 0.42)
		SailDrawerBackdrop = ui.RGBA(10, 37, 64, 0.22)
		return
	}
	SailDivider = ui.Hex("#2b2b31")
	SailBgCanvas, SailBgSurface, SailBgControl = ui.Hex("#1a1a1e"), ui.Hex("#232327"), ui.Hex("#28282d")
	SailBgSidebar, SailBgSubtle = ui.Hex("#1a1a1e"), ui.Hex("#1c1c20")
	SailBgMuted, SailBgHover = ui.Hex("#303037"), ui.Hex("#2c2c33")
	SailNavyBg, SailNavyHeader = ui.Hex("#111114"), ui.Hex("#18181c")
	SailNavyBorder = ui.RGBA(255, 255, 255, 0.10)
	SailNavyText, SailNavyMuted = ui.Hex("#f4f4f5"), ui.Hex("#a1a1aa")
	SailInkStrong, SailInkBody, SailInkMuted, SailInkFaint = ui.Hex("#f4f4f5"), ui.Hex("#d4d4d8"), ui.Hex("#a1a1aa"), ui.Hex("#71717a")
	SailBorder, SailBorderStrong = ui.Hex("#303036"), ui.Hex("#43434c")
	SailAccent, SailAccentHover, SailAccentPressed = ui.Hex("#7a73ff"), ui.Hex("#8f89ff"), ui.Hex("#635bff")
	SailAccentSoft, SailAccentBorder = ui.Hex("#272546"), ui.Hex("#454185")
	SailSuccessBg, SailSuccessBorder, SailSuccessInk = ui.Hex("#132b20"), ui.Hex("#1f503a"), ui.Hex("#4ade80")
	SailWarningBg, SailWarningBorder, SailWarningInk = ui.Hex("#2c2211"), ui.Hex("#564019"), ui.Hex("#fbbf24")
	SailDangerBg, SailDangerBorder, SailDangerInk = ui.Hex("#2e161a"), ui.Hex("#5c252c"), ui.Hex("#f87171")
	SailInfoBg, SailInfoBorder, SailInfoInk = ui.Hex("#202139"), ui.Hex("#363a6a"), ui.Hex("#a5b4fc")
	SailNeutralBg, SailNeutralBorder, SailNeutralInk = ui.Hex("#28282d"), ui.Hex("#36363e"), ui.Hex("#a1a1aa")
	SailSurfaceBorder = ui.RGBA(255, 255, 255, 0.08)
	SailElevationBorderWidth = 0.5
	SailDarkElevationRim = true
	SailCardBorderTop = ui.RGBA(255, 255, 255, 0.055)
	SailCardBorderMid = ui.RGBA(255, 255, 255, 0.015)
	SailCardBorderBottom = ui.Transparent
	SailControlBorderTop = ui.RGBA(255, 255, 255, 0.06)
	SailControlBorderMid = ui.RGBA(255, 255, 255, 0.015)
	SailControlBorderBottom = ui.Transparent
	SailControlShadow = ui.RGBA(0, 0, 0, 0.22)
	SailCardShadow = ui.RGBA(0, 0, 0, 0.16)
	SailFloatingShadow = ui.RGBA(0, 0, 0, 0.36)
	SailModalShadow = ui.RGBA(0, 0, 0, 0.50)
	SailModalBackdrop = ui.RGBA(0, 0, 0, 0.62)
	SailDrawerBackdrop = ui.RGBA(0, 0, 0, 0.42)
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

func colorsForTone(tone BadgeTone) toneColors {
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

	IconChevronRight = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m9 18 6-6-6-6"/></svg>`))

	IconArrowUpRight = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M7 17 17 7M7 7h10v10"/></svg>`))
)

// applySailTheme follows the system appearance while preserving the decluttered palette.
func applySailTheme(c *ui.Context) {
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
	t.AccentText = ui.Hex("#ffffff")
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
func applyCardElevation(el ui.Element) ui.Element {
	el.Border(SailElevationBorderWidth, SailSurfaceBorder).Shadow(0, 3, 10, 0, SailCardShadow)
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
func applyControlElevation(el ui.Element, withRim bool) ui.Element {
	el.Shadow(0, 2, 6, 0, SailControlShadow)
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

// SailCard renders a spacious elevated surface card with single-layer border and light shadow.
func SailCard(c *ui.Context, fn func()) ui.Element {
	return applyCardElevation(
		ui.Column(c).
			FillWidth().
			Padding(20, 22).
			Gap(16).
			Radius(10).
			Background(SailBgSurface),
	).Children(fn)
}

// SailFlushCard renders a zero-padding card container for hairline-divided lists (no card-in-card borders).
func SailFlushCard(c *ui.Context, fn func()) ui.Element {
	return applyCardElevation(
		ui.Column(c).
			FillWidth().
			Radius(10).
			Background(SailBgSurface),
	).Clip().Children(fn)
}

// SailGroupHeader renders an in-list group label without a fill: groups are
// separated by a single hairline above the label plus whitespace. The row
// before a group header must not draw its own bottom divider (no double
// rules), and the label sits on its first row without a divider in between.
// The first group in a list (directly under a toolbar) omits the hairline.
func SailGroupHeader(c *ui.Context, label string, count int, padX float32, first bool) {
	row := ui.Row(c).FillWidth().Padding(16, padX, 6, padX).Gap(6).AlignItems(ui.Baseline)
	if first {
		row.Padding(14, padX, 6, padX)
	} else {
		row.BorderWidth(1, 0, 0, 0).BorderColor(SailDivider)
	}
	row.Children(func() {
		ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(SailInkMuted).SingleLine()
		ui.Textf(c, "%d", count).FontSize(11.5).FontFeatures("tnum").TextColor(SailInkFaint).SingleLine()
	})
}

// SailListCardHeader renders a clean header row at the top of a SailFlushCard.
func SailListCardHeader(c *ui.Context, title, note string, right func()) {
	ui.Row(c).
		FillWidth().
		Padding(16, 20).
		Gap(12).
		BorderWidth(0, 0, 1, 0).
		BorderColor(SailDivider).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Children(func() {
			ui.Row(c).Grow(1).MinWidth(0).Gap(10).AlignItems(ui.Baseline).Children(func() {
				ui.Text(c, title).FontSize(14.5).FontWeight(600).TextColor(SailInkStrong).SingleLine()
				if note != "" {
					ui.Text(c, note).FontSize(12).TextColor(SailInkMuted).SingleLine()
				}
			})
			if right != nil {
				ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Children(right)
			}
		})
}

// SailSubtleCard renders a borderless soft inset surface so nested sections never stack double borders.
func SailSubtleCard(c *ui.Context, fn func()) ui.Element {
	return ui.Column(c).
		FillWidth().
		Padding(14, 16).
		Gap(10).
		Radius(8).
		Background(SailBgSubtle).
		Children(fn)
}

// SailCardTitle renders a consistent card header row with optional short note and right-aligned actions.
func SailCardTitle(c *ui.Context, title, subtitle string, right func()) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(15).FontWeight(600).TextColor(SailInkStrong)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(12).TextColor(SailInkMuted)
			}
		})
		if right != nil {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(right)
		}
	})
}

// SailSectionHeader renders a restrained top-of-page title and right-aligned primary actions.
func SailSectionHeader(c *ui.Context, title, subtitle string, right func()) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(21).Bold().LetterSpacing(-0.2).TextColor(SailInkStrong)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(12.5).TextColor(SailInkMuted)
			}
		})
		if right != nil {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(right)
		}
	})
}

// SailBadge renders a semantic pill badge. Reserve high-saturation tones for RW, warnings, or errors.
func SailBadge(c *ui.Context, label string, tone BadgeTone) ui.Element {
	tc := colorsForTone(tone)
	return ui.Row(c).
		Padding(2, 7).
		Radius(999).
		Background(tc.Bg).
		Border(1, tc.Border).
		AlignItems(ui.Center).
		Gap(4).
		Children(func() {
			ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(tc.Ink).SingleLine()
		})
}

// SailBadgeDot renders a semantic pill badge with a leading status dot.
func SailBadgeDot(c *ui.Context, label string, tone BadgeTone) ui.Element {
	tc := colorsForTone(tone)
	return ui.Row(c).
		Padding(2, 8).
		Radius(999).
		Background(tc.Bg).
		Border(1, tc.Border).
		AlignItems(ui.Center).
		Gap(5).
		Children(func() {
			ui.Box(c).Size(6, 6).Radius(999).Background(tc.Ink)
			ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(tc.Ink).SingleLine()
		})
}

// SailQuietStatus renders a low-noise dot + plain text indicator for normal healthy states (Badge Diet).
func SailQuietStatus(c *ui.Context, label string, dotColor, textColor ui.Color) ui.Element {
	return ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Box(c).Size(6, 6).Radius(999).Background(dotColor).Shrink(0)
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(textColor).SingleLine()
	})
}

// SailStatusDot renders a small circular status dot.
func SailStatusDot(c *ui.Context, color ui.Color) ui.Element {
	return ui.Box(c).Size(6.5, 6.5).Radius(999).Background(color).Shrink(0)
}

// SailKPICardSpec configures a SailKPICard metric card.
type SailKPICardSpec struct {
	Label   string
	Value   string
	Hint    string
	Tone    BadgeTone
	OnClick func()
}

// SailKPICard renders a clean metric card with generous padding and optional click-to-filter state.
func SailKPICard(c *ui.Context, spec SailKPICardSpec) {
	tc := colorsForTone(spec.Tone)
	card := applyCardElevation(
		ui.Column(c).
			Grow(1).
			FillHeight().
			MinWidth(176).
			Padding(18, 20).
			Gap(6).
			Radius(10).
			Background(SailBgSurface),
	)
	if spec.OnClick != nil {
		card.Cursor(ui.CursorPointer)
		if card.Hovered() {
			card.Background(SailBgHover).Border(1, SailBorderStrong)
		}
		card.OnClick(spec.OnClick)
	}
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, spec.Label).FontSize(12).FontWeight(500).TextColor(SailInkMuted).SingleLine()
			if spec.Tone == ToneWarning || spec.Tone == ToneDanger {
				SailStatusDot(c, tc.Ink)
			}
		})
		ui.Text(c, spec.Value).FontSize(24).Bold().TextColor(SailInkStrong).FontFeatures("tnum")
		if spec.Hint != "" {
			ui.Text(c, spec.Hint).FontSize(11.5).TextColor(SailInkFaint).SingleLine()
		}
	})
}

// SailEmptyState renders a calm centered placeholder with optional primary action.
func SailEmptyState(c *ui.Context, title, description, actionLabel string, onAction func()) {
	ui.Column(c).
		FillWidth().
		Padding(32, 24).
		Gap(8).
		Radius(8).
		Background(SailBgSubtle).
		AlignItems(ui.Center).
		Children(func() {
			ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(SailInkStrong)
			if description != "" {
				ui.Text(c, description).FontSize(12.5).LineHeight(1.5).TextColor(SailInkMuted).TextAlign(ui.Center).MaxWidth(440)
			}
			if actionLabel != "" && onAction != nil {
				if SailPrimaryButton(c, actionLabel).Margin(6, 0, 0, 0).Clicked() {
					onAction()
				}
			}
		})
}

// SailKeyValueRow renders a two-column hairline metadata row.
func SailKeyValueRow(c *ui.Context, key, value string, mono bool) {
	ui.Row(c).FillWidth().Padding(6, 0).Gap(12).AlignItems(ui.Start).Children(func() {
		ui.Text(c, key).Width(116).Shrink(0).FontSize(12).FontWeight(500).TextColor(SailInkMuted)
		val := ui.Text(c, value).Grow(1).MinWidth(0).FontSize(12.5).LineHeight(1.45).TextColor(SailInkStrong).Selectable()
		if mono {
			val.Font("monospace").FontSize(12)
		}
	})
}

// SailCodeBlock renders a Deep Navy (#0a2540) code/JSON viewer with a one-click copy button.
func SailCodeBlock(c *ui.Context, title, code string, onCopied func()) {
	ui.Column(c).
		FillWidth().
		Radius(8).
		Background(SailNavyBg).
		Border(1, SailNavyBorder).
		Clip().
		Children(func() {
			ui.Row(c).
				FillWidth().
				Padding(8, 12).
				Background(SailNavyHeader).
				BorderWidth(0, 0, 1, 0).
				BorderColor(SailNavyBorder).
				AlignItems(ui.Center).
				Justify(ui.SpaceBetween).
				Children(func() {
					label := title
					if label == "" {
						label = "JSON"
					}
					ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(SailNavyMuted).Font("monospace")
					copyBtn := ui.ButtonBase(c).
						Padding(3, 9).
						Radius(5).
						Background(ui.RGBA(255, 255, 255, 0.08)).
						Border(1, SailNavyBorder).
						Cursor(ui.CursorPointer)
					if copyBtn.Hovered() {
						copyBtn.Background(ui.RGBA(255, 255, 255, 0.15))
					}
					copyBtn.Children(func() {
						ui.Text(c, i18n.T("common.copy")).FontSize(11).FontWeight(500).TextColor(SailNavyText).SingleLine()
					})
					if copyBtn.Clicked() {
						c.WriteClipboard(code)
						if onCopied != nil {
							onCopied()
						} else {
							c.Toast(i18n.T("theme.copied"))
						}
					}
				})
			ui.ScrollBoth(c).FillWidth().MaxHeight(300).Padding(12, 14).Children(func() {
				ui.Text(c, code).
					Font("monospace").
					FontSize(12).
					FixedLineHeight(18).
					TextColor(SailNavyText).
					Selectable().
					NoWrap()
			})
		})
}

// SailAlertBox renders a tinted semantic banner for errors, warnings, or status feedback.
func SailAlertBox(c *ui.Context, tone BadgeTone, title, detail string) {
	if title == "" && detail == "" {
		return
	}
	tc := colorsForTone(tone)
	ui.Column(c).
		FillWidth().
		Padding(12, 14).
		Gap(4).
		Radius(8).
		Background(tc.Bg).
		Border(1, tc.Border).
		Children(func() {
			if title != "" {
				ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(tc.Ink)
			}
			if detail != "" {
				ui.Text(c, detail).FontSize(12).LineHeight(1.45).TextColor(tc.Ink).Selectable()
			}
		})
}

const (
	// SailControlHeightMd is the standard 32px height for toolbars, search fields, form inputs, selects, segmented controls, and standard buttons.
	SailControlHeightMd float32 = 32
	// SailControlHeightSm is the compact 28px height for inline row actions, card header actions, and topbar chips.
	SailControlHeightSm float32 = 28
)

// SailButton keeps secondary actions lightly raised, with a flat pressed face.
func SailButton(c *ui.Context, label string) ui.Element {
	btn := ui.Button(c, label).
		Height(SailControlHeightMd).
		Padding(0, 12).
		FontSize(12.5).
		Background(SailBgControl).
		Border(1, SailSurfaceBorder)
	if btn.Pressed() {
		btn.Background(SailBgMuted)
	} else {
		applyControlElevation(btn, true)
		if btn.Hovered() {
			btn.Background(SailBgHover)
		}
	}
	return btn
}

// SailPrimaryButton preserves the native primary face and its interaction states.
func SailPrimaryButton(c *ui.Context, label string) ui.Element {
	btn := ui.PrimaryButton(c, label).
		Height(SailControlHeightMd).
		Padding(0, 12).
		FontSize(12.5)
	if !btn.Pressed() {
		applyControlElevation(btn, false)
	}
	return btn
}

// SailSmallButton renders a compact secondary action using the shared control surface.
func SailSmallButton(c *ui.Context, label string) ui.Element {
	return SailButton(c, label).Height(SailControlHeightSm).Padding(0, 10).FontSize(12)
}

// SailSmallPrimaryButton renders a compact primary action aligned to SailControlHeightSm.
func SailSmallPrimaryButton(c *ui.Context, label string) ui.Element {
	return SailPrimaryButton(c, label).Height(SailControlHeightSm).Padding(0, 10).FontSize(12)
}

// SailDangerButton renders a compact red-tinted action button for destructive or warning actions.
func SailDangerButton(c *ui.Context, label string) ui.Element {
	btn := ui.ButtonBase(c).
		Height(SailControlHeightSm).
		Padding(0, 10).
		Radius(6).
		Background(SailDangerBg).
		Border(1, SailDangerBorder).
		Cursor(ui.CursorPointer)
	if btn.Hovered() {
		btn.Background(SailDangerBorder)
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(SailDangerInk).SingleLine()
	})
	return btn
}

// SailTextInput creates a standard-height single-line text input aligned to SailControlHeightMd.
func SailTextInput(c *ui.Context, value *string) ui.Element {
	return ui.TextInput(c, value).Height(SailControlHeightMd).FontSize(12.5)
}

// SailSearchField creates a standard-height search field aligned to SailControlHeightMd.
func SailSearchField(c *ui.Context, query *string) ui.Element {
	return ui.SearchField(c, query).Height(SailControlHeightMd).FontSize(12.5)
}

// SailSegmented creates a standard-height segmented control aligned to SailControlHeightMd.
func SailSegmented(c *ui.Context, selected *int, labels ...string) ui.Element {
	return ui.Segmented(c, selected, labels...).Height(SailControlHeightMd)
}

// SailSmallSegmented creates a compact segmented control aligned to SailControlHeightSm.
func SailSmallSegmented(c *ui.Context, selected *int, labels ...string) ui.Element {
	return ui.Segmented(c, selected, labels...).Height(SailControlHeightSm)
}

// SailSelect creates a standard-height select trigger aligned to SailControlHeightMd.
func SailSelect(c *ui.Context, selected *string, options []string) ui.Element {
	return ui.Select(c, selected, options).Height(SailControlHeightMd).FontSize(12.5)
}

// --- Unified Description Cleaning & Structured Typography ---

var (
	descFenceRe      = regexp.MustCompile("(?s)```.*?```")
	descLinkRe       = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	descNumberedRe   = regexp.MustCompile(`^\d+[.)]\s+`)
	descInlineTailRe = regexp.MustCompile(`(?i)(?:^|\s+)(args|arguments|parameters|params|returns|return|examples?|参数|参数说明|输入参数|返回值?)\s*[:：].*$`)
	descParamLineRe  = regexp.MustCompile("^[-*•+]?\\s*`?([A-Za-z0-9_.-]+)`?(?:\\s*\\(([^)]*)\\))?\\s*[:：-]\\s*(.+)$")
	descSpaceRe      = regexp.MustCompile(`\s+`)
)

// DescParamItem represents an extracted parameter line from an Args:/Parameters: block.
type DescParamItem struct {
	Name string
	Type string
	Desc string
}

// StructuredDescription represents a parsed tool or service description for detail/inspector views.
type StructuredDescription struct {
	Lead       string
	Paragraphs []string
	Bullets    []string
	Params     []DescParamItem
	HasMoreRaw bool
}

func isDescSectionHeader(line string) (kind string, rest string) {
	trimmed := strings.TrimSpace(strings.TrimLeft(line, "#*>- "))
	trimmed = strings.Trim(trimmed, "*_")
	lower := strings.ToLower(trimmed)

	paramPrefixes := []string{
		"args:", "args：", "arguments:", "arguments：",
		"parameters:", "parameters：", "params:", "params：",
		"inputs:", "inputs：", "input:", "input：",
		"参数:", "参数：", "参数说明:", "参数说明：", "输入参数:", "输入参数：",
	}
	for _, p := range paramPrefixes {
		if strings.HasPrefix(lower, p) {
			return "params", strings.TrimSpace(trimmed[len(p):])
		}
	}

	otherPrefixes := []string{
		"returns:", "returns：", "return:", "return：",
		"outputs:", "outputs：", "output:", "output：",
		"example:", "example：", "examples:", "examples：",
		"usage:", "usage：", "raises:", "raises：",
		"返回:", "返回：", "返回值:", "返回值：", "示例:", "示例：",
	}
	for _, p := range otherPrefixes {
		if strings.HasPrefix(lower, p) {
			return "meta", strings.TrimSpace(trimmed[len(p):])
		}
	}
	return "", ""
}

func stripInlineMarkdown(s string) string {
	s = descLinkRe.ReplaceAllString(s, "$1")
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	s = strings.ReplaceAll(s, "`", "")
	s = descSpaceRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func isIdentifierOnlyHeading(s string) bool {
	if s == "" || strings.ContainsAny(s, " \t") {
		return false
	}
	for _, r := range s {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '.' || r == '/') {
			return false
		}
		if r > 127 {
			return false
		}
	}
	return true
}

func extractFirstSentence(text string, maxRunes int) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) == 0 {
		return ""
	}
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == '。' || r == '！' || r == '？' || r == '；' {
			if i >= 5 {
				if r == '；' {
					return strings.TrimSpace(string(runes[:i]))
				}
				return strings.TrimSpace(string(runes[:i+1]))
			}
		}
		if (r == '.' || r == '!' || r == '?') && i >= 6 {
			if i+1 == len(runes) {
				return strings.TrimSpace(string(runes[:i+1]))
			}
			if unicode.IsSpace(runes[i+1]) {
				// Avoid splitting version numbers (v1.0) or abbreviations (e.g., i.e.).
				prev := runes[i-1]
				if unicode.IsDigit(prev) {
					continue
				}
				tailLower := strings.ToLower(string(runes[max(0, i-3) : i+1]))
				if strings.HasSuffix(tailLower, "e.g.") || strings.HasSuffix(tailLower, "i.e.") {
					continue
				}
				return strings.TrimSpace(string(runes[:i+1]))
			}
		}
	}
	if maxRunes > 0 && len(runes) > maxRunes {
		return strings.TrimSpace(string(runes[:maxRunes])) + "…"
	}
	return strings.TrimSpace(string(runes))
}

// CleanDescriptionSummary extracts a crisp one-sentence core summary suitable for 1–2 line list rows.
func CleanDescriptionSummary(raw string) string {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	norm = strings.TrimSpace(norm)
	if norm == "" {
		return ""
	}

	norm = descFenceRe.ReplaceAllString(norm, "\n")
	lines := strings.Split(norm, "\n")

	var paraParts []string
	for idx, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || line == "---" || line == "===" || line == "***" {
			if len(paraParts) > 0 {
				break
			}
			continue
		}
		if kind, _ := isDescSectionHeader(line); kind != "" {
			break
		}

		isHeading := strings.HasPrefix(line, "#")
		cleanedLine := strings.TrimSpace(strings.TrimLeft(line, "#>"))
		if isHeading && isIdentifierOnlyHeading(cleanedLine) && idx+1 < len(lines) {
			continue
		}

		// Strip leading list markers if description starts directly with bullets.
		for _, prefix := range []string{"- ", "* ", "+ ", "• "} {
			if strings.HasPrefix(cleanedLine, prefix) {
				if len(paraParts) > 0 {
					goto doneLines
				}
				cleanedLine = strings.TrimSpace(strings.TrimPrefix(cleanedLine, prefix))
				break
			}
		}
		if loc := descNumberedRe.FindStringIndex(cleanedLine); loc != nil {
			if len(paraParts) > 0 {
				break
			}
			cleanedLine = strings.TrimSpace(cleanedLine[loc[1]:])
		}

		cleanedLine = descInlineTailRe.ReplaceAllString(cleanedLine, "")
		cleanedLine = stripInlineMarkdown(cleanedLine)
		if cleanedLine != "" {
			paraParts = append(paraParts, cleanedLine)
			// Stop after first complete heading line so heading + body don't run together without punctuation.
			if isHeading {
				break
			}
		}
	}
doneLines:
	joined := strings.Join(paraParts, " ")
	joined = descInlineTailRe.ReplaceAllString(joined, "")
	joined = stripInlineMarkdown(joined)
	return extractFirstSentence(joined, 140)
}

// SailDescSummary renders a cleaned secondary summary in list rows without blowing up row height.
func SailDescSummary(c *ui.Context, raw, emptyFallback string, maxLines int) ui.Element {
	summary := CleanDescriptionSummary(raw)
	if summary == "" {
		if emptyFallback == "" {
			return ui.Element{}
		}
		return ui.Text(c, emptyFallback).
			FontSize(12).
			TextColor(SailInkFaint).
			SingleLine()
	}
	t := ui.Text(c, summary).
		FontSize(12.5).
		LineHeight(1.42).
		TextColor(SailInkMuted)
	if maxLines <= 1 {
		t.SingleLine()
	} else {
		t.MaxLines(maxLines)
	}
	return t
}

// ParseStructuredDescription splits a raw description into lead prose, bullets, and parameter blocks.
func ParseStructuredDescription(raw string) StructuredDescription {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	norm = strings.TrimSpace(norm)
	if norm == "" {
		return StructuredDescription{}
	}

	hasCodeFence := strings.Contains(norm, "```")
	lines := strings.Split(descFenceRe.ReplaceAllString(norm, "\n"), "\n")
	p := descParser{mode: "prose"}
	for idx, rawLine := range lines {
		p.feedLine(rawLine, idx, len(lines))
	}
	p.flushPara()
	p.finalize(norm, hasCodeFence)
	return p.out
}

type descParser struct {
	out     StructuredDescription
	mode    string // "prose", "params", "meta"
	curPara []string
}

func (p *descParser) flushPara() {
	if len(p.curPara) == 0 {
		return
	}
	para := strings.TrimSpace(strings.Join(p.curPara, " "))
	p.curPara = nil
	if para == "" {
		return
	}
	if p.out.Lead == "" {
		p.out.Lead = para
	} else {
		p.out.Paragraphs = append(p.out.Paragraphs, para)
	}
}

func (p *descParser) feedLine(rawLine string, idx, totalLines int) {
	trimmed := strings.TrimSpace(rawLine)
	if trimmed == "" || trimmed == "---" || trimmed == "===" {
		p.flushPara()
		return
	}
	if secKind, rest := isDescSectionHeader(trimmed); secKind != "" {
		p.handleSectionHeader(secKind, rest)
		return
	}
	if p.mode == "params" && p.handleParamsLine(rawLine, trimmed) {
		return
	}
	if p.mode == "meta" {
		if item := strings.TrimSpace(strings.TrimLeft(trimmed, "-*•+ ")); item != "" {
			p.out.Bullets = append(p.out.Bullets, item)
		}
		return
	}
	p.handleProseLine(trimmed, idx, totalLines)
}

func (p *descParser) handleSectionHeader(secKind, rest string) {
	p.flushPara()
	p.mode = secKind
	if rest == "" {
		return
	}
	if secKind == "params" {
		if item, ok := parseDescParamLine(rest); ok {
			p.out.Params = append(p.out.Params, item)
		}
		return
	}
	if secKind == "meta" {
		p.out.Bullets = append(p.out.Bullets, rest)
	}
}

func (p *descParser) handleParamsLine(rawLine, trimmed string) bool {
	if item, ok := parseDescParamLine(trimmed); ok {
		p.out.Params = append(p.out.Params, item)
		return true
	}
	isIndented := strings.HasPrefix(rawLine, "  ") || strings.HasPrefix(rawLine, "\t")
	if isIndented && len(p.out.Params) > 0 {
		last := &p.out.Params[len(p.out.Params)-1]
		last.Desc = strings.TrimSpace(last.Desc + " " + stripInlineMarkdown(trimmed))
		return true
	}
	p.mode = "prose"
	return false
}

func (p *descParser) handleProseLine(trimmed string, idx, totalLines int) {
	if strings.HasPrefix(trimmed, "#") {
		p.flushPara()
		h := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
		if isIdentifierOnlyHeading(h) && idx+1 < totalLines {
			return
		}
		if h != "" {
			p.curPara = append(p.curPara, h)
			p.flushPara()
		}
		return
	}
	if bulletBody, ok := parseDescBulletLine(trimmed); ok {
		p.flushPara()
		if bulletBody != "" {
			p.out.Bullets = append(p.out.Bullets, bulletBody)
		}
		return
	}
	if loc := descInlineTailRe.FindStringIndex(trimmed); loc != nil && loc[0] > 0 {
		if head := strings.TrimSpace(trimmed[:loc[0]]); head != "" {
			p.curPara = append(p.curPara, head)
		}
		p.flushPara()
		tail := strings.TrimSpace(trimmed[loc[0]:])
		if _, rest := isDescSectionHeader(tail); rest != "" {
			p.out.HasMoreRaw = true
		}
		return
	}
	p.curPara = append(p.curPara, descLinkRe.ReplaceAllString(trimmed, "$1"))
}

func (p *descParser) finalize(norm string, hasCodeFence bool) {
	if p.out.Lead == "" && len(p.out.Bullets) > 0 {
		p.out.Lead = p.out.Bullets[0]
		p.out.Bullets = p.out.Bullets[1:]
	}
	if hasCodeFence ||
		len(p.out.Paragraphs) > 1 ||
		len(p.out.Bullets) > 5 ||
		len(p.out.Params) > 0 ||
		(strings.Contains(norm, "\n") && len([]rune(norm)) > len([]rune(p.out.Lead))+20) {
		p.out.HasMoreRaw = true
	}
}

func parseDescParamLine(line string) (DescParamItem, bool) {
	m := descParamLineRe.FindStringSubmatch(line)
	if m == nil {
		return DescParamItem{}, false
	}
	return DescParamItem{
		Name: m[1],
		Type: strings.TrimSpace(m[2]),
		Desc: stripInlineMarkdown(m[3]),
	}, true
}

func parseDescBulletLine(trimmed string) (string, bool) {
	for _, pfx := range []string{"- ", "* ", "+ ", "• "} {
		if strings.HasPrefix(trimmed, pfx) {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, pfx)), true
		}
	}
	if loc := descNumberedRe.FindStringIndex(trimmed); loc != nil {
		return strings.TrimSpace(trimmed[loc[1]:]), true
	}
	return "", false
}

// buildInlineSpans converts inline `code` and **bold** markers into crisp RichText spans.
func buildInlineSpans(text string, baseSize float32) []ui.Span {
	text = descLinkRe.ReplaceAllString(text, "$1")
	var spans []ui.Span
	rem := text
	for len(rem) > 0 {
		tickIdx := strings.IndexByte(rem, '`')
		boldIdx := strings.Index(rem, "**")

		if tickIdx == -1 && boldIdx == -1 {
			spans = append(spans, ui.Span{Text: rem})
			break
		}

		if tickIdx != -1 && (boldIdx == -1 || tickIdx < boldIdx) {
			end := strings.IndexByte(rem[tickIdx+1:], '`')
			if end > 0 {
				if tickIdx > 0 {
					spans = append(spans, ui.Span{Text: rem[:tickIdx]})
				}
				codeStr := rem[tickIdx+1 : tickIdx+1+end]
				spans = append(spans, ui.Span{
					Text:       codeStr,
					Font:       "monospace",
					Size:       baseSize - 1,
					Color:      SailInkStrong,
					Background: SailBgMuted,
					Radius:     4,
					PaddingX:   4,
					PaddingY:   1,
				})
				rem = rem[tickIdx+1+end+1:]
				continue
			}
		}

		if boldIdx != -1 {
			end := strings.Index(rem[boldIdx+2:], "**")
			if end > 0 {
				if boldIdx > 0 {
					spans = append(spans, ui.Span{Text: rem[:boldIdx]})
				}
				boldStr := rem[boldIdx+2 : boldIdx+2+end]
				spans = append(spans, ui.Span{
					Text:   boldStr,
					Weight: 600,
					Color:  SailInkStrong,
				})
				rem = rem[boldIdx+2+end+2:]
				continue
			}
		}

		// Unmatched delimiter: emit as plain text.
		spans = append(spans, ui.Span{Text: rem})
		break
	}
	return spans
}

func renderInlineRichText(c *ui.Context, text string, fontSize, lineHeight float32, color ui.Color) ui.Element {
	spans := buildInlineSpans(text, fontSize)
	return ui.RichText(c, spans...).
		FontSize(fontSize).
		LineHeight(lineHeight).
		TextColor(color).
		Pretty().
		Selectable()
}

// SailDescriptionDetail renders a structured, high-readability description block for detail/inspector views.
func SailDescriptionDetail(c *ui.Context, key, raw string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		ui.Text(c, i18n.T("theme.no_description")).FontSize(12.5).TextColor(SailInkFaint)
		return
	}

	parsed := ParseStructuredDescription(trimmed)
	col := ui.Column(c.Key(key)).FillWidth().Gap(10)
	rawOpen := ui.Local(col, "raw-open", func() bool { return false })

	col.Children(func() {
		if parsed.Lead != "" {
			renderInlineRichText(c, parsed.Lead, 13, 1.55, SailInkStrong)
		}

		maxParas := min(len(parsed.Paragraphs), 2)
		for i := 0; i < maxParas; i++ {
			renderInlineRichText(c, parsed.Paragraphs[i], 12.5, 1.55, SailInkBody)
		}

		if len(parsed.Bullets) > 0 {
			maxBullets := min(len(parsed.Bullets), 6)
			ui.Column(c).FillWidth().Gap(6).Padding(2, 0).Children(func() {
				for i := 0; i < maxBullets; i++ {
					item := parsed.Bullets[i]
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
						ui.Box(c).Size(4.5, 4.5).Radius(999).Background(SailInkFaint).Margin(7, 0, 0, 2).Shrink(0)
						renderInlineRichText(c, item, 12.5, 1.5, SailInkBody).Grow(1).MinWidth(0)
					})
				}
			})
		}

		if len(parsed.Params) > 0 {
			maxParams := min(len(parsed.Params), 6)
			ui.Column(c).FillWidth().Padding(10, 12).Gap(6).Radius(8).Background(SailBgSubtle).Children(func() {
				ui.Text(c, i18n.T("theme.parameters")).FontSize(11.5).FontWeight(600).TextColor(SailInkMuted)
				for i := 0; i < maxParams; i++ {
					p := parsed.Params[i]
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
						label := p.Name
						if p.Type != "" {
							label += " (" + p.Type + ")"
						}
						ui.Text(c, label).Font("monospace").FontSize(11.5).FontWeight(600).TextColor(SailInkStrong).Shrink(0)
						ui.Text(c, p.Desc).Grow(1).MinWidth(0).FontSize(12).LineHeight(1.45).TextColor(SailInkMuted).Selectable()
					})
				}
			})
		}

		if parsed.HasMoreRaw {
			toggleBtn := ui.ButtonBase(c.Key("toggle-raw")).
				Padding(3, 6).
				Margin(0, 0, 0, -6).
				Radius(5).
				Gap(5).
				AlignItems(ui.Center).
				AlignSelf(ui.Start).
				Cursor(ui.CursorPointer)
			if toggleBtn.Hovered() {
				toggleBtn.Background(SailBgHover)
			}
			toggleBtn.Children(func() {
				rot := float32(0)
				lbl := i18n.T("theme.expand_raw")
				if *rawOpen {
					rot = 90
					lbl = i18n.T("theme.collapse_raw")
				}
				ui.Icon(c, IconChevronRight).Size(12, 12).TextColor(SailInkMuted).Rotate(rot)
				ui.Text(c, lbl).FontSize(12).FontWeight(500).TextColor(SailInkMuted).SingleLine()
			})
			if toggleBtn.Clicked() {
				*rawOpen = !*rawOpen
			}

			if *rawOpen {
				ui.Scroll(c.Key("raw-scroll")).
					FillWidth().
					MaxHeight(200).
					Padding(10, 12).
					Radius(6).
					Background(SailBgSubtle).
					Border(1, SailDivider).
					Children(func() {
						ui.Text(c, trimmed).
							Font("monospace").
							FontSize(11.5).
							LineHeight(1.5).
							TextColor(SailInkBody).
							Selectable()
					})
			}
		}
	})
}
