package apiclient

import (
	"context"
	"net/http"

	"gatewaylab/internal/apitypes"
)

// CLIExec sends a scoped CLI invocation. signScope, when supplied, receives
// the exact JSON bytes that will be sent to the gateway.
func (c *Client) CLIExec(ctx context.Context, in apitypes.CLIExecRequest, signScope func([]byte) (string, error)) (apitypes.InvokeResult, error) {
	var out apitypes.InvokeResult
	err := c.direct().doJSONWithScope(ctx, http.MethodPost, "/cli/exec", in, &out, signScope)
	return out, err
}
