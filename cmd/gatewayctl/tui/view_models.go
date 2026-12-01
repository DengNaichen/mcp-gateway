package tui

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"gatewaylab/cmd/gatewayctl/internal/redact"
	"gatewaylab/internal/apitypes"
)

type pingResult struct {
	ok      bool
	model   string
	ms      int64
	err     string
	running bool
}

type modelsState struct {
	sel        string
	pings      map[string]pingResult
	pingFailed bool
}

func newModelsState() modelsState { return modelsState{pings: map[string]pingResult{}} }

// safeEndpoint drops userinfo, query and fragment from a URL. A value that
// does not parse as a URL with a host is shown only if it carries no auth
// material.
func safeEndpoint(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return sanitizeLine(redact.URL(raw))
	}
	u.User, u.RawQuery, u.ForceQuery, u.Fragment = nil, "", false, ""
	return sanitizeLine(u.String())
}

func endpointHost(raw string) string {
	if u, err := url.Parse(strings.TrimSpace(raw)); err == nil && u.Host != "" {
		return sanitizeLine(u.Host)
	}
	return sanitizeLine(redact.URL(raw))
}

func (m *Model) profiles() []apitypes.ModelProfile { return m.data.profiles.Items }

func profileIDs(ps []apitypes.ModelProfile) []string {
	ids := make([]string, len(ps))
	for i, p := range ps {
		ids[i] = p.ID
	}
	return ids
}

func (m *Model) selectedProfile() (apitypes.ModelProfile, bool) {
	ps := m.profiles()
	if len(ps) == 0 {
		return apitypes.ModelProfile{}, false
	}
	return ps[selIndex(profileIDs(ps), m.md.sel)], true
}

func (m *Model) viewModels(w, h int) []string {
	return m.masterDetail(w, h, m.modelsMaster, m.modelsDetail)
}

func (m *Model) modelsMaster(w, h int) []string {
	t := m.theme
	ps := m.profiles()
	lines := []string{m.sectionTitle("Routing model profiles", len(ps))}
	if len(ps) == 0 {
		msg := "No saved profile · n adds one"
		if !m.data.loaded[slotModels] {
			msg = "Loading profiles…"
			if err := m.errs[slotModels]; err != nil {
				msg = "Profiles unavailable: " + errText(err)
			}
		}
		return append(lines, t.Faint.Render(clip("  "+msg, w)))
	}
	ids := profileIDs(ps)
	cur := selIndex(ids, m.md.sel)
	start, end := scrollWindow(len(ps), h-1, cur, 0)
	for i := start; i < end; i++ {
		p := ps[i]
		mark := t.dotOff()
		if p.Active || p.ID == m.data.profiles.ActiveID {
			mark = t.dotReady()
		}
		right := t.Faint.Render(endpointHost(p.BaseURL))
		if r, ok := m.md.pings[p.ID]; ok {
			switch {
			case r.running:
				right = m.spinner.View() + " ping"
			case r.ok:
				right = t.Success.Render(fmtMS(r.ms))
			default:
				right = t.Danger.Render("ping failed")
			}
		}
		lines = append(lines, m.row(spread(mark+" "+sanitizeLine(p.Model), right, w-2), w, i == cur, m.focus[viewModels] == 0))
	}
	return lines
}

