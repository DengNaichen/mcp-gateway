package clientplugin

import (
	"slices"
	"testing"
)

func TestWindowsMergeEnv(t *testing.T) {
	base := []string{"USERPROFILE=first", "UserProfile=second", "Path=keep", `=C:=C:\one`}
	if got := mergeEnv(base, nil); !slices.Equal(got, base[1:]) {
		t.Fatalf("deduplicate inherited environment: %q", got)
	}
	overrides := []string{"userprofile=override", "NEW=one=two", `=c:=C:\two`}
	want := []string{overrides[0], base[2], overrides[2], overrides[1]}
	if got := mergeEnv(base, overrides); !slices.Equal(got, want) {
		t.Fatalf("mergeEnv = %q, want %q", got, want)
	}
}
