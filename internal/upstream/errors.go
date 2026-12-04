package upstream

import (
	"errors"
	"fmt"

	"gatewaylab/internal/fault"
)

var ErrInvalid = errors.New("invalid upstream definition")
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

// invalid keeps request mapping errors in the gateway's generic audit category.
func invalid(message string) error { return &Error{Kind: ErrInvalid, Message: message} }

func invalidImport(message string) error {
	return &fault.Error{Kind: fault.Invalid, Message: message, Sentinel: ErrInvalid}
}

func failure(message string, cause error) error {
	if _, ok := errors.AsType[*fault.Error](cause); ok {
		return &Error{Kind: ErrUpstream, Message: message, Cause: cause}
	}
	kind := fault.Upstream
	if errors.Is(cause, ErrInvalid) {
		kind = fault.Invalid
	}
	return &fault.Error{Kind: kind, Message: message, Cause: cause, Sentinel: ErrUpstream}
}
