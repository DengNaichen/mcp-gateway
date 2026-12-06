package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRecordHookSuccessMemoizesConfirmedInstalls(t *testing.T) {
	dir := t.TempDir()
	const id = "install"
	path := hookSuccessPath(dir, "codex", id)
	// Obstruct the marker directory so the first attempt cannot record success.
	markerDir := filepath.Dir(path)
	if err := os.WriteFile(markerDir, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := RecordHookSuccess(dir, "codex", id); err == nil {
		t.Fatal("failed write was treated as success")
	}
	if err := os.Remove(markerDir); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(markerDir, 0700); err != nil {
		t.Fatal(err)
	}
	// A second Gateway process can supply the marker after a failed attempt.
	if err := os.WriteFile(path, []byte("verified\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := RecordHookSuccess(dir, "codex", id); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := RecordHookSuccess(dir, "codex", "another-install"); err != nil {
		t.Fatal(err)
	}
	if err := RecordHookSuccess(dir, "codex", id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("confirmed marker accessed again: %v", err)
	}
	if !HookSucceeded(dir, "codex", "another-install") {
		t.Fatal("success was shared across installation IDs")
	}
	other := t.TempDir()
	if err := RecordHookSuccess(other, "codex", id); err != nil || !HookSucceeded(other, "codex", id) {
		t.Fatalf("success was shared across data directories: %v", err)
	}
}
