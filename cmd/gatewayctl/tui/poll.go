package tui

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"gatewaylab/internal/apiclient"
	"gatewaylab/internal/apitypes"
)

// Polling is tiered: one 1 s tick decides which reads are due for the view
// on screen, with at most one read in flight per resource. /api/bootstrap is
// read once at startup and then at most once a minute while Overview is
// visible, for the request pulse only. While a modal is open only the
// liveness check runs, so lists never shift under the operator.

type connState struct {
	ok           bool
	down         bool
	failures     int
	retryAt      time.Time
	instanceID   string
	dataIdentity string
}

var backoffSteps = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second}

func (m *Model) interval(s slot) time.Duration {
	v := m.view
	switch s {
	case slotHealth:
		return 5 * time.Second
	case slotMe:
		return time.Minute
	case slotApprovals:
		if v == viewAudit {
			return 2 * time.Second
		}
		return 5 * time.Second
	case slotEvents:
		if v == viewOverview || v == viewTraces || v == viewAudit {
			return 3 * time.Second
		}
		return 15 * time.Second
	case slotRegistry:
		if v == viewOverview || v == viewServices || v == viewTools {
			return 15 * time.Second
		}
		return time.Minute
	case slotBootstrap:
		if v == viewOverview {
			return time.Minute
		}
	case slotSkills:
		if v == viewServices {
			return time.Minute
		}
	case slotScopes:
		if v == viewScopes {
			return 30 * time.Second
		}
	case slotModels:
		if v == viewModels {
			return 30 * time.Second
		}
	}
	return 0
}

var pollOrder = []slot{slotHealth, slotMe, slotApprovals, slotEvents, slotRegistry, slotBootstrap, slotSkills, slotScopes, slotModels}

func viewSlots(v viewID) []slot {
	switch v {
	case viewOverview:
		return []slot{slotBootstrap, slotRegistry, slotEvents, slotApprovals}
	case viewServices:
		return []slot{slotRegistry, slotSkills, slotEvents}
	case viewTools:
		return []slot{slotRegistry}
	case viewScopes:
		return []slot{slotScopes, slotRegistry}
	case viewTraces:
		return []slot{slotEvents, slotApprovals}
	case viewAudit:
		return []slot{slotEvents, slotApprovals}
	case viewModels:
		return []slot{slotModels, slotMe}
	}
	return nil
}

// pollDue starts every read whose interval has elapsed.
func (m *Model) pollDue() tea.Cmd {
	now := m.now()
	if m.conn.down {
		if !now.Before(m.conn.retryAt) && !m.inflight[slotHealth] {
			return m.fetchSlot(slotHealth)
		}
		return nil
	}
	var cmds []tea.Cmd
	for _, s := range pollOrder {
		if m.modal != nil && s != slotHealth {
			continue
		}
		iv := m.interval(s)
		if iv == 0 || m.inflight[s] || now.Sub(m.lastFetch[s]) < iv {
			continue
		}
		cmds = append(cmds, m.fetchSlot(s))
	}
	return tea.Batch(cmds...)
}

// refreshAll loads every resource the console shows on its first screen and
// those of the current view.
func (m *Model) refreshAll() tea.Cmd {
	slots := []slot{slotHealth, slotMe, slotBootstrap, slotRegistry, slotApprovals, slotEvents}
	for _, s := range viewSlots(m.view) {
		if !slices.Contains(slots, s) {
			slots = append(slots, s)
		}
	}
	var cmds []tea.Cmd
	for _, s := range slots {
		cmds = append(cmds, m.fetchSlot(s))
	}
	return tea.Batch(cmds...)
}

// refreshAfterModal reloads the view's resources once a dialog closes:
// reads paused (and in-flight ones were dropped) while it was open.
func (m *Model) refreshAfterModal() tea.Cmd {
	if m.conn.down {
		return nil
	}
	var cmds []tea.Cmd
	for _, s := range viewSlots(m.view) {
		if !m.inflight[s] {
			cmds = append(cmds, m.fetchSlot(s))
		}
	}
	return tea.Batch(cmds...)
}

