package tui

import (
	tea "github.com/charmbracelet/bubbletea"
)

// confirmModal asks before a consequential change. y or Enter confirms.
type confirmModal struct {
	modalBase
	title string
	body  []string
	yes   string
	onYes func(m *Model) tea.Cmd
}

func (c *confirmModal) Update(m *Model, msg tea.Msg) tea.Cmd {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return nil
	}
	switch k.String() {
	case "y", "enter":
		m.closeModal()
		return c.onYes(m)
	case "n", "esc", "q":
		m.closeModal()
	}
	return nil
}

func (c *confirmModal) View(m *Model, w, _ int) []string {
	var body []string
	for _, b := range c.body {
		body = append(body, wrap(b, w-4)...)
	}
	return m.modalBox(c.title, body, m.keyHints("y/enter", c.yes, "esc", "cancel"), w)
}

func (c *confirmModal) close() {}
