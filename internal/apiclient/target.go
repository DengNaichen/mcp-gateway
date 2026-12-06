package apiclient

import (
	"slices"
	"strings"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

// UpstreamTargetChanged reports whether saving next over current changes the
// server's upstream target, which makes the gateway clear the server's saved
// credentials and OAuth session (see apitypes.SavedServer). It compares the
// kind, the transport as written ("" and "http" differ), and the fields that
// transport uses: the endpoint of HTTP and remote MCP sources, the command,
// args and work_dir of stdio sources, and the command pin of CLI sources.
// Clients use it to warn before a write; the gateway decides.
func UpstreamTargetChanged(current, next apitypes.Server) bool {
	if current.Kind != next.Kind || current.Transport != next.Transport {
		return true
	}
	switch {
	case current.Kind == "cli":
		return current.Command != next.Command || !strings.EqualFold(current.CommandSHA256, next.CommandSHA256) && next.CommandSHA256 != ""
	case current.Kind == "mcp" && current.Transport == "stdio":
		return current.Command != next.Command || current.WorkDir != next.WorkDir || !slices.Equal(current.Args, next.Args)
	default:
		return current.Endpoint != next.Endpoint
	}
}
