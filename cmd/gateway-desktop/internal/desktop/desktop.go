package desktop

import (
	"context"
	_ "embed"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/frontend"

	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/backend"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/chrome"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/clilink"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/instance"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/launch"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/clientplugin"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"
	"github.com/DengNaichen/mcp-gateway/internal/sailpalette"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/plugins/updater/native"
)

//go:embed assets/tray.png
var trayIconPNG []byte

type desktopApp struct {
	addr       string
	addrCustom bool
	loginPath  string
	dataDir    string

	appCtx    context.Context
	appCancel context.CancelFunc

	mu          sync.Mutex
	runtime     *backend.GatewayRuntime
	web         *desktopService
	win         *mygo.Window
	tray        *mygo.Tray
	trayMenu    *mygo.Menu
	releaseNap  func()
	stopControl func()

	quitting         atomic.Bool
	alwaysShowInDock atomic.Bool
	cleanupOnce      sync.Once
}

func (d *desktopApp) menuItems(platform string) []*mygo.MenuItem {
	settings := &mygo.MenuItem{Label: i18n.T("menu.settings"), Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) { d.openSettings() }}
	file := &mygo.MenuItem{Label: i18n.T("menu.file"), Submenu: []*mygo.MenuItem{
		{Label: i18n.T("menu.open_window"), Accelerator: "CmdOrCtrl+1", Click: func(*mygo.MenuItem, *mygo.Window) { d.showMainWindow() }},
		{Label: i18n.T("menu.refresh_data"), Accelerator: "CmdOrCtrl+R", Click: func(*mygo.MenuItem, *mygo.Window) { d.emit("refresh", "") }},
		{Label: i18n.T("menu.copy_mcp_url"), Accelerator: "CmdOrCtrl+Shift+C", Click: func(*mygo.MenuItem, *mygo.Window) { d.copyMCPURL() }},
		mygo.Separator(),
		{Role: mygo.RoleClose},
	}}
	edit := &mygo.MenuItem{Role: mygo.RoleEditMenu}
	view := &mygo.MenuItem{Label: i18n.T("menu.view"), Submenu: []*mygo.MenuItem{{Role: mygo.RoleToggleFullScreen}}}
	if platform != "darwin" {
		file.Submenu = append(file.Submenu, settings, channelUpdateMenuItem(), mygo.Separator(), &mygo.MenuItem{Role: mygo.RoleQuit})
		return []*mygo.MenuItem{file, edit, view}
	}
	return []*mygo.MenuItem{
		{Label: buildinfo.Current().Name, Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout},
			channelUpdateMenuItem(),
			mygo.Separator(),
			settings,
			mygo.Separator(),
			{Role: mygo.RoleServices},
			mygo.Separator(),
			{Role: mygo.RoleHide},
			{Role: mygo.RoleHideOthers},
			{Role: mygo.RoleUnhide},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		file, edit, view, {Role: mygo.RoleWindowMenu},
	}
}

// Keep the WebView2 .chrome-bar fallback aligned with the native caption.
const desktopTitleBarHeight = 38

func (d *desktopApp) setupMenus() {
	mygo.App.SetMenu(mygo.NewMenu(d.menuItems(runtime.GOOS)))
	if runtime.GOOS != "darwin" {
		return
	}
	mygo.App.Dock.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: i18n.T("menu.open_window"), Click: func(*mygo.MenuItem, *mygo.Window) { d.showMainWindow() }},
		{Label: i18n.T("menu.copy_mcp_url"), Click: func(*mygo.MenuItem, *mygo.Window) { d.copyMCPURL() }},
	}))
}

