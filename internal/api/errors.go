package api

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/httpfault"
)

type appError struct {
	status  int
	code    string
	message string
	cause   error
	// retryAfter is surfaced as the Retry-After header and retry_after_seconds.
	retryAfter time.Duration
}

func (e *appError) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %v", e.message, e.cause)
	}
	return e.message
}
func (e *appError) Unwrap() error { return e.cause }
func problem(status int, message string, cause error) error {
	return &appError{status: status, message: message, cause: cause}
}
func invalid(message string) error { return problem(http.StatusBadRequest, message, nil) }

func httpError(err error) *appError {
	if app, ok := errors.AsType[*appError](err); ok {
		return app
	}
	classified, ok := errors.AsType[*fault.Error](err)
	if !ok {
		classified = domainFault(err)
		if classified == nil {
			return nil
		}
	}
	return &appError{status: httpfault.Status(classified.Kind), code: classified.Code, message: classified.Message, cause: classified.Cause, retryAfter: classified.RetryAfter}
}

// retryAfterSeconds rounds up: waiting less than the provider asked is useless.
func (e *appError) retryAfterSeconds() int {
	return int(math.Ceil(e.retryAfter.Seconds()))
}

// payload is the machine-readable error body shared by HTTP responses and MCP
// tool results: callers branch on code and retry_after_seconds, not on text.
func (e *appError) payload(message string) map[string]any {
	out := map[string]any{"error": message}
	if e.code != "" {
		out["code"] = e.code
	}
	if e.retryAfter > 0 {
		out["retry_after_seconds"] = e.retryAfterSeconds()
	}
	return out
}

// failWithDetail writes an error response preserving err's HTTP status,
// machine-readable code, and Retry-After header while overriding the message
// and attaching redacted diagnostic details.
func failWithDetail(w http.ResponseWriter, message, detail string, err error) {
	failWithMessage(w, message, detail, "", err)
}

// failWithCode is failWithDetail with err's machine-readable code replaced,
// for responses whose code reports the outcome of the request rather than the
// cause of the failure.
func failWithCode(w http.ResponseWriter, message, detail, code string, err error) {
	failWithMessage(w, message, detail, code, err)
}

func fail(w http.ResponseWriter, err error) {
	failWithMessage(w, "", "", "", err)
}

// errorCode is err's machine-readable code, or fallback when it has none.
func errorCode(err error, fallback string) string {
	if app := httpError(err); app != nil && app.code != "" {
		return app.code
	}
	return fallback
}

func failWithMessage(w http.ResponseWriter, message, detail, code string, err error) {
	if app := httpError(err); app != nil {
		if app.cause != nil {
			if fe, ok := errors.AsType[*fault.Error](err); ok && fe.Kind == fault.Upstream {
				slog.Warn("upstream operation failed", "status", app.status, "code", app.code)
			} else {
				slog.Warn("gateway operation failed", "status", app.status, "error", err)
			}
		}
		msg := app.message
		if message != "" {
			msg = message
		}
		if app.retryAfter > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(app.retryAfterSeconds()))
		}
		body := apitypes.Error{Error: msg, Detail: detail, Code: app.code}
		if code != "" {
			body.Code = code
		}
		if app.retryAfter > 0 {
			body.RetryAfterSeconds = app.retryAfterSeconds()
		}
		respond(w, app.status, body)
		return
	}
	slog.Error("gateway operation failed", "error", err)
	msg := "操作失败，请查看后端日志"
	if message != "" {
		msg = message
	}
	respond(w, 500, apitypes.Error{Error: msg, Detail: detail, Code: code})
}
