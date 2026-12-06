package gateway

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/policy"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/routing"
	"github.com/DengNaichen/mcp-gateway/internal/scope"
)

type ToolSchema struct {
	registry.Tool
	NeedsApproval bool `json:"needs_approval,omitempty"`
}

func (g *Gateway) ToolSchema(ctx context.Context, id string) (_ ToolSchema, retErr error) {
	started := time.Now()
	ctx, request := g.tracer.Start(ctx, "get_tool_schema", started, g.identity(ctx).Trace)
	defer func() {
		status := "success"
		detail := map[string]any{"tool_id": id, "scope": scope.EventForContext(ctx)}
		if retErr != nil {
			status = "error"
			detail["error"] = g.ErrorDetail(retErr)
		}
		detail["trace"] = request.Finish(status, time.Now())
		g.activity.Record("schema", status, id, started, detail)
	}()
	if err := g.scope.CheckExecutionScope(ctx); err != nil {
		return ToolSchema{}, err
	}
	catalog := g.registry.ReadOnly()
	snapshot, identity := g.policySnapshot(ctx, ""), g.identity(ctx)
	tool, exists := catalog.Tool(id)
	if !exists {
		return ToolSchema{}, fault.New(fault.NotFound, "工具不存在", nil)
	}
	server, exists := catalog.Server(tool.ServerID)
	decision := snapshot.AuthorizeWithoutTrace(identity, tool, "")
	if !exists || !server.Enabled || decision.Effect == policy.EffectDeny {
		return ToolSchema{}, fault.WithCode(fault.New(fault.Forbidden, "工具已禁用或没有访问权限", nil), "policy_denied")
	}
	return ToolSchema{Tool: registry.CloneTool(tool), NeedsApproval: decision.Effect == policy.EffectApprove}, nil
}

type CatalogServer struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	ToolCount   int    `json:"tool_count"`
}
type Catalog struct {
	Servers []CatalogServer      `json:"servers"`
	Tools   []routing.Capability `json:"tools"`
}

func (g *Gateway) Catalog(ctx context.Context, includeDemo bool) Catalog {
	reg := g.registry.ReadOnly().View()
	snapshot, identity := g.policySnapshot(ctx, ""), g.identity(ctx)
	out := Catalog{Servers: []CatalogServer{}, Tools: []routing.Capability{}}
	for _, server := range reg.Servers {
		if !server.Enabled || server.Demo && !includeDemo {
			continue
		}
		count := 0
		for _, tool := range reg.Tools {
			if tool.ServerID != server.ID {
				continue
			}
			decision := snapshot.AuthorizeWithoutTrace(identity, tool, "")
			if decision.Effect != policy.EffectDeny {
				capability := routing.Summarize(tool)
				capability.Tags = slices.Clone(capability.Tags)
				capability.NeedsApproval = decision.Effect == policy.EffectApprove
				out.Tools = append(out.Tools, capability)
				count++
			}
		}
		if count > 0 {
			out.Servers = append(out.Servers, CatalogServer{server.ID, server.Name, server.Description, count})
		}
	}
	return out
}

// ServiceSummary is one service the caller may use, without its tool list.
type ServiceSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	AccessMode  string `json:"access_mode"`
	ToolCount   int    `json:"tool_count"`
}

// ServiceCatalog is the service-level view of Catalog for one
// repository scope. ETag changes whenever any other field does.
type ServiceCatalog struct {
	RepoID      string           `json:"repo_id,omitempty"`
	RepoKey     string           `json:"repo_key,omitempty"`
	RepoName    string           `json:"repo_name,omitempty"`
	ScopeStatus string           `json:"scope_status"`
	ETag        string           `json:"etag"`
	Services    []ServiceSummary `json:"services"`
}

func (g *Gateway) ServiceCatalog(ctx context.Context, includeDemo bool) ServiceCatalog {
	reg := g.registry.ReadOnly().View()
	snapshot, identity := g.policySnapshot(ctx, ""), g.identity(ctx)
	ev := scope.EventForContext(ctx)
	out := ServiceCatalog{
		RepoID:      ev.RepoID,
		RepoKey:     cmp.Or(ev.MatchedRule, ev.RepoID),
		RepoName:    ev.RepoName,
		ScopeStatus: cmp.Or(ev.Status, "unscoped"),
		Services:    []ServiceSummary{},
	}
	for _, server := range reg.Servers {
		if !server.Enabled || server.Demo && !includeDemo {
			continue
		}
		count, mode := 0, "ro"
		for _, tool := range reg.Tools {
			if tool.ServerID != server.ID || snapshot.AuthorizeWithoutTrace(identity, tool, "").Effect == policy.EffectDeny {
				continue
			}
			count++
			if !tool.ReadOnly {
				mode = "rw"
			}
		}
		if count > 0 {
			out.Services = append(out.Services, ServiceSummary{server.ID, server.Name, server.Description, mode, count})
		}
	}
	slices.SortFunc(out.Services, func(a, b ServiceSummary) int { return strings.Compare(a.ID, b.ID) })
	out.ETag = serviceCatalogETag(out)
	return out
}

// serviceCatalogETag digests every field except the tag itself. The fixed field
// order and the absence of omitempty keep the hashed JSON canonical.
func serviceCatalogETag(c ServiceCatalog) string {
	// Strings and integers always encode.
	canonical, _ := json.Marshal(struct {
		RepoID      string           `json:"repo_id"`
		RepoKey     string           `json:"repo_key"`
		RepoName    string           `json:"repo_name"`
		ScopeStatus string           `json:"scope_status"`
		Services    []ServiceSummary `json:"services"`
	}{c.RepoID, c.RepoKey, c.RepoName, c.ScopeStatus, c.Services})
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:16])
}
