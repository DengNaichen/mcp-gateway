package services

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/telemetry"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

type serviceToolEditState struct {
	show   bool
	tool   *apitypes.Tool
	desc   string
	write  bool
	busy   bool
	errMsg string
}

func (s *serviceToolEditState) open(t apitypes.Tool) {
	if s.busy {
		return
	}
	*s = serviceToolEditState{show: true, tool: &t, desc: t.Description, write: !t.ReadOnly}
}

type whitelistUndo struct {
	serverID string
	before   []string
	after    []string
	message  string
}

type serviceHTTPToolState struct {
	show     bool
	name     string
	method   string
	path     string
	desc     string
	readOnly bool
	schema   string
	busy     bool
	errMsg   string
}

func defaultServiceHTTPToolState() serviceHTTPToolState {
	return serviceHTTPToolState{
		method:   "GET",
		readOnly: true,
		schema:   "{\n  \"type\": \"object\",\n  \"properties\": {},\n  \"required\": [],\n  \"additionalProperties\": false\n}",
	}
}

func (s *serviceHTTPToolState) open() {
	*s = defaultServiceHTTPToolState()
	s.show = true
}

func (s *serviceHTTPToolState) buildPayload(serverID string) (apitypes.Tool, error) {
	name := strings.TrimSpace(s.name)
	path := strings.TrimSpace(s.path)
	desc := strings.TrimSpace(s.desc)
	if name == "" || path == "" || desc == "" {
		return apitypes.Tool{}, errors.New(i18n.T("services.err.http_tool_required"))
	}
	var schema map[string]any
	if err := json.Unmarshal([]byte(s.schema), &schema); err != nil {
		return apitypes.Tool{}, errors.New(i18n.T("services.err.schema_invalid", err.Error()))
	}
	return apitypes.Tool{
		ID:          serverID + "." + name,
		ServerID:    serverID,
		Name:        name,
		Description: desc,
		Method:      s.method,
		Path:        path,
		ReadOnly:    s.readOnly,
		InputSchema: schema,
		Tags:        []string{},
		Enabled:     true,
	}, nil
}

func allToolIDs(srvTools []apitypes.Tool) []string {
	ids := make([]string, 0, len(srvTools))
	for _, t := range srvTools {
		ids = append(ids, t.ID)
	}
	return ids
}

func filterServiceTools(srvTools []apitypes.Tool, filter int, query string) []apitypes.Tool {
	q := strings.ToLower(strings.TrimSpace(query))
	var visible []apitypes.Tool
	for _, t := range srvTools {
		if !toolMatchesFilter(t, filter) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(t.Name+" "+t.Description+" "+t.ID), q) {
			continue
		}
		visible = append(visible, t)
	}
	return visible
}

func toolMatchesFilter(t apitypes.Tool, filter int) bool {
	switch filter {
	case 1:
		return t.Enabled
	case 2:
		return !t.Enabled
	default:
		return true
	}
}

func (u *Page) renderServiceToolsTab(c *ui.Context, st *ServicesPageState, server apitypes.Server, srvTools []apitypes.Tool, enabledCount int) {
	counts := summarizeServiceTools(srvTools)
	activeWrites := 0
	if server.Enabled {
		activeWrites = counts.writable
	}
	u.renderServiceToolsToolbar(c, st, server, srvTools, enabledCount, activeWrites > 0)
	visible := filterServiceTools(srvTools, st.toolFilter, st.toolQuery)
	if st.toolKind != 0 {
		visible = slices.DeleteFunc(visible, func(t apitypes.Tool) bool { return t.ReadOnly != (st.toolKind == 2) })
	}
	hits := u.Telemetry.ToolHitCounts
	slices.SortFunc(visible, func(a, b apitypes.Tool) int {
		hitOrder := 0
		if st.toolSort == 0 {
			hitOrder = cmp.Compare(hits[b.ID], hits[a.ID])
		}
		if a.ReadOnly != b.ReadOnly {
			if a.ReadOnly {
				return 1
			}
			return -1
		}
		return cmp.Or(hitOrder, compareToolNames(a, b))
	})
	if len(visible) == 0 {
		u.renderServiceToolsEmptyState(c, st, server, len(srvTools) > 0)
		return
	}
	writeEnd := 0
	for writeEnd < len(visible) && !visible[writeEnd].ReadOnly {
		writeEnd++
	}
	u.renderToolGroup(c, st, server, srvTools, visible[:writeEnd], true, activeWrites > 0)
	u.renderToolGroup(c, st, server, srvTools, visible[writeEnd:], false, false)
}

