package main

import (
	"encoding/json"
	"os"

	"github.com/DengNaichen/mcp-gateway/internal/antigravitytrace"
)

func antigravityTraceTurn(event map[string]any) string {
	stepIndex, ok := event["stepIdx"].(json.Number)
	if !ok {
		stepIndex, ok = event["step_idx"].(json.Number)
	}
	if !ok {
		return ""
	}
	before, err := stepIndex.Int64()
	if err != nil {
		return ""
	}
	home, _ := os.UserHomeDir()
	return antigravitytrace.Turn(home, firstString(event, "conversationId", "conversation_id"),
		firstString(event, "transcriptPath", "transcript_path"), before)
}
