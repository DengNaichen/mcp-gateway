package catalog

import (
	"context"
	"fmt"
	"strings"
	"time"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/telemetry"
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"
	"gatewaylab/internal/uitext"

	"github.com/egoist/mygo/ui"
)

func (u *Page) renderCatalogDetailPanel(
	c *ui.Context,
	st *catalogPageState,
	tool apitypes.Tool,
	srv apitypes.Server,
	hits int,
) {
	st.edit.sync(tool)

	theme.ApplyCardElevation(
		ui.Column(c.Key("cat-detail-"+tool.ID)).
			Width(420).
			Shrink(0).
			Padding(20, 22).
			Gap(16).
			Radius(10).
			Background(theme.SailBgSurface),
	).Children(func() {
		// Top Status Row + Collapse Button (Badge Diet).
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			ui.Row(c).Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
				if tool.Enabled {
					theme.SailQuietStatus(c, i18n.T("ops.filter-enabled"), theme.SailSuccessInk, theme.SailInkStrong)
				} else {
					theme.SailQuietStatus(c, i18n.T("ops.filter-disabled"), theme.SailInkFaint, theme.SailInkMuted)
				}
				if tool.ReadOnly {
					ui.Text(c, i18n.T("ops.read-only")).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
				} else {
					theme.SailBadge(c, i18n.T("ops.write-access"), theme.ToneWarning)
				}
				if srv.Demo {
					ui.Text(c, i18n.T("ops.demo-badge")).FontSize(12).TextColor(theme.SailInkFaint).SingleLine()
				}
			})

			if theme.SailSmallButton(c.Key("cat-detail-close"), i18n.T("ops.collapse")).Clicked() {
				st.panelCollapsed = true
			}
		})

		// Tool Name & Copy ID.
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			ui.Text(c, tool.Name).
				Font("monospace").
				FontSize(16).
				Bold().
				TextColor(theme.SailInkStrong).
				Selectable()

			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, tool.ID).
					Grow(1).
					MinWidth(0).
					Font("monospace").
					FontSize(12).
					TextColor(theme.SailInkMuted).
					Selectable().
					SingleLine()

				if theme.SailSmallButton(c.Key("cat-copy-id-"+tool.ID), i18n.T("ops.copy-id")).Padding(2, 8).FontSize(11).Clicked() {
					c.WriteClipboard(tool.ID)
					u.Notify(i18n.T("ops.copied-tool-id", tool.ID))
				}
			})
		})

		// Borderless Quick Governance Switch + Sandbox Jump Surface.
		theme.SailSubtleCard(c, func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(10).Children(func() {
				ui.Text(c, i18n.T("ops.allowlist")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkStrong)
				enabledVal := tool.Enabled
				if ui.Switch(c.Key("cat-detail-sw-"+tool.ID), &enabledVal).
					Disabled(st.togglingIDs[tool.ID]).
					Label(i18n.T("ops.toggle-allowlist")).
					Changed() {
					u.catalogToggleToolWhitelist(st, tool)
				}
			})

			ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				if theme.SailSmallPrimaryButton(c.Key("cat-sandbox-jump-"+tool.ID), i18n.T("ops.sandbox-test")).Grow(1).Clicked() {
					intent := catalogBuildTestIntent(tool)
					u.OpenPlaygroundReplay(intent)
				}
				if theme.SailSmallButton(c.Key("cat-open-srv-"+tool.ID), i18n.T("ops.owning-service")).Clicked() {
					u.OpenServiceDetail(tool.ServerID)
				}
			})
		})

		// Detail Sub-tabs: 属性与 Schema | 编辑契约 | 完整 JSON.
		ui.Segmented(c.Key("cat-detail-tab"), &st.DetailTab, i18n.T("ops.props-schema"), i18n.T("ops.edit-contract"), i18n.T("ops.raw-json")).
			FillEqually().
			Label(i18n.T("ops.tool-detail-view"))

		switch st.DetailTab {
		case 1:
			if appstate.ServerIsCLI(srv) {
				ui.Text(c, i18n.T("ops.cli-contract-locked")).FontSize(12.5).LineHeight(1.5).TextColor(theme.SailInkMuted)
			} else {
				u.renderCatalogEditTab(c, st, tool)
			}
		case 2:
			theme.SailCodeBlock(c, "TOOL CONTRACT JSON", telemetry.PrettyJSON(tool), func() {
				u.Notify(i18n.T("ops.copied-contract-json"))
			})
		default:
			u.renderCatalogOverviewTab(c, tool, srv, hits)
		}
	})
}

