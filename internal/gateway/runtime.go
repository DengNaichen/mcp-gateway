package gateway

import (
	"context"
	"errors"
	"maps"
	"strings"

	"github.com/DengNaichen/mcp-gateway/core/modelclient"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/approval"
	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/routing"
	"github.com/DengNaichen/mcp-gateway/core/tooltrace"
	"github.com/DengNaichen/mcp-gateway/internal/cliexec"
	"github.com/DengNaichen/mcp-gateway/internal/maintenance/sandbox"
	"github.com/DengNaichen/mcp-gateway/internal/remote"
	"github.com/DengNaichen/mcp-gateway/internal/scope"
)

func (g *Gateway) identity(ctx context.Context) core.Identity {
	sc := g.scope.ExecutionScope(ctx)
	return core.Identity{Scope: scope.EventForContext(ctx), Session: sc.RequesterSession, Trace: tooltrace.Correlation(scope.VerifiedTrace(ctx))}
}

func (g *Gateway) runtimeOptions() core.Options {
	return core.Options{
		DiscoverAuditTitle: func(intent string) string { return g.auditRedactor().RedactString(intent) },
		ResolveIdentity: func(ctx context.Context) (core.Identity, error) {
			return g.identity(ctx), g.scope.CheckExecutionScope(ctx)
		},
		ReadSnapshot: g.readSnapshot,
		Credentials:  g.runtimeCredentials,
		Approvals:    g.governance, Managed: localTools{g}, Tracer: g.tracer,
		Audit: func(_ context.Context, e core.Event) {
			detail := e.Detail
			if fields, ok := detail.(map[string]any); ok && e.ErrorCode != "" {
				fields["error_code"] = e.ErrorCode
			}
			g.activity.RecordAudit(e.Kind, e.Status, e.Title, e.Started, e.Meta, detail)
		},
	}
}

func (g *Gateway) readSnapshot(ctx context.Context, _ core.Identity, skill string, use func(context.Context, core.Snapshot) error) error {
	g.publicationConfigMu.RLock()
	defer g.publicationConfigMu.RUnlock()
	s := g.policySnapshot(ctx, skill)
	s.PreparedCatalog = g.registry.ReadOnly()
	settings, key := g.model.RuntimeConfig()
	s.Model, s.MaxTools, s.Routing, s.Client = settings.Model, settings.MaxTools, g.routing, modelclient.New(settings, func() string { return key }, nil)
	return use(ctx, s)
}

// Maintenance evaluates an unpublished catalog. Model diagnostics exercise
// the configured model even when interactive requests use local routing.
func (g *Gateway) discoverRegistry(ctx context.Context, req core.DiscoverRequest, reg registry.Registry, record bool, route routing.Options) (core.DiscoverResult, error) {
	opts := g.runtimeOptions()
	if !record {
		opts.Audit = func(context.Context, core.Event) {}
	}
	opts.ReadSnapshot = func(ctx context.Context, id core.Identity, skill string, use func(context.Context, core.Snapshot) error) error {
		return g.readSnapshot(ctx, id, skill, func(ctx context.Context, s core.Snapshot) error {
			s.Catalog = reg
			s.PreparedCatalog = nil
			s.Routing = route
			return use(ctx, s)
		})
	}
	runtime, err := core.New(opts)
	if err != nil {
		return core.DiscoverResult{}, err
	}
	return runtime.Discover(ctx, req)
}

type localTools struct{ g *Gateway }

func (localTools) ResolveCommand(command, dir string) string { return resolveCommand(command, dir) }

func (localTools) ValidateCLI(s registry.Server, t registry.Tool, args map[string]any) error {
	_, err := cliexec.RenderGHArgs(strings.TrimPrefix(t.ID, s.ID+"."), args)
	return err
}
func (l localTools) Call(ctx context.Context, id core.Identity, s registry.Server, t registry.Tool, c core.Credentials, args map[string]any) (any, error) {
	switch s.Kind {
	case "cli":
		return cliexec.Run(ctx, l.g.dir, s, strings.TrimPrefix(t.ID, s.ID+"."), args, c.Lookup("GH_TOKEN"), func() { remote.MarkDispatched(ctx) })
	case "mcp":
		return l.g.upstream.CallMCPForPrincipal(ctx, s, t, c.Lookup, args, id.Principal.Subject, c.ManagedMCPGeneration)
	default:
		data, err := l.g.callAdapter(ctx, s, t, c.Lookup, args)
		if e, ok := errors.AsType[*sandbox.ValidationError](err); ok {
			return nil, fault.New(fault.Invalid, e.Message, nil)
		}
		return data, err
	}
}

// Freeze references against the selected target before releasing credentials.
// A control-plane retarget between policy evaluation and lookup requires a new request.
func (g *Gateway) runtimeCredentials(_ context.Context, _ core.Identity, s registry.Server) (core.Credentials, error) {
	g.publicationConfigMu.RLock()
	defer g.publicationConfigMu.RUnlock()
	current, err := g.oauthServer(s.ID)
	if err != nil {
		return core.Credentials{}, err
	}
	if approval.TargetFingerprint(s, resolveCommand) != approval.TargetFingerprint(current, resolveCommand) || !maps.Equal(s.Headers, current.Headers) || !maps.Equal(s.Env, current.Env) || s.OAuth != current.OAuth {
		return core.Credentials{}, fault.New(fault.Conflict, "Service connection changed", nil)
	}
	values := map[string]string{}
	lookup := g.serverLookup(s)
	for _, key := range serverReferences(s) {
		values[key] = lookup(key)
	}
	credentials := core.Credentials{Lookup: func(k string) string { return values[k] }, ExtraSecrets: g.upstream.TokenSecrets}
	if s.Kind == "mcp" && s.OAuth && s.Transport != "stdio" {
		credentials.ManagedMCPGeneration = g.upstream.MCPConfigGeneration(s.ID)
	}
	return credentials, nil
}
