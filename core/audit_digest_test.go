package core

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/request"
	"github.com/DengNaichen/mcp-gateway/core/tooltrace"
)

func TestArgumentDigestScopeAndCanonicalization(t *testing.T) {
	var digests argumentDigests
	id := Identity{Scope: request.EventScope{RepoID: "repo"}, Trace: tooltrace.Correlation{Agent: "codex", Session: "session", Turn: "turn"}}
	first := map[string]any{"n": json.Number("5e0"), "object": map[string]any{"a": true, "apiKey": "private"}, "_gw_ctx": "token", "custom": "credential"}
	second := map[string]any{"object": map[string]any{"a": true, "apiKey": "changed"}, "n": 5, "custom": "other credential"}
	want := digests.digest(id, "svc.read", first, []string{"custom"})
	if len(want) != 32 || want != digests.digest(id, "svc.read", second, []string{"custom"}) {
		t.Fatal("equivalent arguments must have the same digest")
	}
	second["n"] = 6
	if want == digests.digest(id, "svc.read", second, []string{"custom"}) {
		t.Fatal("changed arguments must have a different digest")
	}
	other := id
	other.Trace.Turn = "next"
	if want == digests.digest(other, "svc.read", first, []string{"custom"}) {
		t.Fatal("digest was reused across turns")
	}
	other = id
	other.Scope.RepoID = "other"
	if want == digests.digest(other, "svc.read", first, []string{"custom"}) {
		t.Fatal("digest was reused across repositories")
	}
	if digests.digest(Identity{}, "svc.read", first, nil) != "" {
		t.Fatal("an unscoped call must not receive a digest")
	}
	digests.expires = time.Now().Add(-time.Second)
	if want == digests.digest(id, "svc.read", first, []string{"custom"}) {
		t.Fatal("digest was reused after key rotation")
	}
}
