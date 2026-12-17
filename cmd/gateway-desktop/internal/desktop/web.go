package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"

	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/clilink"

	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/clientplugin"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"
	"github.com/DengNaichen/mcp-gateway/internal/telemetry"
)

type desktopService struct {
	desktop *desktopApp
	localMu sync.Mutex
	local   *localServices
}

func (s *desktopService) client() (*apiclient.Client, error) {
	local, err := s.localClients()
	if err != nil {
		return nil, err
	}
	return local.Client, nil
}

func (s *desktopService) localClients() (*localServices, error) {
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
	s.local = newLocalServices(&d.runtime.Connection)
	return s.local, nil
}

func (s *desktopService) Snapshot(ctx context.Context) (map[string]any, error) {
	local, err := s.localClients()
	if err != nil {
		return nil, err
	}
	rt := local.Runtime
	boot, etag, err := local.Client.BootstrapConditional(ctx, "")
	if err != nil {
		return nil, err
	}
	info := buildinfo.Current()

	return map[string]any{
		"boot": boot, "etag": etag, "info": info, "dataDir": rt.DataDir, "listenAddr": rt.ListenAddr,
		"pluginVersion": buildinfo.PluginVersion(), "clients": s.clientSnapshotStub(local), "theme": local.ThemeSource(),
		"lang": i18n.Current(), "login": mygo.App.OpenAtLogin(), "alwaysShowInDock": local.AlwaysShowInDock(),
		"platform":           runtime.GOOS + "/" + runtime.GOARCH,
		"communityTelemetry": telemetry.Enabled(rt.DataDir),
		"automaticUpdates":   buildinfo.Current().Channel == "stable" && updater.AutomaticChecks(),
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

type bootstrapRefresh struct {
	Boot *apitypes.Bootstrap `json:"boot,omitempty"`
	ETag string              `json:"etag"`
}

func (s *desktopService) Bootstrap(ctx context.Context, etag string) (bootstrapRefresh, error) {
	c, err := s.client()
	if err != nil {
		return bootstrapRefresh{}, err
	}
	boot, tag, err := c.BootstrapConditional(ctx, etag)
	return bootstrapRefresh{Boot: boot, ETag: tag}, err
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
	scope := eventRepositoryScope(ev.Detail)
	if scope == nil || (scope.Root == "" && scope.GitCommonDir == "") {
		return apitypes.Repository{}, errors.New("event has no repository path")
	}
	boot, err := c.Bootstrap(ctx)
	if err != nil {
		return apitypes.Repository{}, err
	}
	return c.SaveRepository(ctx, repositoryFromScope(boot.Scopes.Observed, *scope))
}

func (s *desktopService) clientSnapshotStub(local *localServices) map[string]any {
	info := buildinfo.Current()
	rel := clilink.BundledRelativePath()
	loginPath := ""
	if s.desktop != nil {
		loginPath = s.desktop.loginPath
	}
	return map[string]any{
		"loaded": false,
		"slug":   info.Slug, "endpoint": local.Runtime.MCPURL, "pluginsAvailable": local.ClientPlugins != nil,
		"supportsReleaseUpdates": local.ClientPlugins != nil && local.ClientPlugins.SupportsReleaseUpdates(),
		"geminiCommand":          clientplugin.GeminiSetupCommand(local.Runtime.MCPURL), "showGemini": runtime.GOOS == "darwin",
		"plugins": []clientplugin.Status{}, "configs": []map[string]any{}, "prompts": map[string]string{},
		"cli": map[string]any{
			"name": clilink.ExecutableName(), "relPath": rel, "installed": false, "linked": false,
			"loginPath": loginPath, "inPath": false,
		},
	}
}

func (s *desktopService) clientSnapshot(local *localServices) map[string]any {
	info := buildinfo.Current()
	plugins := []clientplugin.Status{}
	configs := []map[string]any{}
	if local.ClientPlugins != nil {
		plugins = local.ClientPlugins.Statuses(local.Runtime.MCPURL)
		for i := range plugins {
			plugins[i].State = clientStateKey(plugins[i].State)
		}
	}
	if local.ClientConfigs != nil {
		for _, status := range local.ClientConfigs.Statuses(local.Runtime.MCPURL) {
			configs = append(configs, map[string]any{
				"id": status.ID, "name": status.Name, "path": status.Path,
				"state": clientStateKey(status.State), "detail": status.Detail, "can_write": status.CanWrite,
				"can_update": status.CanUpdate, "can_revoke": status.CanRevoke,
			})
		}
	}
	clients := map[string]any{
		"loaded": true,
		"slug":   info.Slug, "endpoint": local.Runtime.MCPURL, "pluginsAvailable": local.ClientPlugins != nil,
		"supportsReleaseUpdates": local.ClientPlugins != nil && local.ClientPlugins.SupportsReleaseUpdates(),
		"geminiCommand":          clientplugin.GeminiSetupCommand(local.Runtime.MCPURL), "showGemini": runtime.GOOS == "darwin",
		"plugins": plugins, "configs": configs,
		"cli": s.cliSnapshot(),
	}

	prompts := map[string]string{}
	if local.ClientPlugins != nil {
		for _, row := range plugins {
			prompts[row.ID] = local.ClientPlugins.VerificationPrompt(row.ID, local.Runtime.MCPURL)
		}
	}
	clients["prompts"] = prompts
	return clients
}
func (s *desktopService) cliSnapshot() map[string]any {
	home, _ := os.UserHomeDir()
	if override := os.Getenv("GATEWAY_CLIENT_CONFIG_HOME"); override != "" {
		home = override
	}
	name, rel := clilink.ExecutableName(), clilink.BundledRelativePath()
	if runtime.GOOS == "windows" {
		exe, _ := os.Executable()
		installed, resolved, inPath := clilink.WindowsStatus(exe, home)
		return map[string]any{
			"name": name, "relPath": rel, "installed": installed != "", "linked": false,
			"loginPath": "", "inPath": inPath, "installPath": installed, "resolvedPath": resolved,
		}
	}
	src := filepath.Join(home, rel)
	_, statErr := os.Stat(src) //nolint:gosec // G703: fixed bundled CLI path below the locally configured client home.
	link := filepath.Join(home, clilink.LocalBinDir, name)
	loginPath := ""
	if s.desktop != nil {
		loginPath = s.desktop.loginPath
	}
	return map[string]any{
		"name": name, "relPath": rel, "installed": statErr == nil, "linked": clilink.PointsTo(link, src),
		"loginPath": loginPath, "inPath": slices.Contains(filepath.SplitList(loginPath), filepath.Dir(link)),
	}
}

func (s *desktopService) ClientAction(ctx context.Context, kind, id, action string) (map[string]any, error) {
	local, err := s.localClients()
	if err != nil {
		return nil, err
	}
	endpoint := local.Runtime.MCPURL
	switch kind {
	case "config":
		err = local.ChangeClientConfig(id, action, endpoint)
	case "plugin":
		err = local.ChangeClientPlugin(id, action, endpoint)
	case "updates":
		if local.ClientPlugins == nil {
			return nil, errors.New("plugin manager unavailable")
		}
		_, err = local.ClientPlugins.CheckUpdates(ctx)
	case "refresh":
	default:
		return nil, errors.New("unknown client action")
	}
	if err != nil {
		return nil, err
	}
	return s.clientSnapshot(local), nil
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
	local, err := s.localClients()
	if err != nil {
		return err
	}
	if local.ClientConfigs != nil {
		for _, r := range local.ClientConfigs.Statuses(local.Runtime.MCPURL) {
			if r.ID == id && r.Path == path {
				return RevealClientConfig(r.Path)
			}
		}
	}
	if local.ClientPlugins != nil {
		for _, r := range local.ClientPlugins.Statuses(local.Runtime.MCPURL) {
			if r.ID == id && r.Path == path {
				return RevealClientConfig(r.Path)
			}
		}
	}
	return errors.New("client location unavailable")
}
