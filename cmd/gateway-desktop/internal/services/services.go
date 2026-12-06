package services

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/market"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/telemetry"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"

	"github.com/egoist/mygo/ui"
)

type Page struct {
	*appstate.Core
	local  *ServicesPageState
	Market *market.Page
}

func (u *Page) ensureMarketLoaded() {
	if u.Market == nil {
		return
	}
	st := u.Market.MarketState()
	if !st.Loaded && !st.Loading && u.Client != nil {
		u.Market.FetchMarket(st, "")
	}
}

func (u *Page) renderMarketServiceIcon(c *ui.Context, serverID string) bool {
	if u.Market == nil {
		return false
	}
	st := u.Market.MarketState()
	for _, item := range st.Items {
		if item.ServerID != serverID {
			continue
		}
		entry := u.Market.MarketIcon(st, item)
		if entry != nil && entry.Img != nil {
			ui.Image(c, entry.Img).Size(18, 18).Shrink(0)
			return true
		}
		if entry != nil && entry.Svg != nil {
			ui.Icon(c, entry.Svg).Size(18, 18).Shrink(0)
			return true
		}
		break
	}
	return false
}

var nonServiceIDRe = regexp.MustCompile(`[^a-z0-9._-]+`)

type ServicesPageState struct {
	serviceListState
	serviceDetailState
	ServiceConnFormState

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
			Add:      DefaultServiceAddFormState(),
			httpTool: defaultServiceHTTPToolState(),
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
		st.EnterDetail(selectedServer.ID)
		if id := u.ConsumeServiceTool(); id != "" {
			for _, tool := range u.State.Registry.Tools {
				if tool.ID == id && tool.ServerID == selectedServer.ID {
					st.DetailSubtab = 0
					st.toolEdit.open(tool)
					break
				}
			}
		}
		u.RenderServiceDetail(c, st, *selectedServer)
	} else {
		st.toolEdit.show = false
		st.detailServerID = ""
		u.RenderServiceList(c, st)
	}

	if st.Add.Show {
		u.RenderAddServiceModal(c, st)
	}
	if selectedServer != nil && st.toolEdit.show && st.toolEdit.tool != nil {
		u.renderToolInspector(c, st, *selectedServer)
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
		st.confirmDelete = false
		st.toolEdit.show = false
		st.toolKind = 0
		st.toolSort = 0
		st.undoWhitelist = nil
		st.connAdvanced = false
		st.connHydratedID = ""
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
