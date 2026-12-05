package tui

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

const sentinel = "ghp_SECRET_998877_sentinel"

func assertNoSecret(t *testing.T, hs *harness, secret string) {
	t.Helper()
	for i, f := range hs.frames {
		if strings.Contains(f, secret) {
			t.Fatalf("frame %d echoes the secret:\n%s", i, f)
		}
	}
	if strings.Contains(hs.m.status, secret) || strings.Contains(hs.m.warning, secret) {
		t.Fatal("status line leaks the secret")
	}
	if strings.Contains(hs.clipboard.String(), secret) {
		t.Fatal("the clipboard received a secret")
	}
}

func openServices(t *testing.T, hs *harness, id string) {
	t.Helper()
	hs.keys("2", "home")
	for i := 0; ; i++ {
		if r, ok := hs.m.selectedService(); ok && r.Server.ID == id {
			return
		}
		if i > 20 {
			_, ids := hs.m.serviceList()
			t.Fatalf("service %s not found in %v", id, ids)
		}
		hs.keys("j")
	}
}

func TestCredentialEntryNeverEchoesAndSavesOnlyTouchedFields(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 100, h: 30})
	openServices(t, hs, "github")
	if hs.m.bucketOf("github") != bucketAttention {
		t.Fatal("github starts in Needs attention")
	}
	hs.keys("c")
	cm, ok := hs.m.modal.(*credsModal)
	if !ok {
		t.Fatal("credentials modal did not open")
	}
	if cm.names[cm.focus] != "GITHUB_TOKEN" {
		t.Fatalf("focus %s, want the first missing credential", cm.names[cm.focus])
	}
	// A password-manager paste with a trailing newline; printable keys,
	// including q, are data here.
	hs.paste(sentinel + "\n")
	hs.keys("q")
	if hs.m.modal == nil {
		t.Fatal("q inside the masked field must not close the modal")
	}
	if !strings.Contains(hs.view(), "•••") {
		t.Fatal("masked input not shown")
	}
	hs.send(keyMsg("backspace"))
	hs.send(tea.KeyMsg{Type: tea.KeyBackspace})
	hs.keys("enter")
	if hs.m.modal != nil {
		t.Fatal("modal stays open after a successful save")
	}
	puts := g.requestsTo(http.MethodPut, "/api/servers/github/credentials")
	if len(puts) != 1 {
		t.Fatalf("%d credential PUTs", len(puts))
	}
	var body apitypes.SaveCredentialsRequest
	_ = json.Unmarshal([]byte(puts[0].Body), &body)
	if len(body.Values) != 1 || body.Values["GITHUB_TOKEN"] != sentinel {
		t.Fatalf("PUT values = %v; the untouched GITHUB_HOST must be omitted", body.Values)
	}
	for _, r := range g.requests {
		if strings.Contains(r.Body, sentinel) && !strings.HasSuffix(r.Path, "/credentials") {
			t.Fatalf("secret sent to %s %s", r.Method, r.Path)
		}
	}
	if len(g.requestsTo(http.MethodPost, "/api/servers/github/sync")) != 1 || len(g.requestsTo(http.MethodPost, "/api/setup/source")) != 0 {
		t.Fatal("Enter saves and then tests the MCP service by ID, without re-saving its definition")
	}
	if hs.m.bucketOf("github") != bucketReady || hs.m.sv.sel != "github" {
		t.Fatalf("github bucket %v selection %q; want Ready with the selection held", hs.m.bucketOf("github"), hs.m.sv.sel)
	}
	if !strings.Contains(hs.m.status, "Moved to Ready") {
		t.Fatalf("status = %q", hs.m.status)
	}
	assertNoSecret(t, hs, sentinel)
}

