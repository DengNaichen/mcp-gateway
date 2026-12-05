package upstream

import (
	"errors"
	"fmt"

	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/internal/remote"
)

var ErrUpstream = errors.New("upstream failure")

// Error preserves the classification used for HTTP mapping validation and
// lets an existing fault in an import failure's cause keep its precedence.
type Error struct {
	Kind    error
	Message string
	Cause   error
}

func (e *Error) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}
	return e.Message
}
func (e *Error) Unwrap() error        { return e.Cause }
func (e *Error) Is(target error) bool { return target == e.Kind }

func invalidImport(message string) error {
	return &fault.Error{Kind: fault.Invalid, Message: message, Sentinel: remote.ErrInvalid}
}

func failure(message string, cause error) error {
	if _, ok := errors.AsType[*fault.Error](cause); ok {
		return &Error{Kind: ErrUpstream, Message: message, Cause: cause}
	}
	kind := fault.Upstream
	if errors.Is(cause, remote.ErrInvalid) {
		kind = fault.Invalid
	}
	return &fault.Error{Kind: kind, Message: message, Cause: cause, Sentinel: ErrUpstream}
}
