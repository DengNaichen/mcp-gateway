package catalog

import (
	"fmt"
	"sort"
	"strings"

	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"
)

type catalogGovernanceStats struct {
	realToolCount    int
	enabledRealCount int
	closedRealCount  int
	roEnabledCount   int
	rwEnabledCount   int
	hitRealToolCount int
}

type catalogViewModel struct {
	serverByID    map[string]apitypes.Server
	realServers   []apitypes.Server
	demoServers   []apitypes.Server
	stats         catalogGovernanceStats
	serverOptions []catalogSelectOption
	filtered      []apitypes.Tool
	pagedTools    []apitypes.Tool
	totalPages    int
	startIdx      int
	endIdx        int
	selectedTool  *apitypes.Tool
}

func catalogIndexServers(servers []apitypes.Server) (
	serverByID map[string]apitypes.Server,
	realServerIDs map[string]bool,
	realServers []apitypes.Server,
	demoServers []apitypes.Server,
) {
	serverByID = make(map[string]apitypes.Server, len(servers))
	realServerIDs = make(map[string]bool, len(servers))
	for _, s := range servers {
		serverByID[s.ID] = s
		if s.Demo {
			demoServers = append(demoServers, s)
		} else {
			realServerIDs[s.ID] = true
			realServers = append(realServers, s)
		}
	}
	return serverByID, realServerIDs, realServers, demoServers
}

func catalogCollectStats(
	tools []apitypes.Tool,
	realServerIDs map[string]bool,
	hitCounts map[string]int,
) catalogGovernanceStats {
	var stats catalogGovernanceStats

	for _, t := range tools {
		isReal := realServerIDs[t.ServerID]
		if isReal {
			stats.realToolCount++
			if t.Enabled {
				stats.enabledRealCount++
				if t.ReadOnly {
					stats.roEnabledCount++
				} else {
					stats.rwEnabledCount++
				}
			}
			if hitCounts[t.ID] > 0 {
				stats.hitRealToolCount++
			}
		}
	}
	stats.closedRealCount = max(0, stats.realToolCount-stats.enabledRealCount)

	return stats
}

func catalogBuildServerOptions(servers, realServers []apitypes.Server, showDemo bool) []catalogSelectOption {
	visibleServers := realServers
	if showDemo {
		visibleServers = servers
	}
	opts := make([]catalogSelectOption, 0, 1+len(visibleServers))
	opts = append(opts, catalogSelectOption{Value: "all", Label: i18n.T("ops.all-services")})
	for _, s := range visibleServers {
		lbl := s.Name
		if lbl == "" {
			lbl = s.ID
		}
		if s.Demo {
			lbl += " (DEMO)"
		}
		opts = append(opts, catalogSelectOption{Value: s.ID, Label: lbl})
	}
	return opts
}

func catalogMatchesTool(t apitypes.Tool, srv apitypes.Server, qLower string, st *catalogPageState) bool {
	if !st.showDemo && srv.Demo {
		return false
	}
	if st.serverFilter != "all" && t.ServerID != st.serverFilter {
		return false
	}
	if st.statusIdx == 1 && !t.Enabled {
		return false
	}
	if st.statusIdx == 2 && t.Enabled {
		return false
	}
	if st.accessIdx == 1 && !t.ReadOnly {
		return false
	}
	if st.accessIdx == 2 && t.ReadOnly {
		return false
	}
	if qLower == "" {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{
		t.ID,
		t.Name,
		t.Description,
		t.ServerID,
		srv.Name,
		strings.Join(t.Tags, " "),
		t.Method,
		t.Path,
	}, " "))
	return strings.Contains(haystack, qLower)
}

