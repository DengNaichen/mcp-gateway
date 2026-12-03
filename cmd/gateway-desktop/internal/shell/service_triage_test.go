package shell

import (
	"testing"
)

func TestServicesNavItemPrefersAttentionCount(t *testing.T) {
	if item := servicesNavItem(15, 11); item.badge != "11" || !item.badgeDanger {
		t.Fatalf("attention item = %+v", item)
	}
	if item := servicesNavItem(15, 0); item.badge != "15" || item.badgeDanger {
		t.Fatalf("healthy item = %+v", item)
	}
}
