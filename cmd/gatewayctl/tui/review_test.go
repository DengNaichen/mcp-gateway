package tui

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"gatewaylab/internal/apitypes"
)

// ---- scope edits carry the intended end state ----

func scopePuts(g *fakeGateway) []apitypes.ScopeRule {
	var out []apitypes.ScopeRule
	for _, r := range g.requestsTo(http.MethodPut, "/api/scopes/rules") {
		var rule apitypes.ScopeRule
		_ = json.Unmarshal([]byte(r.Body), &rule)
		out = append(out, rule)
	}
	return out
}

func TestScopeEditsApplyTheTargetStateNotAToggle(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 140, h: 40})
	hs.keys("4")

	// The screen shows * × github granted. Another admin revokes it before
	// the keypress lands: space means "revoke", which is already true, so
	// nothing is written (a toggle of the fresh value would re-grant it).
	g.set(func(g *fakeGateway) { g.scopes.Rules[0].Grants = g.scopes.Rules[0].Grants[1:] })
	hs.m.sc.row, hs.m.sc.col = "*", "github"
	hs.keys("space")
	if puts := scopePuts(g); len(puts) != 0 {
		t.Fatalf("a revoke re-granted the service: %+v", puts)
	}
	if !strings.Contains(hs.m.status, "Nothing to save") {
		t.Fatalf("status = %q", hs.m.status)
	}

	// * × sentry shows RW. Another admin downgrades it to RO first: w means
	// "RO", already true, so RW is not restored.
	hs.m.sc.col = "sentry"
	g.set(func(g *fakeGateway) { g.scopes.Rules[0].Grants[0].Access = "ro" })
	hs.keys("w")
	if puts := scopePuts(g); len(puts) != 0 {
		t.Fatalf("a downgrade restored RW: %+v", puts)
	}

	// mcp-gateway inherits * (sentry, now RO). The screen still shows the
	// grant; another admin revokes sentry on *. Revoking it for the
	// repository is then a no-op and must not pin an explicit rule.
	hs.keys("r")
	hs.m.sc.row, hs.m.sc.col = "repo-1", "sentry"
	g.set(func(g *fakeGateway) { g.scopes.Rules[0].Grants = nil })
	hs.keys("space")
	if puts := scopePuts(g); len(puts) != 0 {
		t.Fatalf("a no-op edit broke inheritance: %+v", puts)
	}
	for _, r := range g.scopes.Rules {
		if r.RepoKey == "repo-1" {
			t.Fatal("repo-1 got an explicit rule")
		}
	}

	// A real change still saves.
	hs.keys("r")
	hs.m.sc.row, hs.m.sc.col = "*", "linear"
	hs.keys("space")
	puts := scopePuts(g)
	if len(puts) != 1 {
		t.Fatalf("%d saves, want 1", len(puts))
	}
	if _, ok := findGrant(puts[0].Grants, "linear"); !ok {
		t.Fatalf("grant not saved: %+v", puts[0])
	}
}

func TestToolAllowlistStaysExplicitUnlessUnrestrictedIsChosen(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 140, h: 40})
	hs.keys("4")
	// * × sentry allows sentry.list_issues, which is every sentry tool today.
	hs.m.sc.row, hs.m.sc.col = "*", "sentry"
	hs.keys("enter")
	if sm, ok := hs.m.modal.(*subsetModal); !ok || sm.unrestricted {
		t.Fatal("an explicit allowlist must open as explicit")
	}
	hs.keys("enter")
	puts := scopePuts(g)
	if len(puts) != 0 {
		t.Fatalf("an unchanged allowlist was saved: %+v", puts)
	}
	if gr, _ := findGrant(g.scopes.Rules[0].Grants, "sentry"); len(gr.ToolIDs) != 1 {
		t.Fatalf("allowlist widened to all tools: %+v", gr)
	}
	// Granting future tools is its own choice.
	hs.keys("enter", "u")
	if !strings.Contains(stripANSI(hs.view()), "[x] All tools (unrestricted") {
		t.Fatal("unrestricted choice not shown")
	}
	hs.keys("enter")
	puts = scopePuts(g)
	if len(puts) != 1 {
		t.Fatalf("%d saves", len(puts))
	}
	if gr, _ := findGrant(puts[0].Grants, "sentry"); gr.ToolIDs != nil {
		t.Fatalf("unrestricted grant still lists tools: %+v", gr)
	}
}

