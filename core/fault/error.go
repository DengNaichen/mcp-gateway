package fault

import (
	"fmt"
	"strings"
	"time"
)

type Kind uint8

const (
	Invalid Kind = iota
	NotFound
	Forbidden
	Conflict
	Upstream
	Internal
	Unauthorized
	RateLimited
	TooLarge
	Timeout
	Unavailable
	Unprocessable
)

type Error struct {
	// PublicMessage contains host-approved diagnostics suitable for the MCP client.
	PublicMessage string
	Kind          Kind
	Code, Message string
	Cause         error
	RetryAfter    time.Duration
	// Sentinel is an optional comparable error matched by errors.Is.
	// Cause remains the error returned by Unwrap.
	Sentinel error
}

func (e *Error) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}
	return e.Message
}
func (e *Error) Unwrap() error { return e.Cause }
func (e *Error) Is(target error) bool {
	return e.Sentinel != nil && target == e.Sentinel
}

func New(kind Kind, message string, cause error) error {
	return &Error{Kind: kind, Message: message, Cause: cause}
}

// NewDetailed constructs an Error with an optional machine-readable code and retry delay.
func NewDetailed(kind Kind, code, message string, retryAfter time.Duration, cause error) error {
	return &Error{Kind: kind, Code: code, Message: message, RetryAfter: retryAfter, Cause: cause}
}

// WithCode attaches a machine-readable code to err, cloning *Error values instead of mutating in place.
func WithCode(err error, code string) error {
	if err == nil {
		return nil
	}
	if fe, ok := err.(*Error); ok {
		copyErr := *fe
		copyErr.Code = code
		return &copyErr
	}
	return &Error{Kind: Internal, Code: code, Message: err.Error(), Cause: err}
}

// WithRetryAfter attaches a retry delay to err, cloning *Error values instead of mutating in place.
func WithRetryAfter(err error, retryAfter time.Duration) error {
	if err == nil {
		return nil
	}
	if fe, ok := err.(*Error); ok {
		copyErr := *fe
		copyErr.RetryAfter = retryAfter
		return &copyErr
	}
	return &Error{Kind: RateLimited, Message: err.Error(), RetryAfter: retryAfter, Cause: err}
}

// RecoveryMessage returns only protocol-defined public text, even when an
// embedding host supplies its own fault with one of these codes.
func (e *Error) RecoveryMessage() string {
	var msg string
	switch e.Code {
	case "upstream_outcome_unknown":
		msg = "写操作可能已执行。请先用只读工具核实上游状态，确认前不要重复提交。"
	case "upstream_not_dispatched":
		msg = "工具请求尚未发送到上游。请检查上游连接和授权。"
	case "upstream_retries_exhausted":
		msg = "上游暂时不可达，网关已停止本次尝试。"
	case "upstream_rate_limited":
		msg = "上游要求稍后再试。"
	case "upstream_session_lost":
		msg = "上游会话已中断，请先恢复原会话状态。"
	default:
		return ""
	}
	const consumed = " 原审批已核销。"
	if strings.HasSuffix(e.Message, consumed) {
		msg += consumed
	}
	return msg
}

func NewRecovery(kind Kind, code string, after time.Duration) *Error {
	e := &Error{Kind: kind, Code: code, RetryAfter: after}
	e.Message = e.RecoveryMessage()
	return e
}
