package workspace

import (
	"os"
	"path/filepath"
	"testing"

	"gatewaylab/internal/buildinfo"
)

func TestSyncBundledTools(t *testing.T) {
	profile := buildinfo.Current()
	home := t.TempDir()
	t.Chdir(t.TempDir())
	dir := filepath.Join("bin", profile.Channel)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"gateway-hook", "gatewayctl"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("v1"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	tools, err := SyncBundledTools(home)
	if err != nil {
		t.Fatal(err)
	}
	wantDir := filepath.Join(home, "."+profile.Slug, "bin")
	if tools.CLI != filepath.Join(wantDir, profile.CLI) || tools.Hook != filepath.Join(wantDir, profile.Slug+"-hook") {
		t.Fatalf("unexpected install paths: %+v", tools)
	}
	for name, path := range map[string]string{"gateway-hook": tools.Hook, "gatewayctl": tools.CLI} {
		// A hard link retains the old inode and bytes across an atomic replacement.
		old := filepath.Join(home, name+".old")
		if err := os.Link(path, old); err != nil {
			t.Fatal(err)
		}
		if _, err := SyncBundledTools(home); err != nil {
			t.Fatal(err)
		}
		before, err := os.Stat(old)
		if err != nil {
			t.Fatal(err)
		}
		after, err := os.Stat(path)
		if err != nil || !os.SameFile(before, after) || after.Mode().Perm() != 0o755 {
			t.Fatalf("unchanged %s was replaced or has wrong mode: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte("v2"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := SyncBundledTools(home); err != nil {
			t.Fatal(err)
		}
		for file, want := range map[string]string{path: "v2", old: "v1"} {
			if got, err := os.ReadFile(file); err != nil || string(got) != want {
				t.Fatalf("%s: got %q, %v, want %q", file, got, err, want)
			}
		}
	}
}
