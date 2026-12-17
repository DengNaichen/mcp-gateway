package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsHomePrefersProfile(t *testing.T) {
	profile := t.TempDir()
	t.Setenv("USERPROFILE", profile)
	t.Setenv("HOME", "/c/Users/wrong-profile")
	if home, err := resolveHomeDir(); err != nil || home != profile {
		t.Fatalf("resolveHomeDir = %q, %v", home, err)
	}
	t.Setenv("USERPROFILE", "")
	if _, err := resolveHomeDir(); err == nil {
		t.Fatal("used Git Bash HOME with no Windows profile")
	}
}

func TestWindowsBundledToolSharing(t *testing.T) {
	dir := t.TempDir()
	src, dest := filepath.Join(dir, "source.exe"), filepath.Join(dir, "target.exe")
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(src, "old")
	write(dest, "old")
	name, err := windows.UTF16PtrFromString(dest)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if lock != 0 {
			_ = windows.CloseHandle(lock)
		}
	}()
	if err := syncBinary(src, dest); err != nil {
		t.Fatalf("identical locked image should be left in place: %v", err)
	}
	write(src, "new")
	if err := syncBinary(src, dest); err == nil || !strings.Contains(err.Error(), "close any running copy") {
		t.Fatalf("expected an actionable sharing error: %v", err)
	}
	if b, err := os.ReadFile(dest); err != nil || string(b) != "old" {
		t.Fatalf("locked copy must remain unchanged: %q, %v", b, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Fatalf("staging file leaked: %v %v", entries, err)
	}
	if err := windows.CloseHandle(lock); err != nil {
		t.Fatal(err)
	}
	lock = 0
	if err := syncBinary(src, dest); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(dest); err != nil || string(b) != "new" {
		t.Fatalf("retry didn't replace the unlocked binary: %q, %v", b, err)
	}
}
