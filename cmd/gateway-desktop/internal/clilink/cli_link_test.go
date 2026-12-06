package clilink

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
)

func TestRemovePreviousCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix CLI installation")
	}
	home := t.TempDir()
	src := filepath.Join(home, BundledRelativePath())
	dir := filepath.Join(home, LocalBinDir)
	name := "gatewayctl"
	if buildinfo.Current().Channel == "dev" {
		name = "gatewayctl-dev"
	}
	oldBin := filepath.Join(filepath.Dir(src), name)
	oldLink := filepath.Join(dir, name)
	for _, path := range []string{filepath.Dir(src), dir} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(oldBin, []byte("old CLI"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(oldBin, oldLink); err != nil {
		t.Fatal(err)
	}
	if err := RemovePreviousCLI(src, dir); err != nil {
		t.Fatal(err)
	}
	if !PointsTo(oldLink, oldBin) {
		t.Fatal("removed the old link before the replacement was available")
	}
	if err := os.WriteFile(src, []byte("new CLI"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := RemovePreviousCLI(src, dir); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{oldBin, oldLink} {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("old installation %s remains: %v", path, err)
		}
	}
	if err := os.WriteFile(oldLink, []byte("user CLI"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := RemovePreviousCLI(src, dir); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(oldLink); err != nil || string(got) != "user CLI" {
		t.Fatalf("user executable changed: %q, %v", got, err)
	}
}