func (u *Page) renderServiceToolsToolbar(c *ui.Context, st *ServicesPageState, server apitypes.Server, srvTools []apitypes.Tool, enabledCount int, hasActiveWrites bool) {
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		theme.SailSearchField(c.Key("detail-tool-search"), &st.toolQuery).
			Placeholder(i18n.T("services.tools.search")).Grow(1).MinWidth(140)
		ui.Row(c).Padding(3).Gap(2).AlignItems(ui.Center).Radius(7).Background(theme.SailBgMuted).Children(func() {
			for index, label := range []string{i18n.T("common.all"), i18n.T("common.write_operation"), i18n.T("services.tools.filter_read_only")} {
				button := ui.ButtonBase(c.Key(fmt.Sprintf("tool-kind-%d", index))).Padding(5, 8).Gap(5).Radius(5).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				if st.toolKind == index {
					button.Background(theme.SailBgSurface)
				} else if button.Hovered() {
					button.Background(theme.SailBgHover)
				}
				button.Children(func() {
					if index == 1 && hasActiveWrites {
						ui.Box(c).Size(6, 6).Radius(3).Background(theme.SailWarningInk)
					}
					ui.Text(c, label).FontSize(12).TextColor(theme.SailInkBody).SingleLine()
				})
				if button.Clicked() {
					st.toolKind = index
				}
			}
		})
		toolFilterMenu(c.Key("detail-tool-status"), &st.toolFilter,
			i18n.T("services.tools.status_all"), i18n.T("services.tools.filter_enabled", enabledCount),
			i18n.T("services.tools.filter_disabled", len(srvTools)-enabledCount))
		toolFilterMenu(c.Key("detail-tool-sort"), &st.toolSort,
			i18n.T("services.tools.sort_hits"), i18n.T("services.tools.sort_name"))
		if !server.Demo && len(srvTools) > 0 {
			u.renderServiceToolsBatchMenu(c, st, server.ID, srvTools)
		}
	})
	if undo := st.undoWhitelist; undo != nil {
		st.undoWhitelist = nil
		c.ToastAction(undo.message, i18n.T("services.tools.undo"), func() {
			u.undoToolWhitelist(st, undo)
		})
	}
}

func toolFilterMenu(c *ui.Context, selected *int, labels ...string) {
	theme.SailSmallButton(c, labels[*selected]+" ▾").PopoverMenuButton(func(menu *ui.Menu) {
		for index, label := range labels {
			if menu.Item(label).Chosen() {
				*selected = index
			}
		}
	})
}

func (u *Page) renderServiceToolsBatchMenu(c *ui.Context, st *ServicesPageState, serverID string, srvTools []apitypes.Tool) {
	theme.SailSmallButton(c.Key("tool-bulk"), i18n.T("services.tools.bulk")+" ▾").
		Disabled(st.toolBatchBusy).
		PopoverMenuButton(func(menu *ui.Menu) {
			if menu.Item(i18n.T("services.tools.batch_read_only")).Chosen() {
				u.applyToolBatch(st, serverID, srvTools, readOnlyToolIDs(srvTools), i18n.T("services.toast.opened_read_only"))
			}
			if menu.Item(i18n.T("services.tools.batch_open_all")).Chosen() {
				u.applyToolBatch(st, serverID, srvTools, allToolIDs(srvTools), i18n.T("services.toast.opened_all_tools"))
			}
			if menu.Item(i18n.T("services.tools.batch_close_all")).Chosen() {
				u.applyToolBatch(st, serverID, srvTools, []string{}, i18n.T("services.toast.closed_all_tools"))
			}
		})
}

