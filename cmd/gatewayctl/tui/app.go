// Package tui is the gatewayctl terminal control plane: seven views over the
// gateway's /api HTTP contract, built for operators on SSH. It talks to the
// gateway only through GatewayAPI (internal/apiclient).
package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	// Imported first for its init; see the package comment.
	_ "gatewaylab/cmd/gatewayctl/tui/termquiet"
	"gatewaylab/internal/apitypes"
)

type viewID int

const (
	viewOverview viewID = iota
	viewServices
	viewTools
	viewScopes
	viewTraces
	viewAudit
	viewModels
	viewCount
)

// Options configure a console.
type Options struct {
	// DisplayURL is the gateway address shown in the top bar.
	DisplayURL string
	// Getenv reads the environment (TMUX/TERM for clipboard passthrough).
	Getenv func(string) string
	// Now is the clock; tests pin it.
	Now func() time.Time
	// Clipboard receives OSC 52 sequences when the operator copies text
	// (y). Production uses the controlling terminal; tests capture it.
	Clipboard io.Writer
}

// Model is the root Bubble Tea model. View() only renders; every request
// runs in a tea.Cmd and comes back as a message tagged with its slot
// sequence, so a late or superseded response can never repaint the screen.
type Model struct {
	api   GatewayAPI
	opts  Options
	theme *Theme
	keys  keyMap
	ctx   context.Context

	width, height int
	view          viewID
	focus         [viewCount]int
	zoom          bool
	help          bool
	chord         bool

	filtering  bool
	filter     textinput.Model
	filters    [viewCount]string
	prevFilter string

	modal    modal
	modalSeq int
	// modalClosed asks Update to refresh the visible view once: background
	// reads pause while a dialog is open.
	modalClosed bool

	data snapshot
	conn connState
	// epoch counts gateway instances and data identities seen. Reads and
	// writes carry it, and a completion from an older epoch is dropped
	// before any callback runs.
	epoch int

	seq       map[slot]uint64
	cancels   map[slot]context.CancelFunc
	inflight  map[slot]bool
	lastFetch map[slot]time.Time
	errs      map[slot]error
	busy      map[string]bool

	status    string
	statusErr bool
	statusAt  time.Time
	warning   string // persistent banner (restart, volatile credentials)

	ov ovState
	sv svcState
	tl toolsState
	sc scopesState
	tr tracesState
	au auditState
	md modelsState

	jump    *jumpFrame
	spinner spinner.Model
	tick    func() tea.Cmd
	derived derivedCache
}

// derivedCache holds values computed from the activity window. They are
// recomputed only when the window changes (eventsGen), not on every frame.
type derivedCache struct {
	invokesGen int
	invokes    []invokeRecord
	turnsGen   int
	turns      []traceTurn
	ungrouped  int
}

// setEvents replaces the activity window and invalidates derived values.
func (m *Model) setEvents(events []apitypes.Event) {
	m.data.events = events
	m.data.eventsGen++
}

func (m *Model) invokes() []invokeRecord {
	if m.derived.invokesGen != m.data.eventsGen+1 {
		m.derived.invokes, m.derived.invokesGen = invokeRecords(m.data.events), m.data.eventsGen+1
	}
	return m.derived.invokes
}

func (m *Model) allTurns() ([]traceTurn, int) {
	if m.derived.turnsGen != m.data.eventsGen+1 {
		m.derived.turns, m.derived.ungrouped = buildTraceTurns(m.data.events)
		m.derived.turnsGen = m.data.eventsGen + 1
	}
	return m.derived.turns, m.derived.ungrouped
}

// services evaluates readiness for every non-demo service.
func (m *Model) services() [bucketCount][]serviceRow {
	return triage(m.data.servers, m.data.tools, m.setupWithSyncs(), m.data.creds, m.invokes())
}

// snapshot is the last good data per resource. It survives a disconnect so
// the operator can keep reading.
type snapshot struct {
	health     apitypes.Health
	me         apitypes.AuthMe
	servers    []apitypes.Server
	tools      []apitypes.Tool
	setup      apitypes.SetupStatus
	creds      map[string]apitypes.ServerCredentials
	skills     []apitypes.Skill
	approvals  []apitypes.Approval
	events     []apitypes.Event
	eventsGen  int
	cursor     string
	pulse      []apitypes.PulseBucket
	access     apitypes.AccessInfo
	persistent *bool
	scopes     apitypes.ScopeOverview
	policies   apitypes.PolicyOverview
	settings   apitypes.SettingsStatus
	profiles   apitypes.ModelProfileList
	loaded     map[slot]bool
	updated    time.Time
}