func (d *desktopApp) setupTray() {
	quitAccelerator := "CmdOrCtrl+Q"
	if runtime.GOOS == "windows" {
		// The notification-area menu opens independently of the active window;
		// its Exit item has no keyboard accelerator.
		quitAccelerator = ""
	}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{ID: "open", Label: i18n.T("menu.open_window"), Click: func(*mygo.MenuItem, *mygo.Window) {
			d.showMainWindow()
		}},
		{ID: "status", Label: i18n.T("tray.status.starting"), Disabled: true},
		mygo.Separator(),
		{ID: "copy-mcp", Label: i18n.T("menu.copy_mcp_url"), Disabled: true, Click: func(*mygo.MenuItem, *mygo.Window) {
			d.copyMCPURL()
		}},
		mygo.Separator(),
		channelUpdateMenuItem(),
		mygo.Separator(),
		{ID: "quit", Label: i18n.T("menu.quit", buildinfo.Current().Name), Accelerator: quitAccelerator, Click: func(*mygo.MenuItem, *mygo.Window) {
			d.requestQuit()
		}},
	})

	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             buildinfo.Current().Slug,
		Icon:           trayIconPNG,
		IconIsTemplate: true,
		ToolTip:        buildinfo.Current().Name,
		Menu:           menu,
	})
	if err != nil {
		slog.Error("create system tray icon", "error", err)
		return
	}

	if runtime.GOOS == "windows" {
		tray.OnClick(d.showMainWindow)
	}

	d.mu.Lock()
	d.tray = tray
	d.trayMenu = menu
	d.mu.Unlock()
}

func (d *desktopApp) refreshLocalizedMenus() {
	d.setupMenus()

	d.mu.Lock()
	menu := d.trayMenu
	rt := d.runtime
	d.mu.Unlock()
	if menu == nil {
		return
	}
	if item := menu.ItemByID("open"); item != nil {
		item.SetLabel(i18n.T("menu.open_window"))
	}
	if item := menu.ItemByID("copy-mcp"); item != nil {
		item.SetLabel(i18n.T("menu.copy_mcp_url"))
	}
	if item := menu.ItemByID("quit"); item != nil {
		item.SetLabel(i18n.T("menu.quit", buildinfo.Current().Name))
	}
	if rt != nil {
		d.updateTrayReady(rt)
	} else if item := menu.ItemByID("status"); item != nil {
		item.SetLabel(i18n.T("tray.status.starting"))
	}
}

func (d *desktopApp) updateTrayReady(rt *backend.GatewayRuntime) {
	d.mu.Lock()
	tray := d.tray
	menu := d.trayMenu
	d.mu.Unlock()
	if tray == nil || menu == nil {
		return
	}

	statusLabel := fmt.Sprintf(i18n.T("app.tray.status.running"), rt.ListenAddr)
	if rt.Mode == instance.ModeAttached {
		statusLabel = fmt.Sprintf(i18n.T("app.tray.status.reused"), rt.ListenAddr)
	}

	if item := menu.ItemByID("status"); item != nil {
		item.SetLabel(statusLabel)
	}
	if item := menu.ItemByID("copy-mcp"); item != nil {
		item.SetSubtitle(rt.MCPURL)
		item.SetEnabled(true)
	}
	tray.SetToolTip(buildinfo.Current().Name + " — " + rt.MCPURL)
}

func (d *desktopApp) copyMCPURL() {
	d.mu.Lock()
	rt := d.runtime
	d.mu.Unlock()
	if rt == nil || rt.MCPURL == "" {
		return
	}
	mygo.Clipboard.WriteText(rt.MCPURL)
	d.emit("toast", i18n.T("app.toast.mcp_endpoint_copied"))
}

// openSettings brings the window forward on the settings page.
func (d *desktopApp) openSettings() {
	d.openWindow("settings")
}

type windowCommand struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

var desktopCommand = mygo.NewEvent[windowCommand]("desktop-command")

func (d *desktopApp) emit(kind, value string) {
	d.mu.Lock()
	win := d.win
	d.mu.Unlock()
	if win != nil {
		if err := desktopCommand.Emit(win, windowCommand{kind, value}); err != nil {
			slog.Warn("send desktop command", "error", err)
		}
	}
}
func (d *desktopApp) setAlwaysShowInDock(show bool) {
	d.alwaysShowInDock.Store(show)
	if show {
		mygo.RunOnMain(mygo.App.Dock.Show)
	}
}