func (u *Page) renderToolGroup(c *ui.Context, st *ServicesPageState, server apitypes.Server, srvTools, visible []apitypes.Tool, write, active bool) {
	if len(visible) == 0 {
		return
	}
	border, bg, ink := theme.SailBorder, theme.SailBgSubtle, theme.SailInkBody
	label := i18n.T("services.tools.filter_read_only")
	if write {
		label = i18n.T("common.write_operation")
	}
	if active {
		border, bg, ink = theme.SailWarningBorder, theme.SailWarningBg, theme.SailWarningInk
	}
	ui.Column(c).FillWidth().Radius(9).Background(theme.SailBgSurface).Border(1, border).Clip().
		Transition(ui.ElementTransition{Colors: true}).Children(func() {
		ui.Row(c).FillWidth().Padding(8, 14).Gap(8).AlignItems(ui.Center).
			Background(bg).BorderWidth(0, 0, 1, 0).BorderColor(border).
			Transition(ui.ElementTransition{Colors: true}).Children(func() {
			ui.Text(c, label).FontSize(12.5).FontWeight(600).TextColor(ink)
			ui.Text(c, appstate.CountBadge(len(visible))).Grow(1).FontSize(11.5).TextColor(theme.SailInkMuted)
			if active && !server.Demo && theme.SailSmallButton(c.Key("tools-close-write"), i18n.T("services.tools.close_write")).
				Disabled(st.toolBatchBusy).Clicked() {
				ids := enabledToolIDs(srvTools, true)
				u.applyToolBatch(st, server.ID, srvTools, ids, i18n.T("services.tools.closed_write"))
			}
		})
		for index, t := range visible {
			u.renderServiceToolRow(c, st, server, t, index == len(visible)-1)
		}
	})
}

func (u *Page) renderServiceToolsEmptyState(c *ui.Context, st *ServicesPageState, server apitypes.Server, hasTools bool) {
	ui.Column(c).FillWidth().Padding(20).Children(func() {
		if hasTools {
			theme.SailEmptyState(c, i18n.T("services.tools.no_match"), "", i18n.T("services.tools.clear_filters"), func() {
				st.toolQuery = ""
				st.toolFilter = 0
				st.toolKind = 0
			})
			return
		}
		switch {
		case server.Kind == "http" && !server.Demo:
			theme.SailEmptyState(c, i18n.T("services.tools.empty"), "", i18n.T("services.detail.add_http_tool"), func() { st.httpTool.open() })
		case server.Kind == "mcp" && !server.Demo:
			theme.SailEmptyState(c, i18n.T("services.tools.not_synced"), "", i18n.T("services.detail.sync_tools"), func() { u.syncServerTools(st, server) })
		default:
			theme.SailEmptyState(c, i18n.T("services.tools.empty"), "", "", nil)
		}
	})
}

func (u *Page) renderServiceToolRow(c *ui.Context, st *ServicesPageState, server apitypes.Server, t apitypes.Tool, isLast bool) {
	row := ui.Row(c.Key("tool-row-"+t.ID)).FillWidth().AlignItems(ui.Center).Gap(12).Padding(0, 14, 0, 0)
	if !isLast {
		row.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
	}
	if row.Hovered() {
		row.Background(theme.SailBgHover)
	}
	row.Children(func() {
		btn := ui.ButtonBase(c.Key("tool-open-"+t.ID)).Grow(1).MinWidth(0).Padding(9, 0, 9, 14).AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer)
		btn.Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, t.Name).Font("monospace").FontSize(13).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
				theme.SailDescSummary(c, t.Description, i18n.T("services.tools.no_description"), 1)
			})
			renderToolHits(c, u.Telemetry.ToolHitCounts[t.ID])
		})
		if btn.Clicked() {
			st.toolEdit.open(t)
		}
		if !server.Demo {
			enabled := t.Enabled
			if ui.Switch(c.Key("tool-sw-"+t.ID), &enabled).Label(i18n.T("services.tools.toggle", t.Name)).
				Disabled(st.toolBatchBusy).Changed() {
				u.toggleSingleTool(st, t.ID, enabled)
			}
		}
	})
}

