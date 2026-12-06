package services

import (
	"cmp"
	"slices"
	"strings"

	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

var iconWritePen = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M11.5 2.5l2 2L5 13H3v-2l8.5-8.5z"/></svg>`))

type toolSearchResult struct {
	tool    apitypes.Tool
	service string
	hits    int
}

// SearchRegistry renders the same tool results in Services and in quick search.
func (u *Page) SearchRegistry(c *ui.Context, query string, includeServices, compact bool, limit int, onSelect func()) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	names := make(map[string]string, len(u.State.Registry.Servers))
	for _, server := range u.State.Registry.Servers {
		if !server.Demo {
			names[server.ID] = server.Name
		}
	}
	var tools []toolSearchResult
	for _, t := range u.State.Registry.Tools {
		name, ok := names[t.ServerID]
		if ok && (matchesTool(t, q) || strings.Contains(strings.ToLower(name), q)) {
			tools = append(tools, toolSearchResult{t, name, u.Telemetry.ToolHitCounts[t.ID]})
		}
	}
	slices.SortFunc(tools, func(a, b toolSearchResult) int {
		return cmp.Or(cmp.Compare(b.hits, a.hits), compareToolNames(a.tool, b.tool))
	})
	var services []apitypes.Server
	if includeServices && q != "" {
		for _, server := range u.State.Registry.Servers {
			if !server.Demo && serviceRowMatchesQuery(serviceListRow{server: server}, q) {
				services = append(services, server)
			}
		}
	}
	if len(tools)+len(services) == 0 {
		return false
	}
	selectResult := func() {
		if onSelect != nil {
			onSelect()
		}
	}
	if !includeServices && len(tools) > 0 {
		sectionLabel(c, i18n.T("services.search.matched_tools", len(tools)))
		theme.SailFlushCard(c, func() { u.renderToolSearchRows(c, tools, compact, selectResult) })
		return true
	}
	u.renderToolSearchRows(c, tools[:min(limit, len(tools))], compact, selectResult)
	for _, server := range services[:min(limit, len(services))] {
		btn := ui.ButtonBase(c.Key("search-service-"+server.ID)).FillWidth().Padding(8, 10).Radius(7).AlignItems(ui.Center).Gap(8).Cursor(ui.CursorPointer)
		if btn.Hovered() {
			btn.Background(theme.SailBgHover)
		}
		btn.Children(func() {
			ui.Icon(c, theme.IconServer).Size(14, 14).TextColor(theme.SailInkMuted)
			ui.Text(c, server.Name).Grow(1).MinWidth(0).FontSize(13).SingleLine().TextColor(theme.SailInkStrong)
			ui.Text(c, i18n.T("nav.services")).FontSize(11).TextColor(theme.SailInkFaint)
		})
		if btn.Clicked() {
			u.OpenServiceDetail(server.ID)
			selectResult()
		}
	}
	return true
}

func (u *Page) renderToolSearchRows(c *ui.Context, tools []toolSearchResult, compact bool, selectResult func()) {
	for index, result := range tools {
		t := result.tool
		btn := ui.ButtonBase(c.Key("search-tool-" + t.ID)).FillWidth().AlignItems(ui.Center).Gap(12).Cursor(ui.CursorPointer)
		if compact {
			btn.Padding(8, 10).Radius(7)
		} else {
			btn.Padding(11, 16)
			if index < len(tools)-1 {
				btn.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
			}
		}
		hovered := btn.Hovered()
		if hovered {
			btn.Background(theme.SailBgHover)
		}
		btn.Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Text(c, t.Name).Font("monospace").FontSize(13).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
					renderServiceChip(c, result.service)
				})
				theme.SailDescSummary(c, t.Description, "", 1)
			})
			ui.Row(c).Shrink(0).Gap(12).AlignItems(ui.Center).Children(func() {
				renderToolHits(c, result.hits)
				if !t.ReadOnly {
					ink := theme.SailInkFaint
					if t.Enabled {
						ink = theme.SailWarningInk
					}
					ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
						ui.Icon(c, iconWritePen).Size(12, 12).TextColor(ink).Shrink(0)
						ui.Text(c, i18n.T("services.tools.write_short")).FontSize(11.5).FontWeight(500).TextColor(ink).SingleLine()
					})
				}
				if !compact {
					chevInk := theme.SailInkFaint
					if !hovered {
						chevInk = theme.SailBgSurface
					}
					ui.Icon(c, theme.IconChevronRight).Size(13, 13).TextColor(chevInk).Shrink(0)
				}
			})
		})
		if btn.Clicked() {
			u.OpenServiceTool(t.ID, t.ServerID)
			selectResult()
		}
	}
}

func renderServiceChip(c *ui.Context, name string) {
	ui.Row(c).Padding(1, 6).Radius(4).Background(theme.SailBgSubtle).Border(1, theme.SailBorder).Shrink(0).Children(func() {
		ui.Text(c, name).FontSize(11.5).FontWeight(500).TextColor(theme.SailInkMuted).SingleLine()
	})
}

func matchesTool(t apitypes.Tool, lowerQuery string) bool {
	return strings.Contains(strings.ToLower(t.ID), lowerQuery) ||
		strings.Contains(strings.ToLower(t.Name), lowerQuery) ||
		strings.Contains(strings.ToLower(t.Description), lowerQuery)
}

func compareToolNames(a, b apitypes.Tool) int {
	return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
}

func renderToolHits(c *ui.Context, hits int) {
	if hits > 0 {
		ui.Text(c, i18n.T("services.tools.hits", hits)).FontSize(12).FontFeatures("tnum").TextColor(theme.SailInkFaint).SingleLine().Shrink(0)
	}
}