func TestCredentialClearIsExplicitAndErrorsAreRedacted(t *testing.T) {
	g := newFakeGateway(t)
	g.override["PUT /api/servers/{id}/credentials"] = func(w http.ResponseWriter, r *http.Request) {
		var req apitypes.SaveCredentialsRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		writeErr(w, 400, "upstream rejected token "+req.Values["GITHUB_TOKEN"], "")
	}
	hs := newHarness(t, g, harnessOpts{w: 80, h: 24})
	openServices(t, hs, "github")
	hs.keys("c")
	hs.typeText(sentinel)
	hs.keys("enter")
	cm := hs.m.modal.(*credsModal)
	if cm.err != "gateway returned HTTP 400" || cm.inputs[cm.focus].Value() != "" {
		t.Fatalf("error %q shows the gateway's message, or the draft was not wiped", cm.err)
	}
	assertNoSecret(t, hs, sentinel)
	// Ctrl+D on GITHUB_HOST sends an explicit empty value; Ctrl+S skips the test.
	delete(g.override, "PUT /api/servers/{id}/credentials")
	hs.keys("shift+tab", "ctrl+d", "ctrl+s")
	puts := g.requestsTo(http.MethodPut, "/api/servers/github/credentials")
	last := puts[len(puts)-1].Body
	if !strings.Contains(last, `"GITHUB_HOST":""`) || strings.Contains(last, "GITHUB_TOKEN") {
		t.Fatalf("clear body = %s", last)
	}
	if n := len(g.requestsTo(http.MethodPost, "/api/setup/source")) + len(g.requestsTo(http.MethodPost, "/api/servers/github/sync")); n != 0 {
		t.Fatalf("ctrl+s must not test, got %d checks", n)
	}
	// Esc wipes whatever was typed.
	hs.keys("c")
	hs.typeText("half-typed")
	cm = hs.m.modal.(*credsModal)
	hs.keys("esc")
	for _, in := range cm.inputs {
		if in.Value() != "" {
			t.Fatal("closing must wipe the draft")
		}
	}
}

func TestHeadlessOAuthTwoStepFlow(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 80, h: 24})
	hs.env["TMUX"] = "/tmp/tmux-1/default,1,0"
	openServices(t, hs, "linear")
	hs.keys("o")
	om, ok := hs.m.modal.(*oauthModal)
	if !ok || om.start.SessionID != "sess-1" {
		t.Fatal("OAuth start did not run")
	}
	authURL := om.start.AuthorizationURL
	// The full URL is on screen, wrapped inside the modal, at 80 columns.
	box := stripANSI(strings.Join(om.View(hs.m, 60, 21), ""))
	if flat := strings.NewReplacer("│", "", " ", "").Replace(box); !strings.Contains(flat, authURL) {
		t.Fatalf("authorization URL not displayed in full:\n%s", box)
	}
	hs.keys("u")
	if !strings.Contains(stripANSI(hs.view()), authURL[:70]) {
		t.Fatal("u should show the URL borderless at full width")
	}
	hs.keys("esc")
	hs.keys("y")
	clip := hs.clipboard.String()
	if !strings.HasPrefix(clip, "\x1bPtmux;\x1b\x1b]52;c;") || !strings.Contains(clip, base64.StdEncoding.EncodeToString([]byte(authURL))) {
		t.Fatalf("OSC 52 copy = %q", clip)
	}
	// Paste the callback; the code never appears on screen.
	callback := "http://127.0.0.1:43192/callback?code=SECRETCODE123&state=sess-1"
	hs.paste(callback)
	hs.keys("enter")
	if hs.m.modal != nil {
		t.Fatalf("modal open after completion: %q", hs.m.modal.(*oauthModal).err)
	}
	completes := g.requestsTo(http.MethodPost, "/api/servers/linear/oauth/complete")
	if len(completes) != 1 || !strings.Contains(completes[0].Body, `"session_id":"sess-1"`) || !strings.Contains(completes[0].Body, "SECRETCODE123") {
		t.Fatalf("complete requests = %+v", completes)
	}
	if len(g.requestsTo(http.MethodPost, "/api/servers/linear/sync")) != 1 || len(g.requestsTo(http.MethodPost, "/api/setup/source")) != 0 {
		t.Fatal("a successful login is verified by syncing the saved service")
	}
	if hs.m.bucketOf("linear") != bucketReady {
		t.Fatalf("linear is %v after login", hs.m.bucketOf("linear"))
	}
	assertNoSecret(t, hs, "SECRETCODE123")
}

