package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

type serviceAddFormState struct {
	Show            bool
	Tab             int // 0=MCP Stdio, 1=MCP HTTP/SSE, 2=OpenAPI 导入, 3=粘贴 JSON, 4=受控 CLI（gh 预设）
	busy            bool
	errMsg          string
	Id              string
	name            string
	description     string
	command         string
	argsText        string
	envText         string
	workDir         string
	endpoint        string
	remoteProto     string // "MCP Streamable HTTP" or i18n.T("services.add.proto_sse")
	remoteOAuth     bool
	headersText     string
	openAPIBaseURL  string
	openAPISpecURL  string
	openAPISpecText string
	openAPIOpsText  string
	openAPIHeaders  string
	PasteText       string
	CliCommand      string
	CliSHA          string
	CliToken        string
}

type openAPIImportRequest struct {
	server    apitypes.Server
	specBytes []byte
	specURL   string
	opIDs     []string
}

func DefaultServiceAddFormState() serviceAddFormState {
	return serviceAddFormState{
		argsText:       "[]",
		envText:        "{}",
		headersText:    "{}",
		openAPIHeaders: "{}",
		remoteProto:    "MCP Streamable HTTP",
	}
}

func (s *serviceAddFormState) Open(tab int) {
	s.Show = true
	s.Tab = tab
	s.errMsg = ""
	s.CliToken = ""
	if s.argsText == "" {
		s.argsText = "[]"
	}
	if s.envText == "" {
		s.envText = "{}"
	}
	if s.headersText == "" {
		s.headersText = "{}"
	}
	if s.openAPIHeaders == "" {
		s.openAPIHeaders = "{}"
	}
	if s.remoteProto == "" {
		s.remoteProto = "MCP Streamable HTTP"
	}
}

func (s *serviceAddFormState) reset() {
	show, tab := s.Show, s.Tab
	*s = DefaultServiceAddFormState()
	s.Show = show
	s.Tab = tab
}

func (s *serviceAddFormState) resolveIdentity(fallbackPrefix string) (id, name string) {
	name = strings.TrimSpace(s.name)
	id = strings.TrimSpace(s.Id)
	if id == "" {
		id = slugServiceID(name, fallbackPrefix)
	}
	if name == "" {
		name = id
	}
	return id, name
}

func (s *serviceAddFormState) buildMCPServerPayload() (apitypes.Server, error) {
	id, name := s.resolveIdentity("mcp")
	payload := apitypes.Server{
		ID:          id,
		Name:        name,
		Description: strings.TrimSpace(s.description),
		Kind:        "mcp",
		Enabled:     true,
	}
	if s.Tab == 0 {
		cmd := strings.TrimSpace(s.command)
		if cmd == "" {
			return payload, errors.New(i18n.T("services.err.command_required"))
		}
		args, err := parseStringSliceJSON(s.argsText)
		if err != nil {
			return payload, errors.New(i18n.T("services.err.args_format", err.Error()))
		}
		env, err := parseStringMapJSON(s.envText)
		if err != nil {
			return payload, errors.New(i18n.T("services.err.env_format", err.Error()))
		}
		payload.Transport = "stdio"
		payload.Command = cmd
		payload.Args = args
		payload.Env = env
		payload.WorkDir = strings.TrimSpace(s.workDir)
		return payload, nil
	}

	ep := strings.TrimSpace(s.endpoint)
	if ep == "" {
		return payload, errors.New(i18n.T("services.err.endpoint_required"))
	}
	headers, err := parseStringMapJSON(s.headersText)
	if err != nil {
		return payload, errors.New(i18n.T("services.err.headers_format", err.Error()))
	}
	payload.Transport = "http"
	payload.Endpoint = ep
	payload.Headers = headers
	payload.OAuth = s.remoteOAuth
	return payload, nil
}