func (u *Page) renderToolInspector(c *ui.Context, st *ServicesPageState, server apitypes.Server) {
	edit := &st.toolEdit
	t := *edit.tool
	defaults, hasDefaults := u.State.ToolDefaults[t.ID]
	editable := !server.Demo && !appstate.ServerIsCLI(server)
	ui.DialogBase(c.Key("tool-inspector-"+t.ID), &edit.show, func(backdrop, panel ui.Element) {
		backdrop.Background(theme.SailDrawerBackdrop).AlignItems(ui.End).Justify(ui.Start)
		theme.ApplyModalSurface(panel.Width(460).MaxWidthPercent(100).FillHeight()).Clip().
			Transition(ui.ElementTransition{Enter: &ui.Motion{XPercent: 100, Opacity: 1}})
		ui.Row(c).FillWidth().Padding(16, 20).Gap(8).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
				ui.Text(c, t.Name).Font("monospace").FontSize(16).Bold().TextColor(theme.SailInkStrong).SingleLine()
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, t.ID).Grow(1).MinWidth(0).Font("monospace").FontSize(12).
						TextColor(theme.SailInkMuted).SingleLine().TruncateMiddle().Tooltip(t.ID).Selectable()
					if theme.SailSmallButton(c.Key("tool-copy-id"), i18n.T("common.copy")).Clicked() {
						c.WriteClipboard(t.ID)
						u.Notify(i18n.T("services.detail.id_copied"))
					}
				})
			})
			if theme.SailSmallButton(c.Key("tool-modal-close"), "×").Label(i18n.T("common.close")).Clicked() {
				edit.show = false
			}
		})
		ui.Scroll(c.Key("tool-edit-scroll")).Grow(1).FillWidth().Padding(16, 20).Gap(14).Children(func() {
			if edit.errMsg != "" {
				theme.SailAlertBox(c, theme.ToneDanger, i18n.T("services.tool.error_title"), edit.errMsg)
			}
			renderToolHits(c, u.Telemetry.ToolHitCounts[t.ID])
			ui.Column(c).FillWidth().Gap(5).Children(func() {
				configLabel(c, i18n.T("services.tool.description"))
				if editable {
					ui.TextArea(c.Key("tool-edit-desc"), &edit.desc).Height(96).FillWidth().Disabled(edit.busy)
				} else {
					theme.SailDescriptionDetail(c, "tool-description-"+t.ID, t.Description)
				}
			})
			if editable {
				configSwitch(c.Key("tool-edit-write"), i18n.T("common.write_operation"), &edit.write, edit.busy)
			}
			schema := "{}"
			if t.InputSchema != nil {
				schema = telemetry.PrettyJSON(t.InputSchema)
			}
			theme.SailCodeBlock(c, "Input Schema", schema, func() { u.Notify(i18n.T("services.tool.schema_copied")) })
			configLabel(c, i18n.T("services.tool.upstream_description"))
			if hasDefaults {
				ui.Text(c, defaults.Description).FontSize(12).TextColor(theme.SailInkMuted).Selectable()
			} else {
				ui.Text(c, i18n.T("services.tool.defaults_unavailable")).FontSize(12).TextColor(theme.SailInkMuted)
			}
		})
		ui.Row(c).FillWidth().Padding(12, 20).Gap(8).AlignItems(ui.Center).
			BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider).Children(func() {
			if theme.SailSmallButton(c.Key("tool-sandbox"), i18n.T("overview.tool.sandbox")).Clicked() {
				edit.show = false
				u.OpenPlaygroundReplay(i18n.T("overview.tool.replay_with", t.Name))
			}
			ui.Box(c).Grow(1)
			if editable {
				if theme.SailSmallButton(c.Key("tool-reset"), i18n.T("services.tool.restore_default")).
					Disabled(edit.busy || !hasDefaults).Clicked() {
					edit.desc, edit.write = defaults.Description, !defaults.ReadOnly
				}
				if theme.SailPrimaryButton(c.Key("tool-edit-save"), i18n.T("services.tool.save")).
					Disabled(edit.busy || st.toolBatchBusy || (edit.desc == t.Description && edit.write == !t.ReadOnly)).Clicked() {
					u.saveEditedTool(st, t)
				}
			}
		})
	})
}

