package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/clilink"
	"github.com/DengNaichen/mcp-gateway/internal/clientplugin"

	"github.com/egoist/mygo"

	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
)

// Enabled in Dev packages built with the shared overview experiment.
func sharedOverviewEnabled() bool {
	return buildinfo.Current().Channel == "dev" && overviewPackaged == "true"
}

var overviewPackaged = "false"

type overviewService struct{ desktop *desktopApp }

func (s *overviewService) client() (*apiclient.Client, error) {
	d := s.desktop
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.runtime == nil {
		return nil, errors.New("gateway is starting")
	}
	return apiclient.New(d.runtime.UIURL), nil
}

func (s *overviewService) Snapshot(ctx context.Context) (map[string]any, error) {
	d := s.desktop
	d.mu.Lock()
	rt := d.runtime
	d.mu.Unlock()
	if rt == nil {
		return nil, errors.New("gateway is starting")
	}
	core := appstate.NewCore(&rt.Connection)
	boot, err := core.Client.Bootstrap(ctx)
	if err != nil {
		return nil, err
	}
	maintenance, err := core.Client.Maintenance(ctx)
	if err != nil {
		return nil, err
	}
	info := buildinfo.Current()
	plugins := []clientplugin.Status{}
	configs := []map[string]any{}
	if core.ClientPlugins != nil {
		plugins = core.ClientPlugins.Statuses(rt.MCPURL)
	}
	if core.ClientConfigs != nil {
		for _, status := range core.ClientConfigs.Statuses(rt.MCPURL) {
			configs = append(configs, map[string]any{"id": status.ID, "name": status.Name, "path": status.Path, "state": status.State, "detail": status.Detail, "can_write": status.CanWrite, "can_update": status.CanUpdate, "can_revoke": status.CanRevoke})
		}
	}
	rel := clilink.BundledRelativePath()
	home, _ := os.UserHomeDir()
	src := filepath.Join(home, rel)
	_, statErr := os.Stat(src)
	link := filepath.Join(home, clilink.LocalBinDir, info.CLI)
	clients := map[string]any{"slug": info.Slug, "endpoint": rt.MCPURL, "pluginsAvailable": core.ClientPlugins != nil, "supportsReleaseUpdates": false, "plugins": plugins, "configs": configs, "failures": map[string]string{}, "lastCheckSuccess": "", "cli": map[string]any{"name": info.CLI, "relPath": rel, "installed": statErr == nil, "linked": clilink.PointsTo(link, src), "loginPath": d.loginPath, "inPath": slices.Contains(filepath.SplitList(d.loginPath), filepath.Dir(link))}}
	return map[string]any{"boot": boot, "maintenance": maintenance, "info": info, "dataDir": rt.DataDir, "listenAddr": rt.ListenAddr, "pluginVersion": buildinfo.PluginVersion(), "clients": clients}, nil
}

func (s *overviewService) Decide(ctx context.Context, id string, approve bool, note string) (apitypes.Approval, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.Approval{}, err
	}
	req := apitypes.ApprovalDecisionRequest{Note: note}
	if approve {
		return c.Approve(ctx, id, req)
	}
	return c.Deny(ctx, id, req)
}
func (d *desktopApp) showOverviewWindow() {
	if d.win != nil {
		d.win.Show()
		d.win.Focus()
		return
	}
	win := mygo.NewWindow(mygo.WindowOptions{Title: buildinfo.Current().Name + " · 概览", URL: "/", Width: 1280, Height: 820, MinWidth: 960, MinHeight: 620})
	win.Page().OnWillNavigate(func(e *mygo.NavigateEvent) { e.PreventDefault() })
	win.Page().SetWindowOpenHandler(func(mygo.WindowOpenRequest) *mygo.WindowOptions { return nil })
	win.OnClosed(func() { d.mu.Lock(); d.win = nil; d.mu.Unlock() })
	d.mu.Lock()
	d.win = win
	d.mu.Unlock()
}

func (s *overviewService) Discover(ctx context.Context, req apitypes.DiscoverRequest) (apitypes.DiscoverResult, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.DiscoverResult{}, err
	}
	return c.DiscoverScoped(ctx, req, req.SimScope)
}

func (s *overviewService) Invoke(ctx context.Context, req apitypes.InvokeRequest) (apitypes.InvokeResult, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.InvokeResult{}, err
	}
	return c.InvokeScoped(ctx, req, req.SimScope)
}

func (s *overviewService) EvaluatePolicy(ctx context.Context, req apitypes.PolicyEvaluateRequest) (apitypes.PolicyEvaluateResult, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.PolicyEvaluateResult{}, err
	}
	return c.EvaluatePolicy(ctx, req)
}

func (s *overviewService) Bootstrap(ctx context.Context) (apitypes.Bootstrap, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.Bootstrap{}, err
	}
	return c.Bootstrap(ctx)
}

func (s *overviewService) BindEventRepository(ctx context.Context, eventID string) (apitypes.Repository, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.Repository{}, err
	}
	ev, err := c.GetEvent(ctx, eventID)
	if err != nil {
		return apitypes.Repository{}, err
	}
	scope := appstate.LogsParseEventDetail(ev, nil).Scope
	if scope == nil || (scope.Root == "" && scope.GitCommonDir == "") {
		return apitypes.Repository{}, errors.New("event has no repository path")
	}
	boot, err := c.Bootstrap(ctx)
	if err != nil {
		return apitypes.Repository{}, err
	}
	return c.SaveRepository(ctx, appstate.SaveRepoRequestFromLogScope(&boot, *scope))
}
