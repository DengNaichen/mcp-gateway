package tui

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

// oauthModal is the two-step headless login for a gateway on another host:
//
//  1. POST /oauth/start returns the authorization URL. It is shown in full
//     (wrapped, or borderless at full width with u) and y copies it through
//     OSC 52. The operator opens it in a browser on their own machine.
//  2. The browser ends on http://127.0.0.1:<port>/callback?code=…&state=…,
//     usually as a connection error. The operator pastes that whole URL into
//     a masked field and the gateway completes the exchange; the console
//     never follows the URL. While waiting, credential status is polled every
//     2 s so a forwarded callback (ssh -L) completes without a paste.
type oauthModal struct {
	modalBase
	server     apitypes.Server
	starting   bool
	start      apitypes.OAuthStartResponse
	startedAt  time.Time
	input      textinput.Model
	completing bool
	err        string
	raw        bool
	polling    bool
	lastPoll   time.Time
}

type oauthStartedMsg struct {
	mid  int
	resp apitypes.OAuthStartResponse
	err  error
}

type oauthPollMsg struct {
	mid        int
	authorized bool
	err        error
}

type oauthCopiedMsg struct {
	mid int
	err error
}

func (m oauthStartedMsg) modalID() int { return m.mid }
func (m oauthPollMsg) modalID() int    { return m.mid }
func (m oauthCopiedMsg) modalID() int  { return m.mid }

const oauthPollEvery = 2 * time.Second

func (m *Model) openOAuthModal(s apitypes.Server) tea.Cmd {
	if !m.guardWrite() {
		return nil
	}
	var om *oauthModal
	open := m.openModal(func(id int) modal {
		om = &oauthModal{modalBase: modalBase{id}, server: s, input: newSecretInput()}
		return om
	})
	return tea.Batch(open, om.begin(m))
}

// begin starts (or restarts) a gateway-owned OAuth session.
func (o *oauthModal) begin(m *Model) tea.Cmd {
	o.starting, o.err, o.completing = true, "", false
	o.start = apitypes.OAuthStartResponse{}
	o.input.Reset()
	id, mid, api, ctx := o.server.ID, o.mid, m.api, m.ctx
	return func() tea.Msg {
		resp, err := api.StartServerOAuth(ctx, id)
		return oauthStartedMsg{mid: mid, resp: resp, err: err}
	}
}

func (o *oauthModal) expired(now time.Time) bool {
	return !o.start.ExpiresAt.IsZero() && !now.Before(o.start.ExpiresAt)
}

func (o *oauthModal) waiting() bool {
	return !o.starting && o.start.SessionID != "" && !o.completing
}

func (o *oauthModal) Update(m *Model, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case oauthStartedMsg:
		o.starting = false
		if msg.err != nil {
			o.err = errText(msg.err)
			if status, _ := apiStatus(msg.err); status == 404 || status == 405 {
				o.err = "This gateway has no headless OAuth (upgrade it, or forward the callback port with ssh -L): " + o.err
			}
			return nil
		}
		o.start, o.startedAt, o.lastPoll = msg.resp, m.now(), m.now()
		return o.input.Focus()
	case tickMsg:
		if o.waiting() && !o.polling && !o.expired(m.now()) && m.now().Sub(o.lastPoll) >= oauthPollEvery {
			o.polling, o.lastPoll = true, m.now()
			id, mid, api, ctx := o.server.ID, o.mid, m.api, m.ctx
			return func() tea.Msg {
				c, err := api.ServerCredentials(ctx, id)
				return oauthPollMsg{mid: mid, authorized: err == nil && c.OAuth != nil && c.OAuth.Authorized, err: err}
			}
		}
		return nil
	case oauthPollMsg:
		o.polling = false
		if msg.authorized && o.waiting() {
			return o.finish(m, "Signed in (callback reached the gateway directly)")
		}
		return nil
	case oauthCopiedMsg:
		if msg.err != nil {
			m.flash("Copy failed: "+errText(msg.err), true)
		} else {
			m.flash("Copy requested (OSC 52) — if nothing arrived, press u and select the URL", false)
		}
		return nil
	case tea.KeyMsg:
		return o.key(m, msg)
	}
	return nil
}

func (o *oauthModal) key(m *Model, msg tea.KeyMsg) tea.Cmd {
	switch msg.Type {
	case tea.KeyEsc:
		if o.raw {
			o.raw = false
			return nil
		}
		m.closeModal()
		return nil
	case tea.KeyEnter:
		return o.complete(m)
	}
	// Shortcuts only apply while the callback field is empty; once the
	// operator types or pastes, every key is data.
	if o.input.Value() == "" && msg.Type == tea.KeyRunes && !msg.Paste {
		switch msg.String() {
		case "y":
			return o.copyURL(m)
		case "u":
			o.raw = !o.raw
			return nil
		case "s":
			if !o.starting && !o.completing {
				return o.begin(m)
			}
			return nil
		}
	}
	if o.completing || o.start.SessionID == "" {
		return nil
	}
	var cmd tea.Cmd
	o.input, cmd = o.input.Update(msg)
	return cmd
}

// authURL is the authorization URL as displayed and copied: sanitized, and
// only if it is an absolute http(s) URL.
func (o *oauthModal) authURL() string {
	u := sanitizeLine(o.start.AuthorizationURL)
	if p, err := url.Parse(u); err != nil || (p.Scheme != "https" && p.Scheme != "http") || p.Host == "" {
		return ""
	}
	return u
}

