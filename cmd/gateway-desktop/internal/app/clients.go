package app

import (
	"runtime"
	"sync/atomic"

	"github.com/DengNaichen/mcp-gateway/internal/clientconfig"
	"github.com/DengNaichen/mcp-gateway/internal/clientplugin"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"
)

type ClientsPageState struct {
	ClientStatuses    []clientconfig.Status
	ClientConfigError string
	ClientsBusy       bool
	PluginStatuses    []clientplugin.Status
	PluginError       string
	PluginsBusy       bool

	LoginPath string

	ShowVerifyModal bool
	VerifyClientID  string
	ShowGeminiGuide bool
}

func (s *ClientsPageState) IsBusy() bool {
	return s.ClientsBusy || s.PluginsBusy
}

func (s *ClientsPageState) setBusy(busy bool) {
	s.ClientsBusy = busy
	s.PluginsBusy = busy
}

func (s *ClientsPageState) InstalledPluginCount() int {
	n := 0
	installedState := i18n.T("client.state.installed")
	for _, row := range s.PluginStatuses {
		if row.State == installedState {
			n++
		}
	}
	return n
}

func (s *ClientsPageState) ClientsNavBadge() string {
	count := len(s.PluginStatuses)
	if count == 0 {
		count = len(s.ClientStatuses)
	}
	if runtime.GOOS == "darwin" {
		count++
	}
	return CountBadge(count)
}

func (u *Core) ClientsState() *ClientsPageState {
	return &u.ClientsPageState
}

func (u *Core) ClientEndpoint() string {
	if u.State != nil {
		return u.State.MCPURL
	}
	if u.Runtime != nil {
		return u.Runtime.MCPURL
	}
	return ""
}

// clientStatusLang records the UI language that the cached client status rows
// were built in. Client state labels are localized when the rows are produced,
// so a language switch must rebuild them before they are compared or rendered.
var clientStatusLang atomic.Value

// noteClientStatusLang remembers the language the cached rows were built in.
func NoteClientStatusLang(lang i18n.Lang) {
	clientStatusLang.Store(lang)
}

// staleClientStatusLang reports whether the cached rows predate the active
// language and therefore need a refresh.
func StaleClientStatusLang() bool {
	lang, ok := clientStatusLang.Load().(i18n.Lang)
	return ok && lang != i18n.Current()
}

func (u *Core) loadClientStatuses(endpoint string) ([]clientconfig.Status, []clientplugin.Status) {
	var clientRows []clientconfig.Status
	if u.ClientConfigs != nil {
		clientRows = u.ClientConfigs.Statuses(endpoint)
	}
	var pluginRows []clientplugin.Status
	if u.ClientPlugins != nil {
		pluginRows = u.ClientPlugins.Statuses(endpoint)
	}
	return clientRows, pluginRows
}

func (u *Core) RunClientAction(isPlugin bool, op func(endpoint string) error, successToast string) {
	st := u.ClientsState()
	if st.IsBusy() {
		return
	}
	endpoint := u.ClientEndpoint()
	lang := i18n.Current()
	st.setBusy(true)
	u.RunAsync(func() error {
		var err error
		if op != nil {
			err = op(endpoint)
		}
		clientRows, pluginRows := u.loadClientStatuses(endpoint)
		u.UpdateUI(func() {
			st.ClientStatuses = clientRows
			st.PluginStatuses = pluginRows
			st.setBusy(false)
			switch {
			case op == nil:
				st.ClientConfigError = ""
				st.PluginError = ""
			case isPlugin:
				st.PluginError = ""
				if err != nil {
					st.PluginError = err.Error()
				}
			default:
				st.ClientConfigError = ""
				if err != nil {
					st.ClientConfigError = err.Error()
				}
			}
			NoteClientStatusLang(lang)
		})
		if err == nil && successToast != "" {
			u.Notify(successToast)
		}
		return nil
	})
}

func (u *Core) RefreshClientConfigs() {
	if (u.ClientConfigs == nil && u.ClientPlugins == nil) || u.ClientsState().IsBusy() {
		return
	}
	u.RunClientAction(false, nil, "")
}