// New builds a console over api. ctx bounds every request it issues.
func New(ctx context.Context, api GatewayAPI, theme *Theme, opts Options) *Model {
	if opts.Getenv == nil {
		opts.Getenv = os.Getenv
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	fi := newInput()
	fi.Prompt = "/ "
	fi.CharLimit = 200
	sp := spinner.New(spinner.WithSpinner(spinner.MiniDot))
	m := &Model{
		api: api, opts: opts, theme: theme, keys: newKeyMap(), ctx: ctx,
		filter: fi, spinner: sp,
		seq: map[slot]uint64{}, cancels: map[slot]context.CancelFunc{}, inflight: map[slot]bool{},
		lastFetch: map[slot]time.Time{}, errs: map[slot]error{}, busy: map[string]bool{},
		tick: tickCmd,
	}
	m.data.creds = map[string]apitypes.ServerCredentials{}
	m.data.loaded = map[slot]bool{}
	m.tr = newTracesState()
	m.md = newModelsState()
	return m
}

func (m *Model) now() time.Time { return m.opts.Now() }

// Init loads health and identity first and schedules the first reads
// independently, so one slow resource never blocks the others.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.refreshAll(), m.tick())
}

type tickMsg time.Time

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// Update routes messages: results by slot and sequence, keys through the
// modal → filter → browse layers. Closing a dialog refreshes the visible
// view once.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.update(msg)
	if m.modalClosed {
		m.modalClosed = false
		if m.modal == nil {
			cmd = tea.Batch(cmd, m.refreshAfterModal())
		}
	}
	return m, cmd
}

func (m *Model) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.clampScrolls()
		return nil
	case tickMsg:
		cmds := []tea.Cmd{m.tick(), m.pollDue()}
		if m.modal != nil {
			cmds = append(cmds, m.modal.Update(m, msg))
		}
		cmds = append(cmds, m.au.reconcileExpired(m))
		return tea.Batch(cmds...)
	case resultMsg:
		m.pinSelections()
		return m.applyResult(msg)
	case mutationMsg:
		if msg.epoch != m.epoch {
			// Issued against a gateway instance or data set that is gone:
			// its target may now name something else.
			return nil
		}
		m.pinSelections()
		delete(m.busy, msg.key)
		if isTransportError(msg.err) {
			m.markDown()
		}
		if msg.done == nil {
			return nil
		}
		return msg.done(m, msg.val, msg.err)
	case modalMsg:
		if m.modal != nil && msg.modalID() == m.modal.id() {
			return m.modal.Update(m, msg)
		}
		return nil
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		if len(m.busy) == 0 && m.modal == nil {
			return nil
		}
		return cmd
	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return nil
}

// tooSmall reports that only the size hint is on screen.
func (m *Model) tooSmall() bool { return m.width < 60 || m.height < 16 }

// pushed reports the narrow layout showing the detail pane over the list.
// It follows focus, so input always goes to the pane on screen.
func (m *Model) pushed() bool {
	return layoutFor(m.width) == layoutNarrow && m.focus[m.view] == 1
}

