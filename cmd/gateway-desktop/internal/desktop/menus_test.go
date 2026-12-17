package desktop

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestMenuItemsByPlatform(t *testing.T) {
	d := &desktopApp{}
	var contains func([]*mygo.MenuItem, mygo.MenuRole) bool
	contains = func(items []*mygo.MenuItem, role mygo.MenuRole) bool {
		for _, item := range items {
			if item.Role == role || contains(item.Submenu, role) {
				return true
			}
		}
		return false
	}
	windows, mac := d.menuItems("windows"), d.menuItems("darwin")
	for _, role := range []mygo.MenuRole{mygo.RoleAbout, mygo.RoleServices, mygo.RoleHide, mygo.RoleHideOthers, mygo.RoleUnhide, mygo.RoleWindowMenu} {
		if contains(windows, role) || !contains(mac, role) {
			t.Errorf("role %s must be macOS-only", role)
		}
	}
	if !contains(windows, mygo.RoleQuit) || !contains(windows, mygo.RoleClose) {
		t.Fatal("Windows menu must provide independent Close and Exit entries")
	}
}
