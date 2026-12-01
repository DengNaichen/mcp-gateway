package tui

import (
	"context"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"gatewaylab/internal/apitypes"
)

// credsModal edits the secrets a service references. Every field is a
// password input from the first keystroke, including paste; saved values
// are never fetched or prefilled. Untouched fields are omitted from the PUT;
// clearing a saved value is a separate, named action (Ctrl+D). The draft is
// wiped the moment it is submitted or the modal closes.
type credsModal struct {
	modalBase
	server  apitypes.Server
	loading bool
	loadErr string
	creds   apitypes.ServerCredentials
	names   []string
	status  map[string]apitypes.CredentialStatus
	inputs  []textinput.Model
	clear   []bool
	focus   int
	saving  bool
	err     string
}

type credsLoadedMsg struct {
	mid   int
	creds apitypes.ServerCredentials
	err   error
}

func (m credsLoadedMsg) modalID() int { return m.mid }

// newInput returns a text input with a steady cursor: no blink timer, so
// nothing repaints over SSH while the operator reads.
func newInput() textinput.Model {
	in := textinput.New()
	in.Cursor.SetMode(cursor.CursorStatic)
	return in
}

func newSecretInput() textinput.Model {
	in := newInput()
	in.EchoMode = textinput.EchoPassword
	in.EchoCharacter = '•'
	in.Prompt = "> "
	in.CharLimit = 8192
	return in
}

func (m *Model) openCredsModal(s apitypes.Server) tea.Cmd {
	if !m.guardWrite() {
		return nil
	}
	var mid int
	open := m.openModal(func(id int) modal {
		mid = id
		return &credsModal{modalBase: modalBase{id}, server: s, loading: true}
	})
	id, api, ctx := s.ID, m.api, m.ctx
	load := func() tea.Msg {
		c, err := api.ServerCredentials(ctx, id)
		return credsLoadedMsg{mid: mid, creds: c, err: err}
	}
	return tea.Batch(open, load)
}

func (c *credsModal) Update(m *Model, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case credsLoadedMsg:
		c.loading = false
		if msg.err != nil {
			c.loadErr = errText(msg.err)
			return nil
		}
		c.creds = msg.creds
		c.status = map[string]apitypes.CredentialStatus{}
		names := referencedEnvVars(c.server)
		for _, st := range msg.creds.Credentials {
			c.status[st.Name] = st
			if !slices.Contains(names, st.Name) {
				names = append(names, st.Name)
			}
		}
		c.names = names
		c.inputs = make([]textinput.Model, len(names))
		c.clear = make([]bool, len(names))
		for i := range names {
			c.inputs[i] = newSecretInput()
		}
		c.focus = 0
		for i, n := range names {
			if !c.status[n].Configured {
				c.focus = i
				break
			}
		}
		if len(c.inputs) > 0 {
			return c.inputs[c.focus].Focus()
		}
		return nil
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyEsc:
			m.closeModal()
			return nil
		case tea.KeyTab, tea.KeyDown, tea.KeyShiftTab, tea.KeyUp:
			if len(c.inputs) == 0 {
				return nil
			}
			c.inputs[c.focus].Blur()
			d := 1
			if msg.Type == tea.KeyShiftTab || msg.Type == tea.KeyUp {
				d = len(c.inputs) - 1
			}
			c.focus = (c.focus + d) % len(c.inputs)
			return c.inputs[c.focus].Focus()
		case tea.KeyCtrlD:
			if len(c.inputs) > 0 {
				c.clear[c.focus] = !c.clear[c.focus]
				c.inputs[c.focus].Reset()
			}
			return nil
		case tea.KeyEnter:
			return c.submit(m, true)
		case tea.KeyCtrlS:
			return c.submit(m, false)
		}
		if len(c.inputs) == 0 || c.saving {
			return nil
		}
		c.clear[c.focus] = false
		var cmd tea.Cmd
		c.inputs[c.focus], cmd = c.inputs[c.focus].Update(msg)
		return cmd
	}
	return nil
}

