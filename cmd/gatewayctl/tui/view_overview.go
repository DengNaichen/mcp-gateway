package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"gatewaylab/internal/apitypes"
)

type ovState struct {
	panel    int // 0 service readiness, 1 top tools
	sel      string
	pulseSel int // 0 = none, else bucket index + 1
}

func (m *Model) pendingCount() int { return len(pendingApprovals(m.data.approvals)) }

func (m *Model) attentionCount() int {
	return len(m.services()[bucketAttention])
}

func (m *Model) modelNeedsAttention() bool {
	if !m.data.loaded[slotModels] && !m.data.loaded[slotBootstrap] {
		return false
	}
	if m.data.loaded[slotModels] {
		return m.data.profiles.ActiveID == "" || m.data.settings.Model == "" || m.md.pingFailed
	}
	return !m.data.setup.ModelConfigured && m.data.loaded[slotRegistry]
}

// recentActivity lists request-level events, handshakes hidden.
func (m *Model) recentActivity() []apitypes.Event {
	var out []apitypes.Event
	for _, ev := range m.data.events {
		if !isHandshake(ev) {
			out = append(out, ev)
		}
	}
	return out
}

func (m *Model) viewOverview(w, h int) []string {
	t := m.theme
	var lines []string
	lines = append(lines, m.inboxStrip(w)...)

	buckets := m.services()
	k := computeKPIs(m.data.pulse, m.data.events, buckets)
	cards := m.kpiCards(k)
	if w >= 80 {
		cw := (w - 3*3) / 4
		for r := 0; r < 3; r++ {
			var parts []string
			for _, c := range cards {
				parts = append(parts, fit(c[r], cw))
			}
			lines = append(lines, strings.Join(parts, t.Divider.Render(" │ ")))
		}
	} else {
		cw := (w - 3) / 2
		for pair := 0; pair < 2; pair++ {
			for r := 0; r < 3; r++ {
				lines = append(lines, fit(cards[pair*2][r], cw)+t.Divider.Render(" │ ")+fit(cards[pair*2+1][r], cw))
			}
		}
	}
	lines = append(lines, "")
	lines = append(lines, m.pulseLines(w)...)
	lines = append(lines, m.hairline(w))

	rest := max(h-len(lines), 0)
	acts := func(aw, ah int) []string { return m.activityPane(aw, ah) }
	if layoutFor(w) == layoutNarrow || m.zoom {
		return append(lines, acts(w, rest)...)
	}
	lw := w/2 - 2
	rw := w - lw - 3
	right := m.readinessPane(rw, rest, buckets)
	if m.ov.panel == 1 {
		right = m.topToolsPane(rw, rest)
	}
	return append(lines, m.hsplit(acts(lw, rest), right, lw, rw, rest)...)
}

// inboxStrip is the pending-approval banner. A forbidden read says so
// instead of showing a misleading zero.
func (m *Model) inboxStrip(w int) []string {
	t := m.theme
	if err := m.errs[slotApprovals]; err != nil {
		label := "Inbox unavailable"
		if isForbidden(err) {
			label = "Inbox requires admin"
		}
		return []string{t.Faint.Render(clip(" "+label, w))}
	}
	pending := pendingApprovals(m.data.approvals)
	if len(pending) == 0 {
		return nil
	}
	newest, _ := newestPending(m.data.approvals)
	ttl, _ := ttlLabel(newest.PendingExpiresAt, m.now())
	count := fmt.Sprintf("%d pending approval", len(pending))
	if len(pending) != 1 {
		count += "s"
	}
	if len(m.data.approvals) >= 100 {
		count = fmt.Sprintf("%d+ pending approvals", len(pending))
	}
	what := strings.Join(nonEmpty(sanitizeLine(newest.Actor), sanitizeLine(newest.RepoName), sanitizeLine(newest.ServiceID)+" / "+sanitizeLine(newest.Action)), " · ")
	left := t.Warning.Render("◐ "+count) + "  " + t.Body.Render(what) + "  " + t.Muted.Render(ttl)
	return []string{spread(left, t.Key.Render("[a]")+" Review", w), m.hairline(w)}
}

func nonEmpty(parts ...string) []string {
	var out []string
	for _, p := range parts {
		if strings.Trim(p, " /") != "" {
			out = append(out, p)
		}
	}
	return out
}

