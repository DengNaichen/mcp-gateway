package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

type tracesState struct {
	sel       string // task ID
	row       string // selected waterfall row key
	collapsed map[string]bool
	compress  bool
}

// jumpFrame remembers the destination's state before a cross-view jump so
// Esc restores its filter, cursor and expansion and returns to the origin.
type jumpFrame struct {
	from, target viewID
	auFilter     string
	auDecision   int
	auHandshakes bool
	auSel        string
	auZone       int
	trSel, trRow string
	trFilter     string
	trCollapsed  map[string]bool
}

func (m *Model) restoreJump() {
	j := m.jump
	m.jump = nil
	switch j.target {
	case viewAudit:
		m.filters[viewAudit], m.au.decision, m.au.handshakes, m.au.sel, m.au.zone = j.auFilter, j.auDecision, j.auHandshakes, j.auSel, j.auZone
	case viewTraces:
		m.filters[viewTraces], m.tr.sel, m.tr.row, m.tr.collapsed = j.trFilter, j.trSel, j.trRow, j.trCollapsed
		m.restoreTraceSelection()
	}
	m.focus[j.target] = 0
	m.view = j.from
}

func (m *Model) viewBack() {
	if m.view == viewScopes && m.sc.zone == 1 {
		m.sc.zone = 0
	}
}

func rowKey(r traceRow) string {
	if r.gap {
		return "gap:" + r.start.Format(time.RFC3339Nano)
	}
	return r.span.ID
}

func (m *Model) tasks() ([]traceTask, int) {
	tasks, ungrouped := m.allTasks()
	f := m.filters[viewTraces]
	if f == "" {
		return tasks, ungrouped
	}
	var out []traceTask
	for _, t := range tasks {
		if matchesFilter(f, t.Title, t.Agent, t.Repo, t.ID) || slices.ContainsFunc(t.Requests, func(req traceRequest) bool {
			return matchesFilter(f, req.Event.Title)
		}) {
			out = append(out, t)
		}
	}
	return out, ungrouped
}

func taskIDs(tasks []traceTask) []string {
	ids := make([]string, len(tasks))
	for i, t := range tasks {
		ids[i] = t.ID
	}
	return ids
}

// Pin the implicit first task and row while the old activity is still loaded.
func (m *Model) pinTraceSelection() {
	if task, ok := m.selectedTurn(); ok {
		m.tr.sel = task.ID
		if m.tr.row == "" {
			m.tr.row = task.Requests[0].Trace.Root.ID
		}
	}
}

// Follow the selected span when a refresh changes the boundaries of its task.
func (m *Model) restoreTraceSelection() {
	tasks, _ := m.tasks()
	if len(tasks) == 0 {
		return
	}
	group, firstRoot, _ := strings.Cut(m.tr.sel, "/")
	spanID := cmp(m.tr.row, firstRoot)
	for _, task := range tasks {
		if task.Turn != group {
			continue
		}
		for _, req := range task.Requests {
			if req.Trace.Root.ID == spanID || slices.ContainsFunc(req.Trace.Steps, func(span traceSpan) bool { return span.ID == spanID }) {
				m.tr.sel, m.tr.row = task.ID, spanID
				return
			}
		}
	}
	// Gap rows have no span. Keep them when their task still exists.
	if slices.ContainsFunc(tasks, func(task traceTask) bool { return task.ID == m.tr.sel }) {
		return
	}
	m.tr.sel, m.tr.row = tasks[0].ID, tasks[0].Requests[0].Trace.Root.ID
}

func (m *Model) selectedTurn() (traceTask, bool) {
	tasks, _ := m.tasks()
	if len(tasks) == 0 {
		return traceTask{}, false
	}
	return tasks[selIndex(taskIDs(tasks), m.tr.sel)], true
}

