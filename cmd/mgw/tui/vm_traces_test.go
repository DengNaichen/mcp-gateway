package tui

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"gatewaylab/internal/apitypes"
)

func tracedEvent(id, kind, title, status, group, rootID string, start time.Time, dur time.Duration, steps ...traceSpan) apitypes.Event {
	return apitypes.Event{ID: id, Kind: kind, Title: title, Status: status, Time: start.Add(dur), Detail: traceDetail(group, rootID, start, dur, steps, nil)}
}

func TestBuildTraceTurnsGroupsByTurnAndCountsUngrouped(t *testing.T) {
	g := newFakeGateway(t)
	turns, ungrouped := buildTraceTurns(g.events)
	if len(turns) != 2 || ungrouped != 1 {
		t.Fatalf("turns=%d ungrouped=%d, want 2 and 1", len(turns), ungrouped)
	}
	if turns[0].ID != "turn-2" || turns[0].State != turnFailed {
		t.Fatalf("newest turn = %+v, want turn-2 failed", turns[0].ID)
	}
	t1 := turns[1]
	if t1.Title != "PR #48 diff and merge" || t1.Discover != 1 || t1.Schema != 1 || t1.Invoke != 2 {
		t.Fatalf("turn-1 = %q d%d s%d i%d", t1.Title, t1.Discover, t1.Schema, t1.Invoke)
	}
	if t1.State != turnDone || t1.FirstSuccess.Sub(t1.Start) != 8*time.Second+648*time.Millisecond {
		t.Fatalf("turn-1 state %s first success %v", t1.State, t1.FirstSuccess.Sub(t1.Start))
	}
	// A pending execute without a later success holds the turn.
	only := tracedEvent("p", "invoke", "gh.pr.merge", "pending", "turn-p", "rp", fixedNow, time.Millisecond)
	turns, _ = buildTraceTurns([]apitypes.Event{only})
	if turns[0].State != turnPending {
		t.Fatalf("state = %s, want pending", turns[0].State)
	}
	// Malformed traces stay out of the waterfall.
	bad := apitypes.Event{ID: "x", Kind: "invoke", Detail: json.RawMessage(`{"trace":{"root":{"span_id":""}}}`)}
	if turns, ungrouped := buildTraceTurns([]apitypes.Event{bad}); len(turns) != 0 || ungrouped != 0 {
		t.Fatal("an event without a valid root span must not form a turn")
	}
}

func TestHeldInvokeShowsNoUpstreamCall(t *testing.T) {
	g := newFakeGateway(t)
	turns, _ := buildTraceTurns(g.events)
	for _, req := range turns[1].Requests {
		if req.Event.ID != "ev-4" {
			continue
		}
		if _, sent := req.upstream(); sent {
			t.Fatal("a held execute must have no upstream.call span")
		}
		if res, _ := traceResult(req); !strings.Contains(res, "not sent upstream") {
			t.Fatalf("result = %q", res)
		}
		return
	}
	t.Fatal("ev-4 not found")
}

func TestParallelRootsUnionBeforeGaps(t *testing.T) {
	t0 := fixedNow
	// Two overlapping requests (0–1s and 0.5–1.5s), then one after a gap.
	evs := []apitypes.Event{
		tracedEvent("a", "discover", "find", "success", "g", "ra", t0, time.Second),
		tracedEvent("b", "schema", "x", "success", "g", "rb", t0.Add(500*time.Millisecond), time.Second),
		tracedEvent("c", "invoke", "x", "success", "g", "rc", t0.Add(1500*time.Millisecond+10*time.Second), time.Second),
	}
	turns, _ := buildTraceTurns(evs)
	turn := turns[0]
	cov := coveredIntervals(turn)
	if len(cov) != 2 || cov[0].end.Sub(cov[0].start) != 1500*time.Millisecond {
		t.Fatalf("covered = %+v, want the overlap merged into 1.5s", cov)
	}
	rows := traceRows(turn, map[string]bool{})
	var gaps []traceRow
	for _, r := range rows {
		if r.gap {
			gaps = append(gaps, r)
		}
	}
	if len(gaps) != 1 || gaps[0].end.Sub(gaps[0].start) != 10*time.Second {
		t.Fatalf("gaps = %d, want one 10s gap and no phantom gap between the overlapping requests", len(gaps))
	}
	// Compression caps the gap at 30% of covered gateway time (2.5s → 750ms).
	sc := newTraceScale(turn, true)
	if !sc.compressed || sc.shown != 2500*time.Millisecond+750*time.Millisecond {
		t.Fatalf("shown = %v, want 3.25s", sc.shown)
	}
	if p := sc.pos(gaps[0].end); p < 0.69 || p > 0.70 {
		t.Fatalf("gap end at %.3f, want (1.5+0.75)/3.25 ≈ 0.692", p)
	}
	if sc.pos(turn.End) != 1 || sc.pos(turn.Start) != 0 {
		t.Fatal("endpoints must map to 0 and 1")
	}
	// Linear axis keeps real time.
	lin := newTraceScale(turn, false)
	if lin.compressed || lin.shown != turn.End.Sub(turn.Start) {
		t.Fatal("linear scale must not compress")
	}
	// Collapsing a request removes only its child rows.
	evs[0] = tracedEvent("a", "discover", "find", "success", "g", "ra", t0, time.Second, span("k1", "routing.bm25", t0, time.Millisecond, nil))
	turns, _ = buildTraceTurns(evs)
	open, closed := traceRows(turns[0], map[string]bool{}), traceRows(turns[0], map[string]bool{"ra": true})
	if len(open)-len(closed) != 1 {
		t.Fatalf("collapse removed %d rows, want 1", len(open)-len(closed))
	}
}

func TestGapThresholdBoundary(t *testing.T) {
	for _, tc := range []struct {
		gap  time.Duration
		want int
	}{{299 * time.Millisecond, 0}, {300 * time.Millisecond, 1}} {
		t0 := fixedNow
		evs := []apitypes.Event{
			tracedEvent("a", "discover", "x", "success", "g", "ra", t0, 100*time.Millisecond),
			tracedEvent("b", "invoke", "x", "success", "g", "rb", t0.Add(100*time.Millisecond+tc.gap), 100*time.Millisecond),
		}
		turns, _ := buildTraceTurns(evs)
		if got := len(turnGaps(turns[0])); got != tc.want {
			t.Fatalf("gap %v: %d gaps, want %d", tc.gap, got, tc.want)
		}
	}
}

func TestShortGapIsNotCompressedAndSubCellSpansGetOneCell(t *testing.T) {
	t0 := fixedNow
	evs := []apitypes.Event{
		tracedEvent("a", "discover", "x", "success", "g", "ra", t0, 10*time.Second),
		tracedEvent("b", "invoke", "x", "success", "g", "rb", t0.Add(10*time.Second+time.Second), time.Millisecond),
	}
	turns, _ := buildTraceTurns(evs)
	sc := newTraceScale(turns[0], true)
	if sc.compressed {
		t.Fatal("a 1s gap is below 30% of 10s covered time and keeps its duration")
	}
	r := turns[0].Requests[1].Trace.Root
	if a, b := sc.cols(r.Start, r.End, 40); b-a != 1 {
		t.Fatalf("sub-cell span drew %d cells", b-a)
	}
}