func (m *Model) modelsDetail(w, h int) []string {
	t := m.theme
	var lines []string
	if p, ok := m.selectedProfile(); ok {
		active := t.Faint.Render("no · enter activates")
		if p.Active || p.ID == m.data.profiles.ActiveID {
			active = t.Success.Render("● active")
		}
		key := t.Danger.Render("not configured")
		if p.KeyConfigured {
			key = t.Success.Render("configured")
		}
		lines = append(lines,
			t.Strong.Render(clip(sanitizeLine(p.Model), w)),
			m.kv("Active", active, w),
			m.kv("Endpoint", safeEndpoint(p.BaseURL), w),
			m.kv("Max tools", fmt.Sprint(p.MaxTools), w),
			m.kv("Timeout", fmt.Sprintf("%ds", p.TimeoutSeconds), w),
			m.kv("API key", key, w),
		)
		if r, ok := m.md.pings[p.ID]; ok && !r.running {
			res := t.Success.Render(fmt.Sprintf("● %s · %s", fmtMS(r.ms), sanitizeLine(r.model)))
			if !r.ok {
				res = t.Danger.Render(clip(r.err, w-16))
			}
			lines = append(lines, m.kv("Ping", res, w))
		}
		lines = append(lines, "")
	}
	lines = append(lines, t.Muted.Render("Connection"))
	h0 := m.data.health
	lines = append(lines, m.kv("Gateway", sanitizeLine(m.opts.DisplayURL), w))
	if h0.Version != "" {
		lines = append(lines, m.kv("Version", sanitizeLine(strings.Join(nonEmpty(h0.Version, h0.Channel), " · ")), w))
		lines = append(lines, m.kv("Instance", sanitizeLine(h0.InstanceID), w))
	}
	me := m.data.me
	mode := cmp(me.SecurityMode, m.data.access.SecurityMode)
	lines = append(lines, m.kv("Security", sanitizeLine(cmp(mode, "—")), w))
	ident := "local operator"
	if me.Shared {
		ident = cmp(me.Principal.ID, "not signed in")
	}
	admin := t.Success.Render("admin")
	if !me.Admin {
		admin = t.Warning.Render("not admin (approvals and management need the admin token)")
	}
	if !m.data.loaded[slotMe] {
		admin = t.Faint.Render("checking")
	}
	lines = append(lines, m.kv("Identity", sanitizeLine(ident)+" · "+admin, w))
	if me.LocalAdminRequired {
		lines = append(lines, m.kv("Admin token", t.Muted.Render("required by this gateway"), w))
	}
	if p := m.data.persistent; p != nil {
		storage := t.Success.Render("persistent (keychain)")
		if !*p {
			storage = t.Warning.Render("memory only · lost when the gateway restarts")
		}
		lines = append(lines, m.kv("Credentials", storage, w))
	}
	if s := m.data.settings; s.Model != "" {
		lines = append(lines, m.kv("Active model", sanitizeLine(s.Model)+t.Faint.Render(" · "+endpointHost(s.BaseURL)), w))
	}
	return lines
}

func (m *Model) modelsKey(msg tea.KeyMsg) tea.Cmd {
	ps := m.profiles()
	ids := profileIDs(ps)
	if d, nav := m.navDelta(msg, 10); nav && msg.String() != "h" && msg.String() != "l" && msg.Type != tea.KeyLeft && msg.Type != tea.KeyRight {
		m.md.sel = moveSel(ids, m.md.sel, d)
		return nil
	}
	if msg.String() == "n" {
		return m.openProfileModal(apitypes.ModelProfile{MaxTools: 5, TimeoutSeconds: 30}, true)
	}
	p, ok := m.selectedProfile()
	if !ok {
		return nil
	}
	switch msg.String() {
	case "enter", "u":
		return m.activateProfile(p)
	case "p":
		return m.pingProfile(p)
	case "e":
		return m.openProfileModal(p, false)
	case "l", "right":
		m.focus[viewModels] = 1
	case "h", "left":
		m.focus[viewModels] = 0
	}
	return nil
}

func (m *Model) activateProfile(p apitypes.ModelProfile) tea.Cmd {
	if p.Active {
		m.flash(sanitizeLine(p.Model)+" is already active", false)
		return nil
	}
	id := p.ID
	return m.mutate("activate:"+id, func(ctx context.Context, api GatewayAPI) (any, error) {
		return api.ActivateModelProfile(ctx, id)
	}, func(m *Model, _ any, err error) tea.Cmd {
		if err != nil {
			m.flash("Not activated: "+errText(err), true)
		} else {
			m.flash("Activated "+sanitizeLine(p.Model), false)
		}
		return m.fetchSlot(slotModels)
	})
}

