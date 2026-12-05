package gateway

import (
	"context"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/upstream"
)

func (g *Gateway) startPeriodicToolSync() func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				g.syncScheduledTools(ctx)
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

func (g *Gateway) syncScheduledTools(ctx context.Context) {
	ctx = upstream.WithoutInteractiveOAuth(ctx)
	for _, server := range g.registry.Servers() {
		if ctx.Err() != nil {
			return
		}
		if server.Kind != "mcp" || server.Demo || !server.Enabled || !server.AutoSync {
			continue
		}
		syncCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		// ImportMCP stores the connection result for the service readiness banner.
		_, _ = g.ImportMCP(syncCtx, server.ID)
		cancel()
	}
}
