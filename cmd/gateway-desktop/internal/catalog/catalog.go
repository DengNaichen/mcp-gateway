package catalog

import (
	"fmt"
	"strings"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/internal/apitypes"

	"github.com/egoist/mygo/ui"
)

type Page struct {
	*appstate.Core
	local *catalogPageState
}

const catalogPageSize = 40

var catalogIconChevron = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`))

type catalogSelectOption struct {
	Value string
	Label string
}

type catalogEditFormState struct {
	loadedID       string
	loadedRev      string
	desc           string
	readOnly       bool
	tags           string
	savingContract bool
}

func (f *catalogEditFormState) sync(t apitypes.Tool) {
	sig := fmt.Sprintf("%s|%s|%t|%s", t.Revision, t.Description, t.ReadOnly, strings.Join(t.Tags, ","))
	if f.loadedID == t.ID && f.loadedRev == sig {
		return
	}
	f.loadedID = t.ID
	f.loadedRev = sig
	f.desc = t.Description
	f.readOnly = t.ReadOnly
	f.tags = strings.Join(t.Tags, ", ")
}

func (f *catalogEditFormState) reset(t apitypes.Tool) {
	f.loadedID = ""
	f.sync(t)
}

type catalogPageState struct {
	query          string
	serverFilter   string // "all" or server.ID
	statusIdx      int    // 0: 全部, 1: 已开放, 2: 已关闭
	accessIdx      int    // 0: 全部, 1: 只读 ro, 2: 写操作 rw
	sortIdx        int    // 0: 按近期命中, 1: 按名称 A–Z
	showDemo       bool
	page           int
	SelectedToolID string
	panelCollapsed bool
	lastFilterSig  string

	DetailTab   int // 0: 属性与 Schema, 1: 编辑契约, 2: 完整 JSON
	edit        catalogEditFormState
	togglingIDs map[string]bool
}

func (u *Page) CatalogState() *catalogPageState {
	if u.local == nil {
		u.local = &catalogPageState{
			serverFilter: "all",
			page:         1,
			togglingIDs:  make(map[string]bool),
		}
	}
	return u.local
}

func (st *catalogPageState) focusTool(toolID, serverID string, serverByID map[string]apitypes.Server) {
	st.query = ""
	st.statusIdx = 0
	st.accessIdx = 0
	st.page = 1
	if serverID != "" {
		st.serverFilter = serverID
		if srv, ok := serverByID[serverID]; ok && srv.Demo {
			st.showDemo = true
		}
	} else {
		st.serverFilter = "all"
	}
	if toolID != "" {
		st.SelectedToolID = toolID
		st.panelCollapsed = false
		st.DetailTab = 0
	}
}

func (st *catalogPageState) applyFilterIntent(filterServerID, filterAccess string, serverByID map[string]apitypes.Server) {
	if filterServerID != "" {
		st.serverFilter = filterServerID
		if srv, found := serverByID[filterServerID]; found && srv.Demo {
			st.showDemo = true
		}
		if filterAccess == "" {
			st.accessIdx = 0
		}
	}
	if filterAccess != "" {
		switch filterAccess {
		case "ro":
			st.accessIdx = 1
		case "rw":
			st.accessIdx = 2
		default:
			st.accessIdx = 0
		}
	}
	st.page = 1
}

func (st *catalogPageState) hasActiveFilters() bool {
	return strings.TrimSpace(st.query) != "" ||
		st.serverFilter != "all" ||
		st.statusIdx != 0 ||
		st.accessIdx != 0
}

func (st *catalogPageState) resetFilters() {
	st.query = ""
	st.serverFilter = "all"
	st.statusIdx = 0
	st.accessIdx = 0
	st.page = 1
}
