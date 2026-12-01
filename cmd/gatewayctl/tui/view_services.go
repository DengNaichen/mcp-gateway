package tui

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"gatewaylab/cmd/gatewayctl/internal/redact"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/uitext"
)

type svcState struct {
	sel       string // server ID
	toolSel   string // tool ID in the detail pane
	moved     string // server whose last fix is waiting for fresh readiness
	movedFrom bucket
	// synced records the outcome of this console's last tool sync per MCP
	// service. A sync re-reads the saved definition without recording a
	// connection check, so its result stands in for an older check.
	synced map[string]apitypes.ConnectionCheck
}

// setupWithSyncs is the setup status with every sync newer than the
// gateway's own check standing in for that check.
func (m *Model) setupWithSyncs() apitypes.SetupStatus {
	setup := m.data.setup
	if len(m.sv.synced) == 0 {
		return setup
	}
	checks := make(map[string]apitypes.ConnectionCheck, len(setup.SourceChecks)+len(m.sv.synced))
	maps.Copy(checks, setup.SourceChecks)
	for id, sync := range m.sv.synced {
		if old, ok := checks[id]; !ok || old.CheckedAt.Before(sync.CheckedAt) {
			checks[id] = sync
		}
	}
	setup.SourceChecks = checks
	return setup
}

// noteMoved reports a repaired service that reached Ready; the selection
// stays on the same ID wherever the row moved.
func (m *Model) noteMoved() {
	if m.sv.moved == "" || !m.data.loaded[slotRegistry] {
		return
	}
	if b := m.bucketOf(m.sv.moved); b == bucketReady && m.sv.movedFrom != bucketReady {
		m.flash("Moved to Ready", false)
		m.sv.moved = ""
	}
}

// serviceList returns the filtered triage buckets and the flat ID order.
func (m *Model) serviceList() ([bucketCount][]serviceRow, []string) {
	all := m.services()
	f := m.filters[viewServices]
	var out [bucketCount][]serviceRow
	var ids []string
	for b, rows := range all {
		for _, r := range rows {
			if matchesFilter(f, r.Server.Name, r.Server.ID, r.Server.Kind, strings.Join(r.Ready.MissingVars, " ")) {
				out[b] = append(out[b], r)
				ids = append(ids, r.Server.ID)
			}
		}
	}
	return out, ids
}

func (m *Model) selectedService() (serviceRow, bool) {
	buckets, ids := m.serviceList()
	if len(ids) == 0 {
		return serviceRow{}, false
	}
	id := ids[selIndex(ids, m.sv.sel)]
	for _, rows := range buckets {
		for _, r := range rows {
			if r.Server.ID == id {
				return r, true
			}
		}
	}
	return serviceRow{}, false
}