func TestHeadlessOAuthForwardedCallbackAndExpiry(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 100, h: 30})
	openServices(t, hs, "linear")
	hs.keys("o")
	// The browser reached the gateway through ssh -L: the 2 s poll notices.
	g.set(func(g *fakeGateway) {
		c := g.creds["linear"]
		c.OAuth = &apitypes.OAuthStatus{Enabled: true, Authorized: true}
		g.creds["linear"] = c
	})
	hs.advance(time.Second)
	if hs.m.modal == nil {
		t.Fatal("polled too early")
	}
	hs.advance(time.Second)
	if hs.m.modal != nil {
		t.Fatal("authorized credential status should finish the login")
	}
	if len(g.requestsTo(http.MethodPost, "/api/servers/linear/oauth/complete")) != 0 {
		t.Fatal("no paste was needed")
	}

	// Expiry disables completion.
	g.set(func(g *fakeGateway) {
		g.creds["linear"] = apitypes.ServerCredentials{OAuth: &apitypes.OAuthStatus{Enabled: true}}
	})
	hs.keys("o")
	hs.advance(6 * time.Minute)
	hs.paste("http://127.0.0.1:43192/callback?code=X&state=sess-2")
	hs.keys("enter")
	om := hs.m.modal.(*oauthModal)
	if !strings.Contains(om.err, "expired") || !strings.Contains(stripANSI(hs.view()), "expired") {
		t.Fatalf("expiry not reported: %q", om.err)
	}
	if len(g.requestsTo(http.MethodPost, "/api/servers/linear/oauth/complete")) != 0 {
		t.Fatal("an expired session must not be completed")
	}
	hs.keys("s")
	if hs.m.modal.(*oauthModal).start.SessionID != "sess-3" {
		t.Fatal("s starts a new session")
	}
}

func TestApprovalSingleSubmitTTLAndConflict(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 100, h: 30})
	hs.keys("A")
	if hs.m.view != viewAudit || hs.m.au.appSel != "apv_1" {
		t.Fatal("A jumps to the newest pending approval in Audit")
	}
	hs.keys("a")
	am := hs.m.modal.(*approvalModal)
	hs.typeText("ship it")
	// Two Enters before the first response: one POST.
	_, c1 := hs.m.Update(keyMsg("enter"))
	_, c2 := hs.m.Update(keyMsg("enter"))
	if c2 != nil {
		t.Fatal("a second Enter while submitting must do nothing")
	}
	hs.run(c1)
	posts := g.requestsTo(http.MethodPost, "/api/approvals/apv_1/")
	if len(posts) != 1 || !strings.Contains(posts[0].Body, "ship it") {
		t.Fatalf("approve posts = %+v", posts)
	}
	if hs.m.modal != nil || am.approval.ID != "apv_1" {
		t.Fatal("modal should close after approval")
	}
	if hs.m.pendingCount() != 0 {
		t.Fatal("queue and badge refresh after the decision")
	}

	// TTL runs out while the note is being written.
	g.set(func(g *fakeGateway) {
		g.approvals = append(g.approvals, apitypes.Approval{ID: "apv_2", Status: "pending", ServiceID: "gh", Action: "pr.merge", ReadOnly: false,
			CreatedAt: fixedNow.Format(time.RFC3339Nano), PendingExpiresAt: fixedNow.Add(90 * time.Second).Format(time.RFC3339Nano)})
	})
	hs.keys("r")
	hs.keys("A", "d")
	if _, ok := hs.m.modal.(*approvalModal); !ok {
		t.Fatal("deny modal did not open")
	}
	hs.advance(91 * time.Second)
	hs.keys("enter")
	if len(g.requestsTo(http.MethodPost, "/api/approvals/apv_2/")) != 0 {
		t.Fatal("an expired approval must not be submitted")
	}
	if !strings.Contains(stripANSI(hs.view()), "Expired") {
		t.Fatal("expiry not shown in the modal")
	}
	hs.keys("esc")

	// Another admin decides first: reconcile from the authoritative record.
	g.set(func(g *fakeGateway) {
		g.approvals = append(g.approvals, apitypes.Approval{ID: "apv_3", Status: "pending", ServiceID: "gh", Action: "pr.merge",
			CreatedAt: fixedNow.Add(time.Hour).Format(time.RFC3339Nano), PendingExpiresAt: fixedNow.Add(2 * time.Hour).Format(time.RFC3339Nano)})
	})
	hs.keys("r", "A", "a")
	g.set(func(g *fakeGateway) {
		g.approvals[2].Status, g.approvals[2].DecidedBy = "denied", "other-admin"
	})
	hs.keys("enter")
	am = hs.m.modal.(*approvalModal)
	if am.approval.Status != "denied" || len(g.requestsTo(http.MethodGet, "/api/approvals/apv_3")) != 1 {
		t.Fatalf("not reconciled: %+v", am.approval)
	}
	if v := stripANSI(hs.view()); !strings.Contains(v, "denied (by other-admin)") || !strings.Contains(v, "(disabled)") {
		t.Fatalf("reconciled state not shown:\n%s", v)
	}
}

