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

type toolSearchResult struct {
	tool    apitypes.Tool
	service string
	hits    int
}

// SearchRegistry renders the same tool results in Services and in quick search.
func (u *Page) SearchRegistry(c *ui.Context, query string, includeServices bool, limit int, onSelect func()) bool {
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
		configLabel(c, i18n.T("services.search.matched_tools", len(tools)))
		theme.SailFlushCard(c, func() { u.renderToolSearchRows(c, tools, selectResult) })
		return true
	}
	u.renderToolSearchRows(c, tools[:min(limit, len(tools))], selectResult)
	for _, server := range services[:min(limit, len(services))] {
		btn := ui.ButtonBase(c.Key("search-service-"+server.ID)).FillWidth().Padding(9, 14).AlignItems(ui.Center).Gap(8).Cursor(ui.CursorPointer)
		if btn.Hovered() {
			btn.Background(theme.SailBgHover)
		}
		btn.Children(func() {
			ui.Icon(c, theme.IconServer).Size(14, 14).TextColor(theme.SailInkMuted)
			ui.Text(c, server.Name).Grow(1).MinWidth(0).SingleLine().TextColor(theme.SailInkStrong)
			ui.Text(c, i18n.T("nav.services")).FontSize(11.5).TextColor(theme.SailInkMuted)
		})
		if btn.Clicked() {
			u.OpenServiceDetail(server.ID)
			selectResult()
		}
	}
	return true
}

func (u *Page) renderToolSearchRows(c *ui.Context, tools []toolSearchResult, selectResult func()) {
	for index, result := range tools {
		t := result.tool
		btn := ui.ButtonBase(c.Key("search-tool-"+t.ID)).FillWidth().Padding(9, 14).AlignItems(ui.Center).Gap(12).Cursor(ui.CursorPointer)
		if index < len(tools)-1 {
			btn.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
		}
		if btn.Hovered() {
			btn.Background(theme.SailBgHover)
		}
		btn.Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
					ui.Text(c, t.Name).Font("monospace").FontSize(13).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
					theme.SailBadge(c, result.service, theme.ToneNeutral)
				})
				theme.SailDescSummary(c, t.Description, "", 1)
			})
			renderToolHits(c, result.hits)
			if !t.ReadOnly {
				ink := theme.SailInkFaint
				if t.Enabled {
					ink = theme.SailWarningInk
				}
				ui.Text(c, i18n.T("services.tools.write_short")).FontSize(11.5).TextColor(ink).Shrink(0)
			}
		})
		if btn.Clicked() {
			u.OpenServiceTool(t.ID, t.ServerID)
			selectResult()
		}
	}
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
		ui.Text(c, i18n.T("services.tools.hits", hits)).FontSize(12).FontFeatures("tnum").TextColor(theme.SailInkMuted).SingleLine().Shrink(0)
	}
}
