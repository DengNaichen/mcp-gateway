package tui

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// Only SGR (color/attribute) sequences may reach the terminal; any other
// escape means untrusted text or a layout bug is driving the terminal.
var (
	anyEscape = regexp.MustCompile("\x1b.|[\u0080-\u009f]")
	sgr       = regexp.MustCompile("\x1b\\[[0-9;:]*m")
)

func checkFrame(t *testing.T, name, frame string, w, h int, mono bool) {
	t.Helper()
	lines := strings.Split(frame, "\n")
	if len(lines) > h {
		t.Errorf("%s: %d lines > height %d", name, len(lines), h)
	}
	for i, l := range lines {
		if cw := ansi.StringWidth(l); cw > w {
			t.Errorf("%s: line %d is %d cells > width %d: %q", name, i, cw, w, ansi.Strip(l))
		}
	}
	rest := sgr.ReplaceAllString(frame, "")
	if loc := anyEscape.FindStringIndex(rest); loc != nil {
		t.Errorf("%s: non-SGR control sequence %q in frame", name, rest[loc[0]:min(loc[1]+12, len(rest))])
	}
	if mono && strings.Contains(frame, "\x1b[") && strings.Contains(frame, "38;") {
		t.Errorf("%s: NO_COLOR frame contains colors", name)
	}
	for _, payload := range []string{"pwned", "ZXZpbA==", "544e", "http://x"} {
		if strings.Contains(frame, payload) {
			t.Errorf("%s: untrusted escape payload %q leaked into the frame", name, payload)
		}
	}
}

type frameCase struct {
	name  string
	setup func(hs *harness)
}

var frameCases = []frameCase{
	{"overview", func(hs *harness) { hs.keys("1") }},
	{"overview-top-tools-pulse", func(hs *harness) { hs.keys("1", "v", "right", "right") }},
	{"services", func(hs *harness) { hs.keys("2") }},
	{"services-detail", func(hs *harness) { hs.keys("2", "enter", "j") }},
	{"services-zoom", func(hs *harness) { hs.keys("2", "tab", "z") }},
	{"services-filter", func(hs *harness) { hs.keys("2", "/"); hs.typeText("数据") }},
	{"tools", func(hs *harness) { hs.keys("3") }},
	{"tools-inspector", func(hs *harness) { hs.keys("3", "j", "j", "j", "enter") }},
	{"tools-evil", func(hs *harness) { hs.keys("3"); hs.m.tl.sel = "sentry.list_issues"; hs.keys("enter") }},
	{"scopes", func(hs *harness) { hs.keys("4") }},
	{"scopes-policies", func(hs *harness) { hs.keys("4", "p") }},
	{"traces", func(hs *harness) { hs.keys("5") }},
	{"traces-waterfall", func(hs *harness) { hs.keys("5", "j", "tab", "j", "j", "j") }},
	{"traces-linear", func(hs *harness) { hs.keys("5", "j", "tab", "x") }},
	{"audit", func(hs *harness) { hs.keys("6") }},
	{"audit-detail-json", func(hs *harness) { hs.keys("6", "j", "enter", "J") }},
	{"audit-evil", func(hs *harness) { hs.keys("6"); hs.m.au.zone, hs.m.au.sel = 1, "ev-8"; hs.keys("enter", "J") }},
	{"models", func(hs *harness) { hs.keys("7") }},
	{"help", func(hs *harness) { hs.keys("2", "?") }},
	{"modal-credentials", func(hs *harness) { hs.keys("2", "home", "c"); hs.typeText("secret-value") }},
	{"modal-oauth", func(hs *harness) {
		hs.keys("2", "home", "j", "o")
		hs.paste("http://127.0.0.1:1/callback?code=c&state=s")
	}},
	{"modal-oauth-raw", func(hs *harness) { hs.keys("2", "home", "j", "o", "u") }},
	{"modal-approval", func(hs *harness) { hs.keys("A", "a"); hs.typeText("合并前已确认 CI") }},
	{"modal-confirm", func(hs *harness) { hs.keys("3"); hs.m.tl.sel = "github.merge_pull_request"; hs.keys("w") }},
	{"modal-snippet", func(hs *harness) { hs.keys("4", "s") }},
	{"modal-subset", func(hs *harness) { hs.keys("4"); hs.m.sc.row, hs.m.sc.col = "*", "github"; hs.keys("enter") }},
	{"modal-profile", func(hs *harness) { hs.keys("7", "n") }},
	{"disconnected", func(hs *harness) {
		hs.g.set(func(g *fakeGateway) { g.down = true })
		hs.advance(5_000_000_000)
	}},
}

func TestFramesFitEveryTerminalSize(t *testing.T) {
	sizes := [][2]int{{80, 24}, {100, 30}, {140, 40}, {119, 30}, {120, 30}, {60, 16}}
	for _, size := range sizes {
		for _, mono := range []bool{false, true} {
			mode := "dark-truecolor"
			if mono {
				mode = "no-color"
			}
			for _, fc := range frameCases {
				name := fmt.Sprintf("%dx%d/%s/%s", size[0], size[1], mode, fc.name)
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					g := newFakeGateway(t)
					hs := newHarness(t, g, harnessOpts{w: size[0], h: size[1], mono: mono})
					fc.setup(hs)
					checkFrame(t, name, hs.view(), size[0], size[1], mono)
					for i, f := range hs.frames {
						checkFrame(t, fmt.Sprintf("%s/frame%d", name, i), f, size[0], size[1], mono)
					}
				})
			}
		}
	}
}

func TestNarrowLayoutPushesDetailAndPops(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 70, h: 20})
	hs.keys("2", "home", "enter")
	if !hs.m.pushed() || !strings.Contains(stripANSI(hs.view()), "esc back") {
		t.Fatal("enter pushes the detail on narrow terminals")
	}
	checkFrame(t, "narrow-detail", hs.view(), 70, 20, false)
	hs.keys("esc")
	if hs.m.pushed() || hs.m.sv.sel != "github" {
		t.Fatal("esc pops back to the same row")
	}
}

func TestTinyTerminalShowsSizeHint(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 50, h: 12})
	v := hs.view()
	if !strings.Contains(v, "60×16") || !strings.Contains(v, "50×12") {
		t.Fatalf("size hint missing:\n%s", v)
	}
	checkFrame(t, "tiny", v, 50, 12, false)
}

func TestFramesShowCJKAndLightPalette(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 140, h: 40})
	hs.keys("2")
	if !strings.Contains(stripANSI(hs.view()), "Postgres 数据库") {
		t.Fatal("CJK service name not rendered")
	}
	dark := hs.view()
	hs.keys("T")
	if hs.m.theme.Dark || hs.view() == dark {
		t.Fatal("T toggles the palette")
	}
	checkFrame(t, "light", hs.view(), 140, 40, false)
}