func (m *Model) viewTraces(w, h int) []string {
	t := m.theme
	tasks, ungrouped := m.tasks()
	if len(tasks) == 0 {
		msg := "No agent tasks in the loaded activity"
		if !m.data.loaded[slotEvents] {
			msg = "Loading activity…"
		} else if m.filters[viewTraces] != "" {
			msg = "No tasks match the filter"
		}
		lines := []string{t.Faint.Render("  " + msg)}
		if ungrouped > 0 {
			lines = append(lines, t.Muted.Render(fmt.Sprintf("  %d requests without turn ID · open them in 6 Audit", ungrouped)))
		}
		return lines
	}
	switch {
	case m.zoom && m.focus[viewTraces] == 0:
		return m.turnList(w, h, tasks, ungrouped)
	case m.zoom, m.pushed():
		return m.turnDetail(w, h)
	case layoutFor(w) == layoutNarrow:
		return m.turnList(w, h, tasks, ungrouped)
	case layoutFor(w) == layoutMedium:
		return append(m.turnPicker(w, tasks), m.turnDetail(w, h-2)...)
	}
	lw := min(36, max(28, w/4))
	rw := w - lw - 3
	return m.hsplit(m.turnList(lw, h, tasks, ungrouped), m.turnDetail(rw, h), lw, rw, h)
}

func (m *Model) turnDot(state string) string {
	switch state {
	case taskFailed:
		return m.theme.dotError()
	case taskPending, taskNoTool:
		return m.theme.dotPending()
	case taskNotRun:
		return m.theme.dotOff()
	}
	return m.theme.dotReady()
}

func (m *Model) turnList(w, h int, tasks []traceTask, ungrouped int) []string {
	t := m.theme
	lines := []string{m.sectionTitle("Agent tasks", len(tasks))}
	ids := taskIDs(tasks)
	cur := selIndex(ids, m.tr.sel)
	room := h - 1
	if ungrouped > 0 {
		room -= 2
	}
	start, end := scrollWindow(len(tasks), room, cur, 0)
	for i := start; i < end; i++ {
		tr := tasks[i]
		content := spread(m.turnDot(tr.State)+" "+sanitizeLine(tr.Title), t.Faint.Render(tr.Start.Local().Format("15:04")), w-2)
		lines = append(lines, m.row(content, w, i == cur, m.focus[viewTraces] == 0))
	}
	if ungrouped > 0 {
		lines = block(lines, w, h-2)
		lines = append(lines, m.hairline(w), t.Muted.Render(clip(fmt.Sprintf("%d without turn ID · 6 Audit", ungrouped), w)))
	}
	return lines
}

// turnPicker is the medium-width replacement for the turn list.
func (m *Model) turnPicker(w int, tasks []traceTask) []string {
	t := m.theme
	cur := selIndex(taskIDs(tasks), m.tr.sel)
	tr := tasks[cur]
	return []string{
		spread(m.turnDot(tr.State)+" "+t.Strong.Render(sanitizeLine(tr.Title)), t.Faint.Render(fmt.Sprintf("[ ] task %d of %d", cur+1, len(tasks))), w),
		m.hairline(w),
	}
}

