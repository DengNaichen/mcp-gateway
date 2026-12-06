package services

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/telemetry"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

type serviceDetailState struct {
	detailServerID string
	DetailSubtab   int // tools or configuration
	toolQuery      string
	toolFilter     int // all, enabled, disabled
	toolKind       int // all, write, read-only
	toolSort       int
	undoWhitelist  *whitelistUndo
	toolBatchBusy  bool
	confirmDelete  bool
	deleteBusy     bool
}

type ServiceConnFormState struct {
	connHydratedID       string
	connAdvanced         bool
	connBaseline         string
	ConnName             string
	connDesc             string
	ConnEndpoint         string
	connCommand          string
	connWorkDir          string
	connArgsText         string
	connEnvText          string
	ConnHeadersText      string
	connOAuth            bool
	connAutoSync         bool
	connRedactEmails     bool
	connRedactFieldsText string
	connBusy             bool
	connError            string
}

func collectServerTools(tools []apitypes.Tool, serverID string) ([]apitypes.Tool, serviceToolCounts) {
	var srvTools []apitypes.Tool
	for _, t := range tools {
		if t.ServerID == serverID {
			srvTools = append(srvTools, t)
		}
	}
	return srvTools, summarizeServiceTools(srvTools)
}

func (u *Page) RenderServiceDetail(c *ui.Context, st *ServicesPageState, server apitypes.Server) {
	st.EnterDetail(server.ID)

	srvTools, counts := collectServerTools(u.State.Registry.Tools, server.ID)
	readiness := u.ReadinessForServer(server)

	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, server.Name).FontSize(23).Bold().TextColor(theme.SailInkStrong).SingleLine().Tooltip(server.Name)
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				theme.SailQuietStatus(c, cmp.Or(readiness.StatusLabel, readiness.BadgeLabel), readiness.DotColor, theme.SailInkMuted)
				if readiness.CredSummary != "" {
					detailMeta(c, readiness.CredSummary)
				}
				detailMeta(c, i18n.T("services.detail.open_count", counts.enabled, counts.total))
				if counts.writable > 0 {
					theme.SailBadge(c, i18n.T("common.write_badge", counts.writable), theme.ToneWarning)
				} else {
					detailMeta(c, i18n.T("services.tools.filter_read_only"))
				}
			})
		})
		u.renderServiceDetailHeaderActions(c, st, server)
	})

	if ui.AlertDialog(c.Key("delete-service-"+server.ID), &st.confirmDelete,
		i18n.T("services.detail.delete_title", server.Name), i18n.T("services.detail.delete_body"),
		i18n.T("common.cancel"), i18n.T("services.detail.delete")) == 1 {
		u.deleteService(st, server)
	}

	u.renderServiceDetailReadinessBanner(c, st, server, readiness, srvTools)
	u.renderServiceDetailSubtab(c, st, server, srvTools, counts.enabled)
}

func detailMeta(c *ui.Context, text string) {
	ui.Text(c, "·").FontSize(12).TextColor(theme.SailInkFaint)
	ui.Text(c, text).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
}

func (u *Page) renderServiceDetailHeaderActions(c *ui.Context, st *ServicesPageState, server apitypes.Server) {
	if server.Demo {
		ui.Text(c, i18n.T("common.demo")).FontSize(12).TextColor(theme.SailInkFaint)
		return
	}
	ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
		enabled := server.Enabled
		enableLabel := i18n.T("common.disabled")
		if enabled {
			enableLabel = i18n.T("common.enabled")
		}
		ui.Text(c, enableLabel).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
		if ui.Switch(c.Key("detail-srv-sw-"+server.ID), &enabled).
			Label(i18n.T("services.detail.enable_label")).Disabled(st.toggleBusyID == server.ID || st.connBusy || st.deleteBusy).Changed() {
			u.toggleServerEnabled(st, server, enabled)
		}
		switch server.Kind {
		case "mcp":
			label := i18n.T("services.detail.sync_tools")
			if st.syncingServerID == server.ID {
				label = i18n.T("common.syncing")
			}
			if theme.SailSmallButton(c.Key("detail-sync-"+server.ID), label).
				Disabled(st.syncingServerID != "" || st.connBusy || st.deleteBusy).Clicked() {
				u.syncServerTools(st, server)
			}
		case "http":
			if theme.SailSmallButton(c.Key("detail-add-http-tool"), i18n.T("services.detail.add_http_tool")).Clicked() {
				st.httpTool.open()
			}
		}
		theme.SailSmallButton(c.Key("detail-more-"+server.ID), "⋯").
			Label(i18n.T("ops.more-actions-for", server.Name)).Disabled(st.deleteBusy).
			PopoverMenuButton(func(menu *ui.Menu) {
				if menu.Item(i18n.T("common.test_connection")).Disabled(st.connBusy || st.syncingServerID != "").Chosen() {
					u.probeServerConnection(st, server)
				}
				if menu.Item(i18n.T("services.detail.copy_endpoint")).Disabled(server.Endpoint == "").Chosen() {
					c.WriteClipboard(server.Endpoint)
					u.Notify(i18n.T("services.toast.endpoint_copied"))
				}
				if menu.Item(i18n.T("services.detail.copy_id")).Chosen() {
					c.WriteClipboard(server.ID)
					u.Notify(i18n.T("services.detail.id_copied"))
				}
				if menu.Item(i18n.T("services.detail.delete")).Disabled(st.connBusy || st.syncingServerID != "").Chosen() {
					st.confirmDelete = true
				}
			})
	})
}