func (d *desktopApp) showMainWindow() { d.openWindow("") }
func (d *desktopApp) openWindow(view string) {
	mygo.RunOnMain(func() {
		d.mu.Lock()
		rt, win := d.runtime, d.win
		d.mu.Unlock()
		if rt == nil {
			return
		}
		mygo.App.Dock.Show()
		if win != nil {
			if win.IsMinimized() {
				win.Restore()
			}
			win.Show()
			win.Focus()
			mygo.App.Focus()
			if view != "" {
				d.emit("navigate", view)
			} else {
				d.emit("refresh", "")
			}
			return
		}
		url := "/"
		if view != "" {
			url += "#/app/" + view
		}
		win = mygo.NewWindow(mygo.WindowOptions{
			Title: buildinfo.Current().Name + " · " + buildinfo.Current().Version, URL: url,
			Width: 1280, Height: 820, MinWidth: 960, MinHeight: 620, StateKey: "main",
			TitleBarStyle: mygo.TitleBarHidden, TrafficLightPosition: &mygo.Point{X: 16, Y: 13}, TitleBarHeight: desktopTitleBarHeight,
			BackgroundColor: "light-dark(" + sailpalette.Light.BgSidebar + ", " + sailpalette.Dark.BgSidebar + ")",
		})
		win.Page().OnWillNavigate(func(e *mygo.NavigateEvent) { e.PreventDefault() })
		win.Page().SetWindowOpenHandler(func(mygo.WindowOpenRequest) *mygo.WindowOptions { return nil })
		win.OnClose(func(e *mygo.CloseEvent) {
			if !d.quitting.Load() {
				e.PreventDefault()
				win.Hide()
				if !d.alwaysShowInDock.Load() {
					mygo.App.Dock.Hide()
				}
			}
		})
		win.OnClosed(func() {
			d.mu.Lock()
			if d.win == win {
				d.win = nil
			}
			d.mu.Unlock()
		})
		d.mu.Lock()
		d.win = win
		d.mu.Unlock()
		mygo.App.Focus()
	})
}

