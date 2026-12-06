package tui

import (
	"github.com/charmbracelet/bubbles/key"
)

// Input is routed in three layers: an open modal or text input receives
// every key (printable keys are data there), then an inline "/" filter, then
// browse keys. Ctrl+C always quits; Esc peels one layer and never quits.

type keyMap struct {
	Quit, ForceQuit, Help, Refresh, Theme, Zoom, Filter, Back key.Binding
	NextPane, PrevPane, Up, Down, Left, Right, Top, Bottom    key.Binding
	PageUp, PageDown, Enter, Space, Chord                     key.Binding
}

func newKeyMap() keyMap {
	return keyMap{
		Quit:      key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quit")),
		ForceQuit: key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "quit from anywhere")),
		Help:      key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "keys")),
		Refresh:   key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		Theme:     key.NewBinding(key.WithKeys("T"), key.WithHelp("T", "light/dark")),
		Zoom:      key.NewBinding(key.WithKeys("z"), key.WithHelp("z", "zoom pane (borderless copy)")),
		Filter:    key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
		Back:      key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back one layer")),
		NextPane:  key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next pane")),
		PrevPane:  key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "previous pane")),
		Up:        key.NewBinding(key.WithKeys("k", "up"), key.WithHelp("k/↑", "up")),
		Down:      key.NewBinding(key.WithKeys("j", "down"), key.WithHelp("j/↓", "down")),
		Left:      key.NewBinding(key.WithKeys("h", "left"), key.WithHelp("h/←", "left")),
		Right:     key.NewBinding(key.WithKeys("l", "right"), key.WithHelp("l/→", "right")),
		Top:       key.NewBinding(key.WithKeys("home"), key.WithHelp("g g/home", "first")),
		Bottom:    key.NewBinding(key.WithKeys("G", "end"), key.WithHelp("G", "last")),
		PageUp:    key.NewBinding(key.WithKeys("pgup", "ctrl+u"), key.WithHelp("pgup", "page up")),
		PageDown:  key.NewBinding(key.WithKeys("pgdown", "ctrl+d"), key.WithHelp("pgdn", "page down")),
		Enter:     key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "inspect")),
		Space:     key.NewBinding(key.WithKeys(" "), key.WithHelp("space", "toggle")),
		Chord:     key.NewBinding(key.WithKeys("g"), key.WithHelp("g s/r/m", "go to view")),
	}
}

// chordViews maps the second key of a "g <char>" chord to a view.
var chordViews = map[string]viewID{
	"s": viewServices, "r": viewRepos, "m": viewModels,
}

// helpEntry is one line of the contextual help overlay.
type helpEntry struct{ keys, desc string }

func (k keyMap) global() []helpEntry {
	var out []helpEntry
	for _, b := range []key.Binding{k.Chord, k.NextPane, k.Up, k.Down, k.Bottom, k.Filter, k.Enter, k.Back, k.Zoom, k.Refresh, k.Theme, k.Help, k.Quit, k.ForceQuit} {
		h := b.Help()
		out = append(out, helpEntry{h.Key, h.Desc})
	}
	return append([]helpEntry{{"1-3", "switch view"}}, out...)
}

// viewHelp lists the actions of the current view with their targets.
func viewHelp(v viewID) []helpEntry {
	switch v {
	case viewServices:
		return []helpEntry{{"space", "enable/disable service or tool"}, {"w", "tool RO/RW"}, {"c", "credentials (masked)"}, {"o", "headless OAuth login"}, {"t", "test connection / sync"}, {"/", "filter services"}}
	case viewRepos:
		return []helpEntry{{"space", "grant/revoke (new = ro)"}, {"w", "flip ro/rw"}, {"enter", "repo tool subset"}, {"b", "bind observed repo"}, {"e", "toggle enforce"}, {"p", "policy rules (space toggle, x delete)"}, {"s", "hook config snippet"}}
	case viewModels:
		return []helpEntry{{"enter/u", "activate profile"}, {"p", "ping (no save)"}, {"n", "new profile"}, {"e", "edit profile"}}
	}
	return nil
}
