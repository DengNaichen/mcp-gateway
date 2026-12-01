package tui

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Every string that comes from the gateway or an upstream service (tool names,
// descriptions, errors, trace titles, raw JSON) passes through these helpers
// before it reaches the terminal. Upstream text must never move the cursor,
// retitle the window, write the clipboard or switch the character set.

// sanitizeLine strips control sequences and folds every line break and tab
// into one space, for single-line fields such as list rows.
func sanitizeLine(s string) string {
	s = stripControls(s, false)
	return strings.Join(strings.Fields(s), " ")
}

// sanitizeBlock strips control sequences but keeps line breaks, for
// inspectors and JSON. Tabs become two spaces so cell widths stay exact.
func sanitizeBlock(s string) string {
	return strings.TrimRight(stripControls(s, true), "\n ")
}

func stripControls(s string, keepNewlines bool) string {
	if s == "" {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			i++
			continue
		case r == 0x1b: // ESC: skip the whole escape sequence.
			i = skipEscape(s, i+1)
			continue
		case r == 0x9b: // C1 CSI
			i = skipCSI(s, i+size)
			continue
		case r == 0x9d || r == 0x90 || r == 0x98 || r == 0x9e || r == 0x9f: // C1 OSC, DCS, SOS, PM, APC
			i = skipString(s, i+size)
			continue
		case r == '\n':
			if keepNewlines {
				b.WriteByte('\n')
			} else {
				b.WriteByte(' ')
			}
		case r == '\r':
			if !keepNewlines {
				b.WriteByte(' ')
			}
		case r == '\t':
			b.WriteString("  ")
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0):
			// Other C0/C1 controls (BEL, BS, SO/SI, ...) are dropped.
		case isBidiControl(r):
			// Bidirectional overrides can make a row read differently from its bytes.
		case !unicode.IsPrint(r) && !unicode.IsSpace(r) && !unicode.Is(unicode.Mn, r) && r != 0x200d:
			// Unassigned or format characters other than ZWJ and combining marks.
		default:
			b.WriteRune(r)
		}
		i += size
	}
	return b.String()
}

func isBidiControl(r rune) bool {
	return (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) || r == 0x200e || r == 0x200f || r == 0x061c
}

// skipEscape returns the index after the escape sequence whose ESC precedes i.
func skipEscape(s string, i int) int {
	if i >= len(s) {
		return i
	}
	switch s[i] {
	case '[':
		return skipCSI(s, i+1)
	case ']', 'P', 'X', '^', '_':
		return skipString(s, i+1)
	case '(', ')', '*', '+', '-', '.', '/', '#', '%', ' ':
		// Two-byte designations such as ESC ( 0 (line drawing).
		return min(i+2, len(s))
	default:
		return i + 1
	}
}

// skipCSI skips parameter and intermediate bytes up to the final byte.
func skipCSI(s string, i int) int {
	for i < len(s) {
		c := s[i]
		i++
		if c >= 0x40 && c <= 0x7e {
			return i
		}
		if c < 0x20 && c != 0x1b {
			continue
		}
		if c == 0x1b {
			return i - 1
		}
	}
	return i
}

// skipString skips an OSC/DCS/SOS/PM/APC payload up to BEL, ST (ESC \) or C1 ST.
func skipString(s string, i int) int {
	for i < len(s) {
		switch {
		case s[i] == 0x07:
			return i + 1
		case s[i] == 0x1b:
			if i+1 < len(s) && s[i+1] == '\\' {
				return i + 2
			}
			return i + 1
		case strings.HasPrefix(s[i:], "\u009c"):
			return i + len("\u009c")
		}
		i++
	}
	return i
}

// redactSecrets replaces every occurrence of a non-trivial secret with a
// mask, so an upstream error that echoes a submitted value cannot leak it.
func redactSecrets(text string, secrets ...string) string {
	for _, secret := range secrets {
		if secret = strings.TrimSpace(secret); len(secret) >= 4 {
			text = strings.ReplaceAll(text, secret, "••••")
		}
	}
	return text
}