func prepareBundledTools() {
	homeOverride := os.Getenv("GATEWAY_CLIENT_CONFIG_HOME")
	if err := clientplugin.SyncBundledTools(homeOverride); err != nil {
		slog.Warn("sync bundled tools", "error", err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		slog.Warn("resolve home for CLI link", "error", err)
		return
	}
	if homeOverride != "" {
		home = homeOverride
	}
	src := filepath.Join(home, clilink.BundledRelativePath())
	dir := filepath.Join(home, clilink.LocalBinDir)
	if err := clilink.LinkCLI(src, filepath.Join(dir, buildinfo.Current().CLI)); err != nil {
		slog.Warn("link bundled CLI", "error", err)
	}
	if err := clilink.RemovePreviousCLI(src, dir); err != nil {
		slog.Warn("remove previous CLI", "error", err)
	}
}

func (d *desktopApp) startBackend() {
	rt, conflict, err := backend.StartOrAttachGateway(d.appCtx, d.addr, d.dataDir)
	if conflict != nil {
		res, dlgErr := mygo.Dialog.Message(mygo.MessageOptions{
			Type:          mygo.MessageWarning,
			Title:         i18n.T("app.dialog.port_conflict.title"),
			Message:       fmt.Sprintf(i18n.T("app.dialog.port_conflict.message"), d.addr),
			Detail:        i18n.T("app.dialog.port_conflict.detail"),
			Buttons:       []string{i18n.T("app.dialog.port_conflict.use_free_port"), i18n.T("app.action.quit")},
			DefaultButton: 0,
			CancelButton:  1,
		})
		if dlgErr != nil || res.Button != 0 {
			d.requestQuit()
			return
		}
		rt, _, err = backend.StartOrAttachGateway(d.appCtx, "127.0.0.1:0", d.dataDir)
	}
	if err != nil {
		slog.Error("start gateway desktop backend", "error", err)
		mygo.Dialog.Error(i18n.T("app.dialog.start_failed.title"), err.Error())
		d.requestQuit()
		return
	}

	d.mu.Lock()
	d.runtime = rt
	d.mu.Unlock()

	if os.Getenv("GATEWAY_CLIENT_CONFIG_HOME") == "" {
		if page, err := d.web.localClients(); err == nil && page.ClientPlugins != nil {
			go page.ClientPlugins.WatchUpdates(d.appCtx, func() { d.emit("clients", "") })
		}
	}
	d.updateTrayReady(rt)
	d.showMainWindow()
}

func (d *desktopApp) requestQuit() {
	d.quitting.Store(true)
	mygo.App.Quit()
}

func (d *desktopApp) cleanup() {
	d.cleanupOnce.Do(func() {
		d.appCancel()

		d.mu.Lock()
		stopCtrl := d.stopControl
		releaseNap := d.releaseNap
		tray := d.tray
		rt := d.runtime
		d.stopControl = nil
		d.releaseNap = nil
		d.tray = nil
		d.mu.Unlock()

		if stopCtrl != nil {
			stopCtrl()
		}
		if releaseNap != nil {
			releaseNap()
		}
		if tray != nil {
			tray.Destroy()
		}
		if rt != nil {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := rt.Shutdown(shutdownCtx); err != nil {
				slog.Error("shutdown desktop gateway", "error", err)
			}
		}
	})
}

func Run() error {
	loginPath := launch.EnrichProcessEnvironment()

	addr, addrCustom, dataFlag, err := launch.ParseDesktopFlags(os.Args[1:])
	if err != nil {
		return err
	}
	if err := backend.ValidateListenAddr(addr); err != nil {
		return err
	}
	dataDir, err := launch.ResolveDataDir(dataFlag)
	if err != nil {
		return err
	}
	_, savedTheme := ApplyDesktopPrefs(dataDir)

	if mygo.App.IsPackaged() && mygo.App.Name() != buildinfo.Current().Name {
		return fmt.Errorf("package identity %q does not match compiled channel %q; rebuild using scripts/build-channel.mjs", mygo.App.Name(), buildinfo.Current().Channel)
	}
	if !mygo.App.IsPackaged() {
		mygo.App.SetName(buildinfo.Current().Name)
		mygo.App.SetVersion(buildinfo.Current().Version)
	}
	// Enforce single-instance lock for standard launches so double-clicking the
	// .app while running in the tray focuses the existing control plane window.
	if !addrCustom {
		if !mygo.App.RequestSingleInstanceLock() {
			return nil
		}
	}

	appCtx, appCancel := context.WithCancel(context.Background())
	d := &desktopApp{
		addr:       addr,
		addrCustom: addrCustom,
		loginPath:  loginPath,
		dataDir:    dataDir,
		appCtx:     appCtx,
		appCancel:  appCancel,
	}
	d.alwaysShowInDock.Store(LoadDesktopPrefs(dataDir).AlwaysShowInDockEnabled())
	defer d.cleanup()
	assets, err := frontend.Assets()
	if err != nil {
		return err
	}
	mygo.SetFrontend(assets)
	d.web = &desktopService{desktop: d}
	mygo.BindAs("Gateway", d.web)

	removeWindowChrome := chrome.ConfigureWindowChrome()
	defer removeWindowChrome()

	mygo.Theme.SetSource(savedTheme)
	if buildinfo.Current().Channel == "stable" {
		mygo.Use(native.Plugin)
	}
	d.setupMenus()

	// Keep the Gateway + Tray alive when all windows are closed/hidden.
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			d.showMainWindow()
		}
	})
	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		d.showMainWindow()
	})
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		d.quitting.Store(true)
		if e.SessionEnding {
			d.cleanup()
		}
	})
	mygo.App.OnQuitCanceled(func() {
		d.quitting.Store(false)
	})
	mygo.App.OnQuit(func() {
		d.cleanup()
	})

	mygo.App.WhenReady(func() {
		d.mu.Lock()
		d.releaseNap = mygo.Power.KeepRunning("Serving local MCP Gateway")
		d.mu.Unlock()

		stopCtrl, ctrlErr := d.startControlSocket()
		if ctrlErr != nil {
			slog.Warn("start desktop control socket", "error", ctrlErr)
		} else {
			d.mu.Lock()
			d.stopControl = stopCtrl
			d.mu.Unlock()
		}

		d.setupTray()
		go func() {
			prepareBundledTools()
			d.startBackend()
		}()
	})

	return mygo.App.Run()
}

func channelUpdateMenuItem() *mygo.MenuItem {
	if buildinfo.Current().Channel == "stable" {
		return updater.MenuItem()
	}
	return &mygo.MenuItem{Label: i18n.T("app.update.dev_disabled"), Disabled: true}
}
