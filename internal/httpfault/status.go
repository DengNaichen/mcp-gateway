package httpfault

import (
	"net/http"

	"github.com/DengNaichen/mcp-gateway/core/fault"
)

var faultHTTPStatus = map[fault.Kind]int{
	fault.Invalid:       http.StatusBadRequest,
	fault.NotFound:      http.StatusNotFound,
	fault.Forbidden:     http.StatusForbidden,
	fault.Conflict:      http.StatusConflict,
	fault.Upstream:      http.StatusBadGateway,
	fault.Internal:      http.StatusInternalServerError,
	fault.Unauthorized:  http.StatusUnauthorized,
	fault.RateLimited:   http.StatusTooManyRequests,
	fault.TooLarge:      http.StatusRequestEntityTooLarge,
	fault.Timeout:       http.StatusGatewayTimeout,
	fault.Unavailable:   http.StatusServiceUnavailable,
	fault.Unprocessable: http.StatusUnprocessableEntity,
}

func Status(kind fault.Kind) int {
	if status := faultHTTPStatus[kind]; status != 0 {
		return status
	}
	return http.StatusInternalServerError
}
