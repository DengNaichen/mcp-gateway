package workspace

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsScopeKey(t *testing.T) {
	dir := t.TempDir()
	var group sync.WaitGroup
	keys := make([][]byte, 8)
	for i := range keys {
		group.Go(func() {
			key, err := EnsureScopeKey(dir)
			if err != nil {
				t.Errorf("initialize scope key: %v", err)
			}
			keys[i] = key
		})
	}
	group.Wait()
	for _, key := range keys {
		if len(key) != ScopeKeyLength || !bytes.Equal(key, keys[0]) {
			t.Fatal("concurrent creation returned inconsistent keys")
		}
	}
	path := ScopeKeyPath(dir)
	sid, descriptor, err := scopeKeySecurity()
	if err != nil {
		t.Fatal(err)
	}
	got, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	control, _, err := got.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		t.Fatalf("scope key DACL permits inheritance: %v", err)
	}
	owner, _, err := got.Owner()
	if err != nil || !sid.Equals(owner) {
		t.Fatalf("unexpected scope key owner: %v", err)
	}
	_, wantACE, _ := strings.Cut(descriptor.String(), "(")
	_, actualACE, _ := strings.Cut(got.String(), "(")
	if actualACE != wantACE {
		t.Fatalf("unexpected scope key ACL for %s: %s", sid, got)
	}
	link := filepath.Join(dir, "linked.key")
	if err := os.Link(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadScopeKey(dir); err == nil {
		t.Fatal("a hard-linked key was accepted")
	}
}