func (u *Page) renderCatalogOverviewTab(c *ui.Context, tool apitypes.Tool, srv apitypes.Server, hits int) {
	srvDisplay := srv.Name
	if srvDisplay == "" {
		srvDisplay = tool.ServerID
	} else if srv.ID != "" && srv.Name != srv.ID {
		srvDisplay = fmt.Sprintf("%s (%s)", srv.Name, srv.ID)
	}

	accessDisplay := i18n.T("ops.access-rw")
	if tool.ReadOnly {
		accessDisplay = i18n.T("ops.access-ro")
	}

	// Structured Description Section (prominent lead + bullets + params + collapsible raw).
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, i18n.T("ops.description")).FontSize(12).FontWeight(600).TextColor(theme.SailInkMuted)
		theme.SailDescriptionDetail(c, "cat-desc-"+tool.ID, tool.Description)
	})

	ui.Box(c).FillWidth().Height(1).Background(theme.SailDivider)

	// Metadata rows (progressive disclosure of secondary fields).
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		theme.SailKeyValueRow(c, i18n.T("ops.full-tool-id"), tool.ID, true)
		theme.SailKeyValueRow(c, i18n.T("ops.owning-service"), srvDisplay, false)
		theme.SailKeyValueRow(c, i18n.T("ops.access-mode"), accessDisplay, false)
		theme.SailKeyValueRow(c, i18n.T("ops.recent-hits"), i18n.T("ops.hits-count", hits), false)
		if tool.Method != "" || tool.Path != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.http-mapping"), strings.TrimSpace(tool.Method+" "+tool.Path), true)
		}
		if appstate.ServerIsCLI(srv) {
			theme.SailKeyValueRow(c, i18n.T("ops.cli-subcommand"), appstate.CliCommandSummary(srv.ID, tool.ID), true)
		}
		if len(tool.Tags) > 0 {
			var cleanTags []string
			for _, tg := range tool.Tags {
				if v := strings.TrimSpace(tg); v != "" {
					cleanTags = append(cleanTags, "#"+v)
				}
			}
			if len(cleanTags) > 0 {
				theme.SailKeyValueRow(c, i18n.T("ops.tags"), strings.Join(cleanTags, "  "), true)
			}
		}
	})

	// input_schema formatted JSON preview with one-click copy.
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, i18n.T("ops.input-schema")).FontSize(12).FontWeight(600).TextColor(theme.SailInkMuted)
		schemaObj := any(tool.InputSchema)
		if len(tool.InputSchema) == 0 {
			schemaObj = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		theme.SailCodeBlock(c, "INPUT SCHEMA", telemetry.PrettyJSON(schemaObj), func() {
			u.Notify(i18n.T("ops.copied-input-schema"))
		})
	})

	if len(tool.Example) > 0 {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			ui.Text(c, i18n.T("ops.param-example")).FontSize(12).FontWeight(600).TextColor(theme.SailInkMuted)
			theme.SailCodeBlock(c, "EXAMPLE", telemetry.PrettyJSON(tool.Example), func() {
				u.Notify(i18n.T("ops.copied-example-args"))
			})
		})
	}
}

func (u *Page) renderCatalogEditTab(c *ui.Context, st *catalogPageState, tool apitypes.Tool) {
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, i18n.T("ops.read-only-mode")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkStrong)
			ui.Switch(c.Key("cat-edit-ro-"+tool.ID), &st.edit.readOnly).Label(i18n.T("ops.read-only-mode"))
		})

		ui.Column(c).FillWidth().Gap(5).Children(func() {
			ui.Text(c, i18n.T("ops.description")).FontSize(12).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextArea(c.Key("cat-edit-desc-"+tool.ID), &st.edit.desc).
				Lines(4, 8).
				FillWidth()
		})

		ui.Column(c).FillWidth().Gap(5).Children(func() {
			ui.Text(c, i18n.T("ops.tags-label")).FontSize(12).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextInput(c.Key("cat-edit-tags-"+tool.ID), &st.edit.tags).
				Placeholder("github, pr").
				FillWidth()
		})

		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.End).Gap(8).Children(func() {
			if theme.SailButton(c.Key("cat-edit-reset-"+tool.ID), i18n.T("ops.reset")).Disabled(st.edit.savingContract).Clicked() {
				st.edit.reset(tool)
			}
			saveLabel := i18n.T("ops.save-contract")
			if st.edit.savingContract {
				saveLabel = i18n.T("ops.saving")
			}
			if theme.SailPrimaryButton(c.Key("cat-edit-save-"+tool.ID), saveLabel).Disabled(st.edit.savingContract).Clicked() {
				u.catalogSaveToolMetadata(st, tool)
			}
		})
	})
}

