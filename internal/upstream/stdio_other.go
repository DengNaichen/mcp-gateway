//go:build !windows

package upstream

import (
	"os/exec"

	"gatewaylab/internal/procutil"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func stdioTransport(cmd *exec.Cmd) mcp.Transport {
	procutil.ConfigureProcess(cmd)
	return &mcp.CommandTransport{Command: cmd}
}
