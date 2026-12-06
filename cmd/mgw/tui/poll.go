package tui

import (
	"context"
	"errors"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

// Polling is tiered: one 1 s tick decides which reads are due for the view
// on screen, with at most one read in flight per resource. While a modal is
// open only the liveness check runs, so lists never shift under the operator.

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
	case slotRegistry:
		if v == viewServices {
			return 15 * time.Second
		}
		return time.Minute
	case slotSkills:
		if v == viewServices {
			return time.Minute
		}
	case slotScopes:
		if v == viewRepos {
			return 30 * time.Second
		}
	case slotModels:
		if v == viewModels {
			return 30 * time.Second
		}
	}
	return 0
}

var pollOrder = []slot{slotHealth, slotRegistry, slotSkills, slotScopes, slotModels}

func viewSlots(v viewID) []slot {
	switch v {
	case viewServices:
		return []slot{slotRegistry, slotSkills}
	case viewRepos:
		return []slot{slotScopes, slotRegistry}
	case viewModels:
		return []slot{slotModels}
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

// refreshAll loads health and the configuration resources so every tab and
// storage status is warm on first render.
func (m *Model) refreshAll() tea.Cmd {
	slots := []slot{slotHealth, slotRegistry, slotSkills, slotScopes, slotModels}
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
	cmds := []tea.Cmd{m.fetchSlot(slotHealth)}
	for _, s := range viewSlots(m.view) {
		cmds = append(cmds, m.fetchSlot(s))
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

type scopesVal struct {
	scopes   apitypes.ScopeOverview
	policies apitypes.PolicyOverview
	polErr   error
}

type modelsVal struct {
	settings apitypes.SettingsStatus
	profiles apitypes.ModelProfileList
}

func (m *Model) fetchSlot(s slot) tea.Cmd {
	switch s {
	case slotHealth:
		return m.fetch(s, func(ctx context.Context, api GatewayAPI) (any, error) { return api.Health(ctx) })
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

// applyResult accepts a read only if it is the newest of its slot and from
// the current gateway instance.
func (m *Model) applyResult(msg resultMsg) tea.Cmd {
	if msg.seq != m.seq[msg.slot] || msg.epoch != m.epoch {
		return nil
	}
	m.inflight[msg.slot] = false
	if msg.err != nil {
		if errors.Is(msg.err, context.Canceled) {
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
	case slotRegistry:
		r := msg.val.(registryVal)
		m.data.servers, m.data.tools, m.data.setup = r.servers, r.tools, r.setup
		m.noteMoved()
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
// all name a target by ID: a service's credentials, an OAuth session, a policy
// rule, a tool, a profile) is closed and its draft wiped, and cached readiness
// is invalidated. Nothing replays.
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
	m.data.setup = apitypes.SetupStatus{}
	if newData {
		m.data = snapshot{loaded: map[slot]bool{}, health: m.data.health, persistent: m.data.persistent}
		m.sv, m.sc = svcState{}, scopesState{}
		m.md = newModelsState()
	}
	if !restarted {
		m.warning = "Gateway data changed: open dialogs from before were discarded"
		m.flash("Gateway data changed", true)
		return
	}
	m.warning = "Gateway restarted (new instance): open dialogs and OAuth sessions from before were discarded"
	if m.data.persistent != nil && !*m.data.persistent {
		m.warning += "; credentials kept only in gateway memory were lost — re-enter them in Services (c)"
	}
	m.flash("Gateway restarted", true)
}
