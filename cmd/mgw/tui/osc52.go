package tui

import (
	"encoding/base64"
	"strings"
)

// osc52 builds the clipboard-write escape sequence for text. Inside tmux the
// sequence is wrapped in a DCS passthrough (every ESC doubled) so it reaches
// the outer terminal; GNU screen gets its own DCS wrapper. The clipboard is
// written only when the operator asks, and never with a secret.
func osc52(text string, env func(string) string) string {
	seq := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x07"
	switch {
	case env("TMUX") != "":
		return "\x1bPtmux;" + strings.ReplaceAll(seq, "\x1b", "\x1b\x1b") + "\x1b\\"
	case strings.HasPrefix(env("TERM"), "screen"):
		return "\x1bP" + seq + "\x1b\\"
	default:
		return seq
	}
}
