package antigravitytrace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAntigravityTraceTurn(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".gemini", "antigravity-cli", "brain", "agy-conv", ".system_generated", "logs")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	transcript := filepath.Join(dir, "transcript_full.jsonl")
	if err := os.WriteFile(transcript, []byte(
		`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"2026-12-04T09:30:00Z","content":"same prompt"}`+"\n"+
			`{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-12-04T09:30:01Z"}`+"\n"+
			`{"step_index":4,"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"2026-12-04T09:31:00Z","content":"same prompt"}`+"\n"+
			`{"step_index":5,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-12-04T09:31:01Z"}`+"\n"+
			`{"step_index":6,"source":"MODEL"`,
	), 0600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		step int64
		want string
	}{
		{2, "step:0:2026-12-04T09:30:00Z"},
		{3, "step:0:2026-12-04T09:30:00Z"},
		{6, "step:4:2026-12-04T09:31:00Z"},
		{0, ""},
	} {
		if got := Turn(home, "agy-conv", transcript, tc.step); got != tc.want {
			t.Errorf("stepIdx %d: turn = %q, want %q", tc.step, got, tc.want)
		}
	}
	if err := os.Rename(transcript, filepath.Join(dir, "transcript.jsonl")); err != nil {
		t.Fatal(err)
	}
	transcript = "~/.gemini/antigravity-cli/brain/agy-conv/.system_generated/logs/transcript.jsonl"
	if got := Turn(home, "agy-conv", transcript, 6); got != "step:4:2026-12-04T09:31:00Z" {
		t.Errorf("home-relative path: turn = %q", got)
	}
	if got := Turn(home, "a-different-conversation", transcript, 6); got != "" {
		t.Errorf("used another conversation's transcript: turn = %q", got)
	}
}
