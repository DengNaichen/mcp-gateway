package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/approval"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/upstream"
)

func (g *Gateway) ImportMCP(ctx context.Context, id string) (int, error) {
	r := g.registry.Snapshot()
	i := slices.IndexFunc(r.Servers, func(s registry.Server) bool { return s.ID == id })
	if i < 0 {
		return 0, ServerNotFound()
	}
	switch r.Servers[i].Kind {
	case "mcp":
	case "http", "cli":
		return 0, invalid("仅 MCP 服务支持工具同步")
	default:
		return 0, invalid("未知服务协议")
	}
	s := r.Servers[i]
	fingerprint, err := upstream.Fingerprint(s, g.serverLookup(s))
	if err != nil {
		return 0, err
	}
	count, err := g.importMCP(ctx, s)
	check := mcpSourceCheck(count)
	if err != nil {
		check.Status, check.Message, check.Detail = "error", "Tool sync failed", g.ErrorDetail(err)
	}
	check.CheckedAt = time.Now()
	if saveErr := g.saveCheck("source:"+id, fingerprint, check); saveErr != nil {
		return count, errors.Join(err, saveErr)
	}
	return count, err
}

func (g *Gateway) importMCP(ctx context.Context, s registry.Server) (int, error) {
	id := s.ID
	timeout := 30 * time.Second
	if s.OAuth {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	imported, err := g.upstream.ImportTools(ctx, s)
	if err != nil {
		return 0, err
	}
	// Commit all imported definitions atomically. New and changed definitions
	// remain disabled until their local owner explicitly enables them again.
	g.publicationConfigMu.Lock()
	defer g.publicationConfigMu.Unlock()
	err = g.registry.UpdateWithCommit(func(current registry.Registry) (registry.Registry, error) {
		i := slices.IndexFunc(current.Servers, func(candidate registry.Server) bool { return candidate.ID == id })
		if i < 0 || approval.TargetFingerprint(current.Servers[i], resolveCommand) != approval.TargetFingerprint(s, resolveCommand) ||
			current.Servers[i].OAuth != s.OAuth || !maps.Equal(current.Servers[i].Headers, s.Headers) || !maps.Equal(current.Servers[i].Env, s.Env) {
			return registry.Registry{}, invalid("服务连接已变更，请重新同步")
		}

		updated := registry.Registry{Servers: current.Servers, Tools: slices.Clone(current.Tools)}
		for i, t := range updated.Tools {
			if t.ServerID == id && !slices.ContainsFunc(imported, func(found registry.Tool) bool { return found.ID == t.ID }) {
				updated.Tools[i].Enabled = false
			}
		}
		for _, t := range imported {
			t.Defaults = &registry.ToolDefaults{Description: t.Description, ReadOnly: t.ReadOnly}
			i := slices.IndexFunc(updated.Tools, func(old registry.Tool) bool { return old.ID == t.ID })
			if i >= 0 {
				old := updated.Tools[i]
				a, err := json.Marshal(old.InputSchema)
				if err != nil {
					return registry.Registry{}, fmt.Errorf("encode existing schema: %w", err)
				}
				b, err := json.Marshal(t.InputSchema)
				if err != nil {
					return registry.Registry{}, fmt.Errorf("encode updated schema: %w", err)
				}
				previous := registry.ToolDefaults{Description: old.Description, ReadOnly: old.ReadOnly}
				if old.Defaults != nil {
					previous = *old.Defaults
					if old.Description != previous.Description {
						t.Description = old.Description
					}
					if old.ReadOnly != previous.ReadOnly {
						t.ReadOnly = old.ReadOnly
					}
				}
				t.Enabled = old.Enabled && previous == *t.Defaults && bytes.Equal(a, b)
				t.Tags, t.Example = old.Tags, old.Example
				updated.Tools[i] = t
			} else {
				updated.Tools = append(updated.Tools, t)
			}
		}
		return updated, nil
	}, g.registryCommit("mcp_sync", id))
	if err != nil {
		return 0, err
	}
	return len(imported), nil
}
