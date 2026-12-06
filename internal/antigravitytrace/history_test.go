package antigravitytrace

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/tooltrace"
)

func TestMatchHistorySkipsAmbiguousTurns(t *testing.T) {
	home := t.TempDir()
	for _, fixture := range []struct{ session, target string }{
		{"first", "github.ambiguous"},
		{"second", "github.ambiguous"},
		{"third", "github.unique"},
	} {
		dir := filepath.Join(home, ".gemini", antigravityCLI, "brain", fixture.session, ".system_generated", "logs")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		steps := fmt.Sprintf(`{"step_index":0,"type":"USER_INPUT","source":"USER_EXPLICIT","created_at":"2026-12-04T09:29:00.123456789Z"}
{"step_index":1,"type":"PLANNER_RESPONSE","created_at":"2026-12-04T09:29:01Z","tool_calls":[{"name":"call_mcp_tool","args":{"ServerName":"mcp-gateway","ToolName":"invoke_tool","Arguments":{"tool_id":%q}}}]}
{"step_index":4,"type":"PLANNER_RESPONSE","created_at":"2026-12-04T09:29:05Z"}
`, fixture.target)
		if err := os.WriteFile(filepath.Join(dir, fullTranscriptFile), []byte(steps), 0600); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Date(2026, time.December, 4, 9, 29, 3, 0, time.UTC)
	groups, err := MatchHistory(home, "mcp-gateway", []HistoricalCall{
		{ID: "a", Kind: "invoke", Target: "github.ambiguous", Start: start},
		{ID: "b", Kind: "invoke", Target: "github.unique", Start: start},
		{ID: "c", Kind: "invoke", Target: "github.absent", Start: start},
	})
	if err != nil {
		t.Fatal(err)
	}
	const turn = "step:0:2026-12-04T09:29:00.123456789Z"
	if expected := tooltrace.TurnGroup("antigravity", "third", turn); len(groups) != 1 || groups["b"] != expected {
		t.Fatalf("groups = %v, want only b with %q", groups, expected)
	}
}