func (m *Model) handleKey(msg tea.KeyMsg) tea.Cmd {
	if key.Matches(msg, m.keys.ForceQuit) {
		return tea.Quit
	}
	if m.tooSmall() {
		// Nothing but the size hint is visible: no key may act on a view or
		// a dialog the operator cannot see.
		if key.Matches(msg, m.keys.Quit) {
			return tea.Quit
		}
		return nil
	}
	if m.modal != nil {
		return m.modal.Update(m, msg)
	}
	if m.filtering {
		return m.updateFilter(msg)
	}
	if m.help {
		if key.Matches(msg, m.keys.Back, m.keys.Help, m.keys.Quit) {
			m.help = false
		}
		return nil
	}
	if m.chord {
		m.chord = false
		if v, ok := chordViews[msg.String()]; ok {
			return m.switchView(v)
		}
		if msg.String() == "g" {
			return m.viewKey(tea.KeyMsg{Type: tea.KeyHome})
		}
		return nil
	}
	s := msg.String()
	switch {
	case key.Matches(msg, m.keys.Quit):
		return tea.Quit
	case key.Matches(msg, m.keys.Back):
		m.back()
		return nil
	case key.Matches(msg, m.keys.Help):
		m.help = true
		return nil
	case key.Matches(msg, m.keys.Chord):
		m.chord = true
		return nil
	case len(s) == 1 && s[0] >= '1' && s[0] <= '7':
		return m.switchView(viewID(s[0] - '1'))
	case key.Matches(msg, m.keys.Theme):
		m.theme.Toggle()
		m.flash(map[bool]string{true: "Dark palette", false: "Light palette"}[m.theme.Dark], false)
		return nil
	case key.Matches(msg, m.keys.Zoom):
		m.zoom = !m.zoom
		return nil
	case key.Matches(msg, m.keys.Refresh):
		m.flash("Refreshing…", false)
		return m.refreshVisible()
	case key.Matches(msg, m.keys.Approvals):
		return m.jumpToNewestApproval()
	case key.Matches(msg, m.keys.Filter) && m.view != viewOverview && m.view != viewModels:
		m.filtering = true
		m.prevFilter = m.filters[m.view]
		m.filter.SetValue(m.filters[m.view])
		m.filter.CursorEnd()
		return m.filter.Focus()
	case key.Matches(msg, m.keys.NextPane, m.keys.PrevPane):
		m.focus[m.view] = 1 - min(m.focus[m.view], 1)
		return nil
	}
	return m.viewKey(msg)
}

// back peels one layer: help, zoom, a cross-view jump, detail focus (a
// pushed detail in the narrow layout). It never quits.
func (m *Model) back() {
	switch {
	case m.zoom:
		m.zoom = false
	case m.jump != nil && m.jump.target == m.view:
		m.restoreJump()
	case m.focus[m.view] != 0:
		m.focus[m.view] = 0
	case m.view == viewTraces || m.view == viewAudit || m.view == viewScopes:
		m.viewBack()
	}
}

func (m *Model) updateFilter(msg tea.KeyMsg) tea.Cmd {
	switch msg.Type {
	case tea.KeyEsc:
		m.filters[m.view] = m.prevFilter
		m.filtering = false
		m.filter.Blur()
		return nil
	case tea.KeyEnter:
		m.filters[m.view] = strings.TrimSpace(m.filter.Value())
		m.filtering = false
		m.filter.Blur()
		return nil
	}
	var cmd tea.Cmd
	m.filter, cmd = m.filter.Update(msg)
	m.filters[m.view] = strings.TrimSpace(m.filter.Value())
	return cmd
}

func (m *Model) switchView(v viewID) tea.Cmd {
	if v == m.view {
		return nil
	}
	m.view, m.zoom = v, false
	return m.enterView()
}

// flash shows a footer message for a few seconds.
func (m *Model) flash(text string, isErr bool) {
	m.status, m.statusErr, m.statusAt = sanitizeLine(text), isErr, m.now()
}

// guardWrite pauses mutations while the gateway is unreachable; they are
// never queued or replayed.
func (m *Model) guardWrite() bool {
	if m.conn.down {
		m.flash("Disconnected — changes are paused until the gateway is back", true)
		return false
	}
	return true
}

// ---- requests ----

type slot string

const (
	slotHealth    slot = "health"
	slotMe        slot = "me"
	slotBootstrap slot = "bootstrap"
	slotRegistry  slot = "registry"
	slotCreds     slot = "creds"
	slotApprovals slot = "approvals"
	slotEvents    slot = "events"
	slotScopes    slot = "scopes"
	slotModels    slot = "models"
	slotSkills    slot = "skills"
	slotEvent     slot = "event"
)

type resultMsg struct {
	slot  slot
	seq   uint64
	epoch int
	val   any
	err   error
}

// fetch starts a read in s. A newer fetch in the same slot cancels the older
// one and bumps the sequence, so its response is dropped if it still lands.
func (m *Model) fetch(s slot, fn func(ctx context.Context, api GatewayAPI) (any, error)) tea.Cmd {
	if c := m.cancels[s]; c != nil {
		c()
	}
	m.seq[s]++
	seq, epoch, api := m.seq[s], m.epoch, m.api
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancels[s] = cancel
	m.inflight[s] = true
	m.lastFetch[s] = m.now()
	return func() tea.Msg {
		defer cancel()
		v, err := fn(ctx, api)
		return resultMsg{slot: s, seq: seq, epoch: epoch, val: v, err: err}
	}
}

type mutationMsg struct {
	key   string
	epoch int
	val   any
	err   error
	done  func(m *Model, val any, err error) tea.Cmd
}

