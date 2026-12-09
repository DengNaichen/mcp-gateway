package core

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/registry"

	"github.com/DengNaichen/mcp-gateway/core/catalog"
	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/request"
	"github.com/DengNaichen/mcp-gateway/internal/remote"
)

// RecordRejectedTool adds the activity event for a meta-tool call rejected at
// the transport boundary, before the gateway operation that would record it.
func (g *Runtime) RecordRejectedTool(ctx context.Context, name, title string, started time.Time, observed *request.EventScope, err error) {
	kind := "discover"
	if name == "discover_tools" && title != name {
		title = g.opts.DiscoverAuditTitle(title)
	}
	if name == "invoke_tool" {
		kind = "invoke"
	}
	id, _ := g.opts.ResolveIdentity(ctx)
	if observed != nil {
		id.Scope = *observed
	}
	ctx, span := g.opts.Tracer.Start(ctx, name, started, id.Trace)
	t := span.Finish("error", time.Now())
	detail := map[string]any{"scope": id.Scope, "trace": t}
	addAuditFailure(detail, err, "request", remote.AttemptFailure{})
	if kind == "discover" && g.opts.ErrorDetail != nil {
		detail["error"] = g.opts.ErrorDetail(err)
	}
	detail["phase"], detail["dispatched"] = "request", false
	if kind == "invoke" {
		detail["service_failure"] = false
	}
	if kind != "discover" && title != name {
		detail["tool_id"] = title
	}
	g.opts.Audit(ctx, Event{ID: newID(), TraceID: t.TraceID, Duration: time.Since(started), ErrorCode: auditFaultCode(err), Subject: id.Principal.Subject, Kind: kind, Status: "error", Title: title, Started: started, Detail: detail})
}

// Invocation errors may contain raw downstream payloads or schema values.
// The ledger only persists a stable error description.
func auditError(err error) string {
	if errors.Is(err, remote.ErrInvalid) {
		return "Tool call failed"
	}
	var fe *fault.Error
	if errors.As(err, &fe) {
		if fe.RecoveryMessage() != "" {
			return "Upstream tool call failed"
		}
		if fe.Code != "" {
			return fe.Code
		}
		switch fe.Kind {
		case fault.Invalid:
			return "Invalid tool arguments"
		case fault.NotFound:
			return "Tool not found"
		case fault.Upstream:
			return "Upstream tool call failed"
		}
	}
	var se interface{ AuditCode() string }
	if errors.As(err, &se) && se.AuditCode() != "" {
		return se.AuditCode()
	}
	return "Tool call failed"
}

// NewAuditRedactor resolves secret references before an audit receiver persists events.
func NewAuditRedactor(servers []registry.Server, lookup func(registry.Server) func(string) string, extra []string) AuditRedactor {
	return remote.NewAuditRedactor(servers, lookup, extra)
}

type AuditRedactor = remote.AuditRedactor

func auditFaultCode(err error) string {
	if e, ok := errors.AsType[*fault.Error](err); ok && e.Code != "" {
		return e.Code
	}
	if e, ok := errors.AsType[interface {
		error
		AuditCode() string
	}](err); ok {
		return e.AuditCode()
	}
	return ""
}

func addAuditFailure(detail map[string]any, err error, phase string, attempt remote.AttemptFailure) {
	detail["error"] = auditError(err)
	detail["error_class"] = auditClass(err, phase, attempt)
	if attempt.Status != nil {
		detail["upstream_status"] = *attempt.Status
		detail["upstream_status_protocol"] = attempt.StatusProtocol
	}
	if d, ok := errors.AsType[*catalog.ArgumentDiagnostic](err); ok && len(d.Violations()) != 0 {
		detail["validation"] = d.Violations()
	}
}

func auditClass(err error, phase string, attempt remote.AttemptFailure) string {
	code := auditFaultCode(err)
	switch {
	case code == "policy_denied":
		return "policy"
	case strings.HasPrefix(code, "approval_"):
		return "approval"
	case code == "credential_missing", code == "cli_credential_missing", strings.HasPrefix(code, "oauth_"),
		code == "scope_required", code == "scope_invalid", code == "tool_auth_failed":
		return "auth"
	case code == "tool_permission_denied":
		return "permission"
	case code == "tool_missing":
		return "tool_missing"
	case code == "tool_execution_error":
		return "upstream_execution"
	case errors.Is(err, remote.ErrInvalid):
		return "gateway_internal"
	}
	if attempt.Status != nil {
		status := *attempt.Status
		if attempt.StatusProtocol == "mcp" {
			switch status {
			case -32601:
				return "tool_missing"
			case -32602:
				return "upstream_validation"
			default:
				return "upstream_execution"
			}
		}
		switch {
		case status == http.StatusUnauthorized:
			return "auth"
		case status == http.StatusForbidden:
			return "permission"
		case status == http.StatusNotFound:
			return "not_found"
		case status == http.StatusTooManyRequests:
			return "rate_limit"
		case status == http.StatusRequestTimeout || status == http.StatusGatewayTimeout:
			return "timeout"
		case status >= 500:
			return "upstream_5xx"
		case status >= 400:
			return "upstream_validation"
		}
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) ||
		strings.Contains(attempt.Reason, "timeout") || attempt.Reason == "cancelled" {
		return "timeout"
	}
	if attempt.Reason == "cooldown" {
		return "rate_limit"
	}
	if e, ok := errors.AsType[*fault.Error](err); ok {
		switch e.Kind {
		case fault.Unauthorized:
			return "auth"
		case fault.Forbidden:
			return "permission"
		case fault.NotFound:
			if phase == "policy" {
				return "tool_missing"
			}
			return "not_found"
		case fault.Invalid, fault.TooLarge:
			return "local_validation"
		case fault.Unprocessable:
			if phase == "dispatch" {
				return "upstream_execution"
			}
			return "local_validation"
		case fault.Timeout:
			return "timeout"
		case fault.RateLimited:
			return "rate_limit"
		case fault.Upstream:
			if attempt.Reason != "" && attempt.Reason != "non_retryable" {
				return "transport"
			}
			if phase == "dispatch" {
				return "upstream_execution"
			}
		}
	}
	return "gateway_internal"
}
