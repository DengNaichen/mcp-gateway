// Package antigravitytrace reads user-turn boundaries from local Antigravity transcripts.
package antigravitytrace

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	antigravityTranscriptTail  = 2 << 20
	antigravityTranscriptChunk = 32 << 10
	antigravityApp             = "antigravity"
	antigravityCLI             = "antigravity-cli"
	antigravityIDE             = "antigravity-ide"
	transcriptFile             = "transcript.jsonl"
	fullTranscriptFile         = "transcript_full.jsonl"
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

	return antigravityUserStep(transcript, info.Size(), before)
}

func antigravityUserStep(transcript *os.File, size, before int64) string {
	budget := int(min(size, antigravityTranscriptTail))
	limit := size - int64(budget)
	data := make([]byte, min(budget, antigravityTranscriptChunk))
	start, end := len(data), len(data)
	skipEOF := true
	var scanner transcriptStepScanner
	for offset := size; offset > limit; {
		count := int(min(offset-limit, antigravityTranscriptChunk))
		if start < count {
			// Keep the unfinished line right-aligned to make room for older bytes.
			pending := data[start:end]
			if len(data) < len(pending)+count {
				data = make([]byte, min(budget, max(2*len(data), len(pending)+count)))
			}
			end = len(data)
			start = end - len(pending)
			copy(data[start:end], pending)
		}
		offset -= int64(count)
		start -= count
		if _, err := transcript.ReadAt(data[start:start+count], offset); err != nil {
			return ""
		}
		// Only the bytes just read can contain a newline we have not seen yet.
		for cursor := start + count; cursor > start; {
			next := bytes.LastIndexByte(data[start:cursor], '\n')
			if next < 0 {
				break
			}
			cursor = start + next
			line := data[cursor+1 : end]
			end = cursor
			if skipEOF {
				skipEOF = false // The suffix after the final newline may still be in flight.
				continue
			}
			if turn, stop := scanner.scan(line, before); stop {
				return turn
			}
		}
	}
	if limit == 0 && !skipEOF {
		turn, _ := scanner.scan(data[start:end], before)
		return turn
	}
	return ""
}

type transcriptStepScanner struct {
	buffer  bytes.Buffer
	decoder jsontext.Decoder
}

func (s *transcriptStepScanner) scan(line []byte, before int64) (turn string, stop bool) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return "", false
	}
	// Escaped ASCII can spell either marker, so let the JSON decoder decide
	// when a Unicode escape is present.
	if !(bytes.Contains(line, []byte("USER_INPUT")) && bytes.Contains(line, []byte("USER_EXPLICIT"))) &&
		!bytes.Contains(line, []byte(`\u`)) {
		return "", !s.validNonUserStep(line)
	}
	var step stepMetadata
	if err := json.Unmarshal(line, &step); err != nil || step.Index == nil {
		return "", true
	}
	if *step.Index < before && step.userInput() {
		return step.turn(), true
	}
	return "", false
}

// Validate complete intervening records and their metadata without decoding
// large tool results or planner payloads into Go values.
func (s *transcriptStepScanner) validNonUserStep(line []byte) bool {
	s.buffer = *bytes.NewBuffer(line)
	d := &s.decoder
	d.Reset(&s.buffer, jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
	if tok, err := d.ReadToken(); err != nil || tok.Kind() != '{' {
		return false
	}
	hasIndex := false
	for d.PeekKind() != '}' {
		key, err := d.ReadToken()
		if err != nil {
			return false
		}
		name := key.String()
		switch {
		case strings.EqualFold(name, "step_index"):
			raw, err := d.ReadValue()
			if err != nil {
				return false
			}
			hasIndex = !bytes.Equal(raw, []byte("null"))
			if hasIndex {
				if _, err := strconv.ParseInt(string(raw), 10, 64); err != nil {
					return false
				}
			}
		case strings.EqualFold(name, "source"), strings.EqualFold(name, "type"):
			kind := d.PeekKind()
			if (kind != '"' && kind != 'n') || d.SkipValue() != nil {
				return false
			}
		case strings.EqualFold(name, "created_at"):
			raw, err := d.ReadValue()
			var createdAt time.Time
			if err != nil || createdAt.UnmarshalJSON(raw) != nil {
				return false
			}
		default:
			if _, err := d.ReadValue(); err != nil {
				return false
			}
		}
	}
	_, err := d.ReadToken()
	return err == nil && hasIndex && d.InputOffset() == int64(len(line))
}