func (o *oauthModal) copyURL(m *Model) tea.Cmd {
	u := o.authURL()
	if u == "" || m.opts.Clipboard == nil {
		m.flash("Clipboard unavailable — press u and select the URL", true)
		return nil
	}
	seq, w, mid := osc52(u, m.opts.Getenv), m.opts.Clipboard, o.mid
	return func() tea.Msg {
		_, err := io.WriteString(w, seq)
		return oauthCopiedMsg{mid: mid, err: err}
	}
}

// complete submits the pasted callback URL once and wipes the field.
func (o *oauthModal) complete(m *Model) tea.Cmd {
	if !o.waiting() {
		return nil
	}
	callback := strings.TrimSpace(o.input.Value())
	invalid := func(msg string) tea.Cmd {
		o.input.Reset()
		o.err = msg
		return nil
	}
	if o.expired(m.now()) {
		return invalid("The login session expired — press s to start again")
	}
	if callback == "" {
		return invalid("Paste the full redirect URL from the browser's address bar")
	}
	if !strings.Contains(callback, "code=") && !strings.Contains(callback, "error=") {
		return invalid("That does not look like the redirect URL (no code= or error= parameter)")
	}
	id, mid, session := o.server.ID, o.mid, o.start.SessionID
	cmd := m.mutate("oauth:"+id, func(ctx context.Context, api GatewayAPI) (any, error) {
		resp, err := api.CompleteServerOAuth(ctx, id, apitypes.OAuthCompleteRequest{SessionID: session, CallbackURL: callback})
		if err != nil {
			// The gateway's message may reflect the code or state on their
			// own; only the status and code are shown.
			return nil, redactedError{privateErrText(err), err}
		}
		return resp, nil
	}, func(m *Model, v any, err error) tea.Cmd {
		cur, open := m.modal.(*oauthModal)
		if !open || cur.mid != mid {
			if err == nil {
				m.flash("Signed in to "+id, false)
				return m.testServer(id, "Signed in · ")
			}
			return nil
		}
		if err != nil {
			cur.completing = false
			cur.err = err.Error() + " — press s to start again"
			return cur.input.Focus()
		}
		return cur.finish(m, "Signed in")
	})
	if cmd == nil {
		// Refused (disconnected or already completing): keep the paste.
		return nil
	}
	o.input.Reset()
	o.completing, o.err = true, ""
	return cmd
}

// finish closes the modal and verifies the service with a fresh check.
func (o *oauthModal) finish(m *Model, note string) tea.Cmd {
	id := o.server.ID
	m.closeModal()
	return m.testServerFrom(id, note+" · ", bucketAttention)
}

func (o *oauthModal) close() {
	o.input.Reset()
}

func (o *oauthModal) View(m *Model, w, h int) []string {
	t := m.theme
	inner := w - 4
	title := "Headless OAuth login · " + sanitizeLine(o.server.Name)
	authURL := o.authURL()
	if o.raw && authURL != "" {
		// Borderless, full width: native selection and tmux copy mode get
		// the URL with nothing but line breaks in between.
		fw := max(m.width, 20)
		lines := []string{t.Muted.Render("Authorization URL — select it, or press y to copy. esc returns.")}
		return append(lines, strings.Split(ansi.Hardwrap(authURL, fw, false), "\n")...)
	}
	var body []string
	switch {
	case o.starting:
		body = append(body, m.spinner.View()+" Starting a login session on the gateway…")
	case o.start.SessionID == "":
		body = append(body, t.Danger.Render(clip(cmp(o.err, "Could not start the login"), inner)), "", t.Muted.Render("s start again · esc close"))
		return m.modalBox(title, body, "", w)
	default:
		ttl := "expires in " + mmss(o.start.ExpiresAt.Sub(m.now()))
		if o.expired(m.now()) {
			ttl = t.Danger.Render("expired")
		}
		body = append(body, spread(t.Strong.Render("1  Open this URL in a browser on your machine"), t.Muted.Render(ttl), inner))
		maxURL := max(h-14, 2)
		urlLines := wrap(cmp(authURL, "(the gateway returned no usable http(s) URL)"), inner-3)
		if len(urlLines) > maxURL {
			urlLines = append(urlLines[:maxURL-1], t.Faint.Render("… u shows the full URL"))
		}
		for _, l := range urlLines {
			body = append(body, "   "+t.Accent.Render(l))
		}
		body = append(body, "")
		body = append(body, t.Strong.Render("2  Paste the full redirect URL from the address bar"))
		body = append(body, t.Faint.Render(clip("   A \"connection refused\" page on 127.0.0.1 is expected; copy its URL.", inner)))
		o.input.Width = max(inner-8, 8)
		body = append(body, "   "+t.Muted.Render("Callback URL ")+o.input.View())
		if o.completing {
			body = append(body, "", m.spinner.View()+" Completing sign-in…")
		} else if o.polling || o.waiting() {
			body = append(body, "", t.Faint.Render("   Waiting for the callback · checking every 2s"))
		}
	}
	if o.err != "" {
		body = append(body, "", t.Danger.Render(clip(o.err, inner)))
	}
	footer := m.keyHints("enter", "complete", "y", "copy URL", "u", "full-width URL", "s", "restart", "esc", "cancel")
	return m.modalBox(title, body, footer, w)
}

func mmss(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second).Seconds())
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}
