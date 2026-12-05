package repos

import (
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"

	"github.com/egoist/mygo/ui"
)

// sailSmallSegmented creates a compact segmented control aligned to SailControlHeightSm.
func sailSmallSegmented(c *ui.Context, selected *int, labels ...string) ui.Element {
	return ui.Segmented(c, selected, labels...).Height(theme.SailControlHeightSm)
}
