package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"gatewaylab/internal/apitypes"
)

type scopesState struct {
	row    string // repo key: "*" or a repository ID
	col    string // server ID
	zone   int    // 0 matrix, 1 policy rules
	polSel string
}

// ---- pure grant editing ----

// effectiveGrants resolves a repository's grants: its explicit rule, else
// the global default "*". inherited reports the fallback.
func effectiveGrants(sc apitypes.ScopeOverview, repoKey string) (grants []apitypes.ServiceGrant, inherited bool) {
	if repoKey != "*" {
		if i := slices.IndexFunc(sc.Rules, func(r apitypes.ScopeRule) bool { return r.RepoKey == repoKey }); i >= 0 {
			return sc.Rules[i].Grants, false
		}
	}
	if i := slices.IndexFunc(sc.Rules, func(r apitypes.ScopeRule) bool { return r.RepoKey == "*" }); i >= 0 {
		return sc.Rules[i].Grants, repoKey != "*"
	}
	return nil, repoKey != "*"
}

func cloneGrants(in []apitypes.ServiceGrant) []apitypes.ServiceGrant {
	out := make([]apitypes.ServiceGrant, 0, len(in))
	for _, g := range in {
		g.ToolIDs = slices.Clone(g.ToolIDs)
		out = append(out, g)
	}
	return out
}

// editRule builds the explicit rule to save for repoKey and reports whether
// it changes anything. The first edit of an inherited repository copies the
// complete effective "*" grants, tool_ids included, then applies the one
// change; removing the last grant saves an explicit empty rule so
// inheritance does not silently return. An edit that changes nothing is not
// saved, so an inherited repository keeps inheriting.
func editRule(sc apitypes.ScopeOverview, repoKey string, edit func([]apitypes.ServiceGrant) []apitypes.ServiceGrant) (apitypes.ScopeRule, bool) {
	grants, _ := effectiveGrants(sc, repoKey)
	out := edit(cloneGrants(grants))
	if out == nil {
		out = []apitypes.ServiceGrant{}
	}
	return apitypes.ScopeRule{RepoKey: repoKey, Grants: out}, !slices.EqualFunc(grants, out, grantEqual)
}

func grantEqual(a, b apitypes.ServiceGrant) bool {
	return a.ServerID == b.ServerID && a.Access == b.Access && slices.Equal(a.ToolIDs, b.ToolIDs)
}

// Edits carry the state the operator asked for, decided from the screen at
// keypress, never a toggle of whatever the gateway holds by the time the
// write is rebased: if another admin already made the change, toggling the
// fresh value would undo theirs.

// setGranted grants serverID read-only, or revokes it.
func setGranted(serverID string, want bool) func([]apitypes.ServiceGrant) []apitypes.ServiceGrant {
	return func(g []apitypes.ServiceGrant) []apitypes.ServiceGrant {
		i := slices.IndexFunc(g, func(x apitypes.ServiceGrant) bool { return x.ServerID == serverID })
		switch {
		case want && i < 0:
			return append(g, apitypes.ServiceGrant{ServerID: serverID, Access: "ro"})
		case !want && i >= 0:
			return slices.Delete(g, i, i+1)
		}
		return g
	}
}

// setAccess sets an existing grant's access; a revoked grant stays revoked.
func setAccess(serverID, access string) func([]apitypes.ServiceGrant) []apitypes.ServiceGrant {
	return func(g []apitypes.ServiceGrant) []apitypes.ServiceGrant {
		for i := range g {
			if g[i].ServerID == serverID {
				g[i].Access = access
			}
		}
		return g
	}
}

// accessLevel maps a grant's access to a known value: "rw", "ro" (also for
// an empty value), or "" for anything else.
func accessLevel(access string) string {
	switch strings.ToLower(strings.TrimSpace(access)) {
	case "rw":
		return "rw"
	case "ro", "":
		return "ro"
	}
	return ""
}