func TestEnforceOffExplainsCompatibilityMode(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 140, h: 40})
	hs.keys("4", "e")
	v := stripANSI(hs.view())
	if !strings.Contains(v, "compatibility mode") || !strings.Contains(v, "neither the repository's nor the global default") {
		t.Fatalf("confirmation does not explain compatibility mode:\n%s", v)
	}
}

// ---- private input never reaches a frame ----

func TestOAuthErrorReflectingCodeOrStateShowsNoSecret(t *testing.T) {
	g := newFakeGateway(t)
	g.override["POST /api/servers/{id}/oauth/complete"] = func(w http.ResponseWriter, r *http.Request) {
		var req apitypes.OAuthCompleteRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		u, _ := url.Parse(req.CallbackURL)
		q := u.Query()
		// The code alone, percent-escaped, and the state alone.
		writeErr(w, 400, "invalid_grant: code "+url.QueryEscape(q.Get("code"))+" for state "+q.Get("state"), "oauth_invalid_grant")
	}
	hs := newHarness(t, g, harnessOpts{w: 100, h: 30})
	openServices(t, hs, "linear")
	hs.keys("o")
	hs.paste("http://127.0.0.1:43192/callback?code=c0de%2BSECRET&state=st4te-XYZ")
	hs.keys("enter")
	om, ok := hs.m.modal.(*oauthModal)
	if !ok || !strings.Contains(om.err, "HTTP 400 (oauth_invalid_grant)") {
		t.Fatalf("modal error = %+v", hs.m.modal)
	}
	for _, s := range []string{"c0de", "SECRET", "st4te-XYZ"} {
		assertNoSecret(t, hs, s)
	}
}

func TestCredentialAndModelKeyErrorsShowNoEscapedValue(t *testing.T) {
	g := newFakeGateway(t)
	g.override["PUT /api/servers/{id}/credentials"] = func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, 400, `rejected "abc"`, "")
	}
	g.override["PUT /api/model-profiles"] = func(w http.ResponseWriter, r *http.Request) {
		var req apitypes.SaveModelProfileRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		writeErr(w, 401, "upstream said: bad key "+url.PathEscape(req.APIKey), "model_unauthorized")
	}
	hs := newHarness(t, g, harnessOpts{w: 100, h: 30})
	openServices(t, hs, "github")
	hs.keys("c")
	hs.typeText("abc")
	hs.keys("enter")
	if cm := hs.m.modal.(*credsModal); cm.err != "gateway returned HTTP 400" {
		t.Fatalf("credential error = %q", cm.err)
	}
	hs.keys("esc", "7", "home", "e")
	pm := hs.m.modal.(*profileModal)
	pm.focus = 4
	hs.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("sk/key 42")})
	hs.keys("ctrl+s")
	if pm.err != "gateway returned HTTP 401 (model_unauthorized)" {
		t.Fatalf("profile error = %q", pm.err)
	}
	assertNoSecret(t, hs, "sk/key")
	assertNoSecret(t, hs, "sk%2Fkey")
}

func TestManagementTokenEchoedByTheGatewayIsNeverShown(t *testing.T) {
	const token = "mgmt-T0KEN-9"
	g := newFakeGateway(t)
	g.override["GET /api/scopes"] = func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, 403, "token "+strings.ToLower(r.Header.Get("Authorization")), "")
	}
	hs := newHarness(t, g, harnessOpts{w: 100, h: 30, token: token})
	hs.keys("4")
	if v := stripANSI(hs.view()); !strings.Contains(v, "private input") {
		t.Fatalf("scopes error not replaced:\n%s", v)
	}
	assertNoSecret(t, hs, strings.ToLower(token))
	assertNoSecret(t, hs, token)
}