func TestScopeCopyOnFirstEditAndExplicitEmptyRule(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 140, h: 40})
	hs.keys("4")
	// mcp-gateway inherits *; grant Linear.
	hs.m.sc.row, hs.m.sc.col = "repo-1", "linear"
	hs.keys("space")
	puts := g.requestsTo(http.MethodPut, "/api/scopes/rules")
	if len(puts) != 1 {
		t.Fatalf("%d rule saves", len(puts))
	}
	var rule apitypes.ScopeRule
	_ = json.Unmarshal([]byte(puts[0].Body), &rule)
	if rule.RepoKey != "repo-1" || len(rule.Grants) != 3 {
		t.Fatalf("rule = %+v; want the * grants copied plus linear", rule)
	}
	sentry, _ := findGrant(rule.Grants, "sentry")
	linear, _ := findGrant(rule.Grants, "linear")
	if sentry.Access != "rw" || len(sentry.ToolIDs) != 1 || linear.Access != "ro" {
		t.Fatalf("copied grants lost access or tool_ids: %+v", rule.Grants)
	}
	// payments has one explicit grant; removing it saves an empty rule.
	hs.m.sc.row, hs.m.sc.col = "repo-2", "gh"
	hs.keys("space")
	puts = g.requestsTo(http.MethodPut, "/api/scopes/rules")
	if body := puts[len(puts)-1].Body; !strings.Contains(body, `"repo_key":"repo-2"`) || !strings.Contains(body, `"grants":[]`) {
		t.Fatalf("last removal body = %s", body)
	}
	// w flips access and keeps the subset.
	hs.m.sc.row, hs.m.sc.col = "*", "sentry"
	hs.keys("w")
	puts = g.requestsTo(http.MethodPut, "/api/scopes/rules")
	_ = json.Unmarshal([]byte(puts[len(puts)-1].Body), &rule)
	if g, _ := findGrant(rule.Grants, "sentry"); g.Access != "ro" || len(g.ToolIDs) != 1 {
		t.Fatalf("flip = %+v", g)
	}
	// Enforce off asks first.
	hs.keys("e")
	if _, ok := hs.m.modal.(*confirmModal); !ok {
		t.Fatal("turning enforce off must be confirmed")
	}
	hs.keys("y")
	if g.scopes.Enforce {
		t.Fatal("enforce not turned off")
	}
	// Bind the observed repository.
	hs.keys("b")
	if reqs := g.requestsTo(http.MethodPut, "/api/scopes/repositories"); len(reqs) != 1 || !strings.Contains(reqs[0].Body, "/home/u/scratch/.git") {
		t.Fatalf("bind = %+v", reqs)
	}
}

