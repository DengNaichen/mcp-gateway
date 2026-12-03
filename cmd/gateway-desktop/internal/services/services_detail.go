package services

import (
	"fmt"
	"strings"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/telemetry"
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

type serviceDetailState struct {
	detailServerID    string
	DetailSubtab      int // 0=工具白名单, 1=连接与认证配置, 2=健康与维护概览
	toolQuery         string
	toolFilter        int // 0=全部, 1=已启用, 2=未启用, 3=仅只读
	toolPage          int
	toolBatchBusy     bool
	confirmDeactivate bool
	deactivateBusy    bool
}

type ServiceConnFormState struct {
	connHydratedID       string
	connMode             int // 0=表单视图, 1=JSON 定义
	ConnName             string
	connDesc             string
	ConnEndpoint         string
	connCommand          string
	connWorkDir          string
	connArgsText         string
	connEnvText          string
	ConnHeadersText      string
	connOAuth            bool
	connRedactEmails     bool
	connRedactFieldsText string
	connRawJSON          string
	connBusy             bool
	connError            string
}

type connSaveMode uint8

const (
	connSaveOnly connSaveMode = iota
	connSaveAndTest
)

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
	readiness := u.ReadinessForServer(server, srvTools)

	u.renderServiceDetailTopBar(c, st, server)

	theme.SailSectionHeader(c, server.Name, "", func() {
		u.renderServiceDetailHeaderActions(c, st, server, readiness)
	})

	switch ui.AlertDialog(
		c.Key("deactivate-alert-"+server.ID),
		&st.confirmDeactivate,
		fmt.Sprintf(i18n.T("services.confirm.deactivate_title"), server.Name),
		i18n.T("services.confirm.deactivate_body"),
		i18n.T("common.cancel"),
		i18n.T("services.confirm.deactivate_confirm"),
	) {
	case 1:
		u.deactivateService(st, server)
	}

	u.renderServiceDetailSummaryCard(c, server, readiness, counts)
	u.renderServiceDetailReadinessBanner(c, st, server, readiness, srvTools)
	u.renderServiceDetailSubtab(c, st, server, srvTools, counts.enabled)
}

func (u *Page) renderServiceDetailTopBar(c *ui.Context, st *ServicesPageState, server apitypes.Server) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		backBtn := ui.ButtonBase(c.Key("svc-back-btn")).
			Padding(5, 10).
			Radius(6).
			Background(theme.SailBgSubtle).
			Cursor(ui.CursorPointer)
		if backBtn.Hovered() {
			backBtn.Background(theme.SailBgHover)
		}
		backBtn.Children(func() {
			ui.Text(c, i18n.T("services.detail.back")).FontSize(12.5).FontWeight(500).TextColor(theme.SailInkBody).SingleLine()
		})
		if backBtn.Clicked() {
			u.ClearActiveService()
			st.detailServerID = ""
		}

		if theme.SailSmallButton(c.Key("detail-open-catalog-"+server.ID), i18n.T("services.detail.open_in_catalog")).Clicked() {
			u.OpenCatalogFilter(server.ID, "")
		}
	})
}