func sortedTools(tools []apitypes.Tool) []apitypes.Tool {
	out := slices.Clone(tools)
	slices.SortFunc(out, func(a, b apitypes.Tool) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func (m *Model) viewServices(w, h int) []string {
	return m.masterDetail(w, h, m.servicesMaster, m.servicesDetail)
}

func (m *Model) servicesMaster(w, h int) []string {
	t := m.theme
	buckets, ids := m.serviceList()
	if len(ids) == 0 {
		msg := "No services"
		if !m.data.loaded[slotRegistry] {
			msg = "Loading services…"
		} else if m.filters[viewServices] != "" {
			msg = "No service matches the filter"
		}
		return []string{t.Faint.Render("  " + msg)}
	}
	cur := ids[selIndex(ids, m.sv.sel)]
	var lines []string
	selLine := 0
	focused := m.focus[viewServices] == 0
	first := true
	for b, rows := range buckets {
		if len(rows) == 0 {
			continue
		}
		if !first {
			lines = append(lines, m.hairline(w))
		}
		first = false
		lines = append(lines, m.sectionTitle(bucket(b).String(), len(rows)))
		for _, r := range rows {
			if r.Server.ID == cur {
				selLine = len(lines)
			}
			action := ""
			if r.Ready.Action != actionNone && r.Ready.Action != actionTools {
				action = t.Key.Render("[" + r.Ready.Action.key() + "]")
			}
			if !r.Server.Enabled {
				action = t.Faint.Render("off")
			}
			nameW := min(16, max(w/3, 8))
			summary := sanitizeLine(r.Ready.Summary)
			if r.Ready.Kind == readyOK {
				summary = r.Ready.Summary
			}
			content := m.statusDot(r.Ready) + " " + fit(sanitizeLine(r.Server.Name), nameW) + " " + t.Muted.Render(summary)
			lines = append(lines, m.row(spread(content, action, w-2), w, r.Server.ID == cur, focused))
		}
	}
	start, end := scrollWindow(len(lines), h, selLine, 0)
	return lines[start:end]
}

func (m *Model) servicesDetail(w, h int) []string {
	t := m.theme
	r, ok := m.selectedService()
	if !ok {
		return nil
	}
	s := r.Server
	kind := s.Kind
	if s.Transport != "" {
		kind += " · " + s.Transport
	}
	enabled := t.Success.Render("on")
	if !s.Enabled {
		enabled = t.Faint.Render("off")
	}
	lines := []string{
		spread(t.Strong.Render(sanitizeLine(s.Name)), t.Faint.Render(sanitizeLine(kind)), w),
	}
	if loc := serverLocation(s); loc != "" {
		lines = append(lines, t.Faint.Render(clip(loc, w)))
	}
	if r.Ready.AlertTitle != "" {
		lines = append(lines, "")
		style := t.Danger
		dot := t.dotError()
		if r.Ready.Bucket() != bucketAttention {
			style, dot = t.Warning, t.dotPending()
		}
		lines = append(lines, dot+" "+style.Render(clip(sanitizeLine(r.Ready.AlertTitle), w-2)))
		for _, l := range wrap(sanitizeLine(r.Ready.AlertDetail), w-2) {
			lines = append(lines, "  "+t.Body.Render(l))
		}
		if a := r.Ready.Action; a != actionNone {
			label := map[rowAction]string{actionCreds: "Fill credentials", actionOAuth: "Sign in (headless OAuth)", actionTest: testLabel(s), actionTools: "Open tools below"}[a]
			lines = append(lines, "  "+t.Key.Render("["+a.key()+"]")+" "+t.Muted.Render(label))
		}
	}
	lines = append(lines, "")
	lines = append(lines, m.kv("Enabled", enabled+t.Faint.Render("  space toggles"), w))
	lines = append(lines, m.kv("Connection", m.statusDot(r.Ready)+" "+r.Ready.Status, w))
	if r.Ready.CheckLabel != "" {
		lines = append(lines, m.kv("Last check", r.Ready.CheckLabel, w))
	}
	if r.Ready.CredSummary != "" {
		lines = append(lines, m.kv("Credentials", sanitizeLine(r.Ready.CredSummary), w))
	}
	if c, ok := m.data.creds[s.ID]; ok && !c.Persistent && len(r.Ready.Refs) > 0 {
		lines = append(lines, m.kv("Storage", t.Warning.Render("Until gateway restart (memory only)"), w))
	}
	open := 0
	for _, tool := range r.Tools {
		if tool.Enabled {
			open++
		}
	}
	lines = append(lines, m.kv("Open tools", fmt.Sprintf("%d of %d", open, len(r.Tools)), w))
	if s.Kind == "cli" {
		lines = append(lines, m.kv("CLI", t.Muted.Render("controlled · access classes fixed · gh allowlist below"), w))
	}
	if skills := m.skillsFor(s.ID); len(skills) > 0 {
		lines = append(lines, m.kv("Skills", strings.Join(skills, ", "), w))
	}
	lines = append(lines, "", spread(m.sectionTitle("Tools", len(r.Tools)), t.Faint.Render("tab focus · space on/off · w RO/RW"), w))
	tools := sortedTools(r.Tools)
	ids := make([]string, len(tools))
	for i, tool := range tools {
		ids[i] = tool.ID
	}
	cur := selIndex(ids, m.sv.toolSel)
	focused := m.focus[viewServices] == 1
	room := max(h-len(lines), 1)
	start, end := scrollWindow(len(tools), room, cur, 0)
	for i := start; i < end; i++ {
		lines = append(lines, m.row(m.toolRowContent(tools[i], w-2, false), w, focused && i == cur, focused))
	}
	if len(tools) == 0 {
		lines = append(lines, t.Faint.Render("  No tools imported yet — t tests and imports"))
	}
	return lines
}

// serverLocation is the endpoint, or the command line, as displayed: without
// URL userinfo, query or fragment, and without arguments that pass a
// credential (the same rules as gatewayctl server output).
func serverLocation(s apitypes.Server) string {
	if s.Endpoint != "" {
		return safeEndpoint(s.Endpoint)
	}
	return sanitizeLine(strings.TrimSpace(s.Command + " " + strings.Join(redact.Args(s.Args), " ")))
}

// skillsFor lists skills whose service allowlist names serverID.
func (m *Model) skillsFor(serverID string) []string {
	var out []string
	for _, sk := range m.data.skills {
		if slices.Contains(sk.AllowedServices, serverID) {
			label := sanitizeLine(cmp(sk.Name, sk.ID))
			if !sk.Enabled {
				label += " (off)"
			}
			out = append(out, label)
		}
	}
	return out
}

// toolRowContent: name, cleaned one-line summary, RW pill and on/off.
func (m *Model) toolRowContent(tool apitypes.Tool, w int, withServer bool) string {
	t := m.theme
	right := t.Success.Render("on ")
	if !tool.Enabled {
		right = t.Faint.Render("off")
	}
	if !tool.ReadOnly {
		right = t.pill("RW", false) + " " + right
	}
	name := sanitizeLine(tool.Name)
	if withServer {
		name = sanitizeLine(tool.ServerID) + "." + name
	}
	nameW := min(max(w*2/5, 10), 32)
	summary := sanitizeLine(uitext.CleanDescriptionSummary(tool.Description))
	return spread(fit(name, nameW)+" "+t.Muted.Render(summary), right, w)
}

func (m *Model) servicesHints() string {
	if m.focus[viewServices] == 1 {
		return m.keyHints("space", "tool on/off", "w", "RO/RW", "c", "credentials", "t", "test", "tab", "list")
	}
	return m.keyHints("space", "enable", "c", "credentials", "o", "OAuth", "t", "test", "/", "filter", "?", "keys")
}

func (m *Model) servicesKey(msg tea.KeyMsg) tea.Cmd {
	r, ok := m.selectedService()
	_, ids := m.serviceList()
	if d, nav := m.navDelta(msg, 10); nav && msg.String() != "h" && msg.String() != "l" && msg.Type != tea.KeyLeft && msg.Type != tea.KeyRight {
		if m.focus[viewServices] == 1 && ok {
			tools := sortedTools(r.Tools)
			tids := make([]string, len(tools))
			for i, tool := range tools {
				tids[i] = tool.ID
			}
			m.sv.toolSel = moveSel(tids, m.sv.toolSel, d)
		} else {
			m.sv.sel = moveSel(ids, m.sv.sel, d)
			m.sv.toolSel = ""
		}
		return nil
	}
	if !ok {
		return nil
	}
	s := r.Server
	switch msg.String() {
	case "enter", "l", "right":
		m.focus[viewServices] = 1
	case "h", "left":
		m.focus[viewServices] = 0
	case " ":
		if m.focus[viewServices] == 1 {
			if tool, ok := m.selectedServiceTool(r); ok {
				return m.toggleTool(tool)
			}
			return nil
		}
		return m.toggleServer(s)
	case "w":
		if tool, ok := m.selectedServiceTool(r); ok && m.focus[viewServices] == 1 {
			return m.confirmReadOnly(tool)
		}
	case "c":
		return m.openCredsModal(s)
	case "o":
		if !usesOAuth(s) {
			m.flash(sanitizeLine(s.Name)+" does not use OAuth", true)
			return nil
		}
		return m.openOAuthModal(s)
	case "t":
		return m.testServer(s.ID, "")
	}
	return nil
}

func (m *Model) selectedServiceTool(r serviceRow) (apitypes.Tool, bool) {
	tools := sortedTools(r.Tools)
	if len(tools) == 0 {
		return apitypes.Tool{}, false
	}
	ids := make([]string, len(tools))
	for i, tool := range tools {
		ids[i] = tool.ID
	}
	return tools[selIndex(ids, m.sv.toolSel)], true
}

func (m *Model) serverByID(id string) (apitypes.Server, bool) {
	i := slices.IndexFunc(m.data.servers, func(s apitypes.Server) bool { return s.ID == id })
	if i < 0 {
		return apitypes.Server{}, false
	}
	return m.data.servers[i], true
}

// toggleServer flips Enabled with a single-field PATCH.
func (m *Model) toggleServer(s apitypes.Server) tea.Cmd {
	want := !s.Enabled
	id := s.ID
	return m.mutate("server:"+id, func(ctx context.Context, api GatewayAPI) (any, error) {
		return api.PatchServer(ctx, id, apitypes.PatchServerRequest{Enabled: &want})
	}, func(m *Model, v any, err error) tea.Cmd {
		if err != nil {
			m.flash("Could not change "+id+": "+errText(err), true)
			return nil
		}
		srv := v.(apitypes.Server)
		if i := slices.IndexFunc(m.data.servers, func(x apitypes.Server) bool { return x.ID == id }); i >= 0 {
			m.data.servers[i] = srv
		}
		m.flash(sanitizeLine(srv.Name)+map[bool]string{true: " enabled", false: " disabled"}[srv.Enabled], false)
		return m.fetchSlot(slotRegistry)
	})
}

// toggleTool flips one tool's Enabled with a single-field PATCH.
func (m *Model) toggleTool(tool apitypes.Tool) tea.Cmd {
	want := !tool.Enabled
	return m.patchTool(tool.ID, apitypes.PatchToolRequest{Enabled: &want}, map[bool]string{true: " enabled", false: " disabled"}[want])
}

func (m *Model) patchTool(id string, patch apitypes.PatchToolRequest, verb string) tea.Cmd {
	return m.mutate("tool:"+id, func(ctx context.Context, api GatewayAPI) (any, error) {
		return api.PatchTool(ctx, id, patch)
	}, func(m *Model, v any, err error) tea.Cmd {
		if err != nil {
			_, code := apiStatus(err)
			if code == "cli_tool_protected" {
				m.flash("Controlled CLI tool: only enablement can change", true)
				return nil
			}
			m.flash("Could not change "+id+": "+errText(err), true)
			return nil
		}
		tool := v.(apitypes.Tool)
		if i := slices.IndexFunc(m.data.tools, func(x apitypes.Tool) bool { return x.ID == id }); i >= 0 {
			m.data.tools[i] = tool
		}
		m.flash(sanitizeLine(tool.ID)+verb, false)
		return m.fetchSlot(slotRegistry)
	})
}

// confirmReadOnly asks before changing a tool's access classification,
// which changes its policy eligibility.
func (m *Model) confirmReadOnly(tool apitypes.Tool) tea.Cmd {
	if s, ok := m.serverByID(tool.ServerID); ok && s.Kind == "cli" {
		m.flash("Controlled CLI tool: its access class is fixed by the gateway", true)
		return nil
	}
	want := !tool.ReadOnly
	to := map[bool]string{true: "read-only (RO)", false: "writable (RW)"}[want]
	body := []string{
		"Tool  " + sanitizeLine(tool.ID),
		"Mark the tool " + to + ".",
		"",
		"RO tools are allowed by read-only grants; RW tools need an rw grant",
		"and may hit approval rules. This changes which repositories can call it.",
	}
	id := tool.ID
	return m.openModal(func(mid int) modal {
		return &confirmModal{modalBase: modalBase{mid}, title: "Change access · " + sanitizeLine(tool.Name), body: body, yes: "Change to " + map[bool]string{true: "RO", false: "RW"}[want],
			onYes: func(m *Model) tea.Cmd {
				return m.patchTool(id, apitypes.PatchToolRequest{ReadOnly: &want}, " is now "+map[bool]string{true: "RO", false: "RW"}[want])
			}}
	})
}

// testLabel names what t does for s.
func testLabel(s apitypes.Server) string {
	if s.Kind == "mcp" {
		return "Test connection (sync tools)"
	}
	return "Test connection (re-saves the definition)"
}

// testServer verifies a service. moveNote names the operation in the
// footer.
func (m *Model) testServer(id, moveNote string) tea.Cmd {
	return m.testServerFrom(id, moveNote, m.bucketOf(id))
}

// testServerFrom is testServer for a repair that started while the service
// was in bucket before.
//
// An MCP service is synced by ID: the gateway connects with the definition
// it holds and re-reads tools/list, so a concurrent edit or disable is never
// overwritten. Other kinds have only the setup check, which saves the
// definition it is sent before testing it; the footer says so.
func (m *Model) testServerFrom(id, moveNote string, before bucket) tea.Cmd {
	if s, ok := m.serverByID(id); ok && s.Kind == "mcp" {
		return m.syncServer(id, moveNote, before)
	}
	return m.mutate("test:"+id, func(ctx context.Context, api GatewayAPI) (any, error) {
		s, err := api.GetServer(ctx, id)
		if err != nil {
			return nil, err
		}
		return api.TestSource(ctx, s)
	}, func(m *Model, v any, err error) tea.Cmd {
		if err != nil {
			m.flash(moveNote+"Check failed: "+errText(err)+" · t retries", true)
			return m.fetchSlot(slotRegistry)
		}
		chk := v.(apitypes.ConnectionCheck)
		text := moveNote + "Re-saved and tested · connection " + sanitizeLine(cmp(chk.Status, "ok"))
		if chk.ToolCount > 0 {
			text += fmt.Sprintf(" · %d tools", chk.ToolCount)
		}
		m.flash(text, chk.Status == "error")
		m.sv.moved, m.sv.movedFrom = id, before
		return m.fetchSlot(slotRegistry)
	})
}

func (m *Model) syncServer(id, moveNote string, before bucket) tea.Cmd {
	return m.mutate("test:"+id, func(ctx context.Context, api GatewayAPI) (any, error) {
		return api.SyncServer(ctx, id)
	}, func(m *Model, v any, err error) tea.Cmd {
		if m.sv.synced == nil {
			m.sv.synced = map[string]apitypes.ConnectionCheck{}
		}
		if err != nil {
			if !isTransportError(err) {
				m.sv.synced[id] = apitypes.ConnectionCheck{Status: "error", Message: "Tool sync failed", Detail: errText(err), CheckedAt: m.now()}
			}
			m.flash(moveNote+"Sync failed: "+errText(err)+" · t retries", true)
			return m.fetchSlot(slotRegistry)
		}
		n := v.(int)
		m.sv.synced[id] = apitypes.ConnectionCheck{Status: "ok", Message: "Tools synced", ToolCount: n, CheckedAt: m.now()}
		m.flash(moveNote+fmt.Sprintf("Connection ok · %d tools synced", n), false)
		m.sv.moved, m.sv.movedFrom = id, before
		return m.fetchSlot(slotRegistry)
	})
}

func (m *Model) bucketOf(id string) bucket {
	all := m.services()
	for b, rows := range all {
		for _, r := range rows {
			if r.Server.ID == id {
				return bucket(b)
			}
		}
	}
	return bucketPending
}