func TestStaleResponsesAreDroppedAndRestartInvalidatesSessions(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 100, h: 30})
	// Two reads of the same slot: the older answer arrives last and loses.
	old := hs.m.fetchSlot(slotApprovals)
	g.set(func(g *fakeGateway) { g.approvals = nil })
	newer := hs.m.fetchSlot(slotApprovals)
	newMsg := newer()
	g.set(func(g *fakeGateway) {
		g.approvals = []apitypes.Approval{{ID: "zombie", Status: "pending", PendingExpiresAt: fixedNow.Add(time.Hour).Format(time.RFC3339Nano)}}
	})
	oldMsg := old()
	hs.send(newMsg)
	hs.send(oldMsg)
	if hs.m.pendingCount() != 0 {
		t.Fatal("an out-of-order response repainted the inbox")
	}

	// A restart behind the same URL drops the OAuth session and in-flight reads.
	openServices(t, hs, "linear")
	hs.keys("o")
	stale := hs.m.fetchSlot(slotRegistry)
	g.set(func(g *fakeGateway) { g.health.InstanceID = "inst-2" })
	hs.advance(5 * time.Second)
	if hs.m.modal != nil {
		t.Fatal("the OAuth session of the old instance must be discarded")
	}
	if !strings.Contains(hs.m.warning, "restarted") || !strings.Contains(hs.m.warning, "memory") {
		t.Fatalf("warning = %q", hs.m.warning)
	}
	servers := len(hs.m.data.servers)
	g.set(func(g *fakeGateway) { g.servers = g.servers[:1] })
	hs.send(stale())
	if len(hs.m.data.servers) != servers {
		t.Fatal("a response from before the restart was applied")
	}
}

func TestDisconnectKeepsSnapshotAndPausesWrites(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 100, h: 30})
	openServices(t, hs, "github")
	g.set(func(g *fakeGateway) { g.down = true })
	hs.advance(5 * time.Second)
	if !hs.m.conn.down || !strings.Contains(stripANSI(hs.view()), "Disconnected") {
		t.Fatal("disconnect banner missing")
	}
	if len(hs.m.data.servers) == 0 {
		t.Fatal("last snapshot must stay readable")
	}
	patches := len(g.requestsTo(http.MethodPatch, "/api/servers/"))
	hs.keys("space")
	if len(g.requestsTo(http.MethodPatch, "/api/servers/")) != patches || !strings.Contains(hs.m.status, "paused") {
		t.Fatal("writes must pause while disconnected")
	}
	// Backoff: 1 s, then 2 s.
	hs.advance(time.Second)
	if hs.m.conn.failures != 1 {
		t.Fatalf("failures = %d", hs.m.conn.failures)
	}
	g.set(func(g *fakeGateway) { g.down = false })
	hs.advance(2 * time.Second)
	if hs.m.conn.down || !strings.Contains(hs.m.status, "Reconnected") {
		t.Fatal("did not reconnect")
	}
}

