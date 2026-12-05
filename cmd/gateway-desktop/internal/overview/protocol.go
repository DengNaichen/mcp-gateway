package overview

import (
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func serverProtocolLabel(s apitypes.Server) string {
	if s.Kind == "http" {
		return "HTTP API"
	}
	if s.Transport == "stdio" {
		return "MCP · stdio"
	}
	return "MCP · HTTP"
}