// refreshVisible is r: retry now while disconnected, else reload the view.
func (m *Model) refreshVisible() tea.Cmd {
	if m.conn.down {
		return m.fetchSlot(slotHealth)
	}
	cmds := []tea.Cmd{m.fetchSlot(slotHealth), m.fetchSlot(slotApprovals)}
	for _, s := range viewSlots(m.view) {
		if s != slotApprovals {
			cmds = append(cmds, m.fetchSlot(s))
		}
	}
	return tea.Batch(cmds...)
}

// enterView loads what a view needs if it was never loaded or is stale.
func (m *Model) enterView() tea.Cmd {
	if m.conn.down {
		return nil
	}
	var cmds []tea.Cmd
	for _, s := range viewSlots(m.view) {
		iv := max(m.interval(s), 5*time.Second)
		if !m.inflight[s] && (m.lastFetch[s].IsZero() || m.now().Sub(m.lastFetch[s]) >= iv) {
			cmds = append(cmds, m.fetchSlot(s))
		}
	}
	return tea.Batch(cmds...)
}

type registryVal struct {
	servers []apitypes.Server
	tools   []apitypes.Tool
	setup   apitypes.SetupStatus
}

type eventsVal struct {
	page        apitypes.EventPage
	incremental bool
	// head is the gateway's follow cursor captured before the history read.
	head string
}

// followHead is a timestamp after the whole log: the gateway answers with
// an empty page whose NextCursor is its current commit position.
const followHead = "9999-12-31T23:59:59Z"

type scopesVal struct {
	scopes   apitypes.ScopeOverview
	policies apitypes.PolicyOverview
	polErr   error
}

type modelsVal struct {
	settings apitypes.SettingsStatus
	profiles apitypes.ModelProfileList
}

const eventCap = 1000

func (m *Model) fetchSlot(s slot) tea.Cmd {
	switch s {
	case slotHealth:
		return m.fetch(s, func(ctx context.Context, api GatewayAPI) (any, error) { return api.Health(ctx) })
	case slotMe:
		return m.fetch(s, func(ctx context.Context, api GatewayAPI) (any, error) { return api.AuthMe(ctx) })
	case slotBootstrap:
		return m.fetch(s, func(ctx context.Context, api GatewayAPI) (any, error) { return api.Bootstrap(ctx) })
	case slotRegistry:
		return m.fetch(s, func(ctx context.Context, api GatewayAPI) (any, error) {
			servers, err := api.ListServers(ctx)
			if err != nil {
				return nil, err
			}
			tools, err := api.ListTools(ctx, apitypes.ToolFilter{})
			if err != nil {
				return nil, err
			}
			setup, err := api.SetupStatus(ctx)
			return registryVal{servers, tools, setup}, err
		})
	case slotApprovals:
		return m.fetch(s, func(ctx context.Context, api GatewayAPI) (any, error) { return api.Approvals(ctx, "pending", 100) })
	case slotEvents:
		cursor := m.data.cursor
		return m.fetch(s, func(ctx context.Context, api GatewayAPI) (any, error) {
			if cursor == "" {
				// Capture the commit position before reading history, so an
				// event committed while history loads is still followed;
				// starting after the newest displayed timestamp could skip
				// it, and the local clock is not the gateway's.
				head, err := api.QueryEvents(ctx, apitypes.EventFilter{After: followHead, Limit: 1})
				if err != nil {
					return nil, err
				}
				if head.NextCursor == "" {
					return nil, errors.New("gateway did not return a follow cursor")
				}
				page, err := api.QueryEvents(ctx, apitypes.EventFilter{Limit: 300})
				return eventsVal{page: page, head: head.NextCursor}, err
			}
			page, err := api.QueryEvents(ctx, apitypes.EventFilter{After: cursor, Limit: 200})
			return eventsVal{page: page, incremental: true}, err
		})
	case slotSkills:
		return m.fetch(s, func(ctx context.Context, api GatewayAPI) (any, error) { return api.Skills(ctx) })
	case slotScopes:
		return m.fetch(s, func(ctx context.Context, api GatewayAPI) (any, error) {
			sc, err := api.GetScopes(ctx)
			if err != nil {
				return nil, err
			}
			pol, polErr := api.Policies(ctx)
			return scopesVal{scopes: sc, policies: pol, polErr: polErr}, nil
		})
	case slotModels:
		return m.fetch(s, func(ctx context.Context, api GatewayAPI) (any, error) {
			settings, err := api.GetSettings(ctx)
			if err != nil {
				return nil, err
			}
			profiles, err := api.ListModelProfiles(ctx)
			return modelsVal{settings, profiles}, err
		})
	}
	return nil
}

