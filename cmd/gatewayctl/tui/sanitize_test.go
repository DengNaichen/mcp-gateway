package tui

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestSanitizeStripsTerminalControl(t *testing.T) {
	tests := []struct{ in, want string }{
		{"plain 数据库 text", "plain 数据库 text"},
		{"\x1b[31mred\x1b[0m", "red"},
		{"title\x1b]0;pwned\x07!", "title!"},
		{"clip\x1b]52;c;ZXZpbA==\x1b\\board", "clipboard"},
		{"link\x1b]8;;http://x\x07text\x1b]8;;\x07", "linktext"},
		{"dcs\x1bP+q544e\x1b\\end", "dcsend"},
		{"clear\x1b[2J\x1b[Hscreen", "clearscreen"},
		{"c1\u009b31mcsi\u009d0;t\u009c", "c1csi"},
		{"bell\x07 back\bspace", "bell backspace"},
		{"rtl\u202eevil\u202c", "rtlevil"},
		{"multi\nline\r\ttab", "multi line tab"},
		{"charset\x1b(0lqk", "charsetlqk"},
		{"é combining", "é combining"},
	}
	for _, tt := range tests {
		if got := sanitizeLine(tt.in); got != tt.want {
			t.Errorf("sanitizeLine(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
	if got := sanitizeBlock("a\x1b[1m\n  b\tc\x1b]0;x\x07"); got != "a\n  b  c" {
		t.Fatalf("sanitizeBlock = %q", got)
	}
}

func TestRedactSecrets(t *testing.T) {
	if got := redactSecrets("bad token ghp_123456 rejected", "ghp_123456", "x"); got != "bad token •••• rejected" {
		t.Fatalf("redactSecrets = %q", got)
	}
}

func TestOSC52(t *testing.T) {
	env := map[string]string{}
	get := func(k string) string { return env[k] }
	want := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte("https://x")) + "\x07"
	if got := osc52("https://x", get); got != want {
		t.Fatalf("osc52 = %q", got)
	}
	env["TMUX"] = "/tmp/tmux-1/default,1,0"
	got := osc52("https://x", get)
	if !strings.HasPrefix(got, "\x1bPtmux;\x1b\x1b]52;c;") || !strings.HasSuffix(got, "\x07\x1b\\") {
		t.Fatalf("tmux passthrough = %q", got)
	}
}

func TestParseBackgroundReply(t *testing.T) {
	if dark, ok := parseBackgroundReply("\x1b]11;rgb:1a1a/1a1a/1e1e\x07\x1b[?62;c"); !ok || !dark {
		t.Fatal("dark background not detected")
	}
	if dark, ok := parseBackgroundReply("\x1b]11;rgb:ffff/ffff/ffff\x1b\\"); !ok || dark {
		t.Fatal("light background not detected")
	}
	if _, ok := parseBackgroundReply("\x1b[?1;2c"); ok {
		t.Fatal("a terminal that ignores OSC 11 yields no answer")
	}
}

func TestResolveThemeNeverQueriesWhenToldOrMonochrome(t *testing.T) {
	env := map[string]string{"NO_COLOR": "1"}
	get := func(k string) string { return env[k] }
	if dark, mono := ResolveTheme(ThemeOptions{Mode: "light", Getenv: get}); !mono || !dark {
		t.Fatal("NO_COLOR must win")
	}
	delete(env, "NO_COLOR")
	if _, mono := ResolveTheme(ThemeOptions{NoColor: true, Getenv: get}); !mono {
		t.Fatal("-no-color must select monochrome")
	}
	if dark, mono := ResolveTheme(ThemeOptions{Mode: "light", Getenv: get}); dark || mono {
		t.Fatal("-theme light")
	}
	env["GATEWAY_TUI_THEME"] = "light"
	if dark, _ := ResolveTheme(ThemeOptions{Mode: "auto", Getenv: get}); dark {
		t.Fatal("GATEWAY_TUI_THEME=light")
	}
	delete(env, "GATEWAY_TUI_THEME")
	// No terminal to ask: auto falls back to dark immediately.
	if dark, _ := ResolveTheme(ThemeOptions{Mode: "auto", Getenv: get}); !dark {
		t.Fatal("auto without a terminal falls back to dark")
	}
}
