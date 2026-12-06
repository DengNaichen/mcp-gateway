package tui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

// ---- fake gateway ----

type recorded struct{ Method, Path, Body string }

// fakeGateway is an in-memory /api backend. Tests drive the console through
// the real apiclient against it, so request methods, paths, query escaping
// and omitted fields are exercised end to end.
type fakeGateway struct {
	mu          sync.Mutex
	now         time.Time
	health      apitypes.Health
	servers     []apitypes.Server
	tools       []apitypes.Tool
	checks      map[string]apitypes.ConnectionCheck
	readiness   map[string]apitypes.ServiceReadiness
	creds       map[string]apitypes.ServerCredentials
	saved       map[string]map[string]string
	scopes      apitypes.ScopeOverview
	policies    apitypes.PolicyOverview
	settings    apitypes.SettingsStatus
	profiles    apitypes.ModelProfileList
	skills      []apitypes.Skill
	sessions    map[string]string
	requests    []recorded
	down        bool
	override    map[string]http.HandlerFunc
	srv         *httptest.Server
	checkResult func(id string) apitypes.ConnectionCheck
}

var fixedNow = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func newFakeGateway(t *testing.T) *fakeGateway {
	now := fixedNow
	g := &fakeGateway{
		now:    now,
		health: apitypes.Health{Status: "ok", Version: "0.9.0", Channel: "dev", InstanceID: "inst-1", DataIdentity: "data-1"},
		servers: []apitypes.Server{
			{ID: "github", Name: "GitHub", Kind: "mcp", Transport: "http", Endpoint: "https://api.githubcopilot.com/mcp/", Headers: map[string]string{"Authorization": "Bearer ${GITHUB_TOKEN}"}, Env: map[string]string{"GH_HOST": "${GITHUB_HOST}"}, Enabled: true},
			{ID: "linear", Name: "Linear", Kind: "mcp", Transport: "http", Endpoint: "https://mcp.linear.app/mcp", OAuth: true, Enabled: true},
			{ID: "sentry", Name: "Sentry", Kind: "mcp", Transport: "http", Endpoint: "https://mcp.sentry.dev/mcp", Enabled: true},
			{ID: "postgres", Name: "Postgres 数据库", Kind: "mcp", Transport: "stdio", Command: "pg-mcp", Enabled: true},
			{ID: "archive", Name: "Archive", Kind: "openapi", Endpoint: "https://archive.example", Enabled: false},
			{ID: "gh", Name: "GitHub CLI", Kind: "cli", Command: "gh", Env: map[string]string{"GH_TOKEN": "${GH_TOKEN}"}, Enabled: true},
			{ID: "demo", Name: "Demo", Kind: "mcp", Demo: true, Enabled: true},
		},
		tools: []apitypes.Tool{
			{ID: "github.search_issues", ServerID: "github", Name: "search_issues", Enabled: true, ReadOnly: true,
				Description: "## search_issues\n\n搜索 GitHub Issues 与 Pull Requests，支持按状态和标签过滤。更多细节请参考上游文档。\n\n- 支持 `is:open`\n\nArgs:\n  query (string): 搜索关键词\n",
				InputSchema: map[string]any{"type": "object", "properties": map[string]any{"query": map[string]any{"type": "string"}}}},
			{ID: "github.merge_pull_request", ServerID: "github", Name: "merge_pull_request", Enabled: false, ReadOnly: false, Description: "Merge a pull request into base."},
			{ID: "sentry.list_issues", ServerID: "sentry", Name: "list_issues", Enabled: true, ReadOnly: true,
				Description: "List issues \x1b]0;pwned\x07\x1b[31min red\x1b[0m for a project.\x1b]52;c;ZXZpbA==\x07 Args: project (string)"},
			{ID: "linear.list_issues", ServerID: "linear", Name: "list_issues", Enabled: true, ReadOnly: true, Description: "List Linear issues."},
			{ID: "gh.pr.view", ServerID: "gh", Name: "pr.view", Enabled: true, ReadOnly: true, Description: "View a pull request."},
			{ID: "gh.pr.merge", ServerID: "gh", Name: "pr.merge", Enabled: true, ReadOnly: false, Description: "Merge a pull request."},
			{ID: "postgres.query", ServerID: "postgres", Name: "evil\x1b[2J\x1b[Hquery", Enabled: true, ReadOnly: true, Description: "Run SQL\x1bP+q544e\x1b\\ safely."},
			{ID: "demo.echo", ServerID: "demo", Name: "echo", Enabled: true, ReadOnly: true},
		},
		checks: map[string]apitypes.ConnectionCheck{
			"github": {Status: "ok", CheckedAt: now.Add(-3 * time.Hour)},
			"sentry": {Status: "ok", CheckedAt: now.Add(-time.Hour), ToolCount: 1},
			"gh":     {Status: "ok", CheckedAt: now.Add(-time.Hour)},
			"linear": {Status: "ok", CheckedAt: now.Add(-2 * time.Hour)},
		},
		creds: map[string]apitypes.ServerCredentials{
			"github":   {Persistent: false, Credentials: []apitypes.CredentialStatus{{Name: "GITHUB_HOST", Configured: true, Environment: true}, {Name: "GITHUB_TOKEN"}}},
			"linear":   {Persistent: false, OAuth: &apitypes.OAuthStatus{Enabled: true}},
			"gh":       {Persistent: false, Credentials: []apitypes.CredentialStatus{{Name: "GH_TOKEN", Configured: true, Saved: true}}},
			"postgres": {Persistent: false},
		},
		readiness: map[string]apitypes.ServiceReadiness{
			"github": {Status: apitypes.ReadinessMissingCredentials, Action: apitypes.ReadinessFillCredentials, MissingVars: []string{"GITHUB_TOKEN"}, ToolCount: 2, EnabledTools: 1},
			"linear": {Status: apitypes.ReadinessOAuthRequired, Action: apitypes.ReadinessSignIn, ToolCount: 1, EnabledTools: 1},
			"sentry": {Status: apitypes.ReadinessInvokeFailed, Action: apitypes.ReadinessTestConnection, ToolCount: 1, EnabledTools: 1,
				InvokeFailure: &apitypes.ServiceInvokeFailure{Time: now.Add(-5 * time.Minute), ToolID: "sentry.list_issues", Detail: "upstream: connection refused"}},
			"postgres": {Status: apitypes.ReadinessUnverified, Action: apitypes.ReadinessTestConnection, ToolCount: 1, EnabledTools: 1},
			"archive":  {Status: apitypes.ReadinessDisabled, Action: apitypes.ReadinessNoAction},
			"gh":       {Status: apitypes.ReadinessReady, Action: apitypes.ReadinessNoAction, ToolCount: 2, EnabledTools: 2},
			"demo":     {Status: apitypes.ReadinessDemo, Action: apitypes.ReadinessNoAction},
		},
		saved: map[string]map[string]string{},
		scopes: apitypes.ScopeOverview{
			Enforce:      true,
			Repositories: []apitypes.Repository{{ID: "repo-1", Name: "mcp-gateway"}, {ID: "repo-2", Name: "payments"}},
			Rules: []apitypes.ScopeRule{
				{RepoKey: "*", Grants: []apitypes.ServiceGrant{{ServerID: "github", Access: "ro"}, {ServerID: "sentry", Access: "rw", ToolIDs: []string{"sentry.list_issues"}}}},
				{RepoKey: "repo-2", Grants: []apitypes.ServiceGrant{{ServerID: "gh", Access: "rw"}}},
			},
			Observed: []apitypes.ObservedRepo{{Fingerprint: "fp1", Name: "scratch", Root: "/home/u/scratch", GitCommonDir: "/home/u/scratch/.git"}},
		},
		policies: apitypes.PolicyOverview{Enforce: true, Rules: []apitypes.PolicyRule{{ID: "pol-merge", Effect: "approve", Enabled: true, RepoKey: "*", ServiceID: "gh", ToolIDs: []string{"gh.pr.merge"}, Reason: "merges need a human"}}},
		settings: apitypes.SettingsStatus{Settings: apitypes.Settings{BaseURL: "https://api.example.com/v1", Model: "claude-haiku", MaxTools: 5, TimeoutSeconds: 30}, KeyConfigured: true},
		profiles: apitypes.ModelProfileList{ActiveID: "p1", Items: []apitypes.ModelProfile{
			{ID: "p1", BaseURL: "https://user:pass@api.example.com/v1?key=leak", Model: "claude-haiku", MaxTools: 5, TimeoutSeconds: 30, Active: true, KeyConfigured: true},
			{ID: "p2", BaseURL: "https://api.openai.example/v1", Model: "gpt-mini", MaxTools: 8, TimeoutSeconds: 60},
		}},
		skills:   []apitypes.Skill{{ID: "release", Name: "release", Enabled: true, AllowedServices: []string{"gh"}}},
		sessions: map[string]string{},
		override: map[string]http.HandlerFunc{},
	}
	g.checkResult = func(id string) apitypes.ConnectionCheck {
		return apitypes.ConnectionCheck{Status: "ok", CheckedAt: g.now, ToolCount: 1}
	}
	g.srv = httptest.NewServer(g.routes())
	t.Cleanup(g.srv.Close)
	return g
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg, code string) {
	writeJSON(w, status, apitypes.Error{Error: msg, Code: code})
}

