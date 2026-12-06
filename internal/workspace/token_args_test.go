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
	hash, token, hasField, cleaned, err := VerifyAndStripArgs(raw, field)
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
		if _, _, hasField, _, err := VerifyAndStripArgs([]byte(tc.raw), field); err == nil ||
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
		hash, token, hasField, clean, err := VerifyAndStripArgs(raw, "_gw_ctx")
		if err != nil || hash == "" || token != "token" || !hasField || len(clean) == 0 {
			b.Fatalf("argument preparation failed: %v", err)
		}
	}
}
