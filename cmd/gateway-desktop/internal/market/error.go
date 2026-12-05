package market

import (
	"errors"

	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
)

func splitAPIError(err error) (string, string) {
	var apiErr *apiclient.APIError
	if errors.As(err, &apiErr) {
		return apiErr.Error(), apiErr.Detail
	}
	return err.Error(), ""
}