func (m *Model) kpiCards(k overviewKPIs) [4][3]string {
	t := m.theme
	req, errs := "—", t.Faint.Render("pulse unavailable")
	if k.PulseAvailable {
		req = fmt.Sprintf("%d", k.Requests)
		errs = t.Muted.Render(fmt.Sprintf("%d errors · recorded activity", k.Errors))
		if k.Errors > 0 {
			errs = t.Danger.Render(fmt.Sprintf("%d errors", k.Errors)) + t.Muted.Render(" · recorded activity")
		}
	}
	disc, discSub := "—", t.Faint.Render("no discovery in window")
	if k.DiscoverTotal > 0 {
		disc = fmt.Sprintf("%d%%", k.DiscoverHits*100/k.DiscoverTotal)
		discSub = t.Muted.Render(fmt.Sprintf("p50 %s · %d queries", fmtMS(k.DiscoverP50), k.DiscoverTotal))
	}
	ready := fmt.Sprintf("%d/%d", k.ReadyServices, k.Total)
	readySub := t.Muted.Render("non-demo services")
	if k.Checking {
		readySub = t.Warning.Render("◐ checking credentials")
	}
	if n := m.attentionCount(); n > 0 {
		readySub = t.Danger.Render(fmt.Sprintf("%d need attention", n))
	}
	if !m.data.loaded[slotRegistry] {
		ready, readySub = "—", t.Faint.Render("loading services")
	}
	return [4][3]string{
		{t.Muted.Render("Requests · 12h"), t.Strong.Render(req), errs},
		{t.Muted.Render("Discovery hit"), t.Strong.Render(disc), discSub},
		{t.Muted.Render("Ready services"), t.Strong.Render(ready), readySub},
		{t.Muted.Render("Enabled tools"), t.Strong.Render(fmt.Sprint(k.EnabledTools)), t.Muted.Render("on enabled services")},
	}
}

func (m *Model) pulseLines(w int) []string {
	t := m.theme
	pulse := m.data.pulse
	title := spread(t.Muted.Render("Request pulse"), t.Faint.Render("12 hours · 15 min buckets · ! errors"), w)
	if len(pulse) == 0 {
		return []string{title, t.Faint.Render(clip("  pulse unavailable", w)), "", ""}
	}
	bw := min(len(pulse), w)
	if w >= 2*len(pulse)+2 && layoutFor(w) == layoutWide {
		bw = len(pulse)
	}
	bars, errs := sparkline(pulse, bw)
	start, end := pulseRange(pulse)
	readout := t.Faint.Render(end)
	if i := m.ov.pulseSel - 1; i >= 0 && i < len(pulse) {
		b := pulse[i]
		readout = t.Body.Render(fmt.Sprintf("%s–%s  %d / %d err", b.Start.Local().Format("15:04"), b.End.Local().Format("15:04"), b.Total, b.Error))
		// Mark the selected bucket when drawn one cell per bucket.
		if bw == len(pulse) {
			r := []rune(bars)
			mark := t.Warning.Render(string(r[i]))
			if t.Mono {
				mark = "┃"
			}
			bars = t.Accent.Render(string(r[:i])) + mark + t.Accent.Render(string(r[i+1:]))
			return []string{title, t.Danger.Render(errs), bars, spread(t.Faint.Render(start), readout, min(w, max(bw, 40)))}
		}
	}
	return []string{title, t.Danger.Render(errs), t.Accent.Render(bars), spread(t.Faint.Render(start), readout, min(w, max(bw, 40)))}
}

func (m *Model) activityPane(w, h int) []string {
	t := m.theme
	acts := m.recentActivity()
	lines := []string{spread(t.Muted.Render("Recent activity"), t.Faint.Render(fmt.Sprint(len(acts))), w)}
	if len(acts) == 0 {
		msg := "No requests yet"
		if !m.data.loaded[slotEvents] {
			msg = "Loading activity…"
		}
		return append(lines, t.Faint.Render("  "+msg))
	}
	ids := make([]string, len(acts))
	for i, ev := range acts {
		ids[i] = ev.ID
	}
	cur := selIndex(ids, m.ov.sel)
	start, end := scrollWindow(len(acts), h-1, cur, 0)
	for i := start; i < end; i++ {
		lines = append(lines, m.row(m.eventRowContent(acts[i], w-2), w, i == cur, true))
	}
	return lines
}