func (s *serviceAddFormState) buildOpenAPIServerPayload() (openAPIImportRequest, error) {
	id, name := s.resolveIdentity("api")
	baseURL := strings.TrimSpace(s.openAPIBaseURL)
	if baseURL == "" {
		return openAPIImportRequest{}, errors.New(i18n.T("services.err.base_url_required"))
	}
	headers, err := parseStringMapJSON(s.openAPIHeaders)
	if err != nil {
		return openAPIImportRequest{}, errors.New(i18n.T("services.err.headers_format", err.Error()))
	}
	specBytes := []byte(strings.TrimSpace(s.openAPISpecText))
	specURL := strings.TrimSpace(s.openAPISpecURL)
	if len(specBytes) == 0 && specURL == "" {
		return openAPIImportRequest{}, errors.New(i18n.T("services.err.openapi_required"))
	}
	return openAPIImportRequest{
		server: apitypes.Server{
			ID:          id,
			Name:        name,
			Description: strings.TrimSpace(s.description),
			Kind:        "http",
			Transport:   "http",
			Endpoint:    baseURL,
			Headers:     headers,
			Enabled:     true,
		},
		specBytes: specBytes,
		specURL:   specURL,
		opIDs:     splitCommaList(s.openAPIOpsText),
	}, nil
}

func (s *serviceAddFormState) ParsePasteJSON() {
	s.errMsg = ""
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.PasteText), &raw); err != nil {
		s.errMsg = i18n.T("services.err.json_parse", err.Error())
		return
	}
	if kind, ok := raw["kind"].(string); ok && kind != "" {
		s.applyGatewayServerPaste(raw, kind)
		return
	}
	s.applyMCPServersPaste(raw)
}

func (s *serviceAddFormState) applyGatewayServerPaste(raw map[string]any, kind string) {
	if id, _ := raw["id"].(string); id != "" {
		s.Id = id
	}
	if name, _ := raw["name"].(string); name != "" {
		s.name = name
	} else {
		s.name = s.Id
	}
	s.description, _ = raw["description"].(string)
	transport, _ := raw["transport"].(string)
	if kind == "cli" {
		s.CliCommand, _ = raw["command"].(string)
		s.CliSHA, _ = raw["command_sha256"].(string)
		s.Tab = ServiceAddTabCLI
		return
	}
	if kind == "http" {
		s.openAPIBaseURL, _ = raw["endpoint"].(string)
		s.openAPIHeaders = marshalMapOrDefault(raw["headers"])
		s.Tab = 2
		return
	}
	if transport == "stdio" {
		s.command, _ = raw["command"].(string)
		s.workDir, _ = raw["work_dir"].(string)
		s.argsText = marshalSliceOrDefault(raw["args"])
		s.envText = marshalMapOrDefault(raw["env"])
		s.Tab = 0
		return
	}
	s.endpoint, _ = raw["endpoint"].(string)
	s.headersText = marshalMapOrDefault(raw["headers"])
	s.remoteOAuth, _ = raw["oauth"].(bool)
	s.Tab = 1
}

func (s *serviceAddFormState) applyMCPServersPaste(raw map[string]any) {
	srvName := "my-server"
	entry := raw
	if mcpServers, ok := raw["mcpServers"].(map[string]any); ok {
		if len(mcpServers) != 1 {
			s.errMsg = i18n.T("services.add.paste_single")
			return
		}
		entry = nil
		for k, v := range mcpServers {
			srvName = k
			entry, _ = v.(map[string]any)
		}
	}
	if entry == nil {
		s.errMsg = i18n.T("services.add.paste_unrecognized")
		return
	}

	s.name = srvName
	s.Id = slugServiceID(srvName, "mcp")
	if cmd, _ := entry["command"].(string); cmd != "" {
		s.command = cmd
		s.workDir, _ = entry["cwd"].(string)
		s.argsText = marshalSliceOrDefault(entry["args"])
		s.envText = marshalMapOrDefault(entry["env"])
		s.Tab = 0
		return
	}
	s.endpoint, _ = entry["url"].(string)
	s.headersText = marshalMapOrDefault(entry["headers"])
	s.remoteOAuth, _ = entry["oauth"].(bool)
	if typ, _ := entry["type"].(string); strings.EqualFold(typ, "sse") {
		s.remoteProto = i18n.T("services.add.proto_sse")
	} else {
		s.remoteProto = "MCP Streamable HTTP"
	}
	s.Tab = 1
}

