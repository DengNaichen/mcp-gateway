//go:build !windows

package upstream

import (
	"os/exec"

	"github.com/DengNaichen/mcp-gateway/internal/procutil"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func stdioTransport(cmd *exec.Cmd) mcp.Transport {
	procutil.ConfigureProcess(cmd)
	return &mcp.CommandTransport{Command: cmd}
}
