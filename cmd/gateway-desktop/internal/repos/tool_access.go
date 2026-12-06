package repos

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"
)

type repoToolAccess struct {
	Mode   string
	Writes int
	Detail string
}

func computeToolAccess(grant apitypes.ServiceGrant, enabled bool, tools []apitypes.Tool) repoToolAccess {
	var pool []apitypes.Tool
	if enabled {
		pool = tools
	}
	selected := make(map[string]struct{}, len(grant.ToolIDs))
	for _, id := range grant.ToolIDs {
		selected[id] = struct{}{}
	}

	var totalReads, reads, selectedWrites int
	for _, tool := range pool {
		if tool.ReadOnly {
			totalReads++
		}
		if len(selected) > 0 {
			if _, ok := selected[tool.ID]; !ok {
				continue
			}
		}
		if tool.ReadOnly {
			reads++
		} else {
			selectedWrites++
		}
	}
	totalWrites := len(pool) - totalReads
	writes := 0
	if strings.EqualFold(strings.TrimSpace(grant.Access), "rw") {
		writes = selectedWrites
	}

	var mode string
	switch {
	case writes > 0 && reads > 0:
		mode = i18n.T("ops.read-write")
	case writes > 0:
		mode = i18n.T("ops.repo-access-write-only")
	case reads > 0:
		mode = i18n.T("ops.read-only")
	default:
		mode = i18n.T("ops.repo-access-no-tools")
	}

	var reason string
	switch {
	case !enabled:
		reason = i18n.T("ops.repo-access-disabled")
	case len(pool) == 0:
		reason = i18n.T("ops.service-has-no-tools")
	case totalWrites == 0:
		reason = i18n.T("ops.repo-access-no-write-tools")
	case selectedWrites == 0:
		reason = i18n.T("ops.repo-access-write-not-selected")
	case writes == 0:
		reason = i18n.T("ops.repo-access-read-only-rule")
	}

	var parts []string
	if reads > 0 {
		parts = append(parts, i18n.T("ops.repo-access-read-count", formatAccessCount(reads, totalReads)))
	}
	if writes > 0 {
		parts = append(parts, i18n.T("ops.repo-access-write-count", formatAccessCount(writes, totalWrites)))
	} else if reason != "" {
		parts = append(parts, reason)
	}

	return repoToolAccess{
		Mode:   mode,
		Writes: writes,
		Detail: strings.Join(parts, " · "),
	}
}

func formatAccessCount(available, total int) string {
	if available < total {
		return fmt.Sprintf("%d/%d", available, total)
	}
	return strconv.Itoa(available)
}