// pingProfile runs a live, non-mutating ping; the result is stored under
// the profile's own ID so a late answer cannot land on another profile.
func (m *Model) pingProfile(p apitypes.ModelProfile) tea.Cmd {
	id := p.ID
	settings := apitypes.Settings{BaseURL: p.BaseURL, Model: p.Model, MaxTools: p.MaxTools, TimeoutSeconds: p.TimeoutSeconds}
	private := p.BaseURL != safeEndpoint(p.BaseURL)
	cmd := m.mutate("ping:"+id, func(ctx context.Context, api GatewayAPI) (any, error) {
		return api.PingModel(ctx, settings, id, "", false)
	}, func(m *Model, v any, err error) tea.Cmd {
		r := pingResult{}
		switch {
		case err != nil && private:
			r.err = privateErrText(err)
		case err != nil:
			r.err = errText(err)
		default:
			res := v.(apitypes.PingModelResult)
			r = pingResult{ok: res.OK, model: res.Model, ms: res.DurationMS}
			if !res.OK {
				r.err = "model did not answer"
			}
		}
		m.md.pings[id] = r
		if id == m.data.profiles.ActiveID {
			m.md.pingFailed = !r.ok
		}
		return nil
	})
	if cmd != nil {
		m.md.pings[id] = pingResult{running: true}
	}
	return cmd
}

// ---- profile modal ----

type profileModal struct {
	modalBase
	profile apitypes.ModelProfile
	isNew   bool
	// shownURL is the Base URL as prefilled: without userinfo, query or
	// fragment. Saving it unchanged keeps the saved URL, private parts
	// included, which are never put in the unmasked field.
	shownURL string
	fields   []textinput.Model
	focus    int
	saving   bool
	err      string
}

var profileLabels = []string{"Base URL", "Model", "Max tools", "Timeout (s)", "API key"}

func (m *Model) openProfileModal(p apitypes.ModelProfile, isNew bool) tea.Cmd {
	if !m.guardWrite() {
		return nil
	}
	shownURL := p.BaseURL
	if shownURL != "" {
		shownURL = safeEndpoint(p.BaseURL)
	}
	values := []string{shownURL, p.Model, strconv.Itoa(p.MaxTools), strconv.Itoa(p.TimeoutSeconds), ""}
	fields := make([]textinput.Model, len(values))
	for i, v := range values {
		in := newInput()
		in.Prompt = ""
		in.CharLimit = 2048
		in.SetValue(v)
		fields[i] = in
	}
	fields[4] = newSecretInput()
	fields[4].Prompt = ""
	fields[4].Placeholder = map[bool]string{true: "leave empty to keep the saved key", false: "required for most providers"}[p.KeyConfigured]
	var pm *profileModal
	open := m.openModal(func(id int) modal {
		pm = &profileModal{modalBase: modalBase{id}, profile: p, isNew: isNew, shownURL: shownURL, fields: fields}
		return pm
	})
	return tea.Batch(open, pm.fields[0].Focus())
}

func (p *profileModal) Update(m *Model, msg tea.Msg) tea.Cmd {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return nil
	}
	switch k.Type {
	case tea.KeyEsc:
		m.closeModal()
		return nil
	case tea.KeyTab, tea.KeyDown, tea.KeyShiftTab, tea.KeyUp:
		p.fields[p.focus].Blur()
		d := 1
		if k.Type == tea.KeyShiftTab || k.Type == tea.KeyUp {
			d = len(p.fields) - 1
		}
		p.focus = (p.focus + d) % len(p.fields)
		return p.fields[p.focus].Focus()
	case tea.KeyEnter:
		return p.save(m, false)
	case tea.KeyCtrlS:
		return p.save(m, true)
	}
	if p.saving {
		return nil
	}
	var cmd tea.Cmd
	p.fields[p.focus], cmd = p.fields[p.focus].Update(k)
	return cmd
}

