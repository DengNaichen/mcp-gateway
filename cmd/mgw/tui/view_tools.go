package tui

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/uitext"
)

type toolsState struct {
	sel    string
	bucket int // 0 all, 1 writable (RW), 2 disabled
	scroll int
}

var toolBuckets = []string{"All", "Writable RW", "Disabled"}

func (m *Model) toolList() ([]apitypes.Tool, [3]int) {
	var counts [3]int
	var out []apitypes.Tool
	f := m.filters[viewTools]
	demo := map[string]bool{}
	for _, s := range m.data.servers {
		demo[s.ID] = s.Demo
	}
	for _, t := range m.data.tools {
		if demo[t.ServerID] {
			continue
		}
		if !matchesFilter(f, t.ID, t.Name, t.ServerID, t.Description) {
			continue
		}
		counts[0]++
		if !t.ReadOnly {
			counts[1]++
		}
		if !t.Enabled {
			counts[2]++
		}
		switch {
		case m.tl.bucket == 1 && t.ReadOnly, m.tl.bucket == 2 && t.Enabled:
			continue
		}
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b apitypes.Tool) int {
		if c := strings.Compare(a.ServerID, b.ServerID); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out, counts
}

func (m *Model) selectedTool() (apitypes.Tool, bool) {
	tools, _ := m.toolList()
	if len(tools) == 0 {
		return apitypes.Tool{}, false
	}
	ids := toolIDs(tools)
	return tools[selIndex(ids, m.tl.sel)], true
}

func toolIDs(tools []apitypes.Tool) []string {
	ids := make([]string, len(tools))
	for i, t := range tools {
		ids[i] = t.ID
	}
	return ids
}

func (m *Model) viewTools(w, h int) []string {
	return m.masterDetail(w, h, m.toolsMaster, m.toolsDetail)
}

func (m *Model) toolsMaster(w, h int) []string {
	t := m.theme
	tools, counts := m.toolList()
	var chips []string
	for i, label := range toolBuckets {
		chip := fmt.Sprintf("%s %d", label, counts[i])
		if i == m.tl.bucket {
			chip = t.AccentBold.Render("[" + chip + "]")
		} else {
			chip = t.Muted.Render(chip)
		}
		chips = append(chips, chip)
	}
	lines := []string{clip(strings.Join(chips, "  "), w)}
	if len(tools) == 0 {
		msg := "No tools"
		if !m.data.loaded[slotRegistry] {
			msg = "Loading tools…"
		}
		return append(lines, t.Faint.Render("  "+msg))
	}
	ids := toolIDs(tools)
	cur := selIndex(ids, m.tl.sel)
	start, end := scrollWindow(len(tools), h-1, cur, 0)
	focused := m.focus[viewTools] == 0
	for i := start; i < end; i++ {
		lines = append(lines, m.row(m.toolRowContent(tools[i], w-2, true), w, i == cur, focused))
	}
	return lines
}

// toolInspector renders the structured description and input schema.
func (m *Model) toolInspector(tool apitypes.Tool, w int) []string {
	t := m.theme
	access := "read-only"
	if !tool.ReadOnly {
		access = t.pill("RW", false) + " writable"
	}
	state := t.Success.Render("enabled")
	if !tool.Enabled {
		state = t.Faint.Render("disabled")
	}
	lines := []string{
		t.Strong.Render(clip(sanitizeLine(tool.Name), w)),
		t.Faint.Render(clip(sanitizeLine(tool.ID), w)),
		clip(sanitizeLine(tool.ServerID)+" · "+access+" · "+state, w),
	}
	if s, ok := m.serverByID(tool.ServerID); ok && s.Kind == "cli" {
		lines = append(lines, t.Faint.Render(clip("Controlled CLI tool: access class fixed, enablement only", w)))
	}
	lines = append(lines, "")
	desc := uitext.ParseStructuredDescription(sanitizeBlock(tool.Description))
	if desc.Lead == "" {
		lines = append(lines, t.Faint.Render("No description"))
	}
	for _, l := range wrap(sanitizeLine(desc.Lead), w) {
		lines = append(lines, t.Body.Render(l))
	}
	for i, p := range desc.Paragraphs {
		if i >= 2 {
			break
		}
		lines = append(lines, "")
		for _, l := range wrap(sanitizeLine(p), w) {
			lines = append(lines, t.Muted.Render(l))
		}
	}
	for _, b := range desc.Bullets {
		for i, l := range wrap(sanitizeLine(b), w-2) {
			prefix := "• "
			if i > 0 {
				prefix = "  "
			}
			lines = append(lines, t.Muted.Render(prefix+l))
		}
	}
	if len(desc.Params) > 0 {
		lines = append(lines, "", t.Muted.Render("Parameters"))
		for _, p := range desc.Params {
			name := sanitizeLine(p.Name)
			if p.Type != "" {
				name += " (" + sanitizeLine(p.Type) + ")"
			}
			lines = append(lines, clip(t.Accent.Render(name)+"  "+t.Body.Render(sanitizeLine(p.Desc)), w))
		}
	}
	if len(tool.InputSchema) > 0 {
		lines = append(lines, "", t.Muted.Render("Input schema"))
		raw, _ := json.MarshalIndent(tool.InputSchema, "", "  ")
		for _, l := range strings.Split(sanitizeBlock(string(raw)), "\n") {
			lines = append(lines, t.Code.Render(fit(l, w)))
		}
	}
	return lines
}

func (m *Model) toolsDetail(w, h int) []string {
	tool, ok := m.selectedTool()
	if !ok {
		return nil
	}
	return scrolled(m.toolInspector(tool, w), w, h, m.tl.scroll)
}

// scrolled shows a window of content through a viewport. The offset is
// clamped for this frame only; navigation and resizes clamp the stored one
// (clampScrolls), so rendering never changes state.
func scrolled(content []string, w, h, offset int) []string {
	vp := viewport.New(w, h)
	vp.SetContent(strings.Join(content, "\n"))
	vp.SetYOffset(offset)
	return strings.Split(vp.View(), "\n")
}

// clampScroll bounds an inspector offset so the last line can reach the
// bottom of a pane of height h and no further.
func clampScroll(offset, lines, h int) int {
	return min(max(offset, 0), max(lines-h, 0))
}

// clampScrolls bounds the stored inspector offsets of Tools and Audit to
// their content at the current terminal size.
func (m *Model) clampScrolls() {
	if m.tooSmall() {
		return
	}
	bodyH := m.bodyHeight()
	if tool, ok := m.selectedTool(); ok {
		w, h := m.detailSize(bodyH)
		m.tl.scroll = clampScroll(m.tl.scroll, len(m.toolInspector(tool, w)), h)
	} else {
		m.tl.scroll = 0
	}
	rest := max(bodyH-len(m.auditTop(m.width, bodyH)), 3)
	w, h := m.detailSize(rest)
	m.au.scroll = clampScroll(m.au.scroll, len(m.eventDetailLines(w)), h)
}

func (m *Model) toolsKey(msg tea.KeyMsg) tea.Cmd {
	tools, _ := m.toolList()
	ids := toolIDs(tools)
	if d, nav := m.navDelta(msg, 10); nav && msg.String() != "h" && msg.String() != "l" && msg.Type != tea.KeyLeft && msg.Type != tea.KeyRight {
		if m.focus[viewTools] == 1 {
			m.tl.scroll += d
			m.clampScrolls()
		} else {
			m.tl.sel = moveSel(ids, m.tl.sel, d)
			m.tl.scroll = 0
		}
		return nil
	}
	switch msg.String() {
	case "[":
		m.tl.bucket = (m.tl.bucket + 2) % 3
	case "]":
		m.tl.bucket = (m.tl.bucket + 1) % 3
	case "enter", "l", "right":
		m.focus[viewTools] = 1
	case "h", "left":
		m.focus[viewTools] = 0
	case " ":
		if tool, ok := m.selectedTool(); ok {
			return m.toggleTool(tool)
		}
	case "w":
		if tool, ok := m.selectedTool(); ok {
			return m.confirmReadOnly(tool)
		}
	}
	return nil
}
