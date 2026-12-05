package repos

import (
	"slices"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"

	"github.com/egoist/mygo/ui"
)

const (
	repoMatrixRepoWidth       float32 = 216
	repoMatrixMinServiceWidth float32 = 88
	repoMatrixAddColWidth     float32 = 38
	repoMatrixActionWidth     float32 = 104
	repoMatrixDetailsWidth    float32 = 54
	repoMatrixActionSlotWidth float32 = 24
	repoMatrixHeaderHeight    float32 = 40
	repoMatrixRowHeight       float32 = 48
)

var (
	iconMatrixDragGrip = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 12 12" fill="currentColor"><circle cx="4" cy="2.5" r="1"/><circle cx="8" cy="2.5" r="1"/><circle cx="4" cy="6" r="1"/><circle cx="8" cy="6" r="1"/><circle cx="4" cy="9.5" r="1"/><circle cx="8" cy="9.5" r="1"/></svg>`))
	iconMatrixColumns  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><rect x="2" y="2.5" width="12" height="11" rx="2"/><path d="M6.2 2.5v11M10 2.5v11"/></svg>`))
)

type matrixRepoDrag struct{ ID string }

type matrixServiceDrag struct{ ID string }

// Matrix cells resolve the effective repository rule (explicit repo rule or global default).
func RepoMatrixGrants(scopes apitypes.ScopeOverview, repoKey string) []apitypes.ServiceGrant {
	grants, _, _ := appstate.ResolveEffectiveScopeRule(scopes, repoKey)
	return grants
}

func orderedMatrixServers(servers []apitypes.Server, layout apitypes.ScopeMatrixLayout) (allOrdered, visible []apitypes.Server) {
	real := make([]apitypes.Server, 0, len(servers))
	byID := make(map[string]apitypes.Server, len(servers))
	for _, s := range servers {
		if s.Demo {
			continue
		}
		real = append(real, s)
		byID[s.ID] = s
	}

	seen := make(map[string]bool, len(real))
	allOrdered = make([]apitypes.Server, 0, len(real))
	for _, id := range layout.ServiceOrder {
		if s, ok := byID[id]; ok && !seen[id] {
			seen[id] = true
			allOrdered = append(allOrdered, s)
		}
	}
	for _, s := range real {
		if !seen[s.ID] {
			seen[s.ID] = true
			allOrdered = append(allOrdered, s)
		}
	}

	hidden := make(map[string]bool, len(layout.HiddenServiceIDs))
	for _, id := range layout.HiddenServiceIDs {
		hidden[id] = true
	}
	visible = make([]apitypes.Server, 0, len(allOrdered))
	for _, s := range allOrdered {
		if !hidden[s.ID] {
			visible = append(visible, s)
		}
	}
	return allOrdered, visible
}

func matrixServerUsageCounts(scopes apitypes.ScopeOverview) map[string]int {
	counts := make(map[string]int)
	for _, rule := range scopes.Rules {
		seen := make(map[string]bool, len(rule.Grants))
		for _, g := range rule.Grants {
			if !seen[g.ServerID] {
				seen[g.ServerID] = true
				counts[g.ServerID]++
			}
		}
	}
	return counts
}

func currentRepoIDs(repos []apitypes.Repository) []string {
	out := make([]string, len(repos))
	for i, r := range repos {
		out[i] = r.ID
	}
	return out
}

func currentServerIDs(servers []apitypes.Server) []string {
	out := make([]string, len(servers))
	for i, s := range servers {
		out[i] = s.ID
	}
	return out
}

func reorderIDs(order []string, fromID, toID string) ([]string, bool) {
	if fromID == "" || toID == "" || fromID == toID {
		return nil, false
	}
	fromIdx := slices.Index(order, fromID)
	toIdx := slices.Index(order, toID)
	if fromIdx < 0 || toIdx < 0 || fromIdx == toIdx {
		return nil, false
	}
	next := slices.Clone(order)
	item := next[fromIdx]
	next = slices.Delete(next, fromIdx, fromIdx+1)
	next = slices.Insert(next, toIdx, item)
	return next, true
}

func shiftID(order []string, id string, delta int) ([]string, bool) {
	idx := slices.Index(order, id)
	target := idx + delta
	if idx < 0 || target < 0 || target >= len(order) || delta == 0 {
		return nil, false
	}
	next := slices.Clone(order)
	next[idx], next[target] = next[target], next[idx]
	return next, true
}