func TestSavedEndpointsAndArgumentsAreRedacted(t *testing.T) {
	g := newFakeGateway(t)
	g.set(func(g *fakeGateway) {
		g.servers[2].Endpoint = "https://ops:hunter2@mcp.sentry.dev/mcp?token=qq-123#frag"
		g.servers[3].Args = []string{"--dsn", "postgres://db", "--api-key=pk-777"}
	})
	hs := newHarness(t, g, harnessOpts{w: 140, h: 40})
	openServices(t, hs, "sentry")
	if v := stripANSI(hs.view()); !strings.Contains(v, "https://mcp.sentry.dev/mcp") {
		t.Fatalf("endpoint host not shown:\n%s", v)
	}
	openServices(t, hs, "postgres")
	if v := stripANSI(hs.view()); !strings.Contains(v, "pg-mcp [redacted]") {
		t.Fatalf("command line not redacted:\n%s", v)
	}
	for _, s := range []string{"hunter2", "qq-123", "frag", "pk-777"} {
		assertNoSecret(t, hs, s)
	}
}

func TestProfileEditNeverShowsURLCredentialsAndKeepsThem(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 100, h: 30})
	hs.keys("7", "home", "e")
	pm := hs.m.modal.(*profileModal)
	if got := pm.fields[0].Value(); got != "https://api.example.com/v1" {
		t.Fatalf("Base URL field = %q", got)
	}
	// Edit only the model; the saved URL keeps its private parts.
	pm.fields[0].Blur()
	pm.focus = 1
	_ = pm.fields[1].Focus()
	hs.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("-2")})
	hs.keys("ctrl+s")
	puts := g.requestsTo(http.MethodPut, "/api/model-profiles")
	if len(puts) != 1 {
		t.Fatalf("%d saves", len(puts))
	}
	var req apitypes.SaveModelProfileRequest
	_ = json.Unmarshal([]byte(puts[0].Body), &req)
	if req.BaseURL != "https://user:pass@api.example.com/v1?key=leak" || req.Model != "claude-haiku-2" {
		t.Fatalf("saved %q %q", req.BaseURL, req.Model)
	}
	assertNoSecret(t, hs, "pass@")
	assertNoSecret(t, hs, "leak")

	// A new URL with embedded credentials is refused, as in gatewayctl.
	hs.keys("e")
	pm = hs.m.modal.(*profileModal)
	pm.fields[0].SetValue("https://x:y@api.example.com/v1")
	hs.keys("ctrl+s")
	if !strings.Contains(pm.err, "credential reference") || len(g.requestsTo(http.MethodPut, "/api/model-profiles")) != 1 {
		t.Fatalf("URL with credentials accepted: %q", pm.err)
	}
}

// ---- upstream strings cannot inject terminal sequences ----

func TestHostileEventKindAndGrantAccessAreSanitized(t *testing.T) {
	const osc52 = "\x1b]52;c;ZXZpbA==\x07"
	g := newFakeGateway(t)
	g.set(func(g *fakeGateway) {
		g.events = append([]apitypes.Event{{ID: "ev-x", Time: fixedNow.Add(-time.Minute), Kind: "evil" + osc52 + "\x1b[2J", Status: "success", Title: "t", Actor: "a"}}, g.events...)
		g.scopes.Rules[0].Grants[0].Access = "ro" + osc52
	})
	hs := newHarness(t, g, harnessOpts{w: 140, h: 40})
	hs.keys("5", "6", "home", "enter")
	hs.keys("4")
	hs.m.sc.row, hs.m.sc.col = "*", "github"
	hs.keys("1")
	hs.keys("4")
	if v := stripANSI(hs.view()); !strings.Contains(v, "unknown access") {
		t.Fatalf("unknown access value not rendered from known values:\n%s", v)
	}
	for i, f := range hs.frames {
		if strings.Contains(f, "\x1b]") || strings.Contains(f, "\x07") || strings.Contains(f, "\x1b[2J") {
			t.Fatalf("frame %d carries a terminal command: %q", i, f)
		}
	}
	if !strings.Contains(stripANSI(strings.Join(hs.frames, "\n")), "evil") {
		t.Fatal("the unknown kind is not shown at all")
	}
}