// eventRowContent is one ledger line: verb + target, a risk pill or
// duration, and the time.
func (m *Model) eventRowContent(ev apitypes.Event, w int) string {
	t := m.theme
	dot := t.dotReady()
	switch {
	case isErrorStatus(ev.Status):
		dot = t.dotError()
	case ev.Status == "pending" || ev.Status == "no_match" || ev.Status == "needs_context":
		dot = t.dotPending()
	}
	right := t.Faint.Render(fmtMS(ev.DurationMS))
	switch {
	case ev.Decision == "deny":
		right = t.pill("DENY", true)
	case ev.Decision == "approve" || ev.Status == "pending":
		right = t.pill("APPROVE", false)
	case isErrorStatus(ev.Status):
		right = t.pill("ERR", true) + " " + right
	}
	right += "  " + t.Faint.Render(ev.Time.Local().Format("15:04"))
	label := dot + " " + traceVerb(ev.Kind) + "  " + sanitizeLine(ev.Title)
	return spread(label, right, w)
}

func (m *Model) readinessPane(w, h int, buckets [bucketCount][]serviceRow) []string {
	t := m.theme
	lines := []string{spread(t.Muted.Render("Service readiness"), t.Key.Render("[v]")+t.Faint.Render(" top tools"), w)}
	for b := bucketAttention; b < bucketCount; b++ {
		for _, r := range buckets[b] {
			if len(lines) >= h {
				return lines
			}
			lines = append(lines, "  "+spread(m.statusDot(r.Ready)+" "+sanitizeLine(r.Server.Name), t.Muted.Render(clip(sanitizeLine(r.Ready.Summary), w/2)), w-2))
		}
	}
	if len(lines) == 1 {
		lines = append(lines, t.Faint.Render("  No services yet"))
	}
	return lines
}

func (m *Model) topToolsPane(w, h int) []string {
	t := m.theme
	lines := []string{spread(t.Muted.Render("Top tools · loaded window"), t.Key.Render("[v]")+t.Faint.Render(" readiness"), w)}
	for _, tc := range topTools(m.data.events, max(h-1, 0)) {
		right := t.Faint.Render(fmt.Sprintf("%d calls", tc.Calls))
		if tc.Errors > 0 {
			right = t.Danger.Render(fmt.Sprintf("%d err", tc.Errors)) + "  " + right
		}
		lines = append(lines, "  "+spread(sanitizeLine(tc.Tool), right, w-2))
	}
	if len(lines) == 1 {
		lines = append(lines, t.Faint.Render("  No executions in the loaded window"))
	}
	return lines
}

func (m *Model) statusDot(r readiness) string {
	switch r.Bucket() {
	case bucketAttention:
		return m.theme.dotError()
	case bucketPending:
		return m.theme.dotPending()
	case bucketDisabled:
		return m.theme.dotOff()
	}
	return m.theme.dotReady()
}

func (m *Model) overviewKey(msg tea.KeyMsg) tea.Cmd {
	acts := m.recentActivity()
	ids := make([]string, len(acts))
	for i, ev := range acts {
		ids[i] = ev.ID
	}
	if d, ok := m.navDelta(msg, 10); ok && msg.String() != "h" && msg.String() != "l" && msg.Type != tea.KeyLeft && msg.Type != tea.KeyRight {
		m.ov.sel = moveSel(ids, m.ov.sel, d)
		return nil
	}
	switch msg.String() {
	case "a":
		return m.jumpToNewestApproval()
	case "v":
		m.ov.panel = 1 - m.ov.panel
	case "left", "h":
		if n := len(m.data.pulse); n > 0 {
			if m.ov.pulseSel <= 1 {
				m.ov.pulseSel = n
			} else {
				m.ov.pulseSel--
			}
		}
	case "right", "l":
		if n := len(m.data.pulse); n > 0 {
			m.ov.pulseSel = m.ov.pulseSel%n + 1
		}
	case "enter":
		if len(ids) > 0 {
			return m.openAuditEvent(ids[selIndex(ids, m.ov.sel)])
		}
	}
	return nil
}
