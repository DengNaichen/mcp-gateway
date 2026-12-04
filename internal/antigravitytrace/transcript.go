// Package antigravitytrace reads user-turn boundaries from local Antigravity transcripts.
package antigravitytrace

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	antigravityTranscriptTail = 2 << 20
	antigravityApp            = "antigravity"
	antigravityCLI            = "antigravity-cli"
	antigravityIDE            = "antigravity-ide"
	transcriptFile            = "transcript.jsonl"
	fullTranscriptFile        = "transcript_full.jsonl"
)

type stepMetadata struct {
	Index     *int64    `json:"step_index"`
	Source    string    `json:"source"`
	Type      string    `json:"type"`
	CreatedAt time.Time `json:"created_at"`
}

func (s stepMetadata) userInput() bool {
	return s.Source == "USER_EXPLICIT" && s.Type == "USER_INPUT"
}

func (s stepMetadata) turn() string {
	if s.Index == nil || *s.Index < 0 || s.CreatedAt.IsZero() {
		return ""
	}
	// Include the timestamp so a rewound transcript can reuse an index
	// without merging the new branch with the previous turn.
	return fmt.Sprintf("step:%d:%s", *s.Index, s.CreatedAt.UTC().Format(time.RFC3339Nano))
}

// Turn finds the preceding user input for a tool call in its local transcript.
func Turn(home, conversation, path string, before int64) string {
	if !filepath.IsAbs(home) || before <= 0 || !filepath.IsLocal(conversation) || filepath.Base(conversation) != conversation || conversation == "." {
		return ""
	}

	base := filepath.Join(home, ".gemini")
	path = filepath.FromSlash(path)
	if relative, ok := strings.CutPrefix(path, "~"+string(filepath.Separator)); ok {
		path = filepath.Join(home, relative)
	}
	name, err := filepath.Rel(base, path)
	if err != nil {
		return ""
	}
	app, _, _ := strings.Cut(filepath.ToSlash(name), "/")
	switch app {
	case antigravityApp, antigravityCLI, antigravityIDE:
	default:
		return ""
	}
	logs := filepath.Join(app, "brain", conversation, ".system_generated", "logs")
	if name != filepath.Join(logs, transcriptFile) && name != filepath.Join(logs, fullTranscriptFile) {
		return ""
	}

	root, err := os.OpenRoot(base)
	if err != nil {
		return ""
	}
	defer func() { _ = root.Close() }()
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	transcript, err := root.Open(name)
	if err != nil {
		return ""
	}
	defer func() { _ = transcript.Close() }()

	size := min(info.Size(), antigravityTranscriptTail)
	offset := info.Size() - size
	data := make([]byte, size)
	if _, err := transcript.ReadAt(data, offset); err != nil {
		return ""
	}
	return antigravityUserStep(data, offset != 0, before)
}

func antigravityUserStep(data []byte, truncated bool, before int64) string {
	// Skip a partially written line at the end and a partial first line when
	// the file exceeds the read budget. Only metadata is used from each record.
	for end := bytes.LastIndexByte(data, '\n'); end >= 0; {
		start := bytes.LastIndexByte(data[:end], '\n')
		if start < 0 && truncated {
			break
		}
		line := bytes.TrimSpace(data[start+1 : end])
		end = start
		if len(line) == 0 {
			continue
		}
		var step stepMetadata
		if err := json.Unmarshal(line, &step); err != nil || step.Index == nil {
			return ""
		}
		if *step.Index < before && step.userInput() {
			return step.turn()
		}
	}
	return ""
}
