package access

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestReferenceAllowlistLoadAndSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "access.json")
	t.Setenv("GATEWAY_AUTH_FILE", path)
	t.Setenv("REFERENCE_TEST_TOKEN", "fake-reference-token-for-policy-test")
	load := func(refs []string) (*Policy, error) {
		t.Helper()
		principal := Principal{ID: "owner", Groups: []string{"developer"}, Servers: []string{"*"}, Admin: true, References: refs}
		raw, err := json.Marshal(map[string]any{"principals": []PrincipalConfig{{Principal: principal, TokenEnv: "REFERENCE_TEST_TOKEN"}}})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		return LoadPolicy("http://localhost", nil)
	}
	for _, invalid := range []string{"", "nested/path", "bad ref"} {
		if _, err := load([]string{invalid}); err == nil {
			t.Errorf("accepted invalid reference ID %q", invalid)
		}
	}
	for _, refs := range [][]string{nil, {"*"}, {"project-docs"}} {
		policy, err := load(refs)
		if err != nil {
			t.Fatal(err)
		}
		if len(refs) == 0 {
			continue
		}
		policy.Principals()[0].References[0] = "changed"
		if got := policy.Principals()[0].References[0]; got != refs[0] {
			t.Fatalf("returned policy references alias stored value: %q", got)
		}
	}
}