func (u *Page) deleteService(st *ServicesPageState, server apitypes.Server) {
	if u.Client == nil || st.deleteBusy {
		return
	}
	st.deleteBusy = true
	u.RunAsync(func() error {
		defer u.UpdateUI(func() { st.deleteBusy = false })
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := u.Client.DeleteServer(ctx, server.ID); err != nil {
			return err
		}
		u.UpdateUI(func() {
			if u.ActiveServiceID() == server.ID {
				u.ClearActiveService()
				st.Subtab = 0
			}
		})
		u.Notify(i18n.T("services.detail.deleted", server.Name))
		return u.RefreshSync()
	})
}

func (u *Page) renderServiceDetailReadinessBanner(
	c *ui.Context,
	st *ServicesPageState,
	server apitypes.Server,
	readiness appstate.ServiceReadiness,
	srvTools []apitypes.Tool,
) {
	switch readiness.AlertAction {
	case appstate.ReadinessActionOAuthSignIn:
		readiness.AlertActionLabel = i18n.T("services.detail.reauthorize")
	case appstate.ReadinessActionProbe:
		if readiness.AlertTone == theme.ToneDanger {
			readiness.AlertActionLabel = i18n.T("services.detail.retry")
		}
	}
	renderReadinessActionBanner(
		c,
		"detail-readiness-"+server.ID,
		readiness,
		st.connBusy || st.toolBatchBusy || st.credentialBusy,
		func() {
			switch readiness.AlertAction {
			case appstate.ReadinessActionFillCreds:
				st.DetailSubtab = 1
			case appstate.ReadinessActionOAuthSignIn, appstate.ReadinessActionProbe:
				u.probeServerConnection(st, server)
			case appstate.ReadinessActionEnableReadOnly:
				u.applyServerToolWhitelist(st, server.ID, readOnlyToolIDs(srvTools), i18n.T("services.toast.opened_read_only"))
			}
		},
		func(upg apitypes.OAuthUpgradeInfo) {
			u.switchServerToOAuth(st, server, upg)
		},
	)
}

func (u *Page) renderServiceDetailSubtab(
	c *ui.Context,
	st *ServicesPageState,
	server apitypes.Server,
	srvTools []apitypes.Tool,
	enabledCount int,
) {
	if server.Demo {
		st.DetailSubtab = 0
	} else {
		ui.Row(c).FillWidth().BorderWidth(0, 0, 1, 0).BorderColor(theme.SailBorder).Gap(4).Children(func() {
			for index, label := range []string{i18n.T("services.tabs.tools"), i18n.T("services.tabs.config")} {
				tab := ui.ButtonBase(c.Key(fmt.Sprintf("detail-tab-%d", index))).Padding(9, 12).Cursor(ui.CursorPointer).AlignItems(ui.Center).Gap(6)
				ink, weight, countInk := theme.SailInkMuted, 500, theme.SailInkFaint
				if st.DetailSubtab == index {
					tab.BorderWidth(0, 0, 2, 0).BorderColor(theme.SailAccent)
					ink, weight, countInk = theme.SailInkStrong, 600, theme.SailInkMuted
				} else if tab.Hovered() {
					ink = theme.SailInkStrong
				}
				tab.Children(func() {
					ui.Text(c, label).FontSize(13.5).FontWeight(weight).TextColor(ink)
					if index == 0 && len(srvTools) > 0 {
						ui.Text(c, appstate.CountBadge(len(srvTools))).FontSize(12).FontFeatures("tnum").TextColor(countInk)
					}
				})
				if tab.Clicked() {
					st.DetailSubtab = index
				}
			}
		})
	}

	switch st.DetailSubtab {
	case 0:
		u.renderServiceToolsTab(c, st, server, srvTools, enabledCount)
	case 1:
		u.renderServiceConnectionTab(c, st, server)
	}
}

