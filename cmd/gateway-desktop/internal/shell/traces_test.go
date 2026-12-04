package shell

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/instance"
	"gatewaylab/cmd/gateway-desktop/internal/traces"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

type traceTestCall struct {
	kind, id, title, status, group string
	offset, duration               time.Duration
	steps                          []traces.TraceSpan
	extra                          map[string]any
}

func traceTestEvents(t *testing.T, start time.Time, calls []traceTestCall) []apitypes.Event {
	t.Helper()
	events := []apitypes.Event{
		// Untraced and transport-level rows never form a turn.
		{ID: "legacy", Kind: "invoke", Status: "success", Title: "old.log", Time: start, Detail: json.RawMessage(`{}`)},
		{ID: "handshake", Kind: "agent", Status: "observed", Title: "initialize", Time: start, Detail: json.RawMessage(`{"method":"initialize"}`)},
	}
	for _, call := range calls {
		begin := start.Add(call.offset)
		end := begin.Add(call.duration)
		detail := map[string]any{"trace": map[string]any{
			"trace_id": "trace-" + call.id, "group": call.group, "steps": call.steps,
			"root": traces.TraceSpan{ID: call.id, Name: call.kind, Start: begin, End: end, Attributes: map[string]any{"gateway.agent": "claude", "gen_ai.tool.call.id": "toolu_" + call.id}},
		}}
		for k, v := range call.extra {
			detail[k] = v
		}
		raw, err := json.Marshal(detail)
		if err != nil {
			t.Fatal(err)
		}
		events = append(events, apitypes.Event{ID: call.id, Kind: call.kind, Status: call.status, Title: call.title, Time: end, Detail: raw})
	}
	return events
}

func TestCallTracesPage(t *testing.T) {
	i18n.WithLang(i18n.LangEN, func() {
		start := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
		scoring := traces.TraceSpan{ID: "scoring", Name: "routing.score_tools", Start: start.Add(20 * time.Millisecond), End: start.Add(400 * time.Millisecond),
			Attributes: map[string]any{"gateway.candidates": 32, "gateway.selected": 1}}
		upstream := traces.TraceSpan{ID: "up", Name: "upstream.call", Start: start.Add(3010 * time.Millisecond), End: start.Add(3400 * time.Millisecond),
			Attributes: map[string]any{"gateway.service": "github", "gateway.protocol": "mcp"}}
		events := traceTestEvents(t, start, []traceTestCall{
			{kind: "discover", id: "discovery-one", title: "Find the latest release", status: "needs_context", group: "turn-one", duration: 500 * time.Millisecond,
				steps: []traces.TraceSpan{scoring}, extra: map[string]any{"question": "Which service?"}},
			{kind: "discover", id: "discovery-two", title: "Find the latest GitHub release", status: "selected", group: "turn-one", offset: time.Second, duration: 500 * time.Millisecond,
				extra: map[string]any{"tools": []map[string]string{{"id": "github.get_latest_release"}}}},
			{kind: "schema", id: "schema", title: "github.get_latest_release", status: "success", group: "turn-one", offset: 2 * time.Second, duration: 30 * time.Millisecond},
			{kind: "invoke", id: "invoke", title: "github.get_latest_release", status: "success", group: "turn-one", offset: 3 * time.Second, duration: 500 * time.Millisecond,
				steps: []traces.TraceSpan{upstream}},
			{kind: "invoke", id: "bad-args", title: "observability.list_incidents", status: "error", group: "turn-two", offset: 10 * time.Second, duration: 12 * time.Millisecond,
				extra: map[string]any{"error": "Invalid tool arguments"}},
			{kind: "invoke", id: "cursor-call", title: "catalog.list_services", status: "success", offset: 20 * time.Second, duration: 30 * time.Millisecond},
		})

		u := NewDesktopUI(appstate.NewCore(&instance.Connection{UIURL: "http://127.0.0.1:1", Mode: instance.ModeAttached}))
		u.State = &apitypes.Bootstrap{Events: events}
		u.Loading = false
		u.ViewMode = appstate.ViewTraces
		tester := ui.NewTester(func(c *ui.Context) {
			defer u.EnterHeadlessFrame()()
			u.renderActivePage(c)
		}, 1400, 1100)
		click := func(label string) {
			t.Helper()
			if err := tester.Click(label); err != nil {
				t.Fatalf("click %q: %v\n%v", label, err, tester.Texts())
			}
			tester.Frame()
		}
		want := func(texts ...string) {
			t.Helper()
			for _, text := range texts {
				if !tester.HasText(text) {
					t.Fatalf("missing %q in %v", text, tester.Texts())
				}
			}
		}

		// The newest turn is selected first; the client without a turn ID is
		// summarised instead of becoming a turn of its own.
		want("Run observability.list_incidents", "No successful run", "Calls without a turn", "Find the latest release")
		want("Invalid tool arguments; the request never reached the upstream", "The gateway received no successful run request in this turn.")
		if tester.HasText("old.log") || tester.HasText("initialize") {
			t.Fatal("untraced and handshake rows must not appear as turns")
		}

		click("Find the latest release")
		// One row per request: pauses outside the gateway become "+x" on the
		// next row, and child spans are not drawn. The drawer keeps routing.
		want("Completed", "2 / 1 / 1", "1.53 s in gateway", "+500 ms", "+970 ms")
		want("Needs more context: Which service?", "toolu_discovery-one", "Tool scoring", "32 → 1 · 380 ms")
		for _, gone := range []string{"Outside gateway", "32 → 1", "github · mcp"} {
			if slices.Contains(tester.Texts(), gone) {
				t.Fatalf("waterfall still draws %q: %v", gone, tester.Texts())
			}
		}

		// A step links to its audit row, and the audit row links back to the step.
		click("github.get_latest_release") // the schema row; the legend also says "Read schema"
		want("Read schema · github.get_latest_release")
		click("View this request in the audit log")
		if u.CurrentView() != appstate.ViewLogs {
			t.Fatalf("view = %s, want logs", u.CurrentView())
		}
		tester = ui.NewTester(func(c *ui.Context) {
			defer u.EnterHeadlessFrame()()
			u.renderActivePage(c)
		}, 1400, 1100)
		if u.logs.LogsState().SelectedID != "schema" {
			t.Fatalf("audit log selected %q, want schema", u.logs.LogsState().SelectedID)
		}
		if tester.HasText("initialize") {
			t.Fatal("audit log should hide connection handshakes by default")
		}
		click("View in call traces")
		if st := u.traces.TracesState(); u.CurrentView() != appstate.ViewTraces || st.TurnID != "turn-one" || st.SpanID != "schema" {
			t.Fatalf("returned to %s turn=%q span=%q", u.CurrentView(), st.TurnID, st.SpanID)
		}
	})
}

