package gateway

import (
	"github.com/DengNaichen/mcp-gateway/internal/activity"
	"github.com/DengNaichen/mcp-gateway/internal/catalog"
	"github.com/DengNaichen/mcp-gateway/internal/maintenance"
	"github.com/DengNaichen/mcp-gateway/internal/market"
	"github.com/DengNaichen/mcp-gateway/internal/model"
	"github.com/DengNaichen/mcp-gateway/internal/scope"
)

// ModelQueries excludes mutations: those must share publicationConfigMu with maintenance.
type ModelQueries interface {
	Config() (model.Settings, bool)
	ModelProfiles() []model.ModelProfile
}

// Services exposes the single-domain services and immutable runtime metadata
// assembled alongside a Gateway so callers inject them directly rather than
// routing single-service calls through Gateway as a service locator.
type Services struct {
	Activity              *activity.Service
	Maintenance           *maintenance.Maintainer
	Scope                 *scope.Service
	Market                *market.Service
	Registry              *catalog.Service
	Model                 ModelQueries
	CredentialsPersistent bool
	DataDir               string
	BaseURL               string
	InstanceID            string
}

func (g *Gateway) services() Services {
	return Services{
		Activity:              g.activity,
		Maintenance:           g.maintenance,
		Scope:                 g.scope,
		Market:                g.market,
		Registry:              g.registry,
		Model:                 g.model,
		CredentialsPersistent: g.credentials.Persistent(),
		DataDir:               g.dir,
		BaseURL:               g.baseURL,
		InstanceID:            g.instanceID,
	}
}
