package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/clilink"

	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/clients"
	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/clientplugin"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"
)

type desktopService struct {
	desktop *desktopApp
	localMu sync.Mutex
	local   *clients.Page
}

func (s *desktopService) client() (*apiclient.Client, error) {
	page, err := s.localClients()
	if err != nil {
		return nil, err
	}
	return page.Client, nil
}

func (s *desktopService) localClients() (*clients.Page, error) {
	s.localMu.Lock()
	defer s.localMu.Unlock()
	if s.local != nil {
		return s.local, nil
	}
	d := s.desktop
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.runtime == nil {
		return nil, errors.New("gateway is starting")
	}
	s.local = &clients.Page{Core: appstate.NewCore(&d.runtime.Connection)}
	return s.local, nil
}

func (s *desktopService) Snapshot(ctx context.Context) (map[string]any, error) {
	d := s.desktop
	d.mu.Lock()
	rt := d.runtime
	d.mu.Unlock()
	if rt == nil {
		return nil, errors.New("gateway is starting")
	}
	page, err := s.localClients()
	if err != nil {
		return nil, err
	}
	core := page.Core
	boot, err := core.Client.Bootstrap(ctx)
	if err != nil {
		return nil, err
	}
	info := buildinfo.Current()
	platform := mygoPlatform{}
	return map[string]any{
		"boot": boot, "info": info, "dataDir": rt.DataDir, "listenAddr": rt.ListenAddr,
		"pluginVersion": buildinfo.PluginVersion(), "clients": s.clientSnapshot(core), "theme": core.ThemeSource(),
		"lang": i18n.Current(), "login": platform.OpenAtLogin(), "platform": runtime.GOOS + "/" + runtime.GOARCH,
		"automaticUpdates": platform.UpdatesSupported() && platform.AutomaticUpdateChecks(),
	}, nil
}

func (s *desktopService) Decide(ctx context.Context, id string, approve bool, note string) (apitypes.Approval, error) {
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
func (s *desktopService) Discover(ctx context.Context, req apitypes.DiscoverRequest) (apitypes.DiscoverResult, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.DiscoverResult{}, err
	}
	return c.DiscoverScoped(ctx, req, req.SimScope)
}

func (s *desktopService) Invoke(ctx context.Context, req apitypes.InvokeRequest) (apitypes.InvokeResult, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.InvokeResult{}, err
	}
	return c.InvokeScoped(ctx, req, req.SimScope)
}

func (s *desktopService) EvaluatePolicy(ctx context.Context, req apitypes.PolicyEvaluateRequest) (apitypes.PolicyEvaluateResult, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.PolicyEvaluateResult{}, err
	}
	return c.EvaluatePolicy(ctx, req)
}

func (s *desktopService) Bootstrap(ctx context.Context) (apitypes.Bootstrap, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.Bootstrap{}, err
	}
	return c.Bootstrap(ctx)
}

func (s *desktopService) BindEventRepository(ctx context.Context, eventID string) (apitypes.Repository, error) {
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

func (s *desktopService) clientSnapshot(core *appstate.Core) map[string]any {
	info := buildinfo.Current()
	plugins := []clientplugin.Status{}
	configs := []map[string]any{}
	if core.ClientPlugins != nil {
		plugins = core.ClientPlugins.Statuses(core.Runtime.MCPURL)
		for i := range plugins {
			plugins[i].State = clientStateKey(plugins[i].State)
		}
	}
	if core.ClientConfigs != nil {
		for _, status := range core.ClientConfigs.Statuses(core.Runtime.MCPURL) {
			configs = append(configs, map[string]any{
				"id": status.ID, "name": status.Name, "path": status.Path,
				"state": clientStateKey(status.State), "detail": status.Detail, "can_write": status.CanWrite,
				"can_update": status.CanUpdate, "can_revoke": status.CanRevoke,
			})
		}
	}
	rel := clilink.BundledRelativePath()
	home, _ := os.UserHomeDir()
	if override := os.Getenv("GATEWAY_CLIENT_CONFIG_HOME"); override != "" {
		home = override
	}
	src := filepath.Join(home, rel)
	_, statErr := os.Stat(src) //nolint:gosec // G703: fixed bundled CLI path below the locally configured client home.
	link := filepath.Join(home, clilink.LocalBinDir, info.CLI)
	clients := map[string]any{
		"slug": info.Slug, "endpoint": core.Runtime.MCPURL, "pluginsAvailable": core.ClientPlugins != nil,
		"supportsReleaseUpdates": core.ClientPlugins != nil && core.ClientPlugins.SupportsReleaseUpdates(),
		"geminiCommand":          clientplugin.GeminiSetupCommand(core.Runtime.MCPURL), "showGemini": runtime.GOOS == "darwin",
		"plugins": plugins, "configs": configs,
		"cli": map[string]any{
			"name": info.CLI, "relPath": rel, "installed": statErr == nil, "linked": clilink.PointsTo(link, src),
			"loginPath": s.desktop.loginPath, "inPath": slices.Contains(filepath.SplitList(s.desktop.loginPath), filepath.Dir(link)),
		},
	}

	prompts := map[string]string{}
	if core.ClientPlugins != nil {
		for _, row := range plugins {
			prompts[row.ID] = core.ClientPlugins.VerificationPrompt(row.ID, core.Runtime.MCPURL)
		}
	}
	clients["prompts"] = prompts
	return clients
}
func (s *desktopService) ClientAction(ctx context.Context, kind, id, action string) (map[string]any, error) {
	page, err := s.localClients()
	if err != nil {
		return nil, err
	}
	endpoint := page.Runtime.MCPURL
	switch kind {
	case "config":
		err = page.ChangeClientConfig(id, action, endpoint)
	case "plugin":
		err = page.ChangeClientPlugin(id, action, endpoint)
	case "updates":
		if page.ClientPlugins == nil {
			return nil, errors.New("plugin manager unavailable")
		}
		_, err = page.ClientPlugins.CheckUpdates(ctx)
	case "refresh":
	default:
		return nil, errors.New("unknown client action")
	}
	if err != nil {
		return nil, err
	}
	return s.clientSnapshot(page.Core), nil
}

func (s *desktopService) HookSnippet(ctx context.Context, agent string) (apitypes.ScopeSnippetResponse, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.ScopeSnippetResponse{}, err
	}
	return c.GetHookSnippet(ctx, agent)
}

func clientStateKey(label string) string {
	for _, key := range []string{"client.state.installed", "client.state.not-installed", "client.state.upgradable", "client.state.existing-plugin", "client.state.config-changed", "client.state.config-error", "client.state.record-error", "client.state.update-required", "client.state.disabled", "client.state.configured", "client.state.not-configured", "client.state.existing-config", "client.state.read-failed"} {
		if i18n.T(key) == label {
			return key
		}
	}
	return label
}

func (s *desktopService) RevealClient(id, path string) error {
	page, err := s.localClients()
	if err != nil {
		return err
	}
	if page.ClientConfigs != nil {
		for _, r := range page.ClientConfigs.Statuses(page.Runtime.MCPURL) {
			if r.ID == id && r.Path == path {
				return appstate.RevealClientConfig(r.Path)
			}
		}
	}
	if page.ClientPlugins != nil {
		for _, r := range page.ClientPlugins.Statuses(page.Runtime.MCPURL) {
			if r.ID == id && r.Path == path {
				return appstate.RevealClientConfig(r.Path)
			}
		}
	}
	return errors.New("client location unavailable")
}