func (p *profileModal) save(m *Model, skipPing bool) tea.Cmd {
	if p.saving {
		return nil
	}
	maxTools, err1 := strconv.Atoi(strings.TrimSpace(p.fields[2].Value()))
	timeout, err2 := strconv.Atoi(strings.TrimSpace(p.fields[3].Value()))
	if err1 != nil || err2 != nil || maxTools < 1 || maxTools > 12 || timeout < 5 || timeout > 180 {
		p.err = "Max tools must be 1–12 and timeout 5–180 seconds"
		return nil
	}
	baseURL := strings.TrimSpace(p.fields[0].Value())
	if baseURL == p.shownURL {
		baseURL = p.profile.BaseURL
	} else if err := redact.CheckURL(baseURL); err != nil {
		p.err = "Base URL: " + err.Error() + " (put the key in the API key field)"
		return nil
	}
	key := strings.TrimSpace(p.fields[4].Value())
	req := apitypes.SaveModelProfileRequest{
		ModelProfile: apitypes.ModelProfile{ID: p.profile.ID, BaseURL: baseURL, Model: strings.TrimSpace(p.fields[1].Value()), MaxTools: maxTools, TimeoutSeconds: timeout},
		KeyUpdate:    apitypes.KeyUpdate{APIKey: key},
		SkipPing:     skipPing,
		KeepActive:   !p.profile.Active,
	}
	// A request carrying a key or the saved URL's private parts is
	// reported by status and code only.
	private := key != "" || baseURL != safeEndpoint(baseURL)
	mid := p.mid
	cmd := m.mutate("profile:"+cmp(p.profile.ID, "new"), func(ctx context.Context, api GatewayAPI) (any, error) {
		saved, err := api.SaveModelProfileRequest(ctx, req)
		if err != nil && private {
			return nil, redactedError{privateErrText(err), err}
		}
		return saved, err
	}, func(m *Model, v any, err error) tea.Cmd {
		cur, open := m.modal.(*profileModal)
		if err != nil {
			if open && cur.mid == mid {
				cur.saving, cur.err = false, errText(err)
				return nil
			}
			m.flash("Profile not saved: "+errText(err), true)
			return nil
		}
		if open && cur.mid == mid {
			m.closeModal()
		}
		saved := v.(apitypes.ModelProfile)
		m.md.sel = saved.ID
		m.flash("Saved "+sanitizeLine(saved.Model), false)
		return m.fetchSlot(slotModels)
	})
	if cmd == nil {
		// Refused (disconnected or already saving): the key draft stays.
		return nil
	}
	p.fields[4].Reset()
	p.saving, p.err = true, ""
	return cmd
}

func (p *profileModal) close() {
	if len(p.fields) > 4 {
		p.fields[4].Reset()
	}
}

func (p *profileModal) View(m *Model, w, _ int) []string {
	t := m.theme
	inner := w - 4
	var body []string
	for i, label := range profileLabels {
		p.fields[i].Width = max(inner-16, 8)
		l := t.Muted.Render(fit(label, 14))
		if i == p.focus {
			l = t.AccentBold.Render(fit(label, 14))
		}
		body = append(body, l+p.fields[i].View())
	}
	body = append(body, "", t.Faint.Render(clip("The API key is masked, write-only and never shown again.", inner)))
	if p.saving {
		body = append(body, m.spinner.View()+" Saving (the gateway pings the model first)…")
	}
	if p.err != "" {
		body = append(body, t.Danger.Render(clip(p.err, inner)))
	}
	title := "New model profile"
	if !p.isNew {
		title = "Edit profile · " + sanitizeLine(p.profile.Model)
	}
	return m.modalBox(title, body, m.keyHints("enter", "ping & save", "ctrl+s", "save without ping", "tab", "next", "esc", "cancel"), w)
}
