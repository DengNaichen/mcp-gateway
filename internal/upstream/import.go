package upstream

import (
	"context"

	"github.com/DengNaichen/mcp-gateway/core/ingest"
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
			tools, err := ingest.ListMCPTools(ctx, h.Session, id)
			if err != nil && h.ForgetClosed != nil {
				h.ForgetClosed(err)
			}
			return tools, err
		})
		if err != nil {
			return nil, failure("读取下游 tools/list 失败", err)
		}
		return tools, nil
	})
}