func (u *Page) RenderAddServiceModal(c *ui.Context, st *ServicesPageState) {
	ui.DialogBase(c.Key("add-service-dialog"), &st.Add.Show, func(backdrop, panel ui.Element) {
		backdrop.Background(theme.SailModalBackdrop)
		panel.Width(680).
			MaxWidthPercent(92).
			MaxHeightPercent(88).
			Padding(22).
			Gap(14)
		theme.ApplyModalSurface(panel)

		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, i18n.T("services.action.add")).FontSize(17).Bold().TextColor(theme.SailInkStrong)
			if theme.SailSmallButton(c.Key("add-modal-close"), i18n.T("common.close")).Clicked() {
				st.Add.Show = false
			}
		})

		if st.Add.Tab == ServiceAddTabCLI {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).MinWidth(0).Children(func() {
					ui.Text(c, i18n.T("services.cli.preset_title")).FontSize(13.5).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
					ui.Text(c, "CLI").FontSize(11.5).TextColor(theme.SailInkFaint).SingleLine()
				})
				if theme.SailSmallButton(c.Key("add-cli-back"), i18n.T("services.cli.other_methods")).Disabled(st.Add.busy).Clicked() {
					st.Add.Tab = 0
					st.Add.errMsg = ""
				}
			})
		} else {
			ui.Segmented(
				c.Key("add-svc-tabs"),
				&st.Add.Tab,
				i18n.T("services.add.tab_stdio"),
				i18n.T("services.add.tab_remote"),
				i18n.T("services.add.tab_openapi"),
				i18n.T("services.add.tab_paste"),
			).FillEqually()
		}

		if st.Add.errMsg != "" {
			theme.SailAlertBox(c, theme.ToneDanger, i18n.T("services.add.error_title"), st.Add.errMsg)
		}

		ui.Scroll(c.Key("add-svc-scroll")).Grow(1).FillWidth().MaxHeight(460).Gap(12).Children(func() {
			renderAddServiceBody(c, &st.Add)
		})

		u.renderAddServiceFooter(c, st)
	})
}

func renderAddServiceBody(c *ui.Context, add *serviceAddFormState) {
	switch add.Tab {
	case 0:
		renderAddMCPStdioFields(c, add)
	case 1:
		renderAddMCPRemoteFields(c, add)
	case 2:
		renderAddOpenAPIFields(c, add)
	case ServiceAddTabCLI:
		renderAddCLIFields(c, add)
	case 3:
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			ui.Text(c, i18n.T("services.add.paste_label")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextArea(c.Key("add-paste-json"), &add.PasteText).
				Font("monospace").
				FontSize(12).
				Placeholder("{\n  \"mcpServers\": {\n    \"github\": {\n      \"type\": \"http\",\n      \"url\": \"https://api.githubcopilot.com/mcp/\"\n    }\n  }\n}").
				Height(220).
				FillWidth()
		})
	}
}

func renderAddMCPStdioFields(c *ui.Context, add *serviceAddFormState) {
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Padding(8, 12).Radius(7).Background(theme.SailBgSubtle).Children(func() {
		ui.Text(c, i18n.T("services.cli.preset_hint")).FontSize(12).TextColor(theme.SailInkMuted).SingleLine().MinWidth(0)
		if theme.SailSmallButton(c.Key("add-gh-preset"), i18n.T("services.cli.preset_button")).Shrink(0).Clicked() {
			add.ApplyGHPreset()
		}
	})
	renderAddCommonIdentityFields(c, add, "stdio")
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.field.command_required")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextInput(c.Key("add-cmd"), &add.command).
				Font("monospace").
				Placeholder(i18n.T("services.add.command_placeholder")).
				FillWidth()
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.field.workdir")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextInput(c.Key("add-cwd"), &add.workDir).
				Font("monospace").
				FillWidth()
		})
	})
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		ui.Text(c, i18n.T("services.field.args")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
		ui.TextArea(c.Key("add-args"), &add.argsText).
			Font("monospace").
			FontSize(12).
			Placeholder("[\"-y\", \"@modelcontextprotocol/server-filesystem\", \"/tmp\"]").
			Height(84).
			FillWidth()
	})
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Baseline).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, i18n.T("services.field.env")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.Text(c, i18n.T("services.add.env_only")).FontSize(11.5).TextColor(theme.SailInkMuted)
		})
		ui.TextArea(c.Key("add-env"), &add.envText).
			Font("monospace").
			FontSize(12).
			Placeholder("{\"SERVICE_API_KEY\": \"${SERVICE_API_KEY}\"}").
			Height(84).
			FillWidth()
	})
}