func TestTracesAuditJumpRestoresFilters(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 140, h: 40})
	// Audit filtered to Deny hides the held merge.
	hs.keys("6", "[")
	if hs.m.au.decision != 3 {
		t.Fatal("decision filter")
	}
	hs.keys("5")
	hs.m.tr.sel = "turn-1/r1"
	hs.keys("tab")
	for hs.m.tr.row != "r4" {
		before := hs.m.tr.row
		hs.keys("j")
		if hs.m.tr.row == before {
			t.Fatal("merge row not reachable")
		}
	}
	if !strings.Contains(stripANSI(hs.view()), "Held for human approval") {
		t.Fatal("step inspector should explain the hold")
	}
	hs.keys("a")
	if _, ok := hs.m.modal.(*approvalModal); !ok {
		t.Fatal("a on a held step opens the decision")
	}
	hs.keys("esc", "e")
	if hs.m.view != viewAudit || hs.m.au.sel != "ev-4" || hs.m.au.decision != 0 {
		t.Fatalf("jump: view %d sel %s decision %d", hs.m.view, hs.m.au.sel, hs.m.au.decision)
	}
	if ev, ok := hs.m.selectedEvent(); !ok || ev.ID != "ev-4" {
		t.Fatal("jumped event not selected")
	}
	hs.keys("esc")
	if hs.m.view != viewTraces || hs.m.au.decision != 3 || hs.m.tr.row != "r4" {
		t.Fatalf("esc: view %d decision %d row %s", hs.m.view, hs.m.au.decision, hs.m.tr.row)
	}
	// Reverse: Audit event → its turn, selecting the request.
	hs.keys("6", "]")
	hs.m.au.zone, hs.m.au.sel = 1, "ev-3"
	hs.keys("t")
	if hs.m.view != viewTraces || hs.m.tr.sel != "turn-1/r1" || hs.m.tr.row != "r3" {
		t.Fatalf("t: view %d turn %s row %s", hs.m.view, hs.m.tr.sel, hs.m.tr.row)
	}
	hs.keys("esc")
	if hs.m.view != viewAudit {
		t.Fatal("esc returns to Audit")
	}
	// An event with no turn ID says why t does nothing.
	hs.m.au.sel = "ev-8"
	hs.keys("t")
	if hs.m.view != viewAudit || !strings.Contains(hs.m.status, "no turn ID") {
		t.Fatal("t without a turn ID")
	}
}

func TestToolGovernanceUsesSingleFieldPatches(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 120, h: 30})
	hs.keys("3")
	hs.m.tl.sel = "github.merge_pull_request"
	hs.keys("space")
	patches := g.requestsTo(http.MethodPatch, "/api/tools/github.merge_pull_request")
	if len(patches) != 1 || strings.TrimSpace(patches[0].Body) != `{"enabled":true}` {
		t.Fatalf("patch = %+v", patches)
	}
	hs.keys("w")
	if _, ok := hs.m.modal.(*confirmModal); !ok {
		t.Fatal("RO/RW asks first")
	}
	hs.keys("y")
	patches = g.requestsTo(http.MethodPatch, "/api/tools/github.merge_pull_request")
	if strings.TrimSpace(patches[1].Body) != `{"read_only":true}` {
		t.Fatalf("patch = %s", patches[1].Body)
	}
	hs.m.tl.sel = "gh.pr.merge"
	hs.keys("w")
	if hs.m.modal != nil || !strings.Contains(hs.m.status, "fixed") {
		t.Fatal("controlled CLI tools keep their access class")
	}
	hs.keys("]")
	// merge_pull_request is RO now; gh.pr.merge is the one writable tool.
	if tools, _ := hs.m.toolList(); len(tools) != 1 || tools[0].ID != "gh.pr.merge" {
		t.Fatalf("writable filter shows %d tools", len(tools))
	}
}

func TestModelPingIsKeyedByProfile(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 120, h: 30})
	hs.keys("7")
	// Start a ping for p1, move to p2 before it answers.
	_, ping := hs.m.Update(keyMsg("p"))
	hs.keys("j")
	hs.run(ping)
	if r := hs.m.md.pings["p1"]; !r.ok || r.ms != 214 {
		t.Fatalf("p1 ping = %+v", r)
	}
	if _, ok := hs.m.md.pings["p2"]; ok {
		t.Fatal("a late answer for p1 landed on p2")
	}
	if g.profiles.ActiveID != "p1" {
		t.Fatal("ping must not activate")
	}
	hs.keys("enter")
	if g.profiles.ActiveID != "p2" || hs.m.data.profiles.ActiveID != "p2" {
		t.Fatal("enter activates the selected profile")
	}
	if strings.Contains(hs.view(), "leak") || strings.Contains(hs.view(), "user:pass") {
		t.Fatal("endpoint userinfo or query shown")
	}
}

