package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

type auditState struct {
	zone       int // 0 pending approvals, 1 request ledger
	appSel     string
	sel        string
	decision   int // 0 all, 1 allow, 2 approve, 3 deny
	handshakes bool
	raw        bool
	scroll     int
	extra      map[string]apitypes.Event // events loaded by ID for jumps
	expired    map[string]bool           // approvals whose TTL ran out locally
}

var decisionFilters = []string{"All", "Allow", "Approve", "Deny"}

func eventDecision(ev apitypes.Event) int {
	switch {
	case ev.Decision == "deny":
		return 3
	case ev.Decision == "approve" || ev.Status == "pending" || ev.ApprovalID != "":
		return 2
	default:
		return 1
	}
}

// ledger returns request-level events under the current filters. A jump
// target loaded by ID is included even when it is older than the window.
func (m *Model) ledger() []apitypes.Event {
	f := m.filters[viewAudit]
	seen := map[string]bool{}
	var out []apitypes.Event
	add := func(ev apitypes.Event) {
		if seen[ev.ID] {
			return
		}
		if !m.au.handshakes && isHandshake(ev) {
			return
		}
		if m.au.decision != 0 && eventDecision(ev) != m.au.decision {
			return
		}
		if !matchesFilter(f, ev.ID, ev.Title, ev.Kind, ev.ServiceID, ev.Action, ev.RuleID, ev.ApprovalID, ev.RepoID) {
			return
		}
		seen[ev.ID] = true
		out = append(out, ev)
	}
	for _, ev := range m.data.events {
		add(ev)
	}
	for _, ev := range m.au.extra {
		add(ev)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out
}

func eventIDs(evs []apitypes.Event) []string {
	ids := make([]string, len(evs))
	for i, ev := range evs {
		ids[i] = ev.ID
	}
	return ids
}

func approvalIDs(as []apitypes.Approval) []string {
	ids := make([]string, len(as))
	for i, a := range as {
		ids[i] = a.ID
	}
	return ids
}

func (m *Model) selectedEvent() (apitypes.Event, bool) {
	evs := m.ledger()
	if len(evs) == 0 {
		return apitypes.Event{}, false
	}
	return evs[selIndex(eventIDs(evs), m.au.sel)], true
}

func (m *Model) viewAudit(w, h int) []string {
	top := m.auditTop(w, h)
	rest := max(h-len(top), 3)
	return append(top, m.masterDetail(w, rest, m.ledgerPane, m.eventDetail)...)
}

// auditTop is the pending-approvals strip above the ledger.
func (m *Model) auditTop(w, h int) []string {
	t := m.theme
	var top []string
	pending := pendingApprovals(m.data.approvals)
	if err := m.errs[slotApprovals]; err != nil {
		label := "Pending approvals unavailable: " + errText(err)
		if isForbidden(err) {
			label = "Pending approvals require the local admin token or an admin principal"
		}
		top = append(top, t.Faint.Render(clip(" "+label, w)), m.hairline(w))
	} else if len(pending) > 0 {
		top = append(top, spread(t.Warning.Render(fmt.Sprintf("◐ Pending approvals  %d", len(pending))), t.Faint.Render("a approve · d deny · 1s countdown"), w))
		ids := approvalIDs(pending)
		cur := selIndex(ids, m.au.appSel)
		room := min(len(pending), max(h/4, 2))
		start, end := scrollWindow(len(pending), room, cur, 0)
		for i := start; i < end; i++ {
			top = append(top, m.row(m.approvalRow(pending[i], w-2), w, i == cur && m.au.zone == 0, m.au.zone == 0 && m.focus[viewAudit] == 0))
		}
		top = append(top, m.hairline(w))
	}
	return top
}

func (m *Model) approvalRow(a apitypes.Approval, w int) string {
	t := m.theme
	ttl, expired := ttlLabel(a.PendingExpiresAt, m.now())
	right := t.Warning.Render(ttl)
	if expired || m.au.expired[a.ID] {
		right = t.Faint.Render("expired")
	}
	if m.busy["approval:"+a.ID] {
		right = m.spinner.View() + " " + right
	}
	what := strings.Join(nonEmpty(sanitizeLine(cmp(a.RepoName, a.RepoID)), sanitizeLine(a.ServiceID+" "+a.Action)), " · ")
	if !a.ReadOnly {
		what += " " + t.pill("RW", false)
	}
	return spread(what, right, w)
}

func (m *Model) ledgerPane(w, h int) []string {
	t := m.theme
	var chips []string
	for i, label := range decisionFilters {
		if i == m.au.decision {
			chips = append(chips, t.AccentBold.Render("["+label+"]"))
		} else {
			chips = append(chips, t.Muted.Render(label))
		}
	}
	hs := t.Faint.Render("H handshakes hidden")
	if m.au.handshakes {
		hs = t.Accent.Render("H handshakes shown")
	}
	evs := m.ledger()
	lines := []string{spread(strings.Join(chips, " "), hs, w)}
	if len(evs) == 0 {
		msg := "No requests match"
		if !m.data.loaded[slotEvents] {
			msg = "Loading requests…"
		}
		return append(lines, t.Faint.Render("  "+msg))
	}
	ids := eventIDs(evs)
	cur := selIndex(ids, m.au.sel)
	start, end := scrollWindow(len(evs), h-2, cur, 0)
	focused := m.au.zone == 1 && m.focus[viewAudit] == 0
	for i := start; i < end; i++ {
		lines = append(lines, m.row(m.eventRowContent(evs[i], w-2), w, i == cur && (m.au.zone == 1 || m.focus[viewAudit] == 1), focused))
	}
	lines = block(lines, w, h-1)
	return append(lines, t.Faint.Render(clip(fmt.Sprintf("%d loaded requests", len(evs)), w)))
}

func (m *Model) eventDetail(w, h int) []string {
	return scrolled(m.eventDetailLines(w), w, h, m.au.scroll)
}

func (m *Model) eventDetailLines(w int) []string {
	t := m.theme
	ev, ok := m.selectedEvent()
	if !ok {
		return nil
	}
	decision := t.Muted.Render("allow")
	switch eventDecision(ev) {
	case 2:
		decision = t.pill("APPROVE", false)
	case 3:
		decision = t.pill("DENY", true)
	}
	if isErrorStatus(ev.Status) {
		decision += " " + t.pill("ERR", true)
	}
	lines := []string{
		t.Strong.Render(clip(traceVerb(ev.Kind)+" "+sanitizeLine(ev.Title), w)),
		t.Faint.Render(clip(ev.Time.Local().Format("2006-01-02 15:04:05")+" · "+fmtMS(ev.DurationMS)+" · "+sanitizeLine(ev.ID), w)),
		"",
		m.kv("Decision", decision+" "+t.Muted.Render(sanitizeLine(ev.Status)), w),
	}
	req, traced := readTraceRequest(ev)
	repo := ev.RepoID
	if traced && req.Scope.Repo != "" {
		repo = req.Scope.Repo
	}
	for _, kv := range [][2]string{{"Scope", repo}, {"Service", ev.ServiceID}, {"Protocol", ev.Protocol}, {"Action", ev.Action}, {"Rule", ev.RuleID}, {"Approval", ev.ApprovalID}, {"Skill", ev.SkillID}} {
		if kv[1] != "" {
			lines = append(lines, m.kv(kv[0], sanitizeLine(kv[1]), w))
		}
	}
	if a, ok := m.pendingApprovalFor(ev); ok {
		ttl, _ := ttlLabel(a.PendingExpiresAt, m.now())
		lines = append(lines, m.kv("Pending", t.Warning.Render(ttl)+"  "+t.Key.Render("[a]")+" approve "+t.Key.Render("[d]")+" deny", w))
	}
	var detail map[string]any
	if len(ev.Detail) > 0 && json.Unmarshal(ev.Detail, &detail) == nil {
		for _, k := range []string{"args_redacted", "arguments", "output", "error"} {
			if v, ok := detail[k]; ok {
				text := fmt.Sprint(v)
				if b, err := json.Marshal(v); err == nil && k != "error" {
					text = string(b)
				}
				lines = append(lines, m.kv(strings.ReplaceAll(k, "_", " "), sanitizeLine(text), w))
			}
		}
	}
	if traced && req.Trace.Group != "" {
		lines = append(lines, "", t.Key.Render("[t]")+" open task in Traces")
	} else {
		lines = append(lines, "", t.Faint.Render("t unavailable: no turn ID recorded"))
	}
	if len(ev.Detail) > 0 {
		if m.au.raw {
			lines = append(lines, "", t.Muted.Render("Detail JSON (sanitized) · J collapse"))
			var pretty any
			raw := string(ev.Detail)
			if json.Unmarshal(ev.Detail, &pretty) == nil {
				if b, err := json.MarshalIndent(pretty, "", "  "); err == nil {
					raw = string(b)
				}
			}
			for _, l := range strings.Split(sanitizeBlock(raw), "\n") {
				lines = append(lines, t.Code.Render(fit(l, w)))
			}
		} else {
			lines = append(lines, t.Faint.Render(fmt.Sprintf("J detail JSON (%d bytes)", len(ev.Detail))))
		}
	}
	return lines
}

// reconcileExpired disables approvals whose TTL ran out locally and reads
// the queue back once per expiry, with no polling of its own.
func (a *auditState) reconcileExpired(m *Model) tea.Cmd {
	var due bool
	for _, ap := range m.data.approvals {
		if ap.Status != "pending" || a.expired[ap.ID] {
			continue
		}
		if _, expired := ttlLabel(ap.PendingExpiresAt, m.now()); expired {
			if a.expired == nil {
				a.expired = map[string]bool{}
			}
			a.expired[ap.ID] = true
			due = true
		}
	}
	if due && m.modal == nil && !m.conn.down {
		return m.fetchSlot(slotApprovals)
	}
	return nil
}

func (m *Model) auditKey(msg tea.KeyMsg) tea.Cmd {
	pending := pendingApprovals(m.data.approvals)
	if len(pending) == 0 {
		m.au.zone = 1
	}
	if m.focus[viewAudit] == 1 {
		if d, nav := m.navDelta(msg, 10); nav && msg.String() != "h" && msg.String() != "l" && msg.Type != tea.KeyLeft && msg.Type != tea.KeyRight {
			m.au.scroll += d
			m.clampScrolls()
			return nil
		}
	}
	switch msg.String() {
	case "j", "down", "k", "up", "pgdown", "pgup", "G", "end", "home":
		d, _ := m.navDelta(msg, 10)
		if m.au.zone == 0 {
			ids := approvalIDs(pending)
			if i := selIndex(ids, m.au.appSel); d > 0 && i == len(ids)-1 {
				m.au.zone = 1
				return nil
			}
			m.au.appSel = moveSel(ids, m.au.appSel, d)
			return nil
		}
		evs := m.ledger()
		ids := eventIDs(evs)
		if d < 0 && selIndex(ids, m.au.sel) == 0 && len(pending) > 0 {
			m.au.zone = 0
			return nil
		}
		m.au.sel = moveSel(ids, m.au.sel, d)
		m.au.scroll = 0
		return nil
	case "[":
		m.au.decision = (m.au.decision + len(decisionFilters) - 1) % len(decisionFilters)
		return nil
	case "]":
		m.au.decision = (m.au.decision + 1) % len(decisionFilters)
		return nil
	case "H":
		m.au.handshakes = !m.au.handshakes
		return nil
	case "J":
		m.au.raw = !m.au.raw
		return nil
	case "enter", "l", "right":
		if m.au.zone == 0 && len(pending) > 0 {
			ap := pending[selIndex(approvalIDs(pending), m.au.appSel)]
			for _, ev := range m.data.events {
				if ev.ApprovalID == ap.ID {
					m.au.sel = ev.ID
				}
			}
			m.au.zone = 1
		}
		m.focus[viewAudit] = 1
		return nil
	case "h", "left":
		m.focus[viewAudit] = 0
		return nil
	case "a", "d":
		approve := msg.String() == "a"
		if m.au.zone == 0 && len(pending) > 0 {
			return m.openApprovalModal(pending[selIndex(approvalIDs(pending), m.au.appSel)], approve)
		}
		if ev, ok := m.selectedEvent(); ok {
			if ap, ok := m.pendingApprovalFor(ev); ok {
				return m.openApprovalModal(ap, approve)
			}
		}
		m.flash("Select a pending approval to decide", false)
		return nil
	case "t":
		if ev, ok := m.selectedEvent(); ok {
			return m.openTurn(ev, "")
		}
	}
	return nil
}

// openAuditEvent jumps to one event in Audit. If the current filters hide
// it they are suspended for the jump and restored on Esc; an event outside
// the loaded window is read by ID.
func (m *Model) openAuditEvent(id string) tea.Cmd {
	if m.view == viewTraces {
		m.pinTraceSelection()
	}
	m.jump = &jumpFrame{from: m.view, target: viewAudit, auFilter: m.filters[viewAudit], auDecision: m.au.decision, auHandshakes: m.au.handshakes, auSel: m.au.sel, auZone: m.au.zone}
	m.view, m.zoom = viewAudit, false
	m.au.sel, m.au.zone, m.au.scroll = id, 1, 0
	m.focus[viewAudit] = 0
	visible := false
	for _, ev := range m.ledger() {
		if ev.ID == id {
			visible = true
		}
	}
	if !visible {
		m.filters[viewAudit], m.au.decision, m.au.handshakes = "", 0, true
	}
	known := false
	for _, ev := range m.data.events {
		known = known || ev.ID == id
	}
	if known {
		return nil
	}
	return m.mutate("event:"+id, func(ctx context.Context, api GatewayAPI) (any, error) {
		return api.GetEvent(ctx, id)
	}, func(m *Model, v any, err error) tea.Cmd {
		if err != nil {
			m.flash("Event "+id+" unavailable: "+errText(err), true)
			return nil
		}
		if m.au.extra == nil {
			m.au.extra = map[string]apitypes.Event{}
		}
		m.au.extra[id] = v.(apitypes.Event)
		return nil
	})
}

// jumpToNewestApproval opens Audit on the newest pending approval (A).
func (m *Model) jumpToNewestApproval() tea.Cmd {
	a, ok := newestPending(m.data.approvals)
	if !ok {
		m.flash("No pending approvals", false)
		return nil
	}
	m.view, m.zoom = viewAudit, false
	m.au.zone, m.au.appSel = 0, a.ID
	m.focus[viewAudit] = 0
	return m.enterView()
}