func renderAddMCPRemoteFields(c *ui.Context, add *serviceAddFormState) {
	renderAddCommonIdentityFields(c, add, "remote")
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Column(c).Grow(2).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.field.endpoint_required")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			theme.SailTextInput(c.Key("add-url"), &add.endpoint).
				Font("monospace").
				Placeholder("https://api.example.com/mcp").
				FillWidth()
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("common.protocol")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			theme.SailSelect(
				c.Key("add-remote-proto"),
				&add.remoteProto,
				[]string{"MCP Streamable HTTP", i18n.T("services.add.proto_sse")},
			).FillWidth()
		})
	})
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Baseline).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, i18n.T("services.field.headers")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.Text(c, i18n.T("services.add.env_only")).FontSize(11.5).TextColor(theme.SailInkMuted)
		})
		ui.TextArea(c.Key("add-headers"), &add.headersText).
			Font("monospace").
			FontSize(12).
			Placeholder("{\"Authorization\": \"Bearer ${SERVICE_TOKEN}\"}").
			Height(96).
			FillWidth()
	})
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
		ui.Checkbox(c.Key("add-remote-oauth"), &add.remoteOAuth, i18n.T("services.add.remote_oauth"))
		if add.remoteOAuth {
			ui.Text(c, i18n.T("services.add.remote_oauth_hint")).FontSize(11.5).TextColor(theme.SailInkMuted)
		}
	})
}

func renderAddOpenAPIFields(c *ui.Context, add *serviceAddFormState) {
	renderAddCommonIdentityFields(c, add, "openapi")
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, "API Base URL *").FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextInput(c.Key("add-oapi-base"), &add.openAPIBaseURL).
				Font("monospace").
				Placeholder("https://api.internal.example/v1").
				FillWidth()
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.add.doc_url")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextInput(c.Key("add-oapi-url"), &add.openAPISpecURL).
				Font("monospace").
				Placeholder("https://api.internal.example/openapi.json").
				FillWidth()
		})
	})
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		ui.Text(c, "OpenAPI JSON / YAML").FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
		ui.TextArea(c.Key("add-oapi-spec"), &add.openAPISpecText).
			Font("monospace").
			FontSize(12).
			Placeholder("openapi: 3.0.3 ...").
			Height(132).
			FillWidth()
	})
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.add.filter_operations")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextInput(c.Key("add-oapi-ops"), &add.openAPIOpsText).
				Font("monospace").
				Placeholder(i18n.T("services.add.filter_placeholder")).
				FillWidth()
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.field.headers")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextInput(c.Key("add-oapi-hdrs"), &add.openAPIHeaders).
				Font("monospace").
				Placeholder("{\"Authorization\": \"Bearer ${API_TOKEN}\"}").
				FillWidth()
		})
	})
}

func renderAddCommonIdentityFields(c *ui.Context, add *serviceAddFormState, keyPrefix string) {
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.field.name_required")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextInput(c.Key("add-name-"+keyPrefix), &add.name).FillWidth()
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
			ui.Text(c, i18n.T("services.field.service_id")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextInput(c.Key("add-id-"+keyPrefix), &add.Id).
				Font("monospace").
				Placeholder(i18n.T("services.add.id_placeholder")).
				FillWidth()
		})
	})
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		ui.Text(c, i18n.T("services.field.description")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
		ui.TextInput(c.Key("add-desc-"+keyPrefix), &add.description).FillWidth()
	})
}

