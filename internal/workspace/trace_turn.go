package workspace

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// The reserved SID encoding keeps new Codex hooks compatible with older
// gateways, whose signed-token decoder rejects unknown fields.
const codexTurnPrefix = "gw-turn-v1:"

func CodexTurnSID(key []byte, session, turn string) string {
	session, turn = strings.TrimSpace(session), strings.TrimSpace(turn)
	if session == "" || turn == "" || len(session) > 256 || len(turn) > 256 ||
		strings.ContainsRune(session, 0) || strings.ContainsRune(turn, 0) {
		return ""
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte("mcp-gateway:codex-turn:v1\x00" + session + "\x00" + turn))
	return codexTurnPrefix + hex.EncodeToString(mac.Sum(nil))
}

// TraceTurn is valid only on claims returned by signature verification.
func (c Claims) TraceTurn() string {
	if c.Agent != "codex" {
		return ""
	}
	value, ok := strings.CutPrefix(c.SID, codexTurnPrefix)
	if !ok || len(value) != 2*sha256.Size {
		return ""
	}
	if _, err := hex.DecodeString(value); err != nil {
		return ""
	}
	return value
}
