package main

import "testing"

func TestWindowsInstallerPathOwnership(t *testing.T) {
	const dir = "C:\\Users\\ci\\MCP Gateway"
	const other = "C:\\Users\\ci\\MCP Gateway Dev"
	const original = "%LOCALAPPDATA%\\Microsoft\\WindowsApps;\"C:\\A;B\""
	added, owned := reconcileUserPath(original, "", dir, true)
	if added != original+";"+dir || owned != dir {
		t.Fatalf("new PATH entry not recorded: %q %q", added, owned)
	}
	if repeated, ownership := reconcileUserPath(added, owned, dir, true); repeated != added || ownership != owned {
		t.Fatalf("repeated install changed PATH: %q %q", repeated, ownership)
	}
	if untouched, ownership := reconcileUserPath(added, owned, other, false); untouched != added || ownership != owned {
		t.Fatalf("other channel could remove the PATH entry: %q %q", untouched, ownership)
	}
	if removed, ownership := reconcileUserPath(added, owned, dir, false); removed != original || ownership != "" {
		t.Fatalf("uninstall modified user entries: %q %q", removed, ownership)
	}
	if untouched, ownership := reconcileUserPath(added, "", dir, true); untouched != added || ownership != "" {
		t.Fatalf("installer took ownership of a preexisting entry: %q %q", untouched, ownership)
	}
}