func (m *Model) turnDetail(w, h int) []string {
	t := m.theme
	task, ok := m.selectedTurn()
	if !ok {
		return nil
	}
	position := ""
	if task.Of > 1 {
		position = fmt.Sprintf("task %d of %d in turn", task.Index, task.Of)
	}
	who := strings.Join(nonEmpty(sanitizeLine(task.Agent), sanitizeLine(task.Repo), position, task.Start.Local().Format("15:04:05")), " · ")
	first := "no successful execute"
	if !task.FirstSuccess.IsZero() {
		first = "first success " + fmtDur(task.FirstSuccess.Sub(task.Start))
	}
	lines := []string{
		spread(t.Strong.Render(sanitizeLine(task.Title)), t.Faint.Render(who), w),
		spread(t.Muted.Render(fmt.Sprintf("%s · Find %d · Schema %d · Execute %d", first, task.Discover, task.Schema, task.Invoke)), m.turnDot(task.State)+" "+turnStateLabels[task.State], w),
	}
	rows := traceRows(task, m.tr.collapsed)
	sc := newTraceScale(task, m.tr.compress)
	labelW := min(max(w*2/5, 18), 44)
	durW := 7
	barW := max(w-labelW-durW-3, 4)
	total := fmtDur(task.End.Sub(task.Start))
	mid := "linear"
	if sc.compressed {
		mid = "// compressed"
	} else if m.tr.compress {
		mid = ""
	}
	axis := fit("", labelW+1) + spread("0  "+t.Faint.Render(mid), total, barW)
	lines = append(lines, t.Faint.Render(axis))
	keys := make([]string, len(rows))
	for i, r := range rows {
		keys[i] = rowKey(r)
	}
	cur := selIndex(keys, m.tr.row)
	inspector := m.stepInspector(task, rows, cur, w)
	room := max(h-len(lines)-len(inspector)-1, 3)
	start, end := scrollWindow(len(rows), room, cur, 0)
	focused := m.focus[viewTraces] == 1 || layoutFor(m.width) != layoutWide
	for i := start; i < end; i++ {
		lines = append(lines, m.waterfallRow(rows[i], sc, labelW, barW, durW, i == cur && focused))
	}
	lines = block(lines, w, max(h-len(inspector)-1, len(lines)))
	lines = append(lines, m.hairline(w))
	return append(lines, inspector...)
}

func (m *Model) waterfallRow(r traceRow, sc traceScale, labelW, barW, durW int, selected bool) string {
	t := m.theme
	var label string
	style := t.Body
	switch {
	case r.gap:
		label, style = "  Outside gateway", t.Faint
	case r.depth == 0:
		glyph := "▾"
		if m.tr.collapsed[r.span.ID] || r.children == 0 {
			glyph = "▸"
			if r.children == 0 {
				glyph = " "
			}
		}
		label = glyph + " " + traceVerb(r.req.Event.Kind) + " " + sanitizeLine(r.req.Event.Title)
		if r.req.Event.Status == "pending" {
			label += " " + t.pill("APPROVE", false)
		}
	default:
		branch := "├ "
		if r.last {
			branch = "└ "
		}
		label, style = "  "+branch+spanLabel(r.span.Name), t.Muted
	}
	marker := " "
	if selected {
		marker = t.AccentBold.Render(">")
	}
	a, b := sc.cols(r.start, r.end, barW)
	fill := strings.Repeat(spanFill(r), b-a)
	barStyle := t.Accent
	switch {
	case r.gap:
		barStyle = t.Faint
	case r.depth == 0 && isErrorStatus(r.req.Event.Status), r.span.Error:
		barStyle = t.Danger
	case r.depth == 0 && r.req.Event.Kind == "invoke":
		barStyle = t.Success
	case r.depth == 0 && r.req.Event.Kind == "schema":
		barStyle = t.Muted
	case r.span.Name == "upstream.call":
		barStyle = t.SuccessDim
	case r.depth == 1:
		barStyle = t.Muted
	}
	bar := strings.Repeat(" ", a) + barStyle.Render(fill) + strings.Repeat(" ", barW-b)
	dur := fmtDur(r.end.Sub(r.start))
	if selected {
		style = t.AccentBold
	}
	return marker + style.Render(fit(label, labelW)) + " " + bar + " " + t.Faint.Render(fmt.Sprintf("%*s", durW, dur))
}