func setToolIDs(serverID string, ids []string) func([]apitypes.ServiceGrant) []apitypes.ServiceGrant {
	return func(g []apitypes.ServiceGrant) []apitypes.ServiceGrant {
		for i := range g {
			if g[i].ServerID == serverID {
				g[i].ToolIDs = ids
			}
		}
		return g
	}
}

func findGrant(grants []apitypes.ServiceGrant, serverID string) (apitypes.ServiceGrant, bool) {
	i := slices.IndexFunc(grants, func(g apitypes.ServiceGrant) bool { return g.ServerID == serverID })
	if i < 0 {
		return apitypes.ServiceGrant{}, false
	}
	return grants[i], true
}

// ---- view ----

type matrixRow struct{ key, name string }

func (m *Model) matrixRows() []matrixRow {
	rows := []matrixRow{{"*", "* Global default"}}
	repos := slices.Clone(m.data.scopes.Repositories)
	slices.SortFunc(repos, func(a, b apitypes.Repository) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	for _, r := range repos {
		rows = append(rows, matrixRow{r.ID, cmp(r.Name, r.ID)})
	}
	return rows
}

func (m *Model) matrixCols() []apitypes.Server {
	var out []apitypes.Server
	for _, s := range m.data.servers {
		if !s.Demo {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b apitypes.Server) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

func rowKeys(rows []matrixRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.key
	}
	return out
}

func colIDs(cols []apitypes.Server) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = c.ID
	}
	return out
}

func (m *Model) viewScopes(w, h int) []string {
	t := m.theme
	if !m.data.loaded[slotScopes] {
		if err := m.errs[slotScopes]; err != nil {
			return []string{t.Danger.Render(clip("  Scopes unavailable: "+errText(err), w))}
		}
		return []string{t.Faint.Render("  Loading scopes…")}
	}
	sc := m.data.scopes
	enforce := t.Success.Render("on")
	if !sc.Enforce {
		enforce = t.Warning.Render("off (repositories are not isolated)")
	}
	lines := []string{spread(t.Muted.Render("Repository × service grants")+"   enforce "+enforce, t.Faint.Render("e toggles"), w)}
	if obs := m.unboundObserved(); len(obs) > 0 {
		o := obs[0]
		lines = append(lines, spread(t.Warning.Render("◐ Unbound repo seen: ")+sanitizeLine(cmp(o.Name, filepath.Base(o.Root)))+t.Faint.Render(" "+sanitizeLine(o.Root)), t.Key.Render("[b]")+" bind", w))
	}
	rows, cols := m.matrixRows(), m.matrixCols()
	rkeys, cids := rowKeys(rows), colIDs(cols)
	ri, ci := selIndex(rkeys, m.sc.row), selIndex(cids, m.sc.col)
	repoW := min(24, max(w/4, 12))
	colW := 10
	visible := max((w-repoW)/colW, 1)
	first := 0
	if ci >= visible {
		first = ci - visible + 1
	}
	header := fit("", repoW)
	for j := first; j < min(len(cols), first+visible); j++ {
		name := clip(sanitizeLine(cols[j].Name), colW-1)
		style := t.Muted
		if j == ci {
			style = t.AccentBold
		}
		header += style.Render(fit(name, colW))
	}
	lines = append(lines, header)
	policyH := min(len(m.data.policies.Rules)+2, max(h/3, 3))
	matrixH := max(h-len(lines)-3-policyH, 2)
	start, end := scrollWindow(len(rows), matrixH, ri, 0)
	focusM := m.sc.zone == 0
	for i := start; i < end; i++ {
		r := rows[i]
		grants, inherited := effectiveGrants(sc, r.key)
		name := sanitizeLine(r.name)
		label := fit(name, repoW-1) + " "
		switch {
		case i == ri && focusM:
			label = t.AccentBold.Render(fit("> "+name, repoW-1)) + " "
		case inherited:
			label = t.Muted.Render(label)
		}
		line := label
		for j := first; j < min(len(cols), first+visible); j++ {
			g, ok := findGrant(grants, cols[j].ID)
			cell := "[ ]"
			if ok {
				cell = "[x]"
			}
			style := t.Body
			switch {
			case m.busy["scope:"+r.key]:
				cell, style = " … ", t.Faint
			case ok && accessLevel(g.Access) == "rw":
				style = t.Warning
			case inherited:
				style = t.Faint
			}
			cellText := fit(" "+cell, colW)
			if i == ri && j == ci && focusM {
				if t.Mono {
					cellText = fit(">"+cell, colW)
				} else {
					style = t.Selected
				}
			}
			line += style.Render(cellText)
		}
		lines = append(lines, line)
	}
	// Footer for the selected cell.
	if len(cols) > 0 && len(rows) > 0 {
		r, c := rows[ri], cols[ci]
		grants, inherited := effectiveGrants(sc, r.key)
		g, ok := findGrant(grants, c.ID)
		source := "explicit"
		if inherited {
			source = "inherited from *"
		}
		detail := "no grant"
		if ok {
			subset := "all tools"
			if len(g.ToolIDs) > 0 {
				subset = fmt.Sprintf("%d selected tools", len(g.ToolIDs))
			}
			// Rendered from known values only: the gateway's string never
			// reaches the terminal.
			access := map[string]string{"rw": t.pill("RW", false), "ro": "ro", "": t.Warning.Render("unknown access")}[accessLevel(g.Access)]
			detail = access + " · " + subset
		}
		lines = append(lines, m.hairline(w), clip(t.Strong.Render(sanitizeLine(r.name))+t.Muted.Render(" × ")+t.Strong.Render(sanitizeLine(c.Name))+t.Muted.Render("  "+source+" · ")+detail, w))
	} else {
		lines = append(lines, m.hairline(w), t.Faint.Render("  No services to grant yet"))
	}
	lines = append(lines, m.policyLines(w, max(h-len(lines), 0))...)
	return lines
}

