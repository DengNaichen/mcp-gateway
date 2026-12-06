package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/instance"
	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/clientconfig"
	"github.com/DengNaichen/mcp-gateway/internal/clientplugin"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"
)

type localServices struct {
	Runtime       *instance.Connection
	Client        *apiclient.Client
	ClientConfigs *clientconfig.Manager
	ClientPlugins *clientplugin.Manager
	prefsMu       sync.Mutex
}

func newLocalServices(rt *instance.Connection) *localServices {
	d := &localServices{Runtime: rt, Client: apiclient.New(rt.UIURL)}
	home, err := os.UserHomeDir()
	configEnv := os.Getenv
	if testHome := os.Getenv("GATEWAY_CLIENT_CONFIG_HOME"); testHome != "" {
		home, err = testHome, nil
		configEnv = func(string) string { return "" }
	}
	if err == nil {
		d.ClientConfigs = clientconfig.New(home, filepath.Join(home, "."+buildinfo.Current().Slug, "client-config"), configEnv)

		d.ClientPlugins = clientplugin.New(clientplugin.Options{
			HomeDir:       home,
			StateDir:      filepath.Join(home, "."+buildinfo.Current().Slug, "plugins"),
			DataDir:       rt.DataDir,
			Getenv:        configEnv,
			ClientConfigs: d.ClientConfigs,
		})
	}
	return d
}

func (u *localServices) ChangeClientConfig(id, action, endpoint string) error {
	if u.ClientConfigs == nil {
		return errors.New(i18n.T("ops.read-user-config-dir-failed"))
	}
	switch action {
	case "write":
		return u.ClientConfigs.Write(id, endpoint)
	case "update":
		return u.ClientConfigs.Update(id, endpoint)
	case "revoke":
		return u.ClientConfigs.Revoke(id)
	default:
		return errors.New(i18n.T("ops.unknown-config-action"))
	}
}

func (u *localServices) ChangeClientPlugin(id, action, endpoint string) error {
	if u.ClientPlugins == nil {
		return errors.New(i18n.T("ops.read-plugin-status-failed"))
	}
	switch action {
	case "install":
		return u.ClientPlugins.Install(id, endpoint)
	case "update":
		return u.ClientPlugins.Update(id, endpoint)
	case "remove":
		return u.ClientPlugins.Remove(id)
	default:
		return errors.New(i18n.T("ops.unknown-plugin-action"))
	}
}