func (g *fakeGateway) setupStatus() apitypes.SetupStatus {
	sources := make(map[string]apitypes.ServiceReadiness, len(g.readiness))
	for id, r := range g.readiness {
		r.Credentials = g.creds[id]
		sources[id] = r
	}
	return apitypes.SetupStatus{SourceChecks: g.checks, SourceReadiness: sources, ModelConfigured: true}
}

func (g *fakeGateway) routes() http.Handler {
	mux := http.NewServeMux()
	h := func(pattern string, fn func(w http.ResponseWriter, r *http.Request)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(body))
			g.mu.Lock()
			g.requests = append(g.requests, recorded{r.Method, r.URL.RequestURI(), string(body)})
			down, ov := g.down, g.override[pattern]
			g.mu.Unlock()
			if down {
				panic(http.ErrAbortHandler)
			}
			if ov != nil {
				ov(w, r)
				return
			}
			g.mu.Lock()
			defer g.mu.Unlock()
			fn(w, r)
		})
	}
	decode := func(r *http.Request, v any) { _ = json.NewDecoder(r.Body).Decode(v) }
	h("GET /api/health", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, g.health) })
	h("GET /api/setup/status", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, g.setupStatus())
	})
	h("GET /api/servers", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, apitypes.ServerList{Items: g.servers}) })
	h("GET /api/servers/{id}", func(w http.ResponseWriter, r *http.Request) {
		if i := slices.IndexFunc(g.servers, func(s apitypes.Server) bool { return s.ID == r.PathValue("id") }); i >= 0 {
			writeJSON(w, 200, g.servers[i])
			return
		}
		writeErr(w, 404, "server not found", "server_not_found")
	})
	h("PATCH /api/servers/{id}", func(w http.ResponseWriter, r *http.Request) {
		var p apitypes.PatchServerRequest
		decode(r, &p)
		i := slices.IndexFunc(g.servers, func(s apitypes.Server) bool { return s.ID == r.PathValue("id") })
		if p.Enabled != nil {
			g.servers[i].Enabled = *p.Enabled
		}
		writeJSON(w, 200, g.servers[i])
	})
	h("GET /api/tools", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, apitypes.ToolList{Items: g.tools}) })
	h("PATCH /api/tools/{id}", func(w http.ResponseWriter, r *http.Request) {
		var p apitypes.PatchToolRequest
		decode(r, &p)
		i := slices.IndexFunc(g.tools, func(t apitypes.Tool) bool { return t.ID == r.PathValue("id") })
		if p.Enabled != nil {
			g.tools[i].Enabled = *p.Enabled
		}
		if p.ReadOnly != nil {
			if g.tools[i].ServerID == "gh" {
				writeErr(w, 400, "controlled CLI tool", "cli_tool_protected")
				return
			}
			g.tools[i].ReadOnly = *p.ReadOnly
		}
		writeJSON(w, 200, g.tools[i])
	})
	h("GET /api/skills", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, g.skills) })
	h("POST /api/setup/source", func(w http.ResponseWriter, r *http.Request) {
		var s apitypes.Server
		decode(r, &s)
		chk := g.checkResult(s.ID)
		g.checks[s.ID] = chk
		writeJSON(w, 200, chk)
	})
	h("POST /api/servers/{id}/sync", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		chk := g.checkResult(id)
		g.checks[id] = chk
		status := g.readiness[id]
		if chk.Status == "error" {
			status.Status, status.Action = apitypes.ReadinessConnectionFailed, apitypes.ReadinessTestConnection
			g.readiness[id] = status
			writeErr(w, 502, chk.Message, "upstream_error")
			return
		}
		status.Status, status.Action = apitypes.ReadinessReady, apitypes.ReadinessNoAction
		status.MissingVars, status.InvokeFailure = nil, nil
		g.readiness[id] = status
		writeJSON(w, 200, apitypes.SyncServerResult{Imported: chk.ToolCount})
	})
	h("GET /api/servers/{id}/credentials", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, g.creds[r.PathValue("id")])
	})
	h("PUT /api/servers/{id}/credentials", func(w http.ResponseWriter, r *http.Request) {
		var req apitypes.SaveCredentialsRequest
		decode(r, &req)
		id := r.PathValue("id")
		if g.saved[id] == nil {
			g.saved[id] = map[string]string{}
		}
		c := g.creds[id]
		for k, v := range req.Values {
			g.saved[id][k] = v
			for i := range c.Credentials {
				if c.Credentials[i].Name == k {
					c.Credentials[i].Configured, c.Credentials[i].Saved = v != "", v != ""
				}
			}
		}
		g.creds[id] = c
		writeJSON(w, 200, apitypes.Saved{Saved: true})
	})
	h("POST /api/servers/{id}/oauth/start", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		sess := fmt.Sprintf("sess-%d", len(g.sessions)+1)
		g.sessions[sess] = id
		writeJSON(w, 200, apitypes.OAuthStartResponse{SessionID: sess, ServerID: id,
			AuthorizationURL: "https://provider.example/authorize?client_id=gw_91a&redirect_uri=http%3A%2F%2F127.0.0.1%3A43192%2Fcallback&state=" + sess + "&scope=read+write&code_challenge=" + strings.Repeat("x", 60),
			RedirectURL:      "http://127.0.0.1:43192/callback", ExpiresAt: g.now.Add(5 * time.Minute), ExpiresIn: 300})
	})
	h("POST /api/servers/{id}/oauth/complete", func(w http.ResponseWriter, r *http.Request) {
		var req apitypes.OAuthCompleteRequest
		decode(r, &req)
		id := r.PathValue("id")
		if g.sessions[req.SessionID] != id || !strings.Contains(req.CallbackURL, "state="+req.SessionID) {
			writeErr(w, 400, "state mismatch", "oauth_state_mismatch")
			return
		}
		c := g.creds[id]
		c.OAuth = &apitypes.OAuthStatus{Enabled: true, Authorized: true}
		g.creds[id] = c
		writeJSON(w, 200, apitypes.OAuthCompleteResponse{Authorized: true, ServerID: id})
	})
	h("GET /api/scopes", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, g.scopes) })
	h("PUT /api/scopes/rules", func(w http.ResponseWriter, r *http.Request) {
		var rule apitypes.ScopeRule
		decode(r, &rule)
		if i := slices.IndexFunc(g.scopes.Rules, func(x apitypes.ScopeRule) bool { return x.RepoKey == rule.RepoKey }); i >= 0 {
			g.scopes.Rules[i] = rule
		} else {
			g.scopes.Rules = append(g.scopes.Rules, rule)
		}
		writeJSON(w, 200, rule)
	})
	h("PUT /api/scopes/mode", func(w http.ResponseWriter, r *http.Request) {
		var req apitypes.ScopeModeRequest
		decode(r, &req)
		g.scopes.Enforce = req.Enforce
		writeJSON(w, 200, req)
	})
	h("PUT /api/scopes/repositories", func(w http.ResponseWriter, r *http.Request) {
		var req apitypes.SaveRepositoryRequest
		decode(r, &req)
		repo := apitypes.Repository{ID: "repo-new", Name: req.Name, GitCommonDirs: req.GitCommonDirs}
		g.scopes.Repositories = append(g.scopes.Repositories, repo)
		g.scopes.Observed = nil
		writeJSON(w, 200, repo)
	})
	h("GET /api/scopes/snippets", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, apitypes.ScopeSnippetResponse{Agent: r.URL.Query().Get("agent"), ConfigPath: "~/.claude/settings.json", Instructions: "Add this hook.", Snippet: "{\n  \"hooks\": {}\n}"})
	})
	h("GET /api/policies", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, g.policies) })
	h("PUT /api/policies/rules", func(w http.ResponseWriter, r *http.Request) {
		var rule apitypes.PolicyRule
		decode(r, &rule)
		for i := range g.policies.Rules {
			if g.policies.Rules[i].ID == rule.ID {
				g.policies.Rules[i] = rule
			}
		}
		writeJSON(w, 200, rule)
	})
	h("GET /api/settings", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, g.settings) })
	h("GET /api/model-profiles", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, g.profiles) })
	h("POST /api/model-profiles/{id}/activate", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		for i := range g.profiles.Items {
			g.profiles.Items[i].Active = g.profiles.Items[i].ID == id
		}
		g.profiles.ActiveID = id
		writeJSON(w, 200, g.profiles.Items[slices.IndexFunc(g.profiles.Items, func(p apitypes.ModelProfile) bool { return p.ID == id })])
	})
	h("PUT /api/model-profiles", func(w http.ResponseWriter, r *http.Request) {
		var req apitypes.SaveModelProfileRequest
		decode(r, &req)
		for i := range g.profiles.Items {
			if g.profiles.Items[i].ID == req.ID {
				g.profiles.Items[i].BaseURL, g.profiles.Items[i].Model = req.BaseURL, req.Model
				writeJSON(w, 200, g.profiles.Items[i])
				return
			}
		}
		writeJSON(w, 200, req.ModelProfile)
	})
	h("POST /api/model/ping", func(w http.ResponseWriter, r *http.Request) {
		var req apitypes.PingModelRequest
		decode(r, &req)
		writeJSON(w, 200, apitypes.PingModelResult{OK: true, Model: req.Model, DurationMS: 214})
	})
	return mux
}

