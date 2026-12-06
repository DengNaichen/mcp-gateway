// Package sailpalette holds the Sail color and elevation values shared by the
// desktop UI, the terminal UI and the OAuth callback page. Colors are
// "#rrggbb" or "#rrggbbaa" strings so each renderer parses them in its own
// color type. It is a standard-library-only leaf.
package sailpalette

// Shadow is one outer box-shadow layer, offset down by Y and blurred by Blur,
// with no x offset or spread. Elevations stack layers in order.
type Shadow struct {
	Y, Blur float32
	Color   string
}

// Rim is the top-lit border gradient on raised dark surfaces: Top at the top
// edge, Mid at 14% and Bottom from 36% down.
type Rim struct {
	Top, Mid, Bottom string
}

// Palette is one appearance of the Sail theme.
type Palette struct {
	BgCanvas, BgSurface, BgControl, BgSidebar string
	BgSubtle, BgMuted, BgHover                string

	// Navy is the code block: background, header bar, border, text, and its
	// inline button fill at rest and on hover.
	NavyBg, NavyHeader, NavyBorder, NavyText, NavyMuted string
	NavyControl, NavyControlHover                       string

	InkStrong, InkBody, InkMuted, InkFaint string
	Border, Divider, BorderStrong          string

	Accent, AccentHover, AccentPressed, AccentSoft, AccentBorder string
	FocusRing                                                    string
	OnAccent                                                     string

	SuccessBg, SuccessBorder, SuccessInk, SuccessDot   string
	WarningBg, WarningBorder, WarningInk, WarningHover string
	DangerBg, DangerBorder, DangerInk                  string
	InfoBg, InfoBorder, InfoInk                        string
	NeutralBg, NeutralBorder, NeutralInk               string

	// SurfaceBorder edges raised cards and controls, ElevationBorderWidth DIPs
	// wide; when Rimmed, CardRim and ControlRim replace it with a gradient.
	SurfaceBorder        string
	ElevationBorderWidth float32
	Rimmed               bool
	CardRim, ControlRim  Rim

	ControlShadow, CardShadow, FloatingShadow, ModalShadow []Shadow
	ModalBackdrop, DrawerBackdrop                          string
}

// Light is the Stripe palette: indigo primary, deep navy ink and shadow-blue
// elevation.
var Light = Palette{
	BgCanvas: "#ffffff", BgSurface: "#ffffff", BgControl: "#ffffff", BgSidebar: "#f3f6fa",
	BgSubtle: "#f6f9fc", BgMuted: "#ebeff5", BgHover: "#f1f4f9",

	NavyBg: "#0d253d", NavyHeader: "#122d4a", NavyBorder: "#ffffff1f", NavyText: "#e6edf5", NavyMuted: "#8fa3bb",
	NavyControl: "#ffffff14", NavyControlHover: "#ffffff26",

	InkStrong: "#0d253d", InkBody: "#273951", InkMuted: "#64748d", InkFaint: "#8d9bae",
	Border: "#e3e8ee", Divider: "#edf1f5", BorderStrong: "#a8c3de",

	Accent: "#533afd", AccentHover: "#4434d4", AccentPressed: "#2e2b8c", AccentSoft: "#f1efff", AccentBorder: "#cfc8fe",
	FocusRing: "#533afd59",
	OnAccent:  "#ffffff",

	SuccessBg: "#dcfce7", SuccessBorder: "#bbf7d0", SuccessInk: "#15803d", SuccessDot: "#16a34a",
	WarningBg: "#fef3c7", WarningBorder: "#fde68a", WarningInk: "#b45309", WarningHover: "#b453091a",
	DangerBg: "#fee2e2", DangerBorder: "#fecaca", DangerInk: "#b91c1c",
	InfoBg: "#eeecff", InfoBorder: "#d4cdfe", InfoInk: "#4434d4",
	NeutralBg: "#f1f5f9", NeutralBorder: "#e2e8f0", NeutralInk: "#475569",

	SurfaceBorder:        "#00377014",
	ElevationBorderWidth: 1,
	CardRim:              Rim{"#00000000", "#00000000", "#00000000"},
	ControlRim:           Rim{"#00000000", "#00000000", "#00000000"},

	ControlShadow:  []Shadow{{2, 6, "#00377014"}},
	CardShadow:     []Shadow{{1, 3, "#00377014"}},
	FloatingShadow: []Shadow{{8, 24, "#00377014"}, {2, 6, "#0037700a"}},
	ModalShadow:    []Shadow{{12, 36, "#0d253d40"}},
	ModalBackdrop:  "#0d253d6b",
	DrawerBackdrop: "#0d253d38",
}

// Dark keeps Zinc neutrals and lifts the Stripe indigo for contrast on dark
// surfaces.
var Dark = Palette{
	BgCanvas: "#1a1a1e", BgSurface: "#232327", BgControl: "#28282d", BgSidebar: "#111114",
	BgSubtle: "#1c1c20", BgMuted: "#303037", BgHover: "#2c2c33",

	NavyBg: "#111114", NavyHeader: "#18181c", NavyBorder: "#ffffff1a", NavyText: "#f4f4f5", NavyMuted: "#a1a1aa",
	NavyControl: "#ffffff14", NavyControlHover: "#ffffff26",

	InkStrong: "#f4f4f5", InkBody: "#d4d4d8", InkMuted: "#a1a1aa", InkFaint: "#71717a",
	Border: "#303036", Divider: "#2b2b31", BorderStrong: "#43434c",

	Accent: "#7b68ff", AccentHover: "#9082ff", AccentPressed: "#533afd", AccentSoft: "#251f4d", AccentBorder: "#44398f",
	FocusRing: "#7b68ff73",
	OnAccent:  "#ffffff",

	SuccessBg: "#132b20", SuccessBorder: "#1f503a", SuccessInk: "#4ade80", SuccessDot: "#4ade80",
	WarningBg: "#2c2211", WarningBorder: "#564019", WarningInk: "#fbbf24", WarningHover: "#fbbf241f",
	DangerBg: "#2e161a", DangerBorder: "#5c252c", DangerInk: "#f87171",
	InfoBg: "#211d42", InfoBorder: "#3a3274", InfoInk: "#b3a8ff",
	NeutralBg: "#28282d", NeutralBorder: "#36363e", NeutralInk: "#a1a1aa",

	SurfaceBorder:        "#ffffff14",
	ElevationBorderWidth: 1,
	Rimmed:               true,
	CardRim:              Rim{"#ffffff22", "#ffffff16", "#ffffff12"},
	ControlRim:           Rim{"#ffffff24", "#ffffff18", "#ffffff14"},

	ControlShadow:  []Shadow{{1, 2, "#0000002e"}},
	CardShadow:     []Shadow{{1, 2, "#0000001f"}},
	FloatingShadow: []Shadow{{8, 24, "#00000066"}, {2, 6, "#00000033"}},
	ModalShadow:    []Shadow{{16, 40, "#00000080"}},
	ModalBackdrop:  "#0000009e",
	DrawerBackdrop: "#0000006b",
}

// For returns the dark or light palette.
func For(dark bool) Palette {
	if dark {
		return Dark
	}
	return Light
}
