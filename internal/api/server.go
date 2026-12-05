package api

import (
	"context"
	"net/http"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/activity"
	"github.com/DengNaichen/mcp-gateway/internal/gateway"
	"github.com/DengNaichen/mcp-gateway/internal/maintenance"
	"github.com/DengNaichen/mcp-gateway/internal/market"
	"github.com/DengNaichen/mcp-gateway/internal/scope"
)

type registryStore interface {
	Snapshot() registry.Registry
	Servers() []registry.Server
	SaveTool(registry.Tool) error
}

type server struct {
	gw                    *gateway.Gateway
	activity              *activity.Service
	maintenance           *maintenance.Maintainer
	scope                 *scope.Service
	market                *market.Service
	registry              registryStore
	model                 gateway.ModelQueries
	credentialsPersistent bool
	dataDir               string
	baseURL               string
	instanceID            string
}

func newServer(g *gateway.Gateway, svcs gateway.Services) *server {
	return &server{
		gw:                    g,
		activity:              svcs.Activity,
		maintenance:           svcs.Maintenance,
		scope:                 svcs.Scope,
		market:                svcs.Market,
		registry:              svcs.Registry,
		model:                 svcs.Model,
		credentialsPersistent: svcs.CredentialsPersistent,
		dataDir:               svcs.DataDir,
		baseURL:               svcs.BaseURL,
		instanceID:            svcs.InstanceID,
	}
}

func Handler(g *gateway.Gateway, svcs gateway.Services) http.Handler {
	return newServer(g, svcs).handler()
}

// Instance is a Gateway backend opened for hosting behind a caller-owned
// listener. Hosts (cmd/gateway, the desktop app) reach the backend only through
// Handler; they never call Gateway methods directly.
type Instance struct {
	g           *gateway.Gateway
	maintenance *maintenance.Maintainer
	handler     http.Handler
}

// Options configures credentials and interactive OAuth for the backend host.
type Options struct {
	PersistCredentials bool
	// OpenBrowser opens the authorization URL during interactive OAuth sign-in.
	OpenBrowser func(string) error
}

// Open opens the Gateway data in dataDir. baseURL is the externally visible
// origin used to build MCP and OAuth callback URLs.
func Open(dataDir, baseURL string, opts Options) (*Instance, error) {
	g, svcs, err := gateway.NewWithOptions(dataDir, baseURL, gateway.Options{
		PersistCredentials: opts.PersistCredentials,
		OpenBrowser:        opts.OpenBrowser,
	})
	if err != nil {
		return nil, err
	}
	return &Instance{g: g, maintenance: svcs.Maintenance, handler: Handler(g, svcs)}, nil
}

func (i *Instance) Handler() http.Handler { return i.handler }

// StartMaintenance runs background maintenance until ctx is cancelled.
func (i *Instance) StartMaintenance(ctx context.Context) { i.maintenance.Start(ctx) }

func (i *Instance) Close() error { return i.g.Close() }