// mutate runs one write. key deduplicates: while a write to the same target
// is in flight, a repeated keypress does nothing. A nil result means the
// write was refused (duplicate or disconnected): callers lock a form or wipe
// a draft only after mutate accepted the write. done runs only if the
// gateway instance and data identity are still those the write targeted.
func (m *Model) mutate(k string, fn func(ctx context.Context, api GatewayAPI) (any, error), done func(m *Model, val any, err error) tea.Cmd) tea.Cmd {
	if m.busy[k] || !m.guardWrite() {
		return nil
	}
	m.busy[k] = true
	ctx, api, epoch := m.ctx, m.api, m.epoch
	return tea.Batch(func() tea.Msg {
		v, err := fn(ctx, api)
		return mutationMsg{key: k, epoch: epoch, val: v, err: err, done: done}
	}, m.spinner.Tick)
}

// ---- modals ----

type modal interface {
	id() int
	Update(m *Model, msg tea.Msg) tea.Cmd
	View(m *Model, w, h int) []string
	// close wipes any secret draft the modal holds.
	close()
}

type modalMsg interface{ modalID() int }

type modalBase struct{ mid int }

func (b modalBase) id() int { return b.mid }

// openModal shows a dialog. Background reads already in flight are
// dropped, so no list shifts under it; closing it refreshes the view.
func (m *Model) openModal(build func(id int) modal) tea.Cmd {
	if m.modal != nil {
		m.modal.close()
	}
	for s, cancel := range m.cancels {
		// Liveness keeps running; a single event read by ID is not a list.
		if s != slotHealth && s != slotEvent && m.inflight[s] {
			cancel()
			m.seq[s]++
			m.inflight[s] = false
		}
	}
	m.modalSeq++
	m.modal = build(m.modalSeq)
	m.filtering = false
	return m.spinner.Tick
}

func (m *Model) closeModal() {
	if m.modal != nil {
		m.modal.close()
		m.modal = nil
		m.modalClosed = true
	}
}

// ---- rendering ----

// View renders the frame: one top bar, a hairline, the body and one
// contextual footer. Every line is clipped to the terminal width.
func (m *Model) View() string {
	w, h := m.width, m.height
	if w <= 0 || h <= 0 {
		return ""
	}
	if w < 60 || h < 16 {
		return m.sizeHint(w, h)
	}
	lines := []string{m.renderTabs(w), m.hairline(w)}
	if banner := m.bannerLine(w); banner != "" {
		lines = append(lines, banner)
	}
	bodyH := m.bodyHeight()
	body := block(m.renderBody(w, bodyH), w, bodyH)
	if m.help {
		body = overlay(body, m.helpBox(w, bodyH), w, m.reset())
	}
	if m.modal != nil {
		mw := min(max(w*3/4, 56), w-2, 96)
		box := m.modal.View(m, mw, bodyH)
		if len(box) > bodyH {
			box = append(box[:bodyH-1], box[len(box)-1])
		}
		body = overlay(body, box, w, m.reset())
	}
	lines = append(lines, body...)
	lines = append(lines, m.footer(w))
	for i, l := range lines {
		if width(l) > w {
			lines[i] = ansi.Truncate(l, w, "")
		}
	}
	return strings.Join(lines[:min(len(lines), h)], "\n")
}

// bodyHeight is the height between the top bar (and banner) and the footer.
func (m *Model) bodyHeight() int {
	h := m.height - 3
	if m.bannerLine(m.width) != "" {
		h--
	}
	return h
}

func (m *Model) reset() string {
	if m.theme.Mono {
		return ""
	}
	return "\x1b[0m"
}

func (m *Model) sizeHint(w, h int) string {
	msg := []string{"gatewayctl tui needs at least 60×16", fmt.Sprintf("current %d×%d — enlarge the window", w, h), "q quits"}
	var out []string
	for i := 0; i < h; i++ {
		line := ""
		if j := i - (h-len(msg))/2; j >= 0 && j < len(msg) {
			line = lipgloss.PlaceHorizontal(w, lipgloss.Center, clip(msg[j], w))
		}
		out = append(out, clip(line, w))
	}
	return strings.Join(out, "\n")
}

