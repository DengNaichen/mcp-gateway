package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/instance"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/telemetry"
	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/clientconfig"
	"github.com/DengNaichen/mcp-gateway/internal/clientplugin"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// ViewID identifies a top-level control plane page.
type ViewID string

const (
	ViewOverview   ViewID = "overview"
	ViewServices   ViewID = "services"
	ViewRepos      ViewID = "repos"
	ViewPlayground ViewID = "playground"
	ViewTraces     ViewID = "traces"
	ViewLogs       ViewID = "logs"
	ViewClients    ViewID = "clients"
	ViewSettings   ViewID = "settings"
)

// Core owns the native mygo/ui application state, API client, routing,
// background polling, and thread-safe async updates for the desktop window.
type Core struct {
	ClientConfigs     *clientconfig.Manager
	ClientPlugins     *clientplugin.Manager
	Runtime           *instance.Connection
	Client            *apiclient.Client
	OnLanguageChanged func(i18n.Lang)
	// Platform reaches OS integrations (appearance, login item, updates).
	// Nil in headless tests, where the settings page hides those rows.
	Platform Platform

	Window windowHost

	// Core application data (read/written on the UI thread via win.Update).
	State     *apitypes.Bootstrap
	Telemetry telemetry.GatewayTelemetry
	ViewMode  ViewID

	// Encapsulated cross-page navigation & handoff intents.
	Nav navIntent

	SelectedCredentials *CredentialSelection
	ClientsPageState
	hookModal *hookSnippetModalState

	// Auth & bootstrap lifecycle state.
	sessionState

	// Per-page scroll state so switching tabs preserves scroll position.
	ScrollStates map[ViewID]*ui.ScrollState

	// Pending toast messages and headless frame synchronization.
	Toasts   toastQueue
	headless headlessSync
}

// NewCore initializes shared desktop state for a gateway connection.
func NewCore(rt *instance.Connection) *Core {
	var uiURL string
	if rt != nil {
		uiURL = rt.UIURL
	}
	d := &Core{
		Runtime:      rt,
		Client:       apiclient.New(uiURL),
		ViewMode:     ViewOverview,
		sessionState: sessionState{Loading: true},
		ScrollStates: make(map[ViewID]*ui.ScrollState),
	}
	home, err := os.UserHomeDir()
	configEnv := os.Getenv
	if testHome := os.Getenv("GATEWAY_CLIENT_CONFIG_HOME"); testHome != "" {
		home, err = testHome, nil
		configEnv = func(string) string { return "" }
	}
	if err == nil {
		d.ClientConfigs = clientconfig.New(home, filepath.Join(home, "."+buildinfo.Current().Slug, "client-config"), configEnv)
		dataDir := ""
		if rt != nil {
			dataDir = rt.DataDir
		}
		d.ClientPlugins = clientplugin.New(clientplugin.Options{
			HomeDir:       home,
			StateDir:      filepath.Join(home, "."+buildinfo.Current().Slug, "plugins"),
			DataDir:       dataDir,
			Getenv:        configEnv,
			ClientConfigs: d.ClientConfigs,
		})
	} else {
		d.ClientConfigError = err.Error()
		d.PluginError = err.Error()
	}
	d.Nav.setView(ViewOverview)
	return d
}

// AttachWindow binds the mygo.Window to DesktopUI, triggers initial bootstrap,
// and starts a low-overhead background refresh loop.
func (u *Core) AttachWindow(win *mygo.Window) {
	pollCtx := u.Window.attach(win)

	u.Refresh()
	u.RefreshClientConfigs()

	go u.pollLoop(pollCtx)
	if u.ClientPlugins != nil && os.Getenv("GATEWAY_CLIENT_CONFIG_HOME") == "" {
		go u.ClientPlugins.WatchUpdates(pollCtx, func() {
			u.UpdateUI(func() { u.RefreshClientConfigs() })
		})
	}
}

// DetachWindow stops background polling when the window is destroyed.
func (u *Core) DetachWindow() {
	u.Window.detach()
}

// CurrentView returns the active page ID safely from any goroutine.
func (u *Core) CurrentView() ViewID {
	return u.Nav.currentView()
}

func (u *Core) CurrentWindow() *mygo.Window {
	return u.Window.current()
}

// updateUI executes fn on the main UI thread and triggers a window redraw when attached.
func (u *Core) UpdateUI(fn func()) {
	if win := u.Window.current(); win != nil {
		win.Update(fn)
		return
	}
	u.headless.runOrQueue(fn)
}

func (u *Core) EnterHeadlessFrame() func() {
	if u.Window.current() != nil {
		return func() {}
	}
	return u.headless.enterFrame()
}

// Notify queues a toast message and wakes the UI to display it.
// Safe to call from both UI handlers and background goroutines.
func (u *Core) Notify(msg string) {
	if u.Toasts.Push(msg) {
		u.Window.wake()
	}
}

func (u *Core) DrainToasts(c *ui.Context) {
	u.Toasts.drain(c)
}

// RunAsync executes fn in a background goroutine, tracks busy state,
// surfaces errors via Notify, and triggers a thread-safe window redraw on completion.
func (u *Core) RunAsync(fn func() error) {
	u.UpdateUI(func() {
		u.beginBusy()
	})
	go func() {
		err := fn()
		u.UpdateUI(func() {
			u.endBusy()
			if err != nil {
				u.Toasts.Push(err.Error())
			}
		})
	}()
}