func (g *fakeGateway) set(fn func(g *fakeGateway)) {
	g.mu.Lock()
	defer g.mu.Unlock()
	fn(g)
}

func (g *fakeGateway) requestsTo(method, prefix string) []recorded {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []recorded
	for _, r := range g.requests {
		if r.Method == method && strings.HasPrefix(r.Path, prefix) {
			out = append(out, r)
		}
	}
	return out
}

// ---- harness ----

type harness struct {
	t         *testing.T
	g         *fakeGateway
	m         *Model
	clock     time.Time
	clipboard *bytes.Buffer
	frames    []string
	env       map[string]string
}

type harnessOpts struct {
	w, h int
	mono bool
	dark bool
	// token is the management token the client sends.
	token string
}

func newHarness(t *testing.T, g *fakeGateway, o harnessOpts) *harness {
	t.Helper()
	if o.w == 0 {
		o.w, o.h = 140, 40
	}
	hs := &harness{t: t, g: g, clock: fixedNow, clipboard: &bytes.Buffer{}, env: map[string]string{}}
	r := lipgloss.NewRenderer(io.Discard)
	r.SetColorProfile(termenv.TrueColor)
	theme := NewTheme(r, o.dark || !o.mono, o.mono)
	client := apiclient.New(g.srv.URL)
	m := New(context.Background(), NewAPI(client, o.token), theme, Options{
		DisplayURL: g.srv.URL,
		Getenv:     func(k string) string { return hs.env[k] },
		Now:        func() time.Time { return hs.clock },
		Clipboard:  hs.clipboard,
	})
	m.tick = func() tea.Cmd { return nil }
	hs.m = m
	hs.send(tea.WindowSizeMsg{Width: o.w, Height: o.h})
	hs.run(m.Init())
	return hs
}

