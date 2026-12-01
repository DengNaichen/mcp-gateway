package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Layout works in terminal cells. Text is clipped and padded before it is
// colored, so wide (CJK) runes and combining marks never overflow a pane.

// width reports the cell width of s, ignoring escape sequences.
func width(s string) int { return ansi.StringWidth(s) }

// clip truncates s to w cells with an ellipsis.
func clip(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if width(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

// fit clips s to w cells and pads it with spaces to exactly w.
func fit(s string, w int) string {
	s = clip(s, w)
	if pad := w - width(s); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return s
}

// spread places left and right on one line of w cells, shortening left first
// so the right-hand anchor (a time, a count, an action) stays intact.
func spread(left, right string, w int) string {
	rw := width(right)
	if rw >= w {
		return clip(right, w)
	}
	lw := w - rw - 1
	return fit(left, lw) + " " + right
}

// wrap word-wraps plain text to w cells, hard-breaking words that do not fit.
func wrap(s string, w int) []string {
	if w <= 0 {
		return nil
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		if para == "" {
			out = append(out, "")
			continue
		}
		wrapped := ansi.Hardwrap(ansi.Wordwrap(para, w, " -/"), w, true)
		out = append(out, strings.Split(wrapped, "\n")...)
	}
	return out
}

// block pads or truncates lines to exactly h lines of w cells.
func block(lines []string, w, h int) []string {
	out := make([]string, h)
	for i := range out {
		if i < len(lines) {
			out[i] = fit(lines[i], w)
		} else {
			out[i] = strings.Repeat(" ", w)
		}
	}
	return out
}

// scrollWindow returns the slice of n items to show in h rows keeping cursor
// visible, given the previous offset.
func scrollWindow(n, h, cursor, offset int) (start, end int) {
	if h <= 0 || n == 0 {
		return 0, 0
	}
	if cursor < offset {
		offset = cursor
	}
	if cursor >= offset+h {
		offset = cursor - h + 1
	}
	offset = max(0, min(offset, n-h))
	return offset, min(n, offset+h)
}

// splitWidths divides w into a master and detail pane separated by " │ ".
func splitWidths(w int) (left, right int) {
	left = w * 42 / 100
	left = max(min(left, 54), min(42, w/2))
	right = w - left - 3
	return left, right
}

// hsplit joins two panes of exactly h lines with a hairline divider.
func (m *Model) hsplit(left, right []string, lw, rw, h int) []string {
	sep := m.theme.Divider.Render(" │ ")
	l, r := block(left, lw, h), block(right, rw, h)
	out := make([]string, h)
	for i := range out {
		out[i] = l[i] + sep + r[i]
	}
	return out
}

func (m *Model) hairline(w int) string {
	return m.theme.Divider.Render(strings.Repeat("─", max(w, 0)))
}

// sectionTitle renders a muted, uppercase-free group header with a count.
func (m *Model) sectionTitle(label string, count int) string {
	if count < 0 {
		return m.theme.Muted.Render(label)
	}
	return m.theme.Muted.Render(label) + "  " + m.theme.Faint.Render(fmt.Sprint(count))
}

// row renders one list row: a selection marker plus content clipped to w.
// The selected row gets the accent fill; monochrome keeps the leading '>'.
func (m *Model) row(content string, w int, selected, focused bool) string {
	marker := "  "
	if selected {
		marker = "> "
	}
	line := fit(marker+content, w)
	if selected && focused && !m.theme.Mono {
		return m.theme.Selected.Render(ansi.Strip(line))
	}
	if selected {
		return m.theme.AccentBold.Render(marker) + fit(content, w-2)
	}
	return line
}

// kv renders an inspector key/value line.
func (m *Model) kv(key, value string, w int) string {
	const kw = 14
	return m.theme.Muted.Render(fit(key, kw)) + clip(value, max(w-kw, 0))
}

// keyHint renders "k Label" pairs for the footer.
func (m *Model) keyHints(pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, m.theme.Key.Render(pairs[i])+" "+m.theme.Muted.Render(pairs[i+1]))
	}
	return strings.Join(parts, "   ")
}