// stepInspector describes the selected waterfall row.
func (m *Model) stepInspector(task traceTask, rows []traceRow, cur int, w int) []string {
	t := m.theme
	if len(rows) == 0 {
		return nil
	}
	r := rows[cur]
	if r.gap {
		return []string{
			t.Strong.Render("Outside gateway") + t.Muted.Render("  "+fmtDur(r.end.Sub(r.start))+" between requests"),
			t.Faint.Render(clip("The gateway cannot see what the agent or model did in this time.", w)),
		}
	}
	req := r.req
	name := traceVerb(req.Event.Kind) + " " + sanitizeLine(req.Event.Title)
	if r.depth > 0 {
		name = spanLabel(r.span.Name)
	}
	offset := "+" + fmtDur(r.start.Sub(task.Start))
	lines := []string{spread(t.Strong.Render(clip(name, w/2)), t.Faint.Render(offset+" · dur "+fmtDur(r.end.Sub(r.start))), w)}
	attrs := r.span.Attributes
	var facts []string
	if c := attrString(attrs, "gateway.candidates"); c != "" {
		facts = append(facts, "Candidates "+c+" → "+cmp(attrString(attrs, "gateway.selected"), "?"))
	}
	mdl := attrString(attrs, "gen_ai.request.model")
	if mdl == "" && r.depth == 0 {
		mdl = req.Model
	}
	if mdl != "" {
		facts = append(facts, "Model "+mdl)
	}
	if tok := attrString(attrs, "gen_ai.usage.input_tokens"); tok != "" {
		facts = append(facts, "Input "+tok+" tokens")
	} else if r.depth == 0 && req.PromptTokens > 0 {
		facts = append(facts, fmt.Sprintf("Input %d tokens", req.PromptTokens))
	}
	if len(facts) > 0 {
		lines = append(lines, t.Body.Render(clip(sanitizeLine(strings.Join(facts, "   ")), w)))
	}
	if r.depth == 0 {
		res, bad := traceResult(*req)
		style := t.Body
		if bad {
			style = t.Danger
		} else if req.Event.Status == "pending" {
			style = t.Warning
		}
		lines = append(lines, m.kv("Result", style.Render(sanitizeLine(res)), w))
	} else if r.span.Error {
		lines = append(lines, m.kv("Error", t.Danger.Render(sanitizeLine(cmp(attrString(attrs, "error", "gateway.outcome"), "span failed"))), w))
	}
	ids := []string{}
	if call := attrString(req.Trace.Root.Attributes, "gen_ai.tool.call.id"); call != "" {
		ids = append(ids, "Call ID "+sanitizeLine(call))
	}
	ids = append(ids, "Audit event "+sanitizeLine(req.Event.ID))
	actions := t.Key.Render("[e]") + " audit event"
	if a, ok := m.pendingApprovalFor(req.Event); ok {
		ttl, _ := ttlLabel(a.PendingExpiresAt, m.now())
		actions += "   " + t.Key.Render("[a]") + " approve/deny · " + ttl
	}
	lines = append(lines, spread(t.Faint.Render(strings.Join(ids, "   ")), actions, w))
	return lines
}

// pendingApprovalFor returns the pending approval an event is held on.
func (m *Model) pendingApprovalFor(ev apitypes.Event) (apitypes.Approval, bool) {
	if ev.ApprovalID == "" {
		return apitypes.Approval{}, false
	}
	for _, a := range m.data.approvals {
		if a.ID == ev.ApprovalID && a.Status == "pending" {
			return a, true
		}
	}
	return apitypes.Approval{}, false
}