func (u *Page) renderServiceDetailHeaderActions(
	c *ui.Context,
	st *ServicesPageState,
	server apitypes.Server,
	readiness appstate.ServiceReadiness,
) {
	ui.Text(c, ServiceProtocolTag(server)).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
	if server.Demo {
		ui.Text(c, i18n.T("common.demo")).FontSize(12).TextColor(theme.SailInkFaint).SingleLine()
		return
	}

	if readiness.BadgeLabel != "" {
		theme.SailBadgeDot(c, readiness.BadgeLabel, readiness.BadgeTone)
	} else {
		theme.SailQuietStatus(c, readiness.StatusLabel, readiness.DotColor, theme.SailInkBody)
	}

	enabledVal := server.Enabled
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		swLbl := i18n.T("common.disabled")
		if enabledVal {
			swLbl = i18n.T("common.enabled")
		}
		ui.Text(c, swLbl).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
		sw := ui.Switch(c.Key("detail-srv-sw-"+server.ID), &enabledVal).
			Label(i18n.T("services.detail.enable_label")).
			Disabled(st.toggleBusyID == server.ID)
		if sw.Changed() {
			u.toggleServerEnabled(st, server, enabledVal)
		}
	})

	probeLabel := i18n.T("common.test_connection")
	if st.connBusy {
		probeLabel = i18n.T("common.testing")
	}
	if theme.SailSmallButton(c.Key("detail-probe-"+server.ID), probeLabel).
		Disabled(st.connBusy || st.syncingServerID != "").
		Clicked() {
		u.probeServerConnection(st, server)
	}

	if server.Kind == "mcp" {
		syncLabel := i18n.T("services.detail.sync_tools")
		if st.syncingServerID == server.ID {
			syncLabel = i18n.T("common.syncing")
		}
		if theme.SailSmallButton(c.Key("detail-sync-"+server.ID), syncLabel).
			Disabled(st.syncingServerID != "" || st.connBusy).
			Clicked() {
			u.syncServerTools(st, server)
		}
	}

	if server.Kind == "http" {
		if theme.SailPrimaryButton(c.Key("detail-add-http-tool"), i18n.T("services.detail.add_http_tool")).
			Padding(5, 11).
			FontSize(12.5).
			Clicked() {
			st.httpTool.open()
		}
	}

	if theme.SailDangerButton(c.Key("detail-del-btn-"+server.ID), i18n.T("common.disable")).
		Disabled(st.deactivateBusy).
		Clicked() {
		st.confirmDeactivate = true
	}
}

func (u *Page) renderServiceDetailSummaryCard(
	c *ui.Context,
	server apitypes.Server,
	readiness appstate.ServiceReadiness,
	counts serviceToolCounts,
) {
	target := ServerTargetText(server)
	theme.SailCard(c, func() {
		if strings.TrimSpace(server.Description) != "" {
			theme.SailDescriptionDetail(c, "svc-desc-"+server.ID, server.Description)
			ui.Box(c).FillWidth().Height(1).Background(theme.SailDivider)
		}

		ui.Row(c).FillWidth().Gap(24).AlignItems(ui.Center).Justify(ui.SpaceBetween).Wrap().Children(func() {
			ui.Row(c).Gap(24).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Column(c).Gap(3).Children(func() {
					ui.Text(c, i18n.T("services.field.service_id")).FontSize(11.5).TextColor(theme.SailInkMuted)
					ui.Text(c, server.ID).Font("monospace").FontSize(12.5).TextColor(theme.SailInkStrong).Selectable()
				})

				ui.Column(c).MinWidth(180).MaxWidth(480).Gap(3).Children(func() {
					lbl := i18n.T("services.field.endpoint")
					switch {
					case appstate.ServerIsCLI(server):
						lbl = i18n.T("services.cli.command_label")
					case server.Kind == "mcp" && server.Transport == "stdio":
						lbl = i18n.T("services.field.command")
					}
					ui.Text(c, lbl).FontSize(11.5).TextColor(theme.SailInkMuted)
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, target).Font("monospace").FontSize(12.5).TextColor(theme.SailInkStrong).SingleLine().TruncateMiddle().Tooltip(target).Selectable()
						if theme.SailSmallButton(c.Key("detail-copy-target"), i18n.T("common.copy")).Padding(2, 7).FontSize(11).Clicked() {
							c.WriteClipboard(target)
							u.Notify(i18n.T("services.toast.endpoint_copied"))
						}
					})
				})
				if appstate.ServerIsCLI(server) {
					u.renderServiceCLIDigest(c, server)
				}
			})

			renderServiceDetailMetrics(c, readiness, counts)
		})
	})
}

