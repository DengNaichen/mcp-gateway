package clilink

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsStatus(t *testing.T) {
	dir, home := t.TempDir(), t.TempDir()
	exe := filepath.Join(dir, "MCP Gateway.exe")
	name := ExecutableName()
	if filepath.Ext(name) != ".exe" || filepath.Base(BundledRelativePath()) != name {
		t.Fatal("bundled executable must have the profile name and .exe suffix")
	}
	t.Setenv("PATH", dir)
	if installed, resolved, active := WindowsStatus(exe, home); installed != "" || resolved != "" || active {
		t.Fatalf("unexpected initial CLI status %q %q %t", installed, resolved, active)
	}
	installedPath := filepath.Join(dir, name)
	if err := os.WriteFile(installedPath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if installed, resolved, active := WindowsStatus(exe, home); installed != installedPath || resolved != installedPath || !active {
		t.Fatalf("NSIS CLI status %q %q %t", installed, resolved, active)
	}
	bundle := filepath.Join(home, BundledRelativePath())
	if err := os.MkdirAll(filepath.Dir(bundle), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bundle, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if installed, resolved, active := WindowsStatus("", home); installed != bundle || resolved != installedPath || active {
		t.Fatalf("shadowed bundled CLI status %q %q %t", installed, resolved, active)
	}
	t.Chdir(dir)
	t.Setenv("PATH", home)
	if installed, resolved, active := WindowsStatus(exe, home); installed != installedPath || resolved != "" || active {
		t.Fatalf("working directory leaked into PATH %q %q %t", installed, resolved, active)
	}
	t.Setenv("PATH", filepath.Dir(bundle))
	if installed, resolved, active := WindowsStatus(exe, home); installed != bundle || resolved != bundle || !active {
		t.Fatalf("active bundled CLI status %q %q %t", installed, resolved, active)
	}
}