// run executes cmd and every command it produces, feeding results back
// through Update synchronously, and records each rendered frame.
func (hs *harness) run(cmd tea.Cmd) {
	hs.t.Helper()
	queue := []tea.Cmd{cmd}
	for steps := 0; len(queue) > 0; steps++ {
		if steps > 2000 {
			hs.t.Fatal("command loop did not settle")
		}
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		msg := c()
		switch msg := msg.(type) {
		case nil, spinner.TickMsg, tea.QuitMsg:
			continue
		case tea.BatchMsg:
			queue = append(queue, msg...)
			continue
		}
		_, next := hs.m.Update(msg)
		hs.frames = append(hs.frames, hs.m.View())
		queue = append(queue, next)
	}
}

func (hs *harness) send(msg tea.Msg) {
	hs.t.Helper()
	_, cmd := hs.m.Update(msg)
	hs.frames = append(hs.frames, hs.m.View())
	hs.run(cmd)
}

func (hs *harness) keys(keys ...string) {
	hs.t.Helper()
	for _, k := range keys {
		hs.send(keyMsg(k))
	}
}

func (hs *harness) typeText(s string) {
	hs.t.Helper()
	hs.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)})
}

func (hs *harness) paste(s string) {
	hs.t.Helper()
	hs.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s), Paste: true})
}

// advance moves the clock and delivers one tick.
func (hs *harness) advance(d time.Duration) {
	hs.t.Helper()
	hs.clock = hs.clock.Add(d)
	hs.send(tickMsg(hs.clock))
}

func (hs *harness) view() string { return hs.m.View() }

func keyMsg(k string) tea.KeyMsg {
	switch k {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "shift+tab":
		return tea.KeyMsg{Type: tea.KeyShiftTab}
	case "space":
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "left":
		return tea.KeyMsg{Type: tea.KeyLeft}
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}
	case "ctrl+c":
		return tea.KeyMsg{Type: tea.KeyCtrlC}
	case "ctrl+d":
		return tea.KeyMsg{Type: tea.KeyCtrlD}
	case "ctrl+s":
		return tea.KeyMsg{Type: tea.KeyCtrlS}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
}

func stripANSI(s string) string { return ansi.Strip(s) }
