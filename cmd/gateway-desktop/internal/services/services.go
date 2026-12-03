package services

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/market"
	"gatewaylab/cmd/gateway-desktop/internal/telemetry"
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/internal/apitypes"

	"github.com/egoist/mygo/ui"
)

type Page struct {
	*appstate.Core
	local  *ServicesPageState
	Market *market.Page
}

const servicesToolPageSize = 30

var nonServiceIDRe = regexp.MustCompile(`[^a-z0-9._-]+`)

type ServicesPageState struct {
	serviceListState
	serviceDetailState
	ServiceConnFormState
	serviceMaintState

	Add      serviceAddFormState
	toolEdit serviceToolEditState
	httpTool serviceHTTPToolState
	skills   *skillsAdmissionState

	appstate.CredentialSelection
	CredentialValues map[string]string
	credentialBusy   bool
	credentialError  string
}

func (u *Page) ServicesState() *ServicesPageState {
	if u.local == nil {
		u.local = &ServicesPageState{
			serviceMaintState: defaultServiceMaintState(),
			Add:               DefaultServiceAddFormState(),
			httpTool:          defaultServiceHTTPToolState(),
		}
		u.SelectedCredentials = &u.local.CredentialSelection
	}
	return u.local
}

func ServiceProtocolTag(s apitypes.Server) string {
	switch s.Kind {
	case "http":
		return "HTTP REST"
	case "cli":
		return "CLI"
	}
	switch strings.ToLower(strings.TrimSpace(s.Transport)) {
	case "stdio":
		return "MCP Stdio"
	case "sse":
		return "MCP SSE"
	default:
		return "MCP Streamable HTTP"
	}
}

func slugServiceID(name, fallbackPrefix string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = nonServiceIDRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-._")
	if s == "" {
		return fmt.Sprintf("%s-%d", fallbackPrefix, time.Now().Unix()%100000)
	}
	return s
}

func (u *Page) RenderServices(c *ui.Context) {
	st := u.ServicesState()

	// Consume cross-page trigger to open Add Service modal.
	if u.ConsumePendingAddService() {
		st.Add.Open(0)
	}

	var selectedServer *apitypes.Server
	if activeID := u.ActiveServiceID(); activeID != "" {
		for i := range u.State.Registry.Servers {
			if u.State.Registry.Servers[i].ID == activeID {
				selectedServer = &u.State.Registry.Servers[i]
				break
			}
		}
		if selectedServer == nil {
			u.ClearActiveService()
		}
	}

	if selectedServer != nil {
		u.RenderServiceDetail(c, st, *selectedServer)
	} else {
		u.RenderServiceList(c, st)
	}

	if st.Add.Show {
		u.RenderAddServiceModal(c, st)
	}
	if st.toolEdit.show && st.toolEdit.tool != nil {
		u.renderToolEditModal(c, st)
	}
	if st.httpTool.show && selectedServer != nil {
		u.renderAddHTTPToolModal(c, st, *selectedServer)
	}
}

func (st *ServicesPageState) EnterDetail(serverID string) {
	if st.detailServerID != serverID {
		st.detailServerID = serverID
		st.DetailSubtab = 0
		st.toolQuery = ""
		st.toolFilter = 0
		st.toolPage = 1
		st.confirmDeactivate = false
		st.connHydratedID = ""
		st.maintHydratedServerID = ""
		st.maintError = ""
		st.selectedRunID = ""
	}
}

func parseStringSliceJSON(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return []string{}, nil
	}
	var out []string
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []string{}
	}
	return out, nil
}

func parseStringMapJSON(raw string) (map[string]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return map[string]string{}, nil
	}
	var out map[string]string
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]string{}
	}
	return out, nil
}

func splitCommaList(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func splitLines(s string) []string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if v := strings.TrimSpace(l); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func splitCommaOrLineList(s string) []string {
	s = strings.ReplaceAll(s, "\n", ",")
	return splitCommaList(s)
}

func marshalMapOrDefault(v any) string {
	m, ok := v.(map[string]any)
	if !ok || len(m) == 0 {
		return "{}"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	strMap := make(map[string]string, len(m))
	for _, k := range keys {
		strMap[k] = fmt.Sprint(m[k])
	}
	return telemetry.PrettyJSON(strMap)
}

func marshalSliceOrDefault(v any) string {
	arr, ok := v.([]any)
	if !ok || len(arr) == 0 {
		return "[]"
	}
	strSlice := make([]string, 0, len(arr))
	for _, item := range arr {
		strSlice = append(strSlice, fmt.Sprint(item))
	}
	return telemetry.PrettyJSON(strSlice)
}

func subtlePanel(c *ui.Context, minWidth, grow float32, fn func()) ui.Element {
	return ui.Column(c).
		Grow(grow).
		MinWidth(minWidth).
		Padding(14, 16).
		Gap(8).
		Radius(8).
		Background(theme.SailBgSubtle).
		Children(fn)
}