// bannerLine shows the disconnect strip or a persistent warning.
func (m *Model) bannerLine(w int) string {
	if m.conn.down {
		left := max(int(m.conn.retryAt.Sub(m.now()).Seconds()+0.5), 0)
		updated := "never"
		if !m.data.updated.IsZero() {
			updated = m.data.updated.Local().Format("15:04:05")
		}
		return m.theme.Danger.Render(clip(fmt.Sprintf(" Disconnected · last updated %s · retry in %ds · r retry now · data is read-only", updated, left), w))
	}
	if m.warning != "" {
		return m.theme.Warning.Render(clip(" ! "+m.warning, w))
	}
	return ""
}

func (m *Model) footer(w int) string {
	if m.status != "" && m.now().Sub(m.statusAt) < 6*time.Second {
		style := m.theme.Muted
		if m.statusErr {
			style = m.theme.Danger
		}
		return style.Render(clip(" "+m.status, w))
	}
	if m.filtering {
		return " " + clip(m.filter.View(), w-1)
	}
	hints := m.viewHints()
	if f := m.filters[m.view]; f != "" {
		hints = m.theme.Accent.Render("/"+clip(sanitizeLine(f), 20)) + "   " + hints
	}
	if len(m.busy) > 0 {
		hints = m.spinner.View() + " " + hints
	}
	return " " + clip(hints, w-1)
}

func (m *Model) helpBox(w, h int) []string {
	var body []string
	body = append(body, m.theme.Strong.Render(tabs[m.view].full))
	for _, e := range viewHelp(m.view) {
		body = append(body, m.theme.Key.Render(fit(e.keys, 12))+e.desc)
	}
	body = append(body, "", m.theme.Strong.Render("Everywhere"))
	for _, e := range m.keys.global() {
		body = append(body, m.theme.Key.Render(fit(e.keys, 12))+e.desc)
	}
	bw := min(64, w-2)
	maxBody := max(h-6, 1)
	if len(body) > maxBody {
		body = body[:maxBody]
	}
	return m.modalBox("Keys", body, m.keyHints("esc", "close"), bw)
}

func (m *Model) renderBody(w, h int) []string {
	switch m.view {
	case viewOverview:
		return m.viewOverview(w, h)
	case viewServices:
		return m.viewServices(w, h)
	case viewTools:
		return m.viewTools(w, h)
	case viewScopes:
		return m.viewScopes(w, h)
	case viewTraces:
		return m.viewTraces(w, h)
	case viewAudit:
		return m.viewAudit(w, h)
	case viewModels:
		return m.viewModels(w, h)
	}
	return nil
}

func (m *Model) viewKey(msg tea.KeyMsg) tea.Cmd {
	switch m.view {
	case viewOverview:
		return m.overviewKey(msg)
	case viewServices:
		return m.servicesKey(msg)
	case viewTools:
		return m.toolsKey(msg)
	case viewScopes:
		return m.scopesKey(msg)
	case viewTraces:
		return m.tracesKey(msg)
	case viewAudit:
		return m.auditKey(msg)
	case viewModels:
		return m.modelsKey(msg)
	}
	return nil
}

func (m *Model) viewHints() string {
	switch m.view {
	case viewOverview:
		return m.keyHints("a", "approvals", "enter", "inspect", "v", "panel", "r", "refresh", "?", "keys")
	case viewServices:
		return m.servicesHints()
	case viewTools:
		return m.keyHints("[ ]", "filter", "space", "enable", "w", "RO/RW", "/", "search", "?", "keys")
	case viewScopes:
		return m.keyHints("space", "grant", "w", "ro/rw", "enter", "tools", "b", "bind", "e", "enforce", "s", "snippet", "?", "keys")
	case viewTraces:
		return m.keyHints("enter", "expand", "x", "time axis", "e", "audit event", "a", "decide", "?", "keys")
	case viewAudit:
		return m.keyHints("a", "approve", "d", "deny", "[ ]", "decision", "H", "handshakes", "t", "turn", "?", "keys")
	case viewModels:
		return m.keyHints("enter", "activate", "p", "ping", "n", "new", "e", "edit", "?", "keys")
	}
	return ""
}

// layout returns the pane mode for the current width.
type layoutMode int

const (
	layoutNarrow layoutMode = iota
	layoutMedium
	layoutWide
)

func layoutFor(w int) layoutMode {
	switch {
	case w >= 120:
		return layoutWide
	case w >= 80:
		return layoutMedium
	}
	return layoutNarrow
}