func (u *Page) renderAddServiceFooter(c *ui.Context, st *ServicesPageState) {
	ui.Row(c).FillWidth().Padding(8, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(theme.SailBorder).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		if theme.SailButton(c.Key("add-reset"), i18n.T("services.add.clear_form")).Disabled(st.Add.busy).Clicked() {
			st.Add.reset()
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if theme.SailButton(c.Key("add-cancel"), i18n.T("common.cancel")).Disabled(st.Add.busy).Clicked() {
				st.Add.Show = false
			}
			switch st.Add.Tab {
			case 0, 1:
				lbl := i18n.T("services.add.connect_and_read")
				if st.Add.busy {
					lbl = i18n.T("common.connecting")
				}
				if theme.SailPrimaryButton(c.Key("add-submit-mcp"), lbl).Disabled(st.Add.busy).Clicked() {
					u.submitAddMCPService(st)
				}
			case 2:
				lbl := i18n.T("services.add.import_openapi")
				if st.Add.busy {
					lbl = i18n.T("common.importing")
				}
				if theme.SailPrimaryButton(c.Key("add-submit-oapi"), lbl).Disabled(st.Add.busy).Clicked() {
					u.submitAddOpenAPIService(st)
				}
			case ServiceAddTabCLI:
				lbl := i18n.T("services.cli.register")
				if st.Add.busy {
					lbl = i18n.T("services.cli.registering")
				}
				if theme.SailPrimaryButton(c.Key("add-submit-cli"), lbl).Disabled(st.Add.busy).Clicked() {
					u.submitAddCLIService(st)
				}
			case 3:
				if theme.SailPrimaryButton(c.Key("add-parse-paste"), i18n.T("services.add.parse_into_form")).
					Disabled(strings.TrimSpace(st.Add.PasteText) == "").
					Clicked() {
					st.Add.ParsePasteJSON()
				}
			}
		})
	})
}

func (u *Page) submitAddMCPService(st *ServicesPageState) {
	if u.Client == nil || st.Add.busy {
		return
	}
	st.Add.errMsg = ""
	payload, err := st.Add.buildMCPServerPayload()
	if err != nil {
		st.Add.errMsg = err.Error()
		return
	}

	st.Add.busy = true
	u.RunAsync(func() error {
		timeout := 40 * time.Second
		if payload.OAuth {
			timeout = 305 * time.Second
			u.Notify(i18n.T("services.toast.oauth_opened", payload.Name))
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		check, err := u.Client.TestSource(ctx, payload)
		if err != nil {
			if payload.OAuth && !apiclient.IsUnauthorized(err) {
				_ = u.RefreshSync()
			}
			return u.handleAddServiceError(st, err)
		}
		if err := u.RefreshSync(); err != nil && apiclient.IsUnauthorized(err) {
			u.UpdateUI(func() { st.Add.busy = false })
			return err
		}
		msg := check.Message
		if msg == "" {
			msg = i18n.T("services.toast.connected")
		}
		u.finishAddService(st, payload.ID, msg)
		return nil
	})
}

func (u *Page) submitAddOpenAPIService(st *ServicesPageState) {
	if u.Client == nil || st.Add.busy {
		return
	}
	st.Add.errMsg = ""
	req, err := st.Add.buildOpenAPIServerPayload()
	if err != nil {
		st.Add.errMsg = err.Error()
		return
	}

	st.Add.busy = true
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		result, err := u.Client.ImportOpenAPI(ctx, req.server, req.specBytes, req.specURL, req.opIDs)
		if err != nil {
			return u.handleAddServiceError(st, err)
		}
		if err := u.RefreshSync(); err != nil && apiclient.IsUnauthorized(err) {
			u.UpdateUI(func() { st.Add.busy = false })
			return err
		}
		u.finishAddService(st, req.server.ID, fmt.Sprintf(i18n.T("services.toast.openapi_imported"), result.Imported, req.server.Name))
		return nil
	})
}

func (u *Page) handleAddServiceError(st *ServicesPageState, err error) error {
	if apiclient.IsUnauthorized(err) {
		u.UpdateUI(func() { st.Add.busy = false })
		return err
	}
	u.UpdateUI(func() {
		st.Add.busy = false
		st.Add.errMsg = formatAPIError(err)
	})
	return nil
}

func (u *Page) finishAddService(st *ServicesPageState, serverID, msg string) {
	u.UpdateUI(func() {
		st.Add.busy = false
		st.Add.Show = false
		st.Add.reset()
		st.EnterDetail(serverID)
		u.OpenServiceDetail(serverID)
	})
	u.Notify(msg)
}