func (st *ServiceConnFormState) HydrateConnForm(server apitypes.Server) {
	st.connHydratedID = server.ID
	st.ConnName = server.Name
	st.connDesc = server.Description
	st.ConnEndpoint = server.Endpoint
	st.connCommand = server.Command
	st.connWorkDir = server.WorkDir
	if len(server.Args) > 0 {
		st.connArgsText = telemetry.PrettyJSON(server.Args)
	} else {
		st.connArgsText = "[]"
	}
	if len(server.Env) > 0 {
		st.connEnvText = telemetry.PrettyJSON(server.Env)
	} else {
		st.connEnvText = "{}"
	}
	if len(server.Headers) > 0 {
		st.ConnHeadersText = telemetry.PrettyJSON(server.Headers)
	} else {
		st.ConnHeadersText = "{}"
	}
	st.connOAuth = server.OAuth
	st.connAutoSync = server.AutoSync
	st.connRedactEmails = server.RedactEmails
	st.connRedactFieldsText = strings.Join(server.RedactFields, ", ")
	st.connBaseline = st.connectionFormSnapshot()
	st.connError = ""
}

func (st *ServiceConnFormState) connectionFormSnapshot() string {
	return telemetry.PrettyJSON([]any{
		st.ConnName, st.connDesc, st.ConnEndpoint, st.connCommand, st.connWorkDir,
		st.connArgsText, st.connEnvText, st.ConnHeadersText, st.connOAuth,
		st.connAutoSync, st.connRedactEmails, st.connRedactFieldsText,
	})
}

func (st *ServiceConnFormState) connectionDirty() bool {
	return st.connectionFormSnapshot() != st.connBaseline
}

func (st *ServiceConnFormState) BuildServerFromConnForm(orig apitypes.Server) (apitypes.Server, error) {
	out := orig
	out.Name = strings.TrimSpace(st.ConnName)
	out.Description = strings.TrimSpace(st.connDesc)
	out.RedactEmails = st.connRedactEmails
	out.AutoSync = st.connAutoSync
	out.RedactFields = splitCommaList(st.connRedactFieldsText)

	if appstate.ServerIsCLI(out) {
		// The pinned executable and GH_TOKEN reference are not editable here.
		return out, nil
	}
	if out.Kind == "mcp" && out.Transport == "stdio" {
		out.Command = strings.TrimSpace(st.connCommand)
		out.WorkDir = strings.TrimSpace(st.connWorkDir)
		args, err := parseStringSliceJSON(st.connArgsText)
		if err != nil {
			return out, fmt.Errorf("%s: %w", i18n.T("services.err.args_format"), err)
		}
		env, err := parseStringMapJSON(st.connEnvText)
		if err != nil {
			return out, fmt.Errorf("%s: %w", i18n.T("services.err.env_format"), err)
		}
		out.Args = args
		out.Env = env
		out.OAuth = false
		out.Endpoint = ""
		out.Headers = nil
		return out, nil
	}

	if out.Kind == "http" {
		out.Transport = "http"
		out.OAuth = false
	} else {
		if out.Transport == "" {
			out.Transport = "http"
		}
		out.OAuth = st.connOAuth
	}
	out.Endpoint = strings.TrimSpace(st.ConnEndpoint)
	headers, err := parseStringMapJSON(st.ConnHeadersText)
	if err != nil {
		return out, fmt.Errorf("%s: %w", i18n.T("services.err.headers_format"), err)
	}
	out.Headers = headers
	out.Args = nil
	out.Env = nil
	return out, nil
}
