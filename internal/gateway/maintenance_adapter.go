package gateway

import (
	"context"
	"iter"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/openapi"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/request"
	"github.com/DengNaichen/mcp-gateway/internal/activity"
	"github.com/DengNaichen/mcp-gateway/internal/catalog"
	"github.com/DengNaichen/mcp-gateway/internal/jsonutil"
	"github.com/DengNaichen/mcp-gateway/internal/maintenance"
	"github.com/DengNaichen/mcp-gateway/internal/maintenance/sandbox"
	"github.com/DengNaichen/mcp-gateway/internal/remote"
	"github.com/DengNaichen/mcp-gateway/internal/scope"
	"github.com/DengNaichen/mcp-gateway/internal/upstream"
)

func (g *Gateway) acceptanceRoutingFingerprint(serverID string) string {
	g.publicationConfigMu.RLock()
	defer g.publicationConfigMu.RUnlock()
	return g.routingFingerprintForRegistryLocked(serverID, g.registry.Snapshot())
}
func (g *Gateway) routingFingerprintForRegistryLocked(serverID string, reg registry.Registry) string {
	other := registry.Registry{Servers: []registry.Server{}, Tools: []registry.Tool{}}
	for _, server := range reg.Servers {
		if server.ID != serverID {
			other.Servers = append(other.Servers, server)
		}
	}
	for _, tool := range reg.Tools {
		if tool.ServerID != serverID {
			other.Tools = append(other.Tools, tool)
		}
	}
	settings, key := g.model.RuntimeConfig()
	var config any = settings.MaxTools
	if !g.routing.Local {
		config = []any{settings, key}
	}
	return jsonutil.MustDigest([]any{routingProtocol, g.routing, config, other, g.execution, g.governance.Rules()})
}

// Focused port adapters keep maintenance independent of Gateway and its locks
// while reusing existing service methods via embedding rather than forwarding.
type maintenanceCatalog struct {
	*catalog.Service
	g *Gateway
}

type maintenanceRouter struct{ g *Gateway }

type maintenanceUpstream struct {
	*upstream.Service
	g *Gateway
}

type maintenanceRecorder struct {
	*Gateway
	*activity.Service
}

func newMaintainer(g *Gateway) (*maintenance.Maintainer, error) {
	return maintenance.New(maintenance.Options{
		DB: g.db, ConfigAudit: g.configAudit,
		Dir:             g.dir,
		Catalog:         maintenanceCatalog{Service: g.registry, g: g},
		Router:          maintenanceRouter{g: g},
		Upstream:        maintenanceUpstream{Service: g.upstream, g: g},
		Recorder:        maintenanceRecorder{Gateway: g, Service: g.activity},
		Execution:       g.execution,
		ImportOpenAPI:   openapi.ImportOpenAPI,
		ServerLookupEnv: g.lookupServerEnv,
	})
}
func (c maintenanceCatalog) UpdateCatalog(serverID, fingerprint string, update func(registry.Registry) (registry.Registry, error), commit func(registry.Registry) error) error {
	c.g.publicationConfigMu.Lock()
	defer c.g.publicationConfigMu.Unlock()
	return c.g.registry.UpdateWithCommit(func(reg registry.Registry) (registry.Registry, error) {
		if fingerprint != "" && c.g.routingFingerprintForRegistryLocked(serverID, reg) != fingerprint {
			return registry.Registry{}, &maintenance.Error{Kind: maintenance.ErrConflict, Message: "路由配置或候选工具已变化，请重新验收"}
		}
		return update(reg)
	}, commit)
}
func (r maintenanceRouter) RoutingFingerprint(id string) string {
	return r.g.acceptanceRoutingFingerprint(id)
}
func (r maintenanceRouter) Discover(ctx context.Context, c maintenance.RoutingCase, reg registry.Registry) (maintenance.RoutingResult, error) {
	result, err := r.g.discoverRegistry(scope.WithRequestScope(ctx, scope.ResolvedRequestScope{Mode: scope.ModeBypass, Event: request.EventScope{Status: "internal"}}), core.DiscoverRequest{Intent: c.Intent, Context: c.Context}, reg, false, r.g.routing)
	out := maintenance.RoutingResult{Status: result.Status}
	for _, tool := range result.Tools {
		out.Tools = append(out.Tools, tool.ID)
	}
	return out, err
}
func (u maintenanceUpstream) NativeTools(ctx context.Context, s registry.Server) (iter.Seq2[*mcp.Tool, error], func(), error) {
	session, release, err := u.Session(ctx, s, u.g.serverLookup(s))
	if err != nil {
		return nil, nil, err
	}
	return session.Tools(ctx, nil), release, nil
}
func (u maintenanceUpstream) CallHTTP(ctx context.Context, s registry.Server, t registry.Tool, args map[string]any) (any, error) {
	return remote.CallHTTP(ctx, nil, s, t, args, u.g.serverLookup(s))
}
func (g *Gateway) callAdapter(ctx context.Context, s registry.Server, t registry.Tool, lookup func(string) string, args map[string]any) (any, error) {
	if err := remote.CheckProcessEnvironment(s, lookup); err != nil {
		return nil, err
	}
	p, err := g.maintenance.AdapterPath(t)
	if err != nil {
		return nil, err
	}
	return sandbox.CallAdapterFile(ctx, sandbox.AdapterCallOptions{
		Policy: g.execution, Server: s, Tool: t, Args: args, Path: p, Lookup: lookup,
		AfterStart: func() { remote.MarkDispatched(ctx) },
	})
}

func (u maintenanceUpstream) CallMCP(ctx context.Context, s registry.Server, t registry.Tool, args map[string]any) (any, error) {
	return u.Service.CallMCP(ctx, s, t, u.g.serverLookup(s), args)
}
