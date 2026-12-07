package workspace

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestVerifyAndStripArgsPreservesCanonicalBinding(t *testing.T) {
	const field = "_gw_ctx"
	raw := []byte(`{"args":{"integer":9007199254740993,"decimal":1.000e2,"_gw_ctx":"nested"},"\u005fgw_ctx":"token","_gw_ctx_dev":false}`)
	want := []byte(`{"args":{"_gw_ctx":"nested","decimal":1.000e2,"integer":9007199254740993}}`)
	wantHash, _, _, err := CanonicalArgsHashJSON(want, field)
	if err != nil {
		t.Fatal(err)
	}
	hash, token, hasField, cleaned, err := VerifyAndStripArgs(raw, field, "")
	if err != nil || !hasField || token != "token" || hash != wantHash || !bytes.Equal(cleaned, want) {
		t.Fatalf("VerifyAndStripArgs = %q, %q, %v, %s, %v", hash, token, hasField, cleaned, err)
	}
	for _, tc := range []struct {
		raw      string
		badToken bool
	}{
		{`{"_gw_ctx": ["token"]}`, true},
		{`{"_gw_ctx":" "}`, true},
		{`{} null`, false},
		{`[]`, false},
	} {
		if _, _, hasField, _, err := VerifyAndStripArgs([]byte(tc.raw), field, ""); err == nil ||
			hasField != tc.badToken || errors.Is(err, ErrTokenInvalid) != tc.badToken {
			t.Errorf("VerifyAndStripArgs(%s) hasField = %v, err = %v", tc.raw, hasField, err)
		}
	}
}

func BenchmarkVerifyAndStripArgs(b *testing.B) {
	raw := []byte(`{"tool_id":"example","args":{"records":[` +
		strings.Repeat(`{"count":9.007199254740991e15,"body":"<data>","values":[1,2,3]},`, 100) +
		`null]},"_gw_ctx":"token","_gw_ctx_mcp_gateway_dev":"other-token"}`)
	b.ReportAllocs()
	for b.Loop() {
		hash, token, hasField, clean, err := VerifyAndStripArgs(raw, "_gw_ctx", "")
		if err != nil || hash == "" || token != "token" || !hasField || len(clean) == 0 {
			b.Fatalf("argument preparation failed: %v", err)
		}
	}
}

func TestAntigravityMCPArgumentBinding(t *testing.T) {
	const field = "_gw_ctx"
	original := []byte(`{"tool_id":"svc.read","arguments":{"toolSummary":"tool value","count":9007199254740993}}`)
	hash, _, _, err := CanonicalArgsHashJSON(original, field)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, agent, wire string
		match             bool
	}{
		{"summary omitted", "antigravity", `{"_gw_ctx":"token","tool_id":"svc.read","arguments":{"count":9007199254740993,"toolSummary":"tool value"}}`, true},
		{"summary forwarded", "antigravity", `{"_gw_ctx":"token","toolSummary":"host summary","tool_id":"svc.read","arguments":{"toolSummary":"tool value","count":9007199254740993}}`, true},
		{"nested field changed", "antigravity", `{"_gw_ctx":"token","toolSummary":"host summary","tool_id":"svc.read","arguments":{"toolSummary":"changed","count":9007199254740993}}`, false},
		{"different integer", "antigravity", `{"_gw_ctx":"token","tool_id":"svc.read","arguments":{"toolSummary":"tool value","count":9007199254740992}}`, false},
		{"same number with decimal notation", "antigravity", `{"_gw_ctx":"token","tool_id":"svc.read","arguments":{"toolSummary":"tool value","count":9007199254740993.0}}`, true},
		{"unrecognized field added", "antigravity", `{"_gw_ctx":"token","hostSummary":"unexpected","tool_id":"svc.read","arguments":{"toolSummary":"tool value","count":9007199254740993}}`, false},
		{"other host", "codex", `{"_gw_ctx":"token","toolSummary":"host summary","tool_id":"svc.read","arguments":{"toolSummary":"tool value","count":9007199254740993}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, token, found, clean, err := VerifyAndStripArgs([]byte(tc.wire), field, tc.agent)
			if err != nil || token != "token" || !found || (got == hash) != tc.match {
				t.Fatalf("hash match=%t token=%q present=%t error=%v", got == hash, token, found, err)
			}
			if tc.match {
				cleanObject, err := decodeArgsObject(clean)
				if err != nil {
					t.Fatal(err)
				}
				_, tokenRemaining := cleanObject[field]
				_, summaryRemaining := cleanObject["toolSummary"]
				cleanHash, err := ScopeArgsHash(cleanObject, field, "antigravity")
				if err != nil || tokenRemaining || summaryRemaining || cleanHash != hash {
					t.Fatalf("cleaned arguments lost semantic fields or kept host metadata: %s", clean)
				}
			}
		})
	}
}

func TestAntigravityMCPBindsExactDecimal(t *testing.T) {
	const field = "_gw_ctx"
	before := []byte(`{"arguments":{"n":1.0000000000000001}}`)
	after := []byte(`{"arguments":{"n":1.00000000000000001}}`)
	a, _, _, _, err := VerifyAndStripArgs(before, field, "antigravity")
	if err != nil {
		t.Fatal(err)
	}
	b, _, _, _, err := VerifyAndStripArgs(after, field, "antigravity")
	if err != nil || a == b {
		t.Fatalf("different JSON numbers must have different bindings (err %v)", err)
	}
}