func (m *Model) policyLines(w, h int) []string {
	t := m.theme
	if h <= 0 {
		return nil
	}
	rules := m.data.policies.Rules
	lines := []string{spread(m.sectionTitle("Restrictions (deny / approve)", len(rules)), t.Faint.Render("p focus · space on/off · x delete"), w)}
	if len(rules) == 0 {
		return append(lines, t.Faint.Render("  No deny or approve rules"))
	}
	ids := make([]string, len(rules))
	for i, r := range rules {
		ids[i] = r.ID
	}
	cur := selIndex(ids, m.sc.polSel)
	start, end := scrollWindow(len(rules), h-1, cur, 0)
	for i := start; i < end; i++ {
		r := rules[i]
		eff := t.pill("APPROVE", false)
		if r.Effect == "deny" {
			eff = t.pill("DENY", true)
		}
		on := t.Success.Render("on ")
		if !r.Enabled {
			on = t.Faint.Render("off")
		}
		scope := strings.Join(nonEmpty(sanitizeLine(cmp(r.RepoKey, "*")), sanitizeLine(cmp(r.ServiceID, "*")), sanitizeLine(strings.Join(r.ToolIDs, ","))), " · ")
		content := spread(eff+" "+scope+t.Faint.Render(" "+sanitizeLine(r.Reason)), on, w-2)
		lines = append(lines, m.row(content, w, m.sc.zone == 1 && i == cur, m.sc.zone == 1))
	}
	return lines
}

func (m *Model) unboundObserved() []apitypes.ObservedRepo {
	return m.data.scopes.Observed
}

