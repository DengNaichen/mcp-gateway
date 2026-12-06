package apiclient

import (
	"context"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

// CLIExec sends a scoped CLI invocation. signScope, when supplied, receives
// the exact JSON bytes that will be sent to the gateway.
func (c *Client) CLIExec(ctx context.Context, in apitypes.CLIExecRequest, signScope func([]byte) (string, error)) (apitypes.InvokeResult, error) {
	return c.direct().invokeResult(ctx, "/cli/exec", in, callOptions{signScope: signScope})
}