// catalogToggleToolWhitelist toggles a single tool's enablement via POST /api/servers/{server_id}/tools.
func (u *Page) catalogToggleToolWhitelist(st *catalogPageState, target apitypes.Tool) {
	if u.Client == nil || u.State == nil || st.togglingIDs[target.ID] {
		return
	}
	wantEnabled := !target.Enabled
	nextIDs := make([]string, 0, 16)
	for _, t := range u.State.Registry.Tools {
		if t.ServerID != target.ServerID {
			continue
		}
		if t.ID == target.ID {
			if wantEnabled {
				nextIDs = append(nextIDs, t.ID)
			}
		} else if t.Enabled {
			nextIDs = append(nextIDs, t.ID)
		}
	}

	st.togglingIDs[target.ID] = true
	toolID := target.ID
	toolName := target.Name
	serverID := target.ServerID

	u.RunAsync(func() error {
		defer u.UpdateUI(func() {
			delete(st.togglingIDs, toolID)
		})
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := u.Client.EnableServerTools(ctx, serverID, nextIDs); err != nil {
			return err
		}
		if err := u.RefreshSync(); err != nil {
			return err
		}
		if wantEnabled {
			u.Notify(i18n.T("ops.tool-enabled-toast", toolName))
		} else {
			u.Notify(i18n.T("ops.tool-disabled-toast", toolName))
		}
		return nil
	})
}

func (u *Page) catalogSaveToolMetadata(st *catalogPageState, baseTool apitypes.Tool) {
	if u.Client == nil || st.edit.savingContract {
		return
	}
	updated := baseTool
	updated.Description = strings.TrimSpace(st.edit.desc)
	updated.ReadOnly = st.edit.readOnly
	updated.Tags = catalogSplitCSV(st.edit.tags)

	st.edit.savingContract = true
	u.RunAsync(func() error {
		defer u.UpdateUI(func() {
			st.edit.savingContract = false
		})
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := u.Client.SaveTool(ctx, updated); err != nil {
			return err
		}
		if err := u.RefreshSync(); err != nil {
			return err
		}
		u.UpdateUI(func() {
			st.DetailTab = 0
		})
		u.Notify(i18n.T("ops.contract-saved-toast", updated.Name))
		return nil
	})
}

func catalogSplitCSV(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，'
	})
	out := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, p := range parts {
		v := strings.TrimSpace(p)
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func catalogBuildTestIntent(tool apitypes.Tool) string {
	desc := uitext.CleanDescriptionSummary(tool.Description)
	if desc != "" {
		return i18n.T("ops.test-intent-with-desc", tool.Name, desc)
	}
	return i18n.T("ops.test-intent-call", tool.Name, tool.ID)
}

func catalogRenderSelect(c *ui.Context, key string, selected *string, options []catalogSelectOption, width float32) {
	currentLabel := *selected
	for _, opt := range options {
		if opt.Value == *selected {
			currentLabel = opt.Label
			break
		}
	}
	sel := ui.SelectBase(c.Key(key), selected)
	sel.Trigger.
		Width(width).
		Height(theme.SailControlHeightMd).
		Padding(0, 10).
		Gap(6).
		Radius(6).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Background(theme.SailBgSurface).
		Border(1, theme.SailBorder).
		Cursor(ui.CursorPointer)
	if sel.Trigger.Hovered() {
		sel.Trigger.Background(theme.SailBgHover).Border(1, theme.SailBorderStrong)
	}
	sel.Trigger.Children(func() {
		ui.Text(c, currentLabel).Grow(1).MinWidth(0).FontSize(12.5).TextColor(theme.SailInkStrong).SingleLine()
		ui.Icon(c, catalogIconChevron).Size(13, 13).TextColor(theme.SailInkMuted).Shrink(0)
	})
	sel.Popup(func(panel ui.Element) {
		panel.
			MinWidth(width).
			Margin(4, 0, 0, 0).
			Padding(4).
			Radius(8).
			Background(theme.SailBgSurface).
			Border(1, theme.SailBorder)
		theme.ApplyShadow(panel, theme.SailFloatingShadow)
		for _, opt := range options {
			o := opt
			item := sel.Item(o.Value).Padding(6, 10).Radius(5).Cursor(ui.CursorPointer)
			txtColor := theme.SailInkBody
			if item.Highlighted() {
				item.Background(theme.SailAccent)
				txtColor = theme.SailOnAccent
			} else if o.Value == *selected {
				item.Background(theme.SailAccentSoft)
				txtColor = theme.SailAccent
			}
			item.Children(func() {
				ui.Text(c, o.Label).FontSize(12.5).TextColor(txtColor).SingleLine()
			})
		}
	})
}