func (m *Model) scopesKey(msg tea.KeyMsg) tea.Cmd {
	if m.sc.zone == 1 {
		return m.policyKey(msg)
	}
	rows, cols := m.matrixRows(), m.matrixCols()
	rkeys, cids := rowKeys(rows), colIDs(cols)
	switch msg.String() {
	case "j", "down":
		m.sc.row = moveSel(rkeys, m.sc.row, 1)
		return nil
	case "k", "up":
		m.sc.row = moveSel(rkeys, m.sc.row, -1)
		return nil
	case "l", "right":
		m.sc.col = moveSel(cids, m.sc.col, 1)
		return nil
	case "h", "left":
		m.sc.col = moveSel(cids, m.sc.col, -1)
		return nil
	case "p", "tab":
		m.sc.zone = 1
		return nil
	case "e":
		return m.toggleEnforce()
	case "b":
		if obs := m.unboundObserved(); len(obs) > 0 {
			return m.bindObserved(obs[0])
		}
		m.flash("No unbound repository has been observed", false)
		return nil
	case "s":
		return m.openSnippetModal()
	}
	if len(rows) == 0 || len(cols) == 0 {
		return nil
	}
	repo, server := rkeys[selIndex(rkeys, m.sc.row)], cols[selIndex(cids, m.sc.col)]
	grants, _ := effectiveGrants(m.data.scopes, repo)
	g, granted := findGrant(grants, server.ID)
	switch msg.String() {
	case " ":
		return m.saveGrant(repo, setGranted(server.ID, !granted), map[bool]string{true: "Granted (ro)", false: "Grant revoked"}[!granted])
	case "w":
		if !granted {
			m.flash("Grant the service first (space)", true)
			return nil
		}
		want := "rw"
		if accessLevel(g.Access) == "rw" {
			want = "ro"
		}
		return m.saveGrant(repo, setAccess(server.ID, want), "Access set to "+strings.ToUpper(want))
	case "enter":
		if !granted {
			m.flash("Grant the service first (space), then choose its tools", true)
			return nil
		}
		return m.openSubsetModal(repo, server)
	}
	return nil
}

// scopeUnchanged reports a grant edit the gateway already reflects.
type scopeUnchanged struct{}

// saveGrant rereads the scope overview, rebases the one change on it and
// saves the repository's explicit rule, unless it already matches. Only that
// row is locked meanwhile.
func (m *Model) saveGrant(repoKey string, edit func([]apitypes.ServiceGrant) []apitypes.ServiceGrant, done string) tea.Cmd {
	return m.mutate("scope:"+repoKey, func(ctx context.Context, api GatewayAPI) (any, error) {
		sc, err := api.GetScopes(ctx)
		if err != nil {
			return nil, err
		}
		rule, changed := editRule(sc, repoKey, edit)
		if !changed {
			return scopeUnchanged{}, nil
		}
		return api.SaveScopeRule(ctx, rule)
	}, func(m *Model, v any, err error) tea.Cmd {
		_, unchanged := v.(scopeUnchanged)
		switch {
		case err != nil:
			m.flash("Not saved: "+errText(err), true)
		case unchanged:
			m.flash("Nothing to save: the gateway already has this (changed elsewhere)", false)
		default:
			m.flash(done, false)
		}
		return m.fetchSlot(slotScopes)
	})
}

func (m *Model) toggleEnforce() tea.Cmd {
	want := !m.data.scopes.Enforce
	apply := func(m *Model) tea.Cmd {
		return m.mutate("enforce", func(ctx context.Context, api GatewayAPI) (any, error) {
			return nil, api.SetScopeMode(ctx, want)
		}, func(m *Model, _ any, err error) tea.Cmd {
			if err != nil {
				m.flash("Enforce not changed: "+errText(err), true)
			} else {
				m.flash(map[bool]string{true: "Repository isolation enforced", false: "Repository isolation off"}[want], !want)
			}
			return m.fetchSlot(slotScopes)
		})
	}
	if want {
		return apply(m)
	}
	return m.openModal(func(id int) modal {
		return &confirmModal{modalBase: modalBase{id}, title: "Turn repository isolation off?", yes: "Turn off", onYes: apply,
			body: []string{
				"With enforce off, ordinary agent requests run in compatibility mode: no grant is checked, neither the repository's nor the global default, so any enabled tool can be called from any repository.",
				"Deny and approve rules still apply.",
			}}
	})
}