func (u *Page) renderAddHTTPToolModal(c *ui.Context, st *ServicesPageState, server apitypes.Server) {
	ui.DialogBase(c.Key("add-http-tool-dialog-"+server.ID), &st.httpTool.show, func(backdrop, panel ui.Element) {
		backdrop.Background(theme.SailModalBackdrop)
		panel.Width(600).
			MaxWidthPercent(92).
			MaxHeightPercent(88).
			Padding(22).
			Gap(14)
		theme.ApplyModalSurface(panel)

		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, i18n.T("services.detail.add_http_tool")).FontSize(17).Bold().TextColor(theme.SailInkStrong)
			if theme.SailSmallButton(c.Key("http-tool-close"), i18n.T("common.close")).Clicked() {
				st.httpTool.show = false
			}
		})

		if st.httpTool.errMsg != "" {
			theme.SailAlertBox(c, theme.ToneDanger, i18n.T("services.http_tool.error_title"), st.httpTool.errMsg)
		}

		ui.Scroll(c.Key("http-tool-scroll")).Grow(1).FillWidth().MaxHeight(440).Gap(10).Children(func() {
			renderAddHTTPToolFields(c, st)
		})

		ui.Row(c).FillWidth().Padding(8, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(theme.SailBorder).
			AlignItems(ui.Center).Justify(ui.End).Gap(8).Children(func() {
			if theme.SailButton(c.Key("http-tool-cancel"), i18n.T("common.cancel")).Disabled(st.httpTool.busy).Clicked() {
				st.httpTool.show = false
			}
			lbl := i18n.T("services.http_tool.save")
			if st.httpTool.busy {
				lbl = i18n.T("common.saving")
			}
			if theme.SailPrimaryButton(c.Key("http-tool-submit"), lbl).Disabled(st.httpTool.busy).Clicked() {
				u.submitAddHTTPTool(st, server.ID)
			}
		})
	})
}

