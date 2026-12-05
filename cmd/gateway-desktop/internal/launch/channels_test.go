package launch

import (
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
)

func TestDevDoesNotInheritStableDataOverride(t *testing.T) {
	if buildinfo.Current().Channel != "dev" {
		return
	}
	production := t.TempDir()
	t.Setenv("GATEWAY_DATA_DIR", production)
	t.Setenv("GATEWAY_DEV_DATA_DIR", "")
	got, err := ResolveDataDir("")
	if err != nil {
		t.Fatal(err)
	}
	if got == production {
		t.Fatal("Dev inherited the Stable data directory")
	}
}