// ---- identity changes close every target-bound dialog ----

func TestIdentityChangeClosesEveryDialog(t *testing.T) {
	open := map[string]func(hs *harness){
		"credentials": func(hs *harness) { openServices(t, hs, "github"); hs.keys("c"); hs.typeText("half-secret") },
		"policy delete": func(hs *harness) {
			hs.keys("4", "p", "x")
		},
		"tool access": func(hs *harness) { openServices(t, hs, "github"); hs.keys("tab", "w") },
		"scope subset": func(hs *harness) {
			hs.keys("4")
			hs.m.sc.row, hs.m.sc.col = "*", "github"
			hs.keys("enter")
		},
		"profile": func(hs *harness) {
			hs.keys("7", "home", "e")
			pm := hs.m.modal.(*profileModal)
			pm.focus = 4
			hs.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("half-secret")})
		},
		"oauth":    func(hs *harness) { openServices(t, hs, "linear"); hs.keys("o"); hs.paste("half-secret") },
		"approval": func(hs *harness) { hs.keys("A", "a") },
	}
	for name, fn := range open {
		for _, change := range []string{"data", "instance"} {
			t.Run(name+"/"+change, func(t *testing.T) {
				g := newFakeGateway(t)
				hs := newHarness(t, g, harnessOpts{w: 140, h: 40})
				fn(hs)
				md := hs.m.modal
				if md == nil {
					t.Fatal("dialog did not open")
				}
				g.set(func(g *fakeGateway) {
					if change == "data" {
						g.health.DataIdentity = "data-2"
					} else {
						g.health.InstanceID = "inst-2"
					}
				})
				hs.advance(5 * time.Second)
				if hs.m.modal != nil {
					t.Fatalf("%T stayed open across a %s change", md, change)
				}
				switch d := md.(type) {
				case *credsModal:
					if d.inputs != nil {
						t.Fatal("credential draft not wiped")
					}
				case *profileModal:
					if d.fields[4].Value() != "" {
						t.Fatal("API key draft not wiped")
					}
				case *oauthModal:
					if d.input.Value() != "" {
						t.Fatal("callback draft not wiped")
					}
				}
			})
		}
	}
}

// ---- stale completions ----

func TestDelayedPingAfterDataIdentityResetIsDropped(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 140, h: 40})
	hs.keys("7", "home")
	_, ping := hs.m.Update(keyMsg("p"))
	if ping == nil {
		t.Fatal("ping not started")
	}
	g.set(func(g *fakeGateway) { g.health.DataIdentity = "data-2" })
	hs.run(hs.m.fetchSlot(slotHealth))
	if hs.m.md.pings == nil {
		t.Fatal("ping results map must survive the reset")
	}
	hs.run(ping) // must not panic or record a result for the old data set
	if len(hs.m.md.pings) != 0 {
		t.Fatalf("stale ping applied: %+v", hs.m.md.pings)
	}
	// The same ping can run again against the new data set.
	hs.keys("p")
	if r, ok := hs.m.md.pings["p1"]; !ok || !r.ok {
		t.Fatalf("fresh ping = %+v", hs.m.md.pings)
	}
}