func (m *Model) bindObserved(o apitypes.ObservedRepo) tea.Cmd {
	in := apitypes.SaveRepositoryRequest{Name: strings.TrimSpace(o.Name), RemoteHint: o.RemoteHint}
	if in.Name == "" && o.Root != "" {
		in.Name = filepath.Base(o.Root)
	}
	shared := m.data.access.Shared || m.data.me.Shared
	switch {
	case o.GitCommonDir != "":
		in.GitCommonDirs = []string{o.GitCommonDir}
	case shared:
		in.RootPaths = []string{o.Root}
	default:
		in.Path = o.Root
	}
	return m.mutate("bind:"+o.Fingerprint, func(ctx context.Context, api GatewayAPI) (any, error) {
		return api.SaveRepository(ctx, in)
	}, func(m *Model, v any, err error) tea.Cmd {
		if err != nil {
			m.flash("Not bound: "+errText(err), true)
		} else {
			repo := v.(apitypes.Repository)
			m.sc.row = repo.ID
			m.flash("Bound "+sanitizeLine(repo.Name)+" · it inherits the global default until edited", false)
		}
		return m.fetchSlot(slotScopes)
	})
}

func (m *Model) policyKey(msg tea.KeyMsg) tea.Cmd {
	rules := m.data.policies.Rules
	ids := make([]string, len(rules))
	for i, r := range rules {
		ids[i] = r.ID
	}
	if d, nav := m.navDelta(msg, 5); nav && msg.String() != "h" && msg.String() != "l" && msg.Type != tea.KeyLeft && msg.Type != tea.KeyRight {
		m.sc.polSel = moveSel(ids, m.sc.polSel, d)
		return nil
	}
	switch msg.String() {
	case "p", "tab", "h", "left":
		m.sc.zone = 0
		return nil
	case "s":
		return m.openSnippetModal()
	}
	if len(rules) == 0 {
		return nil
	}
	rule := rules[selIndex(ids, m.sc.polSel)]
	switch msg.String() {
	case " ":
		rule.Enabled = !rule.Enabled
		return m.mutate("policy:"+rule.ID, func(ctx context.Context, api GatewayAPI) (any, error) {
			return api.SavePolicyRule(ctx, rule)
		}, func(m *Model, _ any, err error) tea.Cmd {
			if err != nil {
				m.flash("Rule not changed: "+errText(err), true)
			}
			return m.fetchSlot(slotScopes)
		})
	case "x":
		id := rule.ID
		return m.openModal(func(mid int) modal {
			return &confirmModal{modalBase: modalBase{mid}, title: "Delete rule " + sanitizeLine(id) + "?", yes: "Delete",
				body: []string{strings.ToUpper(sanitizeLine(rule.Effect)) + " · " + sanitizeLine(cmp(rule.RepoKey, "*")) + " · " + sanitizeLine(cmp(rule.ServiceID, "*"))},
				onYes: func(m *Model) tea.Cmd {
					return m.mutate("policy:"+id, func(ctx context.Context, api GatewayAPI) (any, error) {
						return nil, api.DeletePolicyRule(ctx, id)
					}, func(m *Model, _ any, err error) tea.Cmd {
						if err != nil {
							m.flash("Rule not deleted: "+errText(err), true)
						} else {
							m.flash("Rule deleted", false)
						}
						return m.fetchSlot(slotScopes)
					})
				}}
		})
	}
	return nil
}

// ---- tool subset modal ----

// subsetModal edits which tools a grant covers. An explicit allowlist stays
// explicit even when it names every tool imported today; granting all tools,
// including those imported later, is its own choice (u).
type subsetModal struct {
	modalBase
	repoKey string
	server  apitypes.Server
	tools   []apitypes.Tool
	chosen  map[string]bool
	// unrestricted: the grant covers all tools, present and future.
	unrestricted bool
	sel          int
}

