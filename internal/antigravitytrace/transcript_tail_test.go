package antigravitytrace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAntigravityTurnChunkBoundaries(t *testing.T) {
	const want = "step:1:2026-12-04T09:30:00Z"
	huge := strings.Repeat("x", 3*antigravityTranscriptChunk)
	crossingUser := strings.TrimSuffix(userRecord, "}\n") + `,"content":"` + huge + toolSuffix
	for _, tc := range []struct {
		name, transcript, want string
	}{
		{"user line spans chunks", crossingUser + toolPrefix + "output" + toolSuffix, want},
		{"tool line spans chunks", userRecord + toolPrefix + huge + toolSuffix, want},
		{"single complete line", userRecord, want},
		{"escaped markers", strings.ReplaceAll(strings.ReplaceAll(userRecord, "USER_INPUT", `USER\u005fINPUT`), "USER_EXPLICIT", `\u0055SER_EXPLICIT`), want},
		{"partial malformed suffix", userRecord + toolPrefix + huge, want},
		{"complete malformed suffix", userRecord + toolPrefix + huge + "\n", ""},
		{"missing index", userRecord + `{"type":"TOOL_RESULT"}` + "\n", ""},
		{"invalid timestamp", userRecord + `{"step_index":2,"created_at":"bad"}` + "\n", ""},
		{"nested marker is not a user turn", userRecord + `{"step_index":2,"payload":{"type":"USER_INPUT","source":"USER_EXPLICIT"}}` + "\n", want},
		{"cutoff crosses user line", userRecord + toolPrefix + strings.Repeat("x", antigravityTranscriptTail-30) + toolSuffix, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, path := writeTranscript(t, tc.transcript)
			if got := Turn(home, "fixture", path, 3); got != tc.want {
				t.Errorf("Turn = %q, want %q", got, tc.want)
			}
		})
	}
}

const (
	userRecord = `{"step_index":1,"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"2026-12-04T09:30:00Z"}` + "\n"
	toolPrefix = `{"step_index":2,"source":"MODEL","type":"TOOL_RESULT","created_at":"2026-12-04T09:30:01Z","content":"`
	toolSuffix = "\"}\n"
)

func writeTranscript(t testing.TB, data string) (home, path string) {
	t.Helper()
	home = t.TempDir()
	dir := filepath.Join(home, ".gemini", antigravityCLI, "brain", "fixture", ".system_generated", "logs")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(dir, fullTranscriptFile)
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return home, path
}

func BenchmarkAntigravityTurn(b *testing.B) {
	toolRecord := toolPrefix + strings.Repeat("x", 96<<10) + toolSuffix
	history := strings.Repeat(toolRecord, 40)
	for _, tc := range []struct {
		name string
		tail string
	}{
		{"near_EOF", toolPrefix + "small output" + toolSuffix},
		{"deep_tail", strings.Repeat(toolRecord, 18)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			home, path := writeTranscript(b, history+userRecord+tc.tail)
			b.ReportAllocs()
			for b.Loop() {
				if got := Turn(home, "fixture", path, 3); got == "" {
					b.Fatal("user turn missing")
				}
			}
		})
	}
}