func TestStaleOAuthSuccessDoesNotTestTheReplacement(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 100, h: 30})
	openServices(t, hs, "linear")
	hs.keys("o")
	hs.paste("http://127.0.0.1:43192/callback?code=X1&state=sess-1")
	_, complete := hs.m.Update(keyMsg("enter"))
	g.set(func(g *fakeGateway) { g.health.InstanceID = "inst-2" })
	hs.run(hs.m.fetchSlot(slotHealth))
	hs.run(complete)
	if n := len(g.requestsTo(http.MethodPost, "/api/servers/linear/sync")); n != 0 {
		t.Fatalf("a completion from the old instance started %d checks", n)
	}
}

// ---- approval and form acceptance ----

func TestUncertainApprovalStaysDisabledUntilReadBack(t *testing.T) {
	g := newFakeGateway(t)
	g.override["POST /api/approvals/{id}/approve"] = func(w http.ResponseWriter, _ *http.Request) {
		writeErr(w, 500, "lost", "")
	}
	g.override["GET /api/approvals/{id}"] = func(w http.ResponseWriter, _ *http.Request) {
		writeErr(w, 500, "unavailable", "")
	}
	hs := newHarness(t, g, harnessOpts{w: 100, h: 30})
	hs.keys("A", "a", "enter")
	am := hs.m.modal.(*approvalModal)
	if am.actionable(hs.m) || !am.uncertain {
		t.Fatal("an unconfirmed decision with a failed read-back must stay disabled")
	}
	hs.keys("enter")
	if n := len(g.requestsTo(http.MethodPost, "/api/approvals/apv_1/")); n != 1 {
		t.Fatalf("%d decisions posted", n)
	}
	delete(g.override, "GET /api/approvals/{id}")
	hs.send(tea.KeyMsg{Type: tea.KeyCtrlR})
	if am.uncertain || !am.actionable(hs.m) {
		t.Fatal("a successful read-back of a still-pending approval re-enables it")
	}
}

func TestRefusedWritesNeitherLockFormsNorWipeDrafts(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 100, h: 30})
	openServices(t, hs, "github")
	hs.keys("c")
	hs.typeText("keep-me")
	hs.m.busy["creds:github"] = true
	hs.keys("enter")
	cm := hs.m.modal.(*credsModal)
	if cm.saving || cm.inputs[cm.focus].Value() != "keep-me" {
		t.Fatal("a refused save locked the form or lost the draft")
	}
	delete(hs.m.busy, "creds:github")
	hs.keys("esc")

	hs.keys("A", "a")
	hs.m.busy["approval:apv_1"] = true
	hs.keys("enter")
	if am := hs.m.modal.(*approvalModal); am.submitting {
		t.Fatal("a refused decision left the dialog submitting")
	}
	delete(hs.m.busy, "approval:apv_1")
	hs.keys("esc")

	openServices(t, hs, "linear")
	hs.keys("o")
	hs.paste("http://127.0.0.1:43192/callback?code=Z&state=sess-1")
	hs.m.busy["oauth:linear"] = true
	hs.keys("enter")
	if om := hs.m.modal.(*oauthModal); om.completing || om.input.Value() == "" {
		t.Fatal("a refused completion locked the dialog or lost the paste")
	}
}

// ---- background reads and dialogs ----

func TestModalDropsInFlightListReadsAndRefreshesOnClose(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 140, h: 40})
	openServices(t, hs, "github")
	stale := hs.m.fetchSlot(slotRegistry)
	hs.keys("c")
	g.set(func(g *fakeGateway) { g.servers[0].Name = "GitHub renamed" })
	hs.send(stale())
	if hs.m.data.servers[0].Name != "GitHub" {
		t.Fatal("a list read in flight when the dialog opened changed the snapshot")
	}
	before := len(g.requestsTo(http.MethodGet, "/api/servers"))
	hs.keys("esc")
	if len(g.requestsTo(http.MethodGet, "/api/servers")) == before || hs.m.data.servers[0].Name != "GitHub renamed" {
		t.Fatal("closing the dialog did not refresh the view")
	}
}