// submit sends the touched values and wipes the draft at once.
func (c *credsModal) submit(m *Model, test bool) tea.Cmd {
	if c.saving || c.loading || len(c.inputs) == 0 {
		return nil
	}
	values := map[string]string{}
	var secrets []string
	for i, name := range c.names {
		v := strings.TrimSpace(c.inputs[i].Value())
		switch {
		case c.clear[i]:
			values[name] = ""
		case v != "":
			values[name] = v
			secrets = append(secrets, v)
		}
	}
	c.wipe()
	if len(values) == 0 {
		c.err = "Nothing to save: type a value, or ctrl+d to clear a saved one"
		return nil
	}
	c.saving, c.err = true, ""
	id, mid, from := c.server.ID, c.mid, m.bucketOf(c.server.ID)
	return m.mutate("creds:"+id, func(ctx context.Context, api GatewayAPI) (any, error) {
		err := api.SaveServerCredentials(ctx, id, values)
		if err != nil {
			// The error text is redacted here, before the value leaves
			// this closure, in case an upstream message echoes it.
			return nil, redactedError{errText(err, secrets...), err}
		}
		return nil, nil
	}, func(m *Model, _ any, err error) tea.Cmd {
		cur, open := m.modal.(*credsModal)
		if err != nil {
			if open && cur.mid == mid {
				cur.saving, cur.err = false, err.Error()
				return cur.focusFirst()
			}
			m.flash("Credentials not saved: "+err.Error(), true)
			return nil
		}
		if open && cur.mid == mid {
			m.closeModal()
		}
		if test {
			return m.testServerFrom(id, "Saved · ", from)
		}
		m.sv.moved, m.sv.movedFrom = id, from
		m.flash("Credentials saved", false)
		return m.fetchSlot(slotRegistry)
	})
}

// redactedError carries a display text with submitted secrets masked. It
// unwraps to the original error so status codes still classify it; its
// text is the only thing ever shown.
type redactedError struct {
	text string
	err  error
}

func (e redactedError) Error() string { return e.text }
func (e redactedError) Unwrap() error { return e.err }

func (c *credsModal) focusFirst() tea.Cmd {
	if len(c.inputs) == 0 {
		return nil
	}
	return c.inputs[c.focus].Focus()
}

// wipe drops every typed value.
func (c *credsModal) wipe() {
	for i := range c.inputs {
		c.inputs[i].Reset()
	}
}

func (c *credsModal) close() {
	c.wipe()
	c.inputs = nil
}

func (c *credsModal) View(m *Model, w, h int) []string {
	t := m.theme
	inner := w - 4
	body := []string{t.Muted.Render("Referenced by headers and env. Input is masked and never echoed.")}
	if c.loading {
		return m.modalBox("Credentials · "+sanitizeLine(c.server.Name), append(body, "", m.spinner.View()+" Loading credential status…"), m.keyHints("esc", "close"), w)
	}
	if c.loadErr != "" {
		return m.modalBox("Credentials · "+sanitizeLine(c.server.Name), append(body, "", t.Danger.Render(clip(c.loadErr, inner))), m.keyHints("esc", "close"), w)
	}
	if !c.creds.Persistent {
		body = append(body, t.Warning.Render(clip("! Volatile storage: kept in gateway memory only, lost on restart.", inner)))
	}
	if c.server.Kind == "cli" {
		body = append(body, t.Faint.Render(clip("The CLI runs inside the gateway: a shell variable does not reach it.", inner)))
	}
	if len(c.names) == 0 {
		body = append(body, "", t.Faint.Render("This service references no credential."))
	}
	for i, name := range c.names {
		st := c.status[name]
		state := t.Danger.Render("missing")
		switch {
		case st.Saved:
			state = t.Success.Render("saved")
		case st.Environment:
			state = t.Muted.Render("from gateway environment")
		case st.Configured:
			state = t.Success.Render("configured")
		}
		body = append(body, "", spread(t.Strong.Render(sanitizeLine(name)), state, inner))
		c.inputs[i].Width = max(inner-4, 8)
		line := c.inputs[i].View()
		if c.clear[i] {
			line = t.Warning.Render("  will be cleared on save (ctrl+d undo)")
		}
		body = append(body, line)
	}
	if c.saving {
		body = append(body, "", m.spinner.View()+" Saving…")
	}
	if c.err != "" {
		body = append(body, "", t.Danger.Render(clip(c.err, inner)))
	}
	footer := m.keyHints("enter", "save & test", "ctrl+s", "save only", "ctrl+d", "clear", "esc", "close")
	return m.modalBox("Credentials · "+sanitizeLine(c.server.Name), body, footer, w)
}