func TestEscNeverQuitsAndCtrlCDoes(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 100, h: 30})
	for _, k := range []string{"esc", "esc", "esc"} {
		if _, cmd := hs.m.Update(keyMsg(k)); cmd != nil {
			if _, quit := cmd().(tea.QuitMsg); quit {
				t.Fatal("esc quit")
			}
		}
	}
	hs.keys("2", "c")
	_, cmd := hs.m.Update(keyMsg("ctrl+c"))
	if _, quit := cmd().(tea.QuitMsg); !quit {
		t.Fatal("ctrl+c must quit from inside a modal")
	}
	hs.keys("esc", "/")
	hs.typeText("q")
	if !hs.m.filtering || hs.m.filters[viewServices] != "q" {
		t.Fatal("q is data inside the filter")
	}
	hs.keys("esc")
	if hs.m.filtering || hs.m.filters[viewServices] != "" {
		t.Fatal("esc restores the previous filter")
	}
}

func TestTraceRefreshPinsAuditJumpAndRestoredSelection(t *testing.T) {
	g := newFakeGateway(t)
	hs := newHarness(t, g, harnessOpts{w: 140, h: 40})
	hs.keys("6")
	m := hs.m
	m.filters[viewTraces] = "GH.PR.MERGE"
	if tasks, _ := m.tasks(); len(tasks) != 1 || tasks[0].ID != "turn-1/r1" {
		t.Fatalf("filter by request title returned %v", taskIDs(tasks))
	}
	// The saved cursor is on a child of the invoke. Audit opens the schema row.
	m.tr.sel, m.tr.row = "turn-1/r1", "s5"
	m.au.zone, m.au.sel = 1, "ev-2"
	hs.keys("t")
	if m.view != viewTraces || m.tr.row != "r2" {
		t.Fatalf("audit jump selected view %d row %q", m.view, m.tr.row)
	}

	earlier := tracedEvent("earlier", "discover", "first search", "no_match", "turn-1", "rd", fixedNow.Add(-24*time.Hour), time.Second)
	m.setEvents(append([]apitypes.Event{earlier}, m.data.events...))
	if m.tr.sel != "turn-1/rd" || m.tr.row != "r2" {
		t.Fatalf("refresh selected task %q row %q", m.tr.sel, m.tr.row)
	}
	hs.keys("esc")
	if m.view != viewAudit || m.filters[viewTraces] != "GH.PR.MERGE" || m.tr.sel != "turn-1/rd" || m.tr.row != "s5" {
		t.Fatalf("restored view %d filter %q task %q row %q", m.view, m.filters[viewTraces], m.tr.sel, m.tr.row)
	}
}

func TestAuditJumpOutsideTraceWindowStaysInAudit(t *testing.T) {
	hs := newHarness(t, newFakeGateway(t), harnessOpts{w: 140, h: 40})
	hs.keys("6")
	m := hs.m
	old := tracedEvent("old", "invoke", "gh.pr.view", "success", "turn-1", "old-root", fixedNow.Add(-24*time.Hour), time.Second)
	m.au.extra = map[string]apitypes.Event{old.ID: old}
	m.au.zone, m.au.sel = 1, old.ID
	m.filters[viewTraces], m.tr.sel, m.tr.row = "merge", "turn-1/r1", "r4"
	hs.keys("t")
	if m.view != viewAudit || m.jump != nil || m.au.sel != old.ID || m.filters[viewTraces] != "merge" || m.tr.sel != "turn-1/r1" || m.tr.row != "r4" || !strings.Contains(m.status, "outside the loaded traces") {
		t.Fatalf("missing trace selected view %d task %q row %q, message %q", m.view, m.tr.sel, m.tr.row, m.status)
	}
}