func TestFollowCursorIsCapturedBeforeHistory(t *testing.T) {
	g := newFakeGateway(t)
	// Committed while history loads, with a timestamp older than the newest
	// displayed event.
	g.late = []apitypes.Event{{ID: "ev-late", Time: fixedNow.Add(-time.Hour), Kind: "invoke", Status: "success", Title: "late.commit"}}
	hs := newHarness(t, g, harnessOpts{w: 140, h: 40})
	if hs.m.data.cursor != "c-head" {
		t.Fatalf("cursor = %q, want the gateway's follow cursor", hs.m.data.cursor)
	}
	hs.advance(3 * time.Second)
	found := false
	for _, e := range hs.m.data.events {
		found = found || e.ID == "ev-late"
	}
	if !found {
		t.Fatal("an event committed during the history read was skipped")
	}
}

// ---- layout and input focus ----

func TestShrinkingKeepsFocusOnTheVisiblePane(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 140, h: 40})
	openServices(t, hs, "github")
	hs.keys("enter")
	hs.send(tea.WindowSizeMsg{Width: 70, Height: 30})
	if !strings.Contains(stripANSI(hs.view()), "esc back") {
		t.Fatal("the focused detail pane is hidden after shrinking")
	}
	// Back on the list, space acts on the visible service list.
	hs.keys("esc")
	if strings.Contains(stripANSI(hs.view()), "esc back") || hs.m.focus[viewServices] != 0 {
		t.Fatal("esc did not return to the list")
	}
}

func TestSizeHintSuspendsInput(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 100, h: 30})
	hs.keys("A", "a")
	hs.send(tea.WindowSizeMsg{Width: 50, Height: 12})
	hs.keys("enter", "space", "y")
	if n := len(g.requestsTo(http.MethodPost, "/api/approvals/")); n != 0 {
		t.Fatalf("an invisible approval was submitted (%d posts)", n)
	}
	_, cmd := hs.m.Update(keyMsg("q"))
	if cmd == nil {
		t.Fatal("q must still quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("q must still quit")
	}
}

// ---- clipboard ----

func TestSnippetCopyNeedsTheSelectedAgentsLoadedSnippet(t *testing.T) {
	g := newFakeGateway(t)
	g.override["GET /api/scopes/snippets"] = func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("agent") == "cursor" {
			writeErr(w, 500, "no snippet", "")
			return
		}
		writeJSON(w, 200, apitypes.ScopeSnippetResponse{Agent: r.URL.Query().Get("agent"), Snippet: "{\"hook\": \"x\x1b]0;pwn\x07\"}"})
	}
	hs := newHarness(t, g, harnessOpts{w: 140, h: 40})
	hs.keys("4", "s", "y")
	got, _ := base64.StdEncoding.DecodeString(strings.TrimSuffix(strings.TrimPrefix(hs.clipboard.String(), "\x1b]52;c;"), "\x07"))
	if string(got) != `{"hook": "x"}` {
		t.Fatalf("copied %q; want the sanitized snippet as displayed", got)
	}
	hs.clipboard.Reset()
	hs.keys("l") // cursor: fails to load
	hs.keys("y")
	if hs.clipboard.Len() != 0 {
		t.Fatal("the previous agent's snippet was copied")
	}
}

// ---- rendering does not change state ----

func TestRenderingDoesNotMoveTheInspectorScroll(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 140, h: 40})
	hs.keys("3", "home", "enter")
	hs.m.tl.scroll = 1000
	_ = hs.m.View()
	if hs.m.tl.scroll != 1000 {
		t.Fatal("View changed the stored scroll offset")
	}
	hs.keys("k")
	if hs.m.tl.scroll >= 1000 || hs.m.tl.scroll < 0 {
		t.Fatalf("navigation did not clamp: %d", hs.m.tl.scroll)
	}
}