func renderAddHTTPToolFields(c *ui.Context, st *ServicesPageState) {
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Column(c).Grow(2).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.http_tool.name_required")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			theme.SailTextInput(c.Key("http-tool-name"), &st.httpTool.name).
				Font("monospace").
				Placeholder("search_documents").
				FillWidth()
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.http_tool.method")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			if theme.SailSelect(c.Key("http-tool-method"), &st.httpTool.method, []string{"GET", "POST", "PUT", "PATCH", "DELETE"}).
				FillWidth().
				Changed() {
				st.httpTool.readOnly = st.httpTool.method == "GET"
			}
		})
	})

	ui.Column(c).FillWidth().Gap(5).Children(func() {
		ui.Text(c, i18n.T("services.http_tool.path_required")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
		ui.TextInput(c.Key("http-tool-path"), &st.httpTool.path).
			Font("monospace").
			Placeholder("/documents/search").
			FillWidth()
	})

	ui.Column(c).FillWidth().Gap(5).Children(func() {
		ui.Text(c, i18n.T("services.http_tool.description_required")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
		ui.TextInput(c.Key("http-tool-desc"), &st.httpTool.desc).FillWidth()
	})

	ui.Column(c).FillWidth().Gap(5).Children(func() {
		ui.Text(c, i18n.T("services.http_tool.schema")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
		ui.TextArea(c.Key("http-tool-schema"), &st.httpTool.schema).
			Font("monospace").
			FontSize(12).
			Height(150).
			FillWidth()
	})

	ui.Checkbox(c.Key("http-tool-ro"), &st.httpTool.readOnly, i18n.T("services.tool.read_only_label"))
}

func (u *Page) syncServerTools(st *ServicesPageState, server apitypes.Server) {
	if u.Client == nil || st.syncingServerID != "" {
		return
	}
	st.syncingServerID = server.ID
	u.RunAsync(func() error {
		defer u.UpdateUI(func() { st.syncingServerID = "" })
		timeout := 35 * time.Second
		if server.OAuth {
			timeout = 305 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		imported, err := u.Client.SyncServer(ctx, server.ID)
		if err != nil {
			return err
		}
		if err := u.RefreshSync(); err != nil {
			return err
		}
		u.Notify(fmt.Sprintf(i18n.T("services.toast.synced"), imported))
		return nil
	})
}

func (u *Page) applyServerToolWhitelist(st *ServicesPageState, serverID string, ids []string, msg string) {
	if u.Client == nil || st.toolBatchBusy {
		return
	}
	st.toolBatchBusy = true
	if ids == nil {
		ids = []string{}
	}
	u.RunAsync(func() error {
		defer u.UpdateUI(func() { st.toolBatchBusy = false })
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := u.Client.EnableServerTools(ctx, serverID, ids); err != nil {
			return err
		}
		if err := u.RefreshSync(); err != nil {
			return err
		}
		u.Notify(fmt.Sprintf(i18n.T("services.toast.whitelist_applied"), msg, len(ids)))
		return nil
	})
}

func enabledToolIDs(tools []apitypes.Tool, readOnly bool) []string {
	ids := []string{}
	for _, t := range tools {
		if t.Enabled && (!readOnly || t.ReadOnly) {
			ids = append(ids, t.ID)
		}
	}
	slices.Sort(ids)
	return ids
}

func (u *Page) applyToolBatch(st *ServicesPageState, serverID string, tools []apitypes.Tool, ids []string, message string) {
	before := enabledToolIDs(tools, false)
	slices.Sort(ids)
	if u.Client == nil || st.toolBatchBusy || slices.Equal(before, ids) {
		return
	}
	st.toolBatchBusy = true
	u.RunAsync(func() error {
		defer u.UpdateUI(func() { st.toolBatchBusy = false })
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := u.Client.EnableServerTools(ctx, serverID, ids); err != nil {
			return err
		}
		if err := u.RefreshSync(); err != nil {
			return err
		}
		u.UpdateUI(func() {
			if u.ActiveServiceID() == serverID {
				st.undoWhitelist = &whitelistUndo{serverID, before, ids, message}
			}
		})
		return nil
	})
}

func (u *Page) undoToolWhitelist(st *ServicesPageState, undo *whitelistUndo) {
	tools, _ := collectServerTools(u.State.Registry.Tools, undo.serverID)
	if !slices.Equal(enabledToolIDs(tools, false), undo.after) {
		u.Notify(i18n.T("services.tools.undo_conflict"))
		return
	}
	u.applyServerToolWhitelist(st, undo.serverID, undo.before, i18n.T("services.tools.undo_done"))
}

func (u *Page) toggleSingleTool(st *ServicesPageState, toolID string, enabled bool) {
	if u.Client == nil || st.toolBatchBusy {
		return
	}
	st.toolBatchBusy = true
	u.RunAsync(func() error {
		defer u.UpdateUI(func() { st.toolBatchBusy = false })
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := u.Client.PatchTool(ctx, toolID, apitypes.PatchToolRequest{Enabled: &enabled}); err != nil {
			return err
		}
		return u.RefreshSync()
	})
}

func (u *Page) saveEditedTool(st *ServicesPageState, orig apitypes.Tool) {
	if u.Client == nil || st.toolEdit.busy || st.toolBatchBusy {
		return
	}
	st.toolEdit.errMsg = ""
	desc, readOnly := strings.TrimSpace(st.toolEdit.desc), !st.toolEdit.write
	patch := apitypes.PatchToolRequest{Description: &desc, ReadOnly: &readOnly}

	st.toolEdit.busy = true
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := u.Client.PatchTool(ctx, orig.ID, patch); err != nil {
			if apiclient.IsUnauthorized(err) {
				u.UpdateUI(func() { st.toolEdit.busy = false })
				return err
			}
			u.UpdateUI(func() {
				st.toolEdit.busy = false
				st.toolEdit.errMsg = formatAPIError(err)
			})
			return nil
		}
		if err := u.RefreshSync(); err != nil {
			u.UpdateUI(func() { st.toolEdit.busy = false })
			if apiclient.IsUnauthorized(err) {
				return err
			}
		}
		u.UpdateUI(func() {
			st.toolEdit.busy = false
			st.toolEdit.show = false
		})
		u.Notify(i18n.T("services.toast.tool_saved"))
		return nil
	})
}

func (u *Page) submitAddHTTPTool(st *ServicesPageState, serverID string) {
	if u.Client == nil || st.httpTool.busy {
		return
	}
	st.httpTool.errMsg = ""
	payload, err := st.httpTool.buildPayload(serverID)
	if err != nil {
		st.httpTool.errMsg = err.Error()
		return
	}

	st.httpTool.busy = true
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := u.Client.SaveTool(ctx, payload); err != nil {
			if apiclient.IsUnauthorized(err) {
				u.UpdateUI(func() { st.httpTool.busy = false })
				return err
			}
			u.UpdateUI(func() {
				st.httpTool.busy = false
				st.httpTool.errMsg = formatAPIError(err)
			})
			return nil
		}
		if err := u.RefreshSync(); err != nil {
			u.UpdateUI(func() { st.httpTool.busy = false })
			if apiclient.IsUnauthorized(err) {
				return err
			}
		}
		u.UpdateUI(func() {
			st.httpTool.busy = false
			st.httpTool.show = false
		})
		u.Notify(i18n.T("services.toast.http_tool_created"))
		return nil
	})
}