func renderServiceDetailMetrics(c *ui.Context, readiness appstate.ServiceReadiness, counts serviceToolCounts) {
	ui.Row(c).Gap(18).AlignItems(ui.Center).Wrap().Children(func() {
		if readiness.CredSummary != "" {
			ui.Column(c).Gap(3).AlignItems(ui.End).Children(func() {
				ui.Text(c, i18n.T("services.field.credentials")).FontSize(11.5).TextColor(theme.SailInkMuted)
				credColor := theme.SailInkStrong
				if readiness.CredDanger {
					credColor = theme.SailDangerInk
				}
				ui.Text(c, readiness.CredSummary).
					FontSize(12.5).
					FontWeight(600).
					TextColor(credColor).
					SingleLine()
			})
		}

		ui.Column(c).Gap(3).AlignItems(ui.End).Children(func() {
			ui.Text(c, i18n.T("services.field.open_tools")).FontSize(11.5).TextColor(theme.SailInkMuted)
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("%d / %d", counts.enabled, counts.total)).
					FontSize(13.5).
					FontWeight(600).
					FontFeatures("tnum").
					TextColor(theme.SailInkStrong)
				if counts.writable > 0 {
					theme.SailBadge(c, fmt.Sprintf(i18n.T("common.write_badge"), counts.writable), theme.ToneWarning)
				}
			})
		})

		if readiness.CheckDisplay != appstate.CheckDisplayNone && readiness.CheckLabel != "" {
			ui.Column(c).Gap(3).AlignItems(ui.End).Children(func() {
				ui.Text(c, i18n.T("common.last_check")).FontSize(11.5).TextColor(theme.SailInkMuted)
				renderServiceCheckBadge(c, readiness)
			})
		}
	})
}

func renderServiceCheckBadge(c *ui.Context, readiness appstate.ServiceReadiness) {
	switch readiness.CheckDisplay {
	case appstate.CheckDisplayDanger:
		theme.SailBadge(c, readiness.CheckLabel, theme.ToneDanger)
	case appstate.CheckDisplayWarn:
		theme.SailBadge(c, readiness.CheckLabel, theme.ToneWarning)
	case appstate.CheckDisplaySuccess:
		theme.SailQuietStatus(c, readiness.CheckLabel, theme.SailSuccessInk, theme.SailInkBody)
	default:
		ui.Text(c, readiness.CheckLabel).FontSize(12).Font("monospace").TextColor(theme.SailInkMuted).SingleLine()
	}
}

func (u *Page) renderServiceDetailReadinessBanner(
	c *ui.Context,
	st *ServicesPageState,
	server apitypes.Server,
	readiness appstate.ServiceReadiness,
	srvTools []apitypes.Tool,
) {
	renderReadinessActionBanner(
		c,
		"detail-readiness-"+server.ID,
		readiness,
		st.connBusy || st.toolBatchBusy || st.credentialBusy,
		func() {
			switch readiness.AlertAction {
			case appstate.ReadinessActionFillCreds:
				st.DetailSubtab = 1
				st.connMode = 0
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
	switch {
	case appstate.ServerIsCLI(server):
		// Controlled CLI tools are generated and maintained by the gateway, so
		// the health & maintenance tab does not apply.
		if st.DetailSubtab > 1 {
			st.DetailSubtab = 0
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Segmented(
				c.Key("detail-subtab-"+server.ID),
				&st.DetailSubtab,
				fmt.Sprintf(i18n.T("services.tools.whitelist_tab"), len(srvTools)),
				i18n.T("services.tabs.connection"),
			)
		})
	case !server.Demo:
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Segmented(
				c.Key("detail-subtab-"+server.ID),
				&st.DetailSubtab,
				fmt.Sprintf(i18n.T("services.tools.whitelist_tab"), len(srvTools)),
				i18n.T("services.tabs.connection"),
				i18n.T("services.tabs.health"),
			)
		})
	default:
		st.DetailSubtab = 0
	}

	switch st.DetailSubtab {
	case 0:
		u.renderServiceToolsTab(c, st, server, srvTools, enabledCount)
	case 1:
		u.renderServiceConnectionTab(c, st, server)
	case 2:
		u.renderServiceMaintenanceTab(c, st, server)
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
	st.connRedactEmails = server.RedactEmails
	st.connRedactFieldsText = strings.Join(server.RedactFields, ", ")
	st.connRawJSON = telemetry.PrettyJSON(server)
	st.connError = ""
}

func (st *ServiceConnFormState) BuildServerFromConnForm(orig apitypes.Server) (apitypes.Server, error) {
	out := orig
	out.Name = strings.TrimSpace(st.ConnName)
	out.Description = strings.TrimSpace(st.connDesc)
	out.RedactEmails = st.connRedactEmails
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