func (m *Model) openSubsetModal(repoKey string, server apitypes.Server) tea.Cmd {
	var tools []apitypes.Tool
	for _, t := range m.data.tools {
		if t.ServerID == server.ID {
			tools = append(tools, t)
		}
	}
	tools = sortedTools(tools)
	grants, _ := effectiveGrants(m.data.scopes, repoKey)
	g, _ := findGrant(grants, server.ID)
	chosen := map[string]bool{}
	for _, t := range tools {
		chosen[t.ID] = len(g.ToolIDs) == 0 || slices.Contains(g.ToolIDs, t.ID)
	}
	return m.openModal(func(id int) modal {
		return &subsetModal{modalBase: modalBase{id}, repoKey: repoKey, server: server, tools: tools, chosen: chosen, unrestricted: len(g.ToolIDs) == 0}
	})
}

func (s *subsetModal) Update(m *Model, msg tea.Msg) tea.Cmd {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return nil
	}
	switch k.String() {
	case "esc":
		m.closeModal()
	case "j", "down":
		s.sel = min(s.sel+1, max(len(s.tools)-1, 0))
	case "k", "up":
		s.sel = max(s.sel-1, 0)
	case " ":
		if len(s.tools) > 0 {
			// Unchecking a tool under "all tools" starts an explicit list.
			s.unrestricted = false
			id := s.tools[s.sel].ID
			s.chosen[id] = !s.chosen[id]
		}
	case "r":
		s.unrestricted = false
		for _, t := range s.tools {
			s.chosen[t.ID] = t.ReadOnly
		}
	case "a":
		// Every tool imported today, as an explicit list.
		s.unrestricted = false
		for _, t := range s.tools {
			s.chosen[t.ID] = true
		}
	case "u":
		s.unrestricted = !s.unrestricted
		if s.unrestricted {
			for _, t := range s.tools {
				s.chosen[t.ID] = true
			}
		}
	case "enter":
		if s.unrestricted {
			m.closeModal()
			return m.saveGrant(s.repoKey, setToolIDs(s.server.ID, nil), "All tools granted, including future ones")
		}
		var ids []string
		for _, t := range s.tools {
			if s.chosen[t.ID] {
				ids = append(ids, t.ID)
			}
		}
		if len(ids) == 0 {
			m.flash("Choose at least one tool, or revoke the grant with space", true)
			return nil
		}
		m.closeModal()
		return m.saveGrant(s.repoKey, setToolIDs(s.server.ID, ids), "Tool allowlist saved")
	}
	return nil
}

func (s *subsetModal) View(m *Model, w, h int) []string {
	t := m.theme
	inner := w - 4
	body := []string{t.Muted.Render(clip("Tools this repository may call on "+sanitizeLine(s.server.Name)+".", inner))}
	mode := "[ ] All tools (unrestricted, includes tools imported later)"
	if s.unrestricted {
		mode = t.Warning.Render("[x] All tools (unrestricted, includes tools imported later)")
	}
	body = append(body, clip(mode, inner))
	start, end := scrollWindow(len(s.tools), max(h-9, 3), s.sel, 0)
	for i := start; i < end; i++ {
		tool := s.tools[i]
		box := "[ ]"
		if s.chosen[tool.ID] {
			box = "[x]"
		}
		rw := ""
		if !tool.ReadOnly {
			rw = " " + t.pill("RW", false)
		}
		body = append(body, m.row(box+" "+sanitizeLine(tool.Name)+rw, inner, i == s.sel, true))
	}
	if len(s.tools) == 0 {
		body = append(body, t.Faint.Render("No tools imported for this service"))
	}
	return m.modalBox("Tools · "+sanitizeLine(s.server.Name), body, m.keyHints("space", "toggle", "r", "read-only only", "a", "check all", "u", "all tools (unrestricted)", "enter", "save", "esc", "cancel"), w)
}

func (s *subsetModal) close() {}

// ---- hook snippet modal ----

var snippetAgents = []struct{ id, name string }{
	{"codex", "Codex CLI"}, {"claude", "Claude Code"}, {"cursor", "Cursor"},
	{"opencode", "OpenCode v2"}, {"pi", "Pi"}, {"antigravity", "Antigravity"},
}

type snippetModal struct {
	modalBase
	agent   int
	loading bool
	// snip is the selected agent's snippet; it is cleared whenever another
	// agent is chosen, so nothing stale can be copied.
	snip apitypes.ScopeSnippetResponse
	err  string
}

