package tui

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func tracedEvent(id, kind, title, status, group, rootID string, start time.Time, dur time.Duration, steps ...traceSpan) apitypes.Event {
	return apitypes.Event{ID: id, Kind: kind, Title: title, Status: status, Time: start.Add(dur), Detail: traceDetail(group, rootID, start, dur, steps, nil)}
}

func TestBuildTraceTurnsGroupsByTurnAndCountsUngrouped(t *testing.T) {
	g := newFakeGateway(t)
	tasks, ungrouped := buildTraceTasks(g.events)
	if len(tasks) != 2 || ungrouped != 1 {
		t.Fatalf("turns=%d ungrouped=%d, want 2 and 1", len(tasks), ungrouped)
	}
	if tasks[0].ID != "turn-2/r5" || tasks[0].State != taskFailed {
		t.Fatalf("newest turn = %+v, want turn-2 failed", tasks[0].ID)
	}
	t1 := tasks[1]
	if t1.Title != "PR #48 diff and merge" || t1.Discover != 1 || t1.Schema != 1 || t1.Invoke != 2 {
		t.Fatalf("turn-1 = %q d%d s%d i%d", t1.Title, t1.Discover, t1.Schema, t1.Invoke)
	}
	if t1.State != taskDone || t1.FirstSuccess.Sub(t1.Start) != 8*time.Second+648*time.Millisecond {
		t.Fatalf("turn-1 state %s first success %v", t1.State, t1.FirstSuccess.Sub(t1.Start))
	}
	// A pending execute without a later success holds the turn.
	only := tracedEvent("p", "invoke", "gh.pr.merge", "pending", "turn-p", "rp", fixedNow, time.Millisecond)
	tasks, _ = buildTraceTasks([]apitypes.Event{only})
	if tasks[0].State != taskPending {
		t.Fatalf("state = %s, want pending", tasks[0].State)
	}
	// Malformed traces stay out of the waterfall.
	bad := apitypes.Event{ID: "x", Kind: "invoke", Detail: json.RawMessage(`{"trace":{"root":{"span_id":""}}}`)}
	if tasks, ungrouped := buildTraceTasks([]apitypes.Event{bad}); len(tasks) != 0 || ungrouped != 0 {
		t.Fatal("an event without a valid root span must not form a turn")
	}
}

func TestHeldInvokeShowsNoUpstreamCall(t *testing.T) {
	g := newFakeGateway(t)
	tasks, _ := buildTraceTasks(g.events)
	for _, req := range tasks[1].Requests {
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
	tasks, _ := buildTraceTasks(evs)
	task := tasks[0]
	cov := coveredIntervals(task)
	if len(cov) != 2 || cov[0].end.Sub(cov[0].start) != 1500*time.Millisecond {
		t.Fatalf("covered = %+v, want the overlap merged into 1.5s", cov)
	}
	rows := traceRows(task, map[string]bool{})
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
	sc := newTraceScale(task, true)
	if !sc.compressed || sc.shown != 2500*time.Millisecond+750*time.Millisecond {
		t.Fatalf("shown = %v, want 3.25s", sc.shown)
	}
	if p := sc.pos(gaps[0].end); p < 0.69 || p > 0.70 {
		t.Fatalf("gap end at %.3f, want (1.5+0.75)/3.25 ≈ 0.692", p)
	}
	if sc.pos(task.End) != 1 || sc.pos(task.Start) != 0 {
		t.Fatal("endpoints must map to 0 and 1")
	}
	// Linear axis keeps real time.
	lin := newTraceScale(task, false)
	if lin.compressed || lin.shown != task.End.Sub(task.Start) {
		t.Fatal("linear scale must not compress")
	}
	// Collapsing a request removes only its child rows.
	evs[0] = tracedEvent("a", "discover", "find", "success", "g", "ra", t0, time.Second, span("k1", "routing.bm25", t0, time.Millisecond, nil))
	tasks, _ = buildTraceTasks(evs)
	open, closed := traceRows(tasks[0], map[string]bool{}), traceRows(tasks[0], map[string]bool{"ra": true})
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
		tasks, _ := buildTraceTasks(evs)
		if got := len(taskGaps(tasks[0])); got != tc.want {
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
	tasks, _ := buildTraceTasks(evs)
	sc := newTraceScale(tasks[0], true)
	if sc.compressed {
		t.Fatal("a 1s gap is below 30% of 10s covered time and keeps its duration")
	}
	r := tasks[0].Requests[1].Trace.Root
	if a, b := sc.cols(r.Start, r.End, 40); b-a != 1 {
		t.Fatalf("sub-cell span drew %d cells", b-a)
	}
}

func TestBuildTraceTasksCutsATurnPerIntent(t *testing.T) {
	evs := []apitypes.Event{
		tracedEvent("a", "discover", "search issues", "success", "turn-x", "ra", fixedNow, time.Second),
		tracedEvent("b", "invoke", "roster.prod.search", "success", "turn-x", "rb", fixedNow.Add(2*time.Second), time.Second),
		tracedEvent("c", "discover", "list teams", "success", "turn-x", "rc", fixedNow.Add(5*time.Minute), time.Second),
		tracedEvent("d", "invoke", "roster.prod.list_teams", "success", "turn-x", "rd", fixedNow.Add(6*time.Minute), time.Second),
	}
	evs[0].Detail = traceDetail("turn-x", "ra", fixedNow, time.Second, nil, map[string]any{
		"tools": []map[string]string{{"id": "roster.prod.search", "server_id": "roster.prod"}},
	})
	evs[1].ServiceID, evs[3].ServiceID = "roster.prod", "roster.prod"
	tasks, _ := buildTraceTasks(evs)
	if len(tasks) != 2 {
		t.Fatalf("tasks = %d, want 2", len(tasks))
	}
	if got := tasks[0]; got.ID != "turn-x/rc" || got.Title != "list teams" || got.Turn != "turn-x" || got.Index != 2 || got.Of != 2 {
		t.Fatalf("newest task = %+v", got)
	}
	if got := tasks[1]; got.ID != "turn-x/ra" || got.Index != 1 || len(got.Requests) != 2 {
		t.Fatalf("first task = %s %d/%d with %d requests", got.ID, got.Index, got.Of, len(got.Requests))
	}
}

func TestTraceApprovalAcrossTasksWithEqualStartTimes(t *testing.T) {
	find := tracedEvent("z", "discover", "find release", "selected", "g", "rd", fixedNow, time.Second)
	held := tracedEvent("a", "invoke", "gh.publish", "pending", "g", "rh", fixedNow, time.Second)
	retry := tracedEvent("retry", "invoke", "gh.publish", "success", "g", "rr", fixedNow.Add(time.Minute), time.Second)
	held.ServiceID, retry.ServiceID = "gh", "gh"
	held.ApprovalID = "held"
	for _, tc := range []struct{ approval, state string }{{"other", taskPending}, {"held", taskNotRun}} {
		retry.ApprovalID = tc.approval
		tasks, _ := buildTraceTasks([]apitypes.Event{find, held, retry})
		if len(tasks) != 2 {
			t.Fatalf("task count = %d, want 2", len(tasks))
		}
		if task := tasks[1]; task.ID != "g/rh" || task.State != tc.state || task.Invoke != 1 || task.Discover != 0 || !task.FirstSuccess.IsZero() {
			t.Fatalf("held task for approval %q = %+v", tc.approval, task)
		}
		if task := tasks[0]; task.ID != "g/rd" || task.State != taskDone || task.Invoke != 1 || task.Discover != 1 {
			t.Fatalf("retry task = %+v", task)
		}
	}
}