func catalogFilterAndSortTools(
	tools []apitypes.Tool,
	serverByID map[string]apitypes.Server,
	hitCounts map[string]int,
	st *catalogPageState,
) []apitypes.Tool {
	qLower := strings.ToLower(strings.TrimSpace(st.query))
	filtered := make([]apitypes.Tool, 0, len(tools))
	for _, t := range tools {
		if catalogMatchesTool(t, serverByID[t.ServerID], qLower, st) {
			filtered = append(filtered, t)
		}
	}

	sort.Slice(filtered, func(i, j int) bool {
		a, b := filtered[i], filtered[j]
		if st.sortIdx == 0 {
			ha, hb := hitCounts[a.ID], hitCounts[b.ID]
			if ha != hb {
				return ha > hb
			}
			if a.Enabled != b.Enabled {
				return a.Enabled
			}
		}
		if nameCmp := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); nameCmp != 0 {
			return nameCmp < 0
		}
		return a.ID < b.ID
	})
	return filtered
}

func catalogResolveSelectedTool(
	tools, filtered []apitypes.Tool,
	serverByID map[string]apitypes.Server,
	st *catalogPageState,
) *apitypes.Tool {
	if st.panelCollapsed || len(filtered) == 0 {
		return nil
	}
	for i := range filtered {
		if filtered[i].ID == st.SelectedToolID {
			return &filtered[i]
		}
	}
	// Also check full registry in case user toggled a status filter while inspecting a tool.
	for i := range tools {
		if tools[i].ID == st.SelectedToolID {
			srv := serverByID[tools[i].ServerID]
			if st.showDemo || !srv.Demo {
				return &tools[i]
			}
			break
		}
	}
	st.SelectedToolID = filtered[0].ID
	return &filtered[0]
}

func catalogPaginateTools(filtered []apitypes.Tool, page, pageSize int) (paged []apitypes.Tool, clampedPage, totalPages, startIdx, endIdx int) {
	if len(filtered) == 0 {
		return nil, 1, 1, 0, 0
	}
	totalPages = max(1, (len(filtered)+pageSize-1)/pageSize)
	clampedPage = max(1, min(page, totalPages))
	startIdx = (clampedPage - 1) * pageSize
	endIdx = min(len(filtered), startIdx+pageSize)
	return filtered[startIdx:endIdx], clampedPage, totalPages, startIdx, endIdx
}

func buildCatalogViewModel(
	servers []apitypes.Server,
	tools []apitypes.Tool,
	hitCounts map[string]int,
	st *catalogPageState,
) catalogViewModel {
	serverByID, realServerIDs, realServers, demoServers := catalogIndexServers(servers)

	// If showDemo was turned off while filtering on a demo server, reset serverFilter.
	if !st.showDemo && st.serverFilter != "all" {
		if srv, ok := serverByID[st.serverFilter]; !ok || srv.Demo {
			st.serverFilter = "all"
		}
	}

	stats := catalogCollectStats(tools, realServerIDs, hitCounts)

	serverOptions := catalogBuildServerOptions(servers, realServers, st.showDemo)

	// Reset pagination when any filter or sort parameter changes.
	filterSig := fmt.Sprintf("%s|%s|%d|%d|%d|%t",
		strings.TrimSpace(st.query), st.serverFilter, st.statusIdx, st.accessIdx, st.sortIdx, st.showDemo)
	if filterSig != st.lastFilterSig {
		st.lastFilterSig = filterSig
		st.page = 1
	}

	filtered := catalogFilterAndSortTools(tools, serverByID, hitCounts, st)
	selectedTool := catalogResolveSelectedTool(tools, filtered, serverByID, st)
	paged, clampedPage, totalPages, startIdx, endIdx := catalogPaginateTools(filtered, st.page, catalogPageSize)
	st.page = clampedPage

	return catalogViewModel{
		serverByID:    serverByID,
		realServers:   realServers,
		demoServers:   demoServers,
		stats:         stats,
		serverOptions: serverOptions,
		filtered:      filtered,
		pagedTools:    paged,
		totalPages:    totalPages,
		startIdx:      startIdx,
		endIdx:        endIdx,
		selectedTool:  selectedTool,
	}
}
