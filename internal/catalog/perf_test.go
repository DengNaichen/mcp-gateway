package catalog

import (
	"context"
	"fmt"
	"testing"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/policy"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/routing"
	"github.com/DengNaichen/mcp-gateway/core/tooltrace"
)

func benchmarkRegistry() registry.Registry {
	services := []string{"github", "linear", "notion", "gitlab", "jira", "slack", "sentry", "vercel", "supabase", "stripe", "drive", "hubspot", "grafana", "asana", "todoist", "confluence", "figma"}
	entities := []string{"issue", "pullRequest", "repository", "project", "page", "database", "comment", "team", "attachment", "release", "branch", "label", "user"}
	actions := []string{"list", "search", "get", "update"}
	var r registry.Registry
	for _, id := range services {
		r.Servers = append(r.Servers, registry.Server{ID: id, Name: id, Kind: "mcp", Enabled: true, Headers: map[string]string{"Authorization": "Bearer ${TOKEN}"}})
	}
	for i := range 655 {
		serverID := services[i%len(services)]
		entity := entities[(i/len(services))%len(entities)]
		action := actions[i/(len(services)*len(entities))]
		name := action + "_" + entity
		schema := map[string]any{
			"type": "object", "required": []string{"workspace"}, "additionalProperties": false,
			"properties": map[string]any{
				"workspace": map[string]any{"type": "string", "description": "Repository owner, team key, or workspace ID"},
				"filters":   map[string]any{"$ref": "#/$defs/filters"},
				"pageInfo": map[string]any{"type": "object", "properties": map[string]any{
					"pageSize":    map[string]any{"type": "integer", "minimum": 1, "maximum": 100},
					"afterCursor": map[string]any{"type": "string"},
				}},
			},
			"$defs": map[string]any{"filters": map[string]any{"type": "object", "properties": map[string]any{
				"query":     map[string]any{"type": "string"},
				"labels":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				"sortOrder": map[string]any{"type": "string", "enum": []string{"ascending", "descending"}},
			}}},
		}
		r.Tools = append(r.Tools, registry.Tool{
			ID: serverID + "." + name, ServerID: serverID, Name: serverID + "__" + name,
			Description: fmt.Sprintf("%s %s records in %s with pagination and optional text and label filters.", action, entity, serverID),
			Tags:        []string{entity, action}, Enabled: true, ReadOnly: action != "update", InputSchema: schema,
			OutputSchema: map[string]any{"type": "object", "properties": map[string]any{
				"items": map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{
					"id": map[string]any{"type": "string"}, "title": map[string]any{"type": "string"},
				}}},
				"nextCursor": map[string]any{"type": "string"},
			}},
			Example: map[string]any{"workspace": "octocat", "filters": map[string]any{"labels": []string{"bug"}}},
		})
	}
	return r
}

func BenchmarkCatalogRead655(b *testing.B) {
	s := New(benchmarkRegistry(), nil)
	b.ReportAllocs()
	for b.Loop() {
		_ = s.ReadOnly()
	}
}

func BenchmarkDiscover655(b *testing.B) {
	s := New(benchmarkRegistry(), nil)
	tracer := tooltrace.New()
	b.Cleanup(func() { _ = tracer.Close() })
	r, err := core.New(core.Options{
		ResolveIdentity: func(context.Context) (core.Identity, error) { return core.Identity{}, nil },
		ReadSnapshot: func(ctx context.Context, _ core.Identity, _ string, use func(context.Context, core.Snapshot) error) error {
			return use(ctx, core.Snapshot{PreparedCatalog: s.ReadOnly(), Mode: policy.ScopeBypass, Routing: routing.Options{Local: true}, MaxTools: 6})
		},
		Credentials: func(context.Context, core.Identity, registry.Server) (core.Credentials, error) {
			return core.Credentials{}, nil
		},
		Audit: func(context.Context, core.Event) {}, Tracer: tracer,
	})
	if err != nil {
		b.Fatal(err)
	}
	req := core.DiscoverRequest{Intent: "search GitHub pull requests by label", Context: "repository octocat/hello-world"}
	b.ReportAllocs()
	for b.Loop() {
		result, err := r.Discover(b.Context(), req)
		if err != nil || len(result.Tools) == 0 || result.Eligible != 655 {
			b.Fatalf("discovery returned %d selections from %d candidates: %v", len(result.Tools), result.Eligible, err)
		}
	}
}

func BenchmarkValidateInputSchema655(b *testing.B) {
	r := benchmarkRegistry()
	tool := r.Tools[0]
	s := New(r, nil).ReadOnly()
	if _, err := s.InputValidator(tool.ID); err != nil {
		b.Fatal(err)
	}
	args := map[string]any{"workspace": "octocat", "filters": map[string]any{"labels": []any{"bug"}}}
	b.ReportAllocs()
	for b.Loop() {
		validate, err := s.InputValidator(tool.ID)
		if err != nil {
			b.Fatal(err)
		}
		if err := validate(args); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPolicyDecision(b *testing.B) {
	in := policy.Input{Available: true, ScopeMode: policy.ScopeBypass, ServiceID: "github", ToolID: "github.list_issue", ReadOnly: true}
	rules := []policy.Rule{{ID: "deny-writes", Enabled: true, Effect: policy.EffectDeny, RepoKey: "*", ServiceID: "github", Access: "rw"}}
	b.ReportAllocs()
	for b.Loop() {
		if got := policy.EvaluateWithoutTrace(in, rules); got.Effect != policy.EffectAllow {
			b.Fatal(got)
		}
	}
}