// modalBox renders a floating rounded box with a title, body and footer.
func (m *Model) modalBox(title string, body []string, footer string, w int) []string {
	inner := w - 4
	border := lipgloss.RoundedBorder()
	bs := m.theme.ModalBorder
	head := border.TopLeft + border.Top + " " + clip(title, inner-2) + " "
	head += strings.Repeat(border.Top, max(w-width(head)-1, 0)) + border.TopRight
	out := []string{bs.Render(head)}
	line := func(s string) string {
		return bs.Render(border.Left) + " " + fit(s, inner) + " " + bs.Render(border.Right)
	}
	out = append(out, line(""))
	for _, b := range body {
		out = append(out, line(b))
	}
	if footer != "" {
		out = append(out, line(""), line(footer))
	}
	out = append(out, bs.Render(border.BottomLeft+strings.Repeat(border.Bottom, max(w-2, 0))+border.BottomRight))
	return out
}

// overlay centers fg over bg (both lists of lines w cells wide).
func overlay(bg, fg []string, w int, reset string) []string {
	if len(fg) == 0 {
		return bg
	}
	fw := 0
	for _, l := range fg {
		fw = max(fw, width(l))
	}
	fw = min(fw, w)
	top := max((len(bg)-len(fg))/2, 0)
	left := max((w-fw)/2, 0)
	out := append([]string(nil), bg...)
	for i, l := range fg {
		y := top + i
		if y >= len(out) {
			break
		}
		base := fit(out[y], w)
		out[y] = ansi.Truncate(base, left, "") + reset + fit(l, fw) + ansi.TruncateLeft(base, left+fw, "")
	}
	return out
}

// tabSpec describes one top-level view tab.
type tabSpec struct {
	key           string
	full, compact string
}

var tabs = [viewCount]tabSpec{
	{"1", "Overview", "Over"},
	{"2", "Services", "Svc"},
	{"3", "Tools", "Tools"},
	{"4", "Scopes", "Scope"},
	{"5", "Traces", "Trace"},
	{"6", "Audit", "Audit"},
	{"7", "Models", "Model"},
}

// renderTabs draws the single-row top bar with badges and the connection
// readout on the right.
func (m *Model) renderTabs(w int) string {
	compact := w < 120
	var parts []string
	for i, t := range tabs {
		label := t.full
		if compact {
			label = t.compact
		}
		text := t.key + " " + label
		style := m.theme.TabIdle
		if viewID(i) == m.view {
			style = m.theme.TabActive
			if m.theme.Mono {
				text = "[" + text + "]"
			}
		}
		s := style.Render(text)
		switch viewID(i) {
		case viewServices:
			if n := m.attentionCount(); n > 0 {
				s += " " + m.theme.Danger.Render(fmt.Sprintf("●%d", n))
			}
		case viewAudit:
			if n := m.pendingCount(); n > 0 {
				s += " " + m.theme.Danger.Render(fmt.Sprintf("●%d", n))
			}
		case viewModels:
			if m.modelNeedsAttention() {
				s += " " + m.theme.Warning.Render("◐")
			}
		}
		parts = append(parts, s)
	}
	sep := "  "
	if w < 80 {
		sep = " "
	}
	left := " " + strings.Join(parts, sep)
	return spread(left, m.connectionReadout(w), w)
}

// connectionReadout is the right-hand status: host, version and liveness.
func (m *Model) connectionReadout(w int) string {
	host := sanitizeLine(m.opts.DisplayURL)
	if m.conn.down {
		return m.theme.Danger.Render("● Disconnected")
	}
	if !m.conn.ok {
		return m.theme.Faint.Render("◌ Connecting")
	}
	live := m.theme.Success.Render("●") + m.theme.Muted.Render(" Live")
	if w < 120 {
		return live
	}
	ver := sanitizeLine(m.data.health.Version)
	if ver != "" {
		host += " · v" + strings.TrimPrefix(ver, "v")
	}
	return m.theme.Faint.Render(clip(host, 36)) + "  " + live
}