func (m *Model) tracesKey(msg tea.KeyMsg) tea.Cmd {
	tasks, ungrouped := m.tasks()
	tids := taskIDs(tasks)
	task, ok := m.selectedTurn()
	var rows []traceRow
	var keys []string
	if ok {
		rows = traceRows(task, m.tr.collapsed)
		keys = make([]string, len(rows))
		for i, r := range rows {
			keys[i] = rowKey(r)
		}
	}
	inRows := m.focus[viewTraces] == 1 || layoutFor(m.width) == layoutMedium
	switch msg.String() {
	case "j", "down", "k", "up", "pgdown", "pgup", "G", "end", "home":
		d, _ := m.navDelta(msg, 10)
		if inRows {
			m.tr.row = moveSel(keys, m.tr.row, d)
		} else {
			m.tr.sel = moveSel(tids, m.tr.sel, d)
			m.tr.row = ""
		}
		return nil
	case "[":
		m.tr.sel, m.tr.row = moveSel(tids, m.tr.sel, -1), ""
		return nil
	case "]":
		m.tr.sel, m.tr.row = moveSel(tids, m.tr.sel, 1), ""
		return nil
	case "x":
		m.tr.compress = !m.tr.compress
		m.flash(map[bool]string{true: "Compressed time axis (outside-gateway gaps capped at 30%)", false: "Real-time linear axis"}[m.tr.compress], false)
		return nil
	case "u":
		if ungrouped > 0 {
			return m.switchView(viewAudit)
		}
		return nil
	}
	if !ok {
		return nil
	}
	if !inRows {
		if msg.String() == "enter" || msg.String() == "l" || msg.String() == "right" {
			m.focus[viewTraces] = 1
		}
		return nil
	}
	if len(rows) == 0 {
		return nil
	}
	r := rows[selIndex(keys, m.tr.row)]
	switch msg.String() {
	case "enter", "l", "right", " ":
		if r.depth == 0 && !r.gap {
			if msg.String() == "l" || msg.String() == "right" {
				delete(m.tr.collapsed, r.span.ID)
			} else {
				m.tr.collapsed[r.span.ID] = !m.tr.collapsed[r.span.ID]
			}
		}
	case "h", "left":
		switch {
		case r.depth == 1:
			m.tr.collapsed[r.req.Trace.Root.ID] = true
			m.tr.row = r.req.Trace.Root.ID
		case r.depth == 0 && !r.gap && !m.tr.collapsed[r.span.ID] && r.children > 0:
			m.tr.collapsed[r.span.ID] = true
		default:
			m.focus[viewTraces] = 0
		}
	case "e":
		if r.gap {
			return nil
		}
		return m.openAuditEvent(r.req.Event.ID)
	case "a", "d":
		if r.gap {
			return nil
		}
		if a, ok := m.pendingApprovalFor(r.req.Event); ok {
			return m.openApprovalModal(a, msg.String() == "a")
		}
		m.flash("This request is not waiting for an approval", false)
	}
	return nil
}

// openTurn jumps from Audit to the task holding event ev and selects its
// request (or the given child span).
func (m *Model) openTurn(ev apitypes.Event, spanID string) tea.Cmd {
	req, ok := readTraceRequest(ev)
	if !ok || req.Trace.Group == "" {
		m.flash("This request has no turn ID, so it is not part of a trace", true)
		return nil
	}
	tasks, _ := m.allTasks()
	i := slices.IndexFunc(tasks, func(task traceTask) bool {
		return task.Turn == req.Trace.Group && slices.ContainsFunc(task.Requests, func(r traceRequest) bool { return r.Trace.Root.ID == req.Trace.Root.ID })
	})
	if i < 0 {
		m.flash("This request is outside the loaded traces", true)
		return nil
	}
	m.pinTraceSelection()
	m.jump = &jumpFrame{from: m.view, target: viewTraces, trSel: m.tr.sel, trRow: m.tr.row, trFilter: m.filters[viewTraces], trCollapsed: cloneMap(m.tr.collapsed)}
	m.filters[viewTraces] = ""
	m.tr.sel = tasks[i].ID
	m.tr.row = cmp(spanID, req.Trace.Root.ID)
	delete(m.tr.collapsed, req.Trace.Root.ID)
	m.view, m.focus[viewTraces] = viewTraces, 1
	return m.enterView()
}

func cloneMap(in map[string]bool) map[string]bool {
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func newTracesState() tracesState {
	return tracesState{collapsed: map[string]bool{}, compress: true}
}
