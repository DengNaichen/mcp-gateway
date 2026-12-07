package core

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"sync"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/argbind"
	"github.com/DengNaichen/mcp-gateway/internal/remote"
)

const digestKeyLifetime = 30 * time.Minute

// Rotate a process-local key and discard the old key. A digest has meaning
// only for calls to the same tool in the same verified session or turn.
type argumentDigests struct {
	mu      sync.Mutex
	key     [32]byte
	expires time.Time
}

func (d *argumentDigests) currentKey() [32]byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	if now := time.Now(); !now.Before(d.expires) {
		rand.Read(d.key[:])
		d.expires = now.Add(digestKeyLifetime)
	}
	return d.key
}

func (d *argumentDigests) digest(id Identity, tool string, args map[string]any, redactedPaths []string) string {
	session := id.Trace.Session
	if session == "" {
		session = id.Session
	}
	if session == "" && id.Trace.Turn == "" {
		return ""
	}
	// Normalize typed SDK containers so their keys receive the same treatment
	// as maps produced by decoding JSON-RPC or REST arguments.
	payload, err := json.Marshal(args)
	if err != nil {
		return ""
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	var object map[string]any
	if err := decoder.Decode(&object); err != nil {
		return ""
	}
	filterDigestArguments(object, "", redactedPaths)
	hash, err := argbind.CanonicalArgsHash(object, "")
	if err != nil {
		return ""
	}
	scope, _ := json.Marshal([]string{"invoke", id.Principal.Subject, id.Scope.RepoID, id.Scope.Root,
		id.Scope.GitCommonDir, id.Trace.Agent, id.Scope.Agent, session, id.Trace.Turn, tool, hash})
	key := d.currentKey()
	mac := hmac.New(sha256.New, key[:])
	_, _ = mac.Write(scope)
	return hex.EncodeToString(mac.Sum(nil)[:16])
}

func filterDigestArguments(value any, path string, redactedPaths []string) {
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			field := key
			if path != "" {
				field = path + "." + key
			}
			if remote.SensitiveKey(key) || argbind.IsReservedContextField(key) || slices.Contains(redactedPaths, field) {
				delete(v, key)
				continue
			}
			filterDigestArguments(child, field, redactedPaths)
		}
	case []any:
		for _, child := range v {
			filterDigestArguments(child, path, redactedPaths)
		}
	}
}