type snippetLoadedMsg struct {
	mid   int
	agent int
	snip  apitypes.ScopeSnippetResponse
	err   error
}

func (s snippetLoadedMsg) modalID() int { return s.mid }

type snippetCopiedMsg struct {
	mid int
	err error
}

func (s snippetCopiedMsg) modalID() int { return s.mid }

func (m *Model) openSnippetModal() tea.Cmd {
	var sm *snippetModal
	open := m.openModal(func(id int) modal {
		sm = &snippetModal{modalBase: modalBase{id}, agent: 1}
		return sm
	})
	return tea.Batch(open, sm.load(m))
}

func (s *snippetModal) load(m *Model) tea.Cmd {
	s.loading, s.err, s.snip = true, "", apitypes.ScopeSnippetResponse{}
	agent, mid, api, ctx := s.agent, s.mid, m.api, m.ctx
	return func() tea.Msg {
		snip, err := api.GetHookSnippet(ctx, snippetAgents[agent].id)
		return snippetLoadedMsg{mid: mid, agent: agent, snip: snip, err: err}
	}
}

func (s *snippetModal) Update(m *Model, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case snippetLoadedMsg:
		if msg.agent != s.agent {
			return nil
		}
		s.loading = false
		if msg.err != nil {
			s.err = errText(msg.err)
			return nil
		}
		s.snip = msg.snip
	case snippetCopiedMsg:
		if msg.err != nil {
			m.flash("Copy failed: "+errText(msg.err), true)
		} else {
			m.flash("Copy requested (OSC 52)", false)
		}
	case tea.KeyMsg:
		switch msg.String() {
		case "esc", "q":
			m.closeModal()
		case "left", "h":
			s.agent = (s.agent + len(snippetAgents) - 1) % len(snippetAgents)
			return s.load(m)
		case "right", "l", "tab":
			s.agent = (s.agent + 1) % len(snippetAgents)
			return s.load(m)
		case "y":
			// Copy exactly what is displayed, and only once the selected
			// agent's snippet has loaded.
			text := sanitizeBlock(s.snip.Snippet)
			if s.loading || s.err != "" || text == "" || m.opts.Clipboard == nil {
				m.flash("Nothing to copy", true)
				return nil
			}
			seq, w, mid := osc52(text, m.opts.Getenv), m.opts.Clipboard, s.mid
			return func() tea.Msg {
				_, err := w.Write([]byte(seq))
				return snippetCopiedMsg{mid: mid, err: err}
			}
		}
	}
	return nil
}

func (s *snippetModal) View(m *Model, w, h int) []string {
	t := m.theme
	inner := w - 4
	var tabsLine []string
	for i, a := range snippetAgents {
		if i == s.agent {
			tabsLine = append(tabsLine, t.AccentBold.Render("["+a.name+"]"))
		} else {
			tabsLine = append(tabsLine, t.Muted.Render(a.name))
		}
	}
	body := []string{clip(strings.Join(tabsLine, " "), inner), ""}
	switch {
	case s.loading:
		body = append(body, m.spinner.View()+" Loading snippet…")
	case s.err != "":
		body = append(body, t.Danger.Render(clip(s.err, inner)))
	default:
		body = append(body, m.kv("Config file", sanitizeLine(s.snip.ConfigPath), inner))
		for _, l := range wrap(sanitizeLine(s.snip.Instructions), inner) {
			body = append(body, t.Muted.Render(l))
		}
		body = append(body, "")
		lines := strings.Split(sanitizeBlock(s.snip.Snippet), "\n")
		room := max(h-len(body)-6, 3)
		for i, l := range lines {
			if i >= room {
				body = append(body, t.Faint.Render("… y copies the full snippet"))
				break
			}
			body = append(body, t.Code.Render(fit(l, inner)))
		}
	}
	return m.modalBox("Hook config snippet", body, m.keyHints("←/→", "agent", "y", "copy", "esc", "close"), w)
}

func (s *snippetModal) close() {}
