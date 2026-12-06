package remote

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

type auditCustomJSON struct{}

func (auditCustomJSON) MarshalJSON() ([]byte, error) {
	return []byte(`{"API-Key":"field-sensitive","credential-example":"credential-example","value":12345}`), nil
}

func TestMarshalAuditDetailMatchesWireRedaction(t *testing.T) {
	r := NewAuditRedactor(nil, nil, []string{"credential-example", "234", "Ynl0ZXM=", "\uFFFD\uFFFD"})
	value := map[string]any{
		"custom": auditCustomJSON{},
		"typed": struct {
			Items []map[string]string `json:"items"`
			Empty string              `json:"empty,omitempty"`
		}{Items: []map[string]string{{"Access-Token": "field-sensitive", "note": "credential-example"}}},
		"raw":   json.RawMessage(`{"token":"field-sensitive","number":9007199254740993}`),
		"array": []any{[]byte("bytes"), 12345, int64(23), nil, true, "\xff\xfe"},
		"list":  []string{"credential-example", "plain"},
	}
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	want, err := r.RedactAuditDetail(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.MarshalDetail(value)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("got %s, want %s (%v)", got, want, err)
	}
	for _, secret := range []string{"credential-example", "234", "Ynl0ZXM=", "field-sensitive"} {
		if bytes.Contains(got, []byte(secret)) {
			t.Fatalf("credential leaked into detail: %s", got)
		}
	}
	unmodified, err := json.Marshal(value)
	if err != nil || !bytes.Equal(raw, unmodified) {
		t.Fatalf("input changed: %s (%v)", unmodified, err)
	}
}

func TestMarshalAuditDetailRejectsInvalidJSON(t *testing.T) {
	var r AuditRedactor
	cyclic := map[string]any{}
	cyclic["cycle"] = cyclic
	for _, value := range []any{cyclic, map[string]any{"body": json.RawMessage(`{"token":`)}} {
		if raw, err := r.MarshalDetail(value); err == nil {
			t.Fatalf("encoded invalid value: %s", raw)
		}
	}
}

func TestAuditRedactorCacheFollowsCredentialChanges(t *testing.T) {
	var cache AuditRedactorCache
	servers := []Server{{Headers: map[string]string{"Authorization": "Bearer ${AUDIT_CACHE_TOKEN}"}}}
	// Use a closure instead of process state so each snapshot can be checked
	// after rotation.
	value := "first-fixture"
	lookup := func(Server) func(string) string { return func(string) string { return value } }
	first := cache.Redactor(servers, lookup, []string{"model-fixture", "another-fixture"})
	same := cache.Redactor(servers, lookup, []string{"another-fixture", "model-fixture", "another-fixture"})
	if first.replace != same.replace {
		t.Fatal("replacer changed for the same secrets")
	}
	value = "second-fixture"
	next := cache.Redactor(servers, lookup, nil)
	if next.replace == first.replace || strings.Contains(next.RedactString("Bearer "+value), value) {
		t.Fatal("rotated credential was not picked up")
	}
	if first.RedactString("first-fixture") != redacted {
		t.Fatal("previous snapshot changed")
	}
	value = ""
	empty := cache.Redactor(nil, lookup, nil)
	if empty.replace != nil {
		t.Fatal("empty secret set retained the previous replacer")
	}
}
