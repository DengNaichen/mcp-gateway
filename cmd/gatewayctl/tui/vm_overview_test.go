package tui

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"gatewaylab/internal/apitypes"
)

func TestComputeKPIs(t *testing.T) {
	g := newFakeGateway(t)
	b := triage(g.servers, g.tools, apitypes.SetupStatus{SourceChecks: g.checks}, g.creds, invokeRecords(g.events))
	k := computeKPIs(g.pulse, g.events, b)
	wantReq, wantErr := 0, 0
	for _, p := range g.pulse {
		wantReq += p.Total
		wantErr += p.Error
	}
	if k.Requests != wantReq || k.Errors != wantErr || !k.PulseAvailable {
		t.Fatalf("requests %d/%d errors %d/%d", k.Requests, wantReq, k.Errors, wantErr)
	}
	if k.DiscoverTotal != 2 || k.DiscoverHits != 2 || k.DiscoverP50 != 412 {
		t.Fatalf("discovery %d/%d p50 %d", k.DiscoverHits, k.DiscoverTotal, k.DiscoverP50)
	}
	// Non-demo, non-disabled: github, linear, sentry, postgres, gh. Only gh is ready.
	if k.Total != 5 || k.ReadyServices != 1 || k.Checking {
		t.Fatalf("ready %d/%d checking %v", k.ReadyServices, k.Total, k.Checking)
	}
	// Without credential status the count is provisional.
	k = computeKPIs(nil, nil, triage(g.servers, g.tools, apitypes.SetupStatus{SourceChecks: g.checks}, nil, nil))
	if !k.Checking || k.PulseAvailable {
		t.Fatal("missing credential status must mark readiness as checking and an empty pulse as unavailable")
	}
}

func TestSparkline(t *testing.T) {
	var pulse []apitypes.PulseBucket
	for i := 0; i < 48; i++ {
		pulse = append(pulse, apitypes.PulseBucket{Start: fixedNow.Add(time.Duration(i) * 15 * time.Minute), Total: i % 8, Error: map[bool]int{true: 2}[i == 5]})
	}
	pulse[7].Total = 80
	bars, errs := sparkline(pulse, 48)
	if utf8.RuneCountInString(bars) != 48 || utf8.RuneCountInString(errs) != 48 {
		t.Fatalf("want one mark per bucket, got %d", utf8.RuneCountInString(bars))
	}
	r := []rune(bars)
	if r[0] != '·' || r[7] != '█' || r[1] != '▁' {
		t.Fatalf("bars = %q", bars)
	}
	if []rune(errs)[5] != '!' || strings.Count(errs, "!") != 1 {
		t.Fatalf("errs = %q", errs)
	}
	if half, _ := sparkline(pulse, 24); utf8.RuneCountInString(half) != 24 {
		t.Fatalf("narrow sparkline has %d marks", utf8.RuneCountInString(half))
	}
	if empty, _ := sparkline(nil, 48); empty != strings.Repeat("-", 48) {
		t.Fatalf("unavailable pulse = %q", empty)
	}
}

func TestApprovalTTLAndOrdering(t *testing.T) {
	now := fixedNow
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339Nano) }
	if got, exp := ttlLabel(at(27*time.Minute+42*time.Second), now); got != "27m 42s left" || exp {
		t.Fatalf("ttl = %q", got)
	}
	if got, exp := ttlLabel(at(0), now); got != "expired" || !exp {
		t.Fatalf("at the deadline: %q %v", got, exp)
	}
	if got, _ := ttlLabel("", now); got != "verify status" {
		t.Fatalf("unknown expiry = %q", got)
	}
	list := []apitypes.Approval{
		{ID: "late", Status: "pending", PendingExpiresAt: at(time.Hour), CreatedAt: at(-time.Minute)},
		{ID: "done", Status: "approved", PendingExpiresAt: at(time.Second)},
		{ID: "unknown", Status: "pending", CreatedAt: at(-time.Hour)},
		{ID: "soon", Status: "pending", PendingExpiresAt: at(time.Minute), CreatedAt: at(-2 * time.Minute)},
	}
	got := pendingApprovals(list)
	if len(got) != 3 || got[0].ID != "soon" || got[1].ID != "late" || got[2].ID != "unknown" {
		t.Fatalf("order = %v", approvalIDs(got))
	}
	if n, _ := newestPending(list); n.ID != "late" {
		t.Fatalf("newest = %s", n.ID)
	}
}

func TestHandshakesAreHiddenFromTheLedger(t *testing.T) {
	if !isHandshake(apitypes.Event{Kind: "agent", Title: "initialize"}) || !isHandshake(apitypes.Event{Kind: "mcp", Title: "tools/list"}) {
		t.Fatal("transport handshakes must be recognized")
	}
	if isHandshake(apitypes.Event{Kind: "invoke", Title: "initialize"}) {
		t.Fatal("a tool call is never a handshake")
	}
}