// fetchCreds reads credential status for every service that references a
// credential or uses OAuth, at most four at a time.
func (m *Model) fetchCreds() tea.Cmd {
	var ids []string
	for _, s := range m.data.servers {
		if needsCredentialCheck(s) {
			ids = append(ids, s.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return m.fetch(slotCreds, func(ctx context.Context, api GatewayAPI) (any, error) {
		out := map[string]apitypes.ServerCredentials{}
		var mu sync.Mutex
		var wg sync.WaitGroup
		sem := make(chan struct{}, 4)
		var firstErr error
		for _, id := range ids {
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				c, err := api.ServerCredentials(ctx, id)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					if firstErr == nil && isTransportError(err) {
						firstErr = err
					}
					return
				}
				out[id] = c
			}()
		}
		wg.Wait()
		return out, firstErr
	})
}

// applyResult accepts a read only if it is the newest of its slot and from
// the current gateway instance.
func (m *Model) applyResult(msg resultMsg) tea.Cmd {
	if msg.seq != m.seq[msg.slot] || msg.epoch != m.epoch {
		return nil
	}
	m.inflight[msg.slot] = false
	if msg.err != nil {
		if errorsIsCanceled(msg.err) {
			return nil
		}
		if isTransportError(msg.err) {
			if msg.slot == slotHealth && m.conn.down {
				m.conn.failures++
				m.conn.retryAt = m.now().Add(backoffSteps[min(m.conn.failures, len(backoffSteps)-1)])
				return nil
			}
			m.markDown()
			return nil
		}
		m.errs[msg.slot] = msg.err
		if apiclient.IsUnauthorized(msg.err) {
			m.warning = "Unauthorized: pass -token or set GATEWAY_TOKEN to a management token"
		}
		if msg.slot == slotHealth {
			// The gateway answered, so it is up even if health is odd.
			m.conn.down = false
		}
		return nil
	}
	delete(m.errs, msg.slot)
	m.data.loaded[msg.slot] = true
	m.data.updated = m.now()
	switch msg.slot {
	case slotHealth:
		return m.applyHealth(msg.val.(apitypes.Health))
	case slotMe:
		m.data.me = msg.val.(apitypes.AuthMe)
	case slotBootstrap:
		b := msg.val.(apitypes.Bootstrap)
		m.data.pulse, m.data.access = b.Pulse, b.Access
		p := b.CredentialsPersistent
		m.data.persistent = &p
		if len(m.data.skills) == 0 {
			m.data.skills = b.Skills
		}
	case slotRegistry:
		r := msg.val.(registryVal)
		m.data.servers, m.data.tools, m.data.setup = r.servers, r.tools, r.setup
		m.noteMoved()
		return m.fetchCreds()
	case slotCreds:
		for id, c := range msg.val.(map[string]apitypes.ServerCredentials) {
			m.data.creds[id] = c
			p := c.Persistent
			m.data.persistent = &p
		}
		m.noteMoved()
	case slotApprovals:
		m.data.approvals = msg.val.([]apitypes.Approval)
	case slotEvents:
		return m.applyEvents(msg.val.(eventsVal))
	case slotSkills:
		m.data.skills = msg.val.([]apitypes.Skill)
	case slotScopes:
		v := msg.val.(scopesVal)
		m.data.scopes = v.scopes
		if v.polErr == nil {
			m.data.policies = v.policies
		}
	case slotModels:
		v := msg.val.(modelsVal)
		m.data.settings, m.data.profiles = v.settings, v.profiles
		p := v.settings.CredentialsPersistent
		m.data.persistent = &p
	}
	return nil
}

func (m *Model) applyEvents(v eventsVal) tea.Cmd {
	page := v.page
	if !v.incremental {
		m.setEvents(page.Items)
		// Events committed between the head capture and the history read
		// come back once more in the first follow page; the merge below
		// drops them by ID.
		m.data.cursor = v.head
		return nil
	}
	if page.NextCursor != "" {
		m.data.cursor = page.NextCursor
	}
	if len(page.Items) > 0 {
		seen := make(map[string]bool, len(m.data.events))
		for _, ev := range m.data.events {
			seen[ev.ID] = true
		}
		var fresh []apitypes.Event
		for i := len(page.Items) - 1; i >= 0; i-- {
			if !seen[page.Items[i].ID] {
				fresh = append(fresh, page.Items[i])
			}
		}
		merged := append(fresh, m.data.events...)
		slices.SortStableFunc(merged, func(a, b apitypes.Event) int { return b.Time.Compare(a.Time) })
		m.setEvents(merged[:min(len(merged), eventCap)])
	}
	if page.HasMore {
		return m.fetchSlot(slotEvents)
	}
	return nil
}

// markDown enters the disconnected state: the last snapshot stays readable,
// writes pause and liveness is retried with backoff.
func (m *Model) markDown() {
	if m.conn.down {
		return
	}
	m.conn.down = true
	m.conn.failures = 0
	m.conn.retryAt = m.now().Add(backoffSteps[0])
}

func (m *Model) applyHealth(h apitypes.Health) tea.Cmd {
	wasDown := m.conn.down
	prev, prevData := m.conn.instanceID, m.conn.dataIdentity
	m.conn.ok, m.conn.down, m.conn.failures = true, false, 0
	m.data.health = h
	m.conn.instanceID, m.conn.dataIdentity = h.InstanceID, h.DataIdentity
	restarted := prev != "" && h.InstanceID != prev
	newData := prevData != "" && h.DataIdentity != prevData
	var cmds []tea.Cmd
	if restarted || newData {
		m.onRestart(restarted, newData)
		cmds = append(cmds, m.refreshAll())
	} else if wasDown {
		m.flash("Reconnected", false)
		cmds = append(cmds, m.refreshAll())
	}
	return tea.Batch(cmds...)
}

// onRestart handles a new gateway instance or data set behind the same URL:
// responses and writes still in flight are dropped, every open dialog (they
// all name a target by ID: a service's credentials, an OAuth session, an
// approval, a policy rule, a tool, a profile) is closed and its draft wiped,
// and cached readiness is invalidated. Nothing replays.
func (m *Model) onRestart(restarted, newData bool) {
	m.epoch++
	for s, cancel := range m.cancels {
		cancel()
		m.seq[s]++
		m.inflight[s] = false
	}
	// Writes of the old epoch never complete here; their keys must not
	// block the same write against the new instance.
	m.busy = map[string]bool{}
	m.closeModal()
	m.data.creds = map[string]apitypes.ServerCredentials{}
	m.data.setup = apitypes.SetupStatus{}
	m.data.cursor = ""
	if newData {
		m.data = snapshot{creds: map[string]apitypes.ServerCredentials{}, loaded: map[slot]bool{}, health: m.data.health, persistent: m.data.persistent, eventsGen: m.data.eventsGen + 1}
		m.sv, m.tl, m.sc, m.au = svcState{}, toolsState{}, scopesState{}, auditState{}
		m.md = newModelsState()
		m.tr = newTracesState()
		m.jump = nil
	}
	if !restarted {
		m.warning = "Gateway data changed: open dialogs and pending decisions from before were discarded"
		m.flash("Gateway data changed", true)
		return
	}
	m.warning = "Gateway restarted (new instance): OAuth sessions and pending decisions from before were discarded"
	if m.data.persistent != nil && !*m.data.persistent {
		m.warning += "; credentials kept only in gateway memory were lost — re-enter them in Services (c)"
	}
	m.flash("Gateway restarted", true)
}

func errorsIsCanceled(err error) bool { return errors.Is(err, context.Canceled) }
