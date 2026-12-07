package api

import (
	"errors"

	"github.com/DengNaichen/mcp-gateway/core/modelclient"

	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/routing"
	"github.com/DengNaichen/mcp-gateway/internal/maintenance"
	"github.com/DengNaichen/mcp-gateway/internal/maintenance/sandbox"
	"github.com/DengNaichen/mcp-gateway/internal/model"
	"github.com/DengNaichen/mcp-gateway/internal/openapi"
	"github.com/DengNaichen/mcp-gateway/internal/remote"
	"github.com/DengNaichen/mcp-gateway/internal/scope"
	"github.com/DengNaichen/mcp-gateway/internal/secrets"
	"github.com/DengNaichen/mcp-gateway/internal/upstream"
)

var maintenanceFaultKinds = map[error]fault.Kind{
	maintenance.ErrInvalid:      fault.Invalid,
	maintenance.ErrNotFound:     fault.NotFound,
	maintenance.ErrConflict:     fault.Conflict,
	maintenance.ErrUnavailable:  fault.Unavailable,
	maintenance.ErrUnauthorized: fault.Unauthorized,
	maintenance.ErrForbidden:    fault.Forbidden,
}

// domainFault adapts errors from packages whose dependency allowlists exclude
// fault, as well as upstream's compatibility errors. Match types in precedence
// order so a wrapped error keeps the same response classification.
func domainFault(err error) *fault.Error {
	if e, ok := errors.AsType[*modelclient.Error](err); ok {
		kind := fault.Invalid
		switch {
		case errors.Is(e, model.ErrNotFound):
			kind = fault.NotFound
		case errors.Is(e, modelclient.ErrRateLimited):
			kind = fault.RateLimited
		case errors.Is(e, modelclient.ErrTimeout):
			kind = fault.Timeout
		case errors.Is(e, modelclient.ErrUpstream):
			kind = fault.Upstream
		}
		return &fault.Error{Kind: kind, Code: e.Code, Message: e.Message, Cause: e.Cause, RetryAfter: e.RetryAfter}
	}
	if e, ok := errors.AsType[*scope.Error](err); ok {
		kind := fault.Invalid
		switch {
		case errors.Is(e, scope.ErrForbidden):
			kind = fault.Forbidden
		case errors.Is(e, scope.ErrConflict):
			kind = fault.Conflict
		}
		return &fault.Error{Kind: kind, Code: e.Code, Message: e.Message, Cause: e.Cause}
	}
	if e, ok := errors.AsType[*routing.Error](err); ok {
		kind := fault.Upstream
		if errors.Is(e, routing.ErrInvalid) {
			kind = fault.Invalid
		}
		return &fault.Error{Kind: kind, Message: e.Message, Cause: e.Cause}
	}
	if e, ok := errors.AsType[*upstream.Error](err); ok {
		kind := fault.Upstream
		if errors.Is(e, remote.ErrInvalid) {
			kind = fault.Invalid
		}
		return &fault.Error{Kind: kind, Message: e.Message, Cause: e.Cause}
	}
	if e, ok := errors.AsType[*maintenance.Error](err); ok {
		kind, known := maintenanceFaultKinds[e.Kind]
		if !known {
			kind = fault.Internal
		}
		return &fault.Error{Kind: kind, Message: e.Message, Cause: e.Cause}
	}
	if e, ok := errors.AsType[*secrets.Error](err); ok {
		return &fault.Error{Kind: fault.Unavailable, Message: e.Message}
	}
	if e, ok := errors.AsType[*registry.ValidationError](err); ok {
		return &fault.Error{Kind: fault.Invalid, Message: e.Message, Cause: e.Cause}
	}
	if e, ok := errors.AsType[*openapi.ValidationError](err); ok {
		return &fault.Error{Kind: fault.Invalid, Message: e.Message}
	}
	if e, ok := errors.AsType[*sandbox.ValidationError](err); ok {
		return &fault.Error{Kind: fault.Invalid, Message: e.Message}
	}
	return nil
}
