package main

import (
	"encoding/json"
	"testing"
	"time"

	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

func TestCallTraceNavigation(t *testing.T) {
	i18n.WithLang(i18n.LangEN, func() {
		start := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
		events := []apitypes.Event{
			{ID: "legacy", Kind: "invoke", Status: "success", Title: "old.log", Time: start, Detail: json.RawMessage(`{}`)},
		}
		for i, call := range []struct{ kind, name, id, title, status string }{
			{"discover", "discover_tools", "discovery-one", "Find the latest release", "needs_context"},
			{"discover", "discover_tools", "discovery-two", "Find the latest GitHub release", "selected"},
			{"schema", "get_tool_schema", "schema", "github.get_latest_release", "success"},
			{"invoke", "invoke_tool", "invoke", "github.get_latest_release", "success"},
		} {
			begin := start.Add(time.Duration(i) * time.Second)
			end := begin.Add(500 * time.Millisecond)
			trace := map[string]any{
				"trace_id": "trace-" + call.id, "group": "turn-one",
				"root": traceStep{ID: call.id, Name: call.name, Start: begin, End: end},
			}
			if i == 0 {
				trace["steps"] = []traceStep{{
					ID: "scoring", Name: "routing.score_tools", Start: begin.Add(20 * time.Millisecond), End: end,
					Attributes: map[string]any{"gateway.candidates": 32, "gateway.selected": 1},
				}}
			}
			detail, err := json.Marshal(map[string]any{"trace": trace})
			if err != nil {
				t.Fatal(err)
			}
			events = append(events, apitypes.Event{ID: call.id, Kind: call.kind, Status: call.status, Title: call.title, Time: end, Detail: detail})
		}

		u := NewDesktopUI(&gatewayRuntime{UIURL: "http://127.0.0.1:1", Mode: modeAttached})
		u.State = &apitypes.Bootstrap{Events: events}
		tester := ui.NewTester(func(c *ui.Context) {
			defer u.enterHeadlessFrame()()
			u.renderLogs(c)
		}, 1400, 1050)
		if tester.HasText("View call trace") {
			t.Fatal("legacy event should remain unassociated")
		}
		click := func(label string) {
			t.Helper()
			if err := tester.Click(label); err != nil {
				t.Fatal(err)
			}
			tester.Frame()
		}
		click("Call traces")
		if !tester.HasText("2 / 1 / 1") || !tester.HasText("3.50 s") || !tester.HasText("Find the latest release") {
			t.Fatalf("missing trace data: %v", tester.Texts())
		}
		click("Tool scoring")
		if !tester.HasText("32 → 1") {
			t.Fatal("missing selected span attributes")
		}
		click("View request event")
		if u.logsState().selectedID != "discovery-one" || !tester.HasText("View call trace") {
			t.Fatal("associated request event did not open")
		}
		click("View call trace")
		if st := u.logsState(); st.view != 1 || st.trace.stepID != "discovery-one" {
			t.Fatalf("request did not return to the matching span: %d, %s", st.view, st.trace.stepID)
		}
	})
}