func TestTraceRowsJoinRequestsAndMarkRounds(t *testing.T) {
	start := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	slowUpstream := traces.TraceSpan{ID: "up", Name: "upstream.call", Start: start.Add(3020 * time.Millisecond), End: start.Add(6850 * time.Millisecond)}
	events := traceTestEvents(t, start, []traceTestCall{
		// Round one: two requests 40 ms apart.
		{kind: "discover", id: "a", title: "find linear", status: "selected", group: "g", duration: 2 * time.Millisecond},
		{kind: "discover", id: "b", title: "find roster", status: "selected", group: "g", offset: 40 * time.Millisecond, duration: time.Millisecond},
		// Round two, after a 2.959 s pause: the gateway holds the reply 2.55 s past the upstream call.
		{kind: "invoke", id: "c", title: "roster.search", status: "success", group: "g", offset: 3 * time.Second, duration: 6400 * time.Millisecond,
			steps: []traces.TraceSpan{slowUpstream}},
	})
	turns, _ := traces.BuildTraceTurns(events)
	rows := traces.TraceRows(turns[0])
	if len(rows) != 3 {
		t.Fatalf("want one row per request, got %d", len(rows))
	}
	if rows[0].After != 0 || rows[1].After != 0 || rows[2].After != 2959*time.Millisecond {
		t.Fatalf("pauses = %v %v %v", rows[0].After, rows[1].After, rows[2].After)
	}
	if rows[0].Batch == rows[2].Batch || rows[0].Batch == rows[1].Batch {
		t.Fatalf("first round should be bracketed and the lone request not: %v %v %v", rows[0].Batch, rows[1].Batch, rows[2].Batch)
	}
	sc := traces.NewTraceScale(turns[0], rows)
	if sc.Shown() != 6441*time.Millisecond {
		t.Fatalf("shown = %v, want the turn minus the pause", sc.Shown())
	}
	// The pause is cut out: the run starts right where the second discover ends.
	if got, want := sc.X(rows[2].Start), sc.X(rows[1].End); got != want {
		t.Fatalf("run starts at %.2f%%, want %.2f%%", got, want)
	}
	if end := sc.X(turns[0].End); end < 99.9 || end > 100.1 {
		t.Fatalf("scale ends at %.2f%%, want 100%%", end)
	}

	i18n.WithLang(i18n.LangEN, func() {
		u := NewDesktopUI(appstate.NewCore(&instance.Connection{UIURL: "http://127.0.0.1:1", Mode: instance.ModeAttached}))
		u.State = &apitypes.Bootstrap{Events: events}
		u.Loading = false
		u.ViewMode = appstate.ViewTraces
		tester := ui.NewTester(func(c *ui.Context) {
			defer u.EnterHeadlessFrame()()
			u.renderActivePage(c)
		}, 1400, 1100)
		for _, text := range []string{"Gateway 2.57 s", "+2.96 s", "6.44 s in gateway"} {
			if !tester.HasText(text) {
				t.Fatalf("missing %q in %v", text, tester.Texts())
			}
		}
	})
}
