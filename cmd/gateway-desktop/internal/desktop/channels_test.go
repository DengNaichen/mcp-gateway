package desktop

import (
	"testing"

	"gatewaylab/internal/buildinfo"
)

func TestUpdateChannel(t *testing.T) {
	if buildinfo.Current().Channel == "stable" {
		return
	} // Stable menu needs the live native updater plugin.
	item := channelUpdateMenuItem()
	if buildinfo.Current().Channel == "dev" && !item.Disabled {
		t.Fatal("Dev updater enabled")
	}
}
