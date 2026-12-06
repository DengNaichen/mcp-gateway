package upstream

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/remote"
)

// ImportTools reads and validates definitions. Enabling and persisting them is
// the caller's responsibility; freshly imported definitions remain disabled.
func (u *Service) ImportTools(ctx context.Context, server Server) ([]Tool, error) {
	id := server.ID
	ctx, interactive, err := u.bindOAuth(ctx, server)
	if err != nil {
		return nil, failure("连接 MCP 服务失败", err)
	}
	return remote.Read(ctx, id, interactive, func(ctx context.Context) ([]Tool, error) {
		h, err := remote.OpenMCP(ctx, interactive, func(ctx context.Context) (remote.SessionHandle, error) {
			return u.openSession(ctx, server, u.serverLookup(server))
		})
		if err != nil {
			return nil, failure("连接 MCP 服务失败", err)
		}
		defer h.Release()
		tools, err := remote.ReadMCP(ctx, func(ctx context.Context) ([]Tool, error) {
			imported := []Tool{}
			for t, err := range h.Session.Tools(ctx, nil) {
				if err != nil {
					h.ForgetClosed(err)
					return nil, err
				}
				b, err := json.Marshal(t.InputSchema)
				if err != nil {
					return nil, fmt.Errorf("encode imported schema: %w", err)
				}
				var schema map[string]any
				if err := json.Unmarshal(b, &schema); err != nil {
					return nil, failure("下游工具的 inputSchema 无效", err)
				}
				if _, err := registry.CompileSchema(schema); err != nil {
					return nil, failure("下游工具 schema 无法编译", err)
				}
				tool := Tool{ID: id + "." + t.Name, ServerID: id, Name: t.Name, Description: t.Description, InputSchema: schema, Tags: []string{}}
				if t.Annotations != nil {
					tool.ReadOnly = t.Annotations.ReadOnlyHint
				}
				if !registry.ValidID(tool.ID) {
					return nil, invalidImport("下游工具名称组合后不是有效工具 ID")
				}
				imported = append(imported, tool)
			}
			return imported, nil
		})
		if err != nil {
			return nil, failure("读取下游 tools/list 失败", err)
		}
		return tools, nil
	})
}