// masterDetail renders a list and an inspector side by side, or one of them
// when the terminal is narrow, a detail is pushed, or a pane is zoomed.
func (m *Model) masterDetail(w, h int, master func(w, h int) []string, detail func(w, h int) []string) []string {
	focus := m.focus[m.view]
	if m.zoom {
		if focus == 0 {
			return master(w, h)
		}
		return detail(w, h)
	}
	if layoutFor(w) == layoutNarrow {
		if m.pushed() {
			return append([]string{m.theme.Faint.Render("← esc back")}, detail(w, h-1)...)
		}
		return master(w, h)
	}
	lw, rw := paneWidths(w)
	return m.hsplit(master(lw, h), detail(rw, h), lw, rw, h)
}

// paneWidths splits a medium or wide body into list and detail widths.
func paneWidths(w int) (lw, rw int) {
	if layoutFor(w) == layoutMedium {
		lw = min(max(34, w*2/5), 44)
		return lw, w - lw - 3
	}
	return splitWidths(w)
}

// detailSize is the size masterDetail gives the detail pane of a body of
// height h at the current terminal width.
func (m *Model) detailSize(h int) (int, int) {
	switch {
	case m.zoom:
		return m.width, h
	case layoutFor(m.width) == layoutNarrow:
		return m.width, h - 1
	}
	_, rw := paneWidths(m.width)
	return rw, h
}

// ---- selection by resource ID ----

// pinSelections records the row the visible list shows as selected by its
// ID before data changes, so a refresh or a repaired service moving to another
// bucket never moves the cursor to a different resource.
func (m *Model) pinSelections() {
	pin := func(sel *string, ids []string) {
		if *sel == "" && len(ids) > 0 {
			*sel = ids[0]
		}
	}
	switch m.view {
	case viewServices:
		_, svc := m.serviceList()
		pin(&m.sv.sel, svc)
	case viewTools:
		tools, _ := m.toolList()
		pin(&m.tl.sel, toolIDs(tools))
	case viewTraces:
		turns, _ := m.turns()
		pin(&m.tr.sel, turnIDs(turns))
	case viewAudit:
		pin(&m.au.sel, eventIDs(m.ledger()))
		pin(&m.au.appSel, approvalIDs(pendingApprovals(m.data.approvals)))
	case viewModels:
		pin(&m.md.sel, profileIDs(m.profiles()))
	}
}

func selIndex(ids []string, cur string) int {
	if i := slices.Index(ids, cur); i >= 0 {
		return i
	}
	return 0
}

func moveSel(ids []string, cur string, delta int) string {
	if len(ids) == 0 {
		return ""
	}
	i := min(max(selIndex(ids, cur)+delta, 0), len(ids)-1)
	return ids[i]
}

// navDelta maps list navigation keys to a cursor delta and whether the key
// was a navigation key at all.
func (m *Model) navDelta(msg tea.KeyMsg, page int) (int, bool) {
	switch {
	case key.Matches(msg, m.keys.Up):
		return -1, true
	case key.Matches(msg, m.keys.Down):
		return 1, true
	case key.Matches(msg, m.keys.PageUp):
		return -max(page, 1), true
	case key.Matches(msg, m.keys.PageDown):
		return max(page, 1), true
	case key.Matches(msg, m.keys.Top):
		return -1 << 30, true
	case key.Matches(msg, m.keys.Bottom):
		return 1 << 30, true
	}
	return 0, false
}

func matchesFilter(filter string, fields ...string) bool {
	if filter == "" {
		return true
	}
	f := strings.ToLower(filter)
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), f) {
			return true
		}
	}
	return false
}

// Run starts the console on the given terminal streams and blocks until the
// operator quits or ctx is cancelled. The terminal is restored on every exit
// path, including a panic in Update or View.
//
// ctx is the only shutdown signal: the caller owns SIGINT/SIGTERM handling
// and cancels ctx, so Bubble Tea installs no signal handler of its own.
// Every exit path, Ctrl+C and cancellation included, wipes the open
// dialog's secret draft.
func Run(ctx context.Context, api GatewayAPI, in io.Reader, out io.Writer, theme *Theme, opts Options) (err error) {
	m := New(ctx, api, theme, opts)
	defer m.closeModal()
	p := tea.NewProgram(m, tea.WithContext(ctx), tea.WithoutSignalHandler(), tea.WithInput(in), tea.WithOutput(out), tea.WithAltScreen())
	_, err = p.Run()
	if errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil && !errors.Is(err, tea.ErrProgramPanic) {
		return nil
	}
	return err
}