// Refresh fetches the latest bootstrap state asynchronously and updates the UI.
func (u *Core) Refresh() {
	if u.Client == nil {
		return
	}
	u.UpdateUI(func() {
		u.beginRefresh(u.State != nil)
	})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		data, tel, err := u.fetchBootstrapSnapshot(ctx)
		u.UpdateUI(func() {
			u.finishRefresh()
			if err != nil {
				if u.State == nil {
					u.BootError = err.Error()
				} else {
					u.Toasts.Push(i18n.T("app.toast.refresh_failed", err.Error()))
				}
				return
			}
			u.applyBootstrapSnapshot(data, tel)
		})
	}()
}

// RefreshSync fetches bootstrap synchronously (suitable inside RunAsync) and updates UI state.
func (u *Core) RefreshSync() error {
	if u.Client == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	data, tel, err := u.fetchBootstrapSnapshot(ctx)
	if err != nil {
		return err
	}
	u.UpdateUI(func() {
		u.applyBootstrapSnapshot(data, tel)
	})
	return nil
}

func (u *Core) fetchBootstrapSnapshot(ctx context.Context) (apitypes.Bootstrap, telemetry.GatewayTelemetry, error) {
	data, err := u.Client.Bootstrap(ctx)
	if err != nil {
		return apitypes.Bootstrap{}, telemetry.GatewayTelemetry{}, err
	}
	tel := telemetry.ComputeGatewayTelemetry(data)
	return data, tel, nil
}

func (u *Core) applyBootstrapSnapshot(data apitypes.Bootstrap, tel telemetry.GatewayTelemetry) {
	u.State = &data
	u.Telemetry = tel
	if u.SelectedCredentials != nil {
		if source, ok := data.Setup.SourceReadiness[u.SelectedCredentials.CredentialServerID]; ok {
			u.SelectedCredentials.CredentialState = source.Credentials
		}
	}
	u.markReady()
}

func (u *Core) pollLoop(ctx context.Context) {
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			u.pollOnce(ctx)
		}
	}
}

func (u *Core) pollOnce(ctx context.Context) {
	if u.Window.isHidden() || u.Client == nil {
		return
	}
	view := u.CurrentView()
	if view == ViewClients {
		u.UpdateUI(func() { u.RefreshClientConfigs() })
		return
	}
	if view != ViewOverview && view != ViewServices && view != ViewTraces && view != ViewLogs && view != ViewRepos {
		return
	}
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	data, tel, err := u.fetchBootstrapSnapshot(reqCtx)
	cancel()
	if err != nil {
		return
	}
	u.UpdateUI(func() {
		u.applyBootstrapSnapshot(data, tel)
	})
}

func (u *Core) setView(view ViewID) {
	u.ViewMode = view
	u.Nav.setView(view)
}

func (u *Core) Navigate(view ViewID) {
	if view == ViewClients {
		u.RefreshClientConfigs()
	}
	u.Nav.ServiceID = ""
	u.Nav.serviceTool = ""
	if view != ViewLogs {
		u.Nav.eventID = ""
		u.Nav.approvalID = nil
	}
	u.setView(view)
}

func (u *Core) OpenServiceDetail(serverID string) {
	u.Nav.ServiceID = serverID
	u.Nav.serviceTool = ""
	u.setView(ViewServices)
}

func (u *Core) OpenServiceTool(toolID, serverID string) {
	u.OpenServiceDetail(serverID)
	u.Nav.serviceTool = toolID
}

func (u *Core) ConsumeServiceTool() string {
	return takeValue(&u.Nav.serviceTool)
}

func (u *Core) OpenQuickSearch() {
	u.Nav.quickSearch = true
}

func (u *Core) ConsumeQuickSearch() bool {
	return takeValue(&u.Nav.quickSearch)
}

func (u *Core) ActiveServiceID() string {
	return u.Nav.ServiceID
}

func (u *Core) ClearActiveService() {
	u.Nav.ServiceID = ""
}

func (u *Core) OpenAddServiceModal() {
	u.Nav.addService = true
	u.Nav.ServiceID = ""
	u.setView(ViewServices)
}

func (u *Core) ConsumePendingAddService() bool {
	return takeValue(&u.Nav.addService)
}

func (u *Core) OpenPlaygroundReplay(intent string, scope ...string) {
	hasScope := len(scope) > 0
	if intent != "" || hasScope {
		next := &PlaygroundReplayIntent{Intent: intent, HasScope: hasScope}
		if hasScope {
			next.RepoKey = scope[0]
		}
		u.Nav.replay = next
	}
	u.setView(ViewPlayground)
}

func (u *Core) ConsumePendingReplay() (PlaygroundReplayIntent, bool) {
	return takeIntent(&u.Nav.replay)
}

func (u *Core) OpenRepos(repoKey string) {
	if repoKey != "" {
		u.Nav.repoKey = repoKey
	}
	u.setView(ViewRepos)
}

func (u *Core) ConsumePendingRepoKey() string {
	return takeValue(&u.Nav.repoKey)
}

func (u *Core) OpenLogsEvent(eventID string) {
	u.Nav.eventID = eventID
	u.setView(ViewLogs)
}

func (u *Core) ConsumePendingEventID() string {
	return takeValue(&u.Nav.eventID)
}

func (u *Core) ScrollState(view ViewID) *ui.ScrollState {
	if u.ScrollStates == nil {
		u.ScrollStates = make(map[ViewID]*ui.ScrollState)
	}
	s, ok := u.ScrollStates[view]
	if !ok {
		s = &ui.ScrollState{}
		u.ScrollStates[view] = s
	}
	return s
}

func CountBadge(n int) string {
	if n <= 0 {
		return ""
	}
	return fmt.Sprintf("%d", n)
}
