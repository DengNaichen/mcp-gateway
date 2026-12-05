package workspace

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
)

func TestSyncBundledTools(t *testing.T) {
	profile := buildinfo.Current()
	home := t.TempDir()
	t.Chdir(t.TempDir())
	dir := t.TempDir()
	dirs := []string{dir}
	checkoutBin := filepath.Join("bin", profile.Channel)
	if err := os.MkdirAll(checkoutBin, 0o700); err != nil {
		t.Fatal(err)
	}
	names := []string{executableName(profile.Slug + "-hook"), executableName(profile.CLI)}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(checkoutBin, name), []byte("stale"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte("v1"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := syncBundledTools(home, dirs); err != nil {
		t.Fatal(err)
	}
	wantDir := filepath.Join(home, "."+profile.Slug, "bin")
	if err := SyncBundledTools(home); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		path := filepath.Join(wantDir, name)
		if got, err := os.ReadFile(path); err != nil || string(got) != "v1" {
			t.Fatalf("source startup changed %s: got %q, %v", path, got, err)
		}
	}
	for _, name := range names {
		path := filepath.Join(wantDir, name)
		// A hard link retains the old inode and bytes across an atomic replacement.
		old := filepath.Join(home, name+".old")
		if err := os.Link(path, old); err != nil {
			t.Fatal(err)
		}
		if err := syncBundledTools(home, dirs); err != nil {
			t.Fatal(err)
		}
		before, err := os.Stat(old)
		if err != nil {
			t.Fatal(err)
		}
		after, err := os.Stat(path)
		if err != nil || !os.SameFile(before, after) || (runtime.GOOS != "windows" && after.Mode().Perm() != 0o755) {
			t.Fatalf("unchanged %s was replaced or has wrong mode: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte("v2"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := syncBundledTools(home, dirs); err != nil {
			t.Fatal(err)
		}
		for file, want := range map[string]string{path: "v2", old: "v1"} {
			if got, err := os.ReadFile(file); err != nil || string(got) != want {
				t.Fatalf("%s: got %q, %v, want %q", file, got, err, want)
			}
		}
	}
}
