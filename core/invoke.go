package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/oauth2"

	"github.com/DengNaichen/mcp-gateway/core/approval"
	"github.com/DengNaichen/mcp-gateway/core/catalog"
	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/policy"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/request"
	"github.com/DengNaichen/mcp-gateway/internal/argbind"
	"github.com/DengNaichen/mcp-gateway/internal/remote"
)

const UpstreamCallSpan = "upstream.call"

func (g *Runtime) Invoke(ctx context.Context, req InvokeRequest) (result InvokeResult, retErr error) {
	started := time.Now()
	callID := newID()
	id, identityErr := g.opts.ResolveIdentity(ctx)
	scopeEv := id.Scope
	phase := "request"
	plan := invocation{}
	audit := request.AuditMeta{RepoID: scopeEv.RepoID, Action: req.ToolID, SkillID: req.SkillID}
	if req.CLIServiceID != "" {
		audit.ServiceID, audit.Protocol = req.CLIServiceID, "cli"
	}
	serviceFailure := false
	var recovery *remote.Report
	ctx, span := g.opts.Tracer.Start(ctx, "invoke_tool", started, id.Trace)
	defer func() {
		status := "success"
		detail := map[string]any{"tool_id": req.ToolID, "fields": req.Fields, "scope": scopeEv}
		if audit.SkillID != "" {
			detail["skill_trust"] = "declared"
		}
		if result.Approval != nil {
			status = "pending"
			audit.ApprovalID = result.Approval.ApprovalID
		}
		var failure remote.AttemptFailure
		dispatched := recovery != nil && recovery.Dispatched()
		if recovery != nil {
			if n := len(recovery.Failures); n > 0 {
				failure = recovery.Failures[n-1]
			}

			detail["upstream"] = map[string]any{"attempts": recovery.Attempts, "retries": max(0, recovery.Attempts-1), "retry_wait_ms": recovery.Wait.Milliseconds(), "retry_outcome": recovery.Outcome, "reasons": recovery.Reasons()}
		}
		if retErr != nil {
			status = "error"
			addAuditFailure(detail, retErr, phase, failure)
			detail["service_failure"] = serviceFailure
		}
		detail["phase"], detail["dispatched"] = phase, dispatched
		if plan.tool.ID != "" {
			detail["read_only"] = plan.tool.ReadOnly
		}
		if plan.tool.Revision != "" {
			detail["revision"] = plan.tool.Revision
		}
		if identityErr == nil {
			if digest := g.argsDigests.digest(id, req.ToolID, req.Arguments, plan.server.RedactFields); digest != "" {
				detail["args_digest"] = digest
			}
		}
		snapshot := span.Finish(status, time.Now())
		detail["trace"] = snapshot
		result.ID = callID
		g.opts.Audit(ctx, Event{ID: callID, TraceID: snapshot.TraceID, ErrorCode: auditFaultCode(retErr), Duration: time.Since(started), ServiceFailure: serviceFailure, Subject: id.Principal.Subject, Kind: "invoke", Status: status, Title: req.ToolID, Started: started, Meta: audit, Detail: detail})
	}()

	if identityErr != nil {
		return result, identityErr
	}
	if req.SkillID != "" && !registry.ValidID(req.SkillID) {
		return result, fault.New(fault.Invalid, "Invalid skill ID", nil)
	}
	if req.Arguments == nil {
		req.Arguments = map[string]any{}
	}
	phase = "policy"
	err := g.opts.ReadSnapshot(ctx, id, req.SkillID, func(ctx context.Context, snapshot Snapshot) error {
		if err := snapshot.validateRules(); err != nil {
			return err
		}
		return g.prepare(ctx, id, snapshot, req, &audit, &plan)
	})
	serviceFailure = plan.serviceFailure
	if plan.lease != "" {
		defer func() {
			consumeErr := g.opts.Approvals.Consume(context.WithoutCancel(ctx), req.ApprovalID, plan.lease)
			if retErr == nil && consumeErr != nil {
				phase = "approval"
			}
			if fe, ok := errors.AsType[*fault.Error](retErr); ok && consumeErr == nil && (fe.Code == "upstream_outcome_unknown" || fe.Code == "upstream_not_dispatched") {
				copyErr := *fe
				copyErr.Message += " 原审批已核销。"
				retErr = &copyErr
			}
			retErr = errors.Join(retErr, consumeErr)
		}()
	}
	if err != nil {
		if strings.HasPrefix(auditFaultCode(err), "approval_") {
			phase = "approval"
		}
		return result, err
	}
	if plan.refusal != nil || plan.result.Approval != nil {
		if plan.result.Approval != nil {
			phase = "approval"
		}
		return plan.result, plan.refusal
	}
	if plan.tool.ID == "" {
		return result, fault.New(fault.Internal, "Snapshot provider did not select a tool", nil)
	}
	srv, tool := plan.server, plan.tool
	req.Arguments = plan.arguments
	phase = "validation"
	if srv.Kind == "cli" {
		if g.opts.Managed == nil {
			return result, missingManaged()
		}
		if err := g.opts.Managed.ValidateCLI(registry.CloneServer(srv), registry.CloneTool(tool), req.Arguments); err != nil {
			return result, err
		}
	} else if err := validateInvokeArguments(plan.catalog, tool, req); err != nil {
		var e *fault.Error
		serviceFailure = errors.As(err, &e) && e.Kind == fault.Internal
		return result, err
	}
	var mcpGeneration remote.MCPGeneration
	if srv.Kind == "mcp" && srv.Transport != "stdio" {
		mcpGeneration = g.mcpPool.Generation(srv.ID)
	}
	phase = "credentials"
	credentials, err := g.opts.Credentials(ctx, id, registry.CloneServer(srv))
	if err != nil {
		return result, err
	}
	if req.ApprovalID == "" && plan.decision.Effect == policy.EffectApprove {
		phase = "approval"
		redacted, err := credentials.redact(req.Arguments, srv)
		if err != nil {
			return result, err
		}
		prompt, err := g.opts.Approvals.Request(ctx, approval.Request{
			Subject:          id.Principal.Subject,
			Agent:            scopeEv.Agent,
			RequesterSession: id.Session,
			RepoID:           scopeEv.RepoID,
			RepoName:         scopeEv.RepoName,
			Protocol:         srv.Kind,
			ServiceID:        srv.ID,
			Action:           tool.ID,
			ReadOnly:         tool.ReadOnly,
			RuleID:           plan.decision.RuleID,
			Reason:           plan.decision.Reason,
			Binding:          plan.hash,
			Arguments:        redacted,
		})
		if err != nil {
			return result, err
		}
		return InvokeResult{ToolID: tool.ID, Protocol: srv.Kind, Status: prompt.Status, Approval: &prompt.Challenge}, nil
	}
	if err := checkInvokeEnvironment(srv, tool, credentials); err != nil {
		return result, err
	}
	phase = "setup"
	deadline := time.Now().Add(g.opts.UpstreamTimeout)
	if !plan.leaseDeadline.IsZero() && plan.leaseDeadline.Before(deadline) {
		deadline = plan.leaseDeadline
	}
	ctx, cancel := context.WithDeadline(ctx, deadline)
	scope := "principal:" + id.Principal.Subject
	if credentials.RateLimitKey != "" {
		scope = "quota:" + credentials.RateLimitKey
	}
	ctx, recovery = g.budgets.Observe(ctx, g.opts.UpstreamRetry, scope)
	defer cancel()
	if ctx.Err() != nil {
		recovery.Outcome = "budget_exceeded"
		return result, fault.NewRecovery(fault.Timeout, "upstream_not_dispatched", 0)
	}
	callCtx, upspan := trace.SpanFromContext(ctx).TracerProvider().Tracer("mcp-gateway/upstream").Start(ctx, UpstreamCallSpan, trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(attribute.String("gateway.service", srv.ID), attribute.String("gateway.protocol", srv.Kind), attribute.String("gen_ai.tool.name", tool.ID)))
	data, err := g.call(callCtx, id, srv, tool, req.Arguments, credentials, mcpGeneration)
	if err != nil {
		upspan.SetStatus(codes.Error, "")
	}
	dispatched := recovery.Dispatched()
	if dispatched {
		phase = "dispatch"
	} else if code := auditFaultCode(err); code == "credential_missing" || code == "cli_credential_missing" {
		phase = "credentials"
	} else if n := len(recovery.Failures); n > 0 {
		switch failure := recovery.Failures[n-1]; failure.Phase {
		case "handshake", "cooldown":
			phase = failure.Phase
		}
	}
	if recovery.Attempts == 0 && dispatched {
		recovery.Attempts = 1
		if err != nil && recovery.Outcome == "none" {
			recovery.Outcome = "non_retryable"
		}
	}
	upspan.SetAttributes(attribute.Bool("gateway.dispatched", dispatched), attribute.String("gateway.phase", phase), attribute.Int("gateway.attempts", recovery.Attempts), attribute.Int("gateway.retries", max(0, recovery.Attempts-1)), attribute.Int64("gateway.retry_wait_ms", recovery.Wait.Milliseconds()), attribute.String("gateway.retry_outcome", recovery.Outcome))
	for _, failure := range recovery.Failures {
		upspan.AddEvent("upstream.retry", trace.WithAttributes(attribute.Int("gateway.attempt", failure.Attempt), attribute.String("gateway.phase", failure.Phase), attribute.String("gateway.reason", failure.Reason)))
	}
	upspan.End()
	if err != nil {
		if fe, ok := errors.AsType[*fault.Error](err); ok {
			if fe.Code == "tool_execution_error" || fe.Code == "tool_rejected" || fe.Code == "tool_missing" {
				err = redactUpstreamFault(fe, credentials, srv)
			}
			serviceFailure = isServiceFailure(fe, phase)
			return result, err
		}
		serviceFailure = true
		return result, fault.New(fault.Upstream, "下游工具调用失败", err)
	}
	phase = "response"
	data, err = credentials.redact(data, srv)
	if err != nil {
		return result, err
	}
	if len(req.Fields) > 0 {
		data = remote.Project(data, req.Fields)
	}
	phase = "dispatch"
	return InvokeResult{ID: callID, ToolID: tool.ID, Protocol: srv.Kind, Data: data, DurationMS: time.Since(started).Milliseconds()}, nil
}

type invocation struct {
	refusal        error
	catalog        *catalog.Snapshot
	tool           registry.Tool
	server         registry.Server
	decision       policy.Decision
	hash, lease    string
	leaseDeadline  time.Time
	result         InvokeResult
	arguments      map[string]any
	serviceFailure bool
}

func (g *Runtime) prepare(ctx context.Context, id Identity, snapshot Snapshot, req InvokeRequest, audit *request.AuditMeta, plan *invocation) error {
	scopeEv := id.Scope
	tool, ok := snapshot.tool(req.ToolID)
	if !ok {
		return fault.New(fault.NotFound, "工具不存在", nil)
	}
	trace.SpanFromContext(ctx).SetAttributes(attribute.String("gateway.tool_id", tool.ID))
	srv, serverExists := snapshot.server(tool.ServerID)
	if req.CLIServiceID != "" && (!serverExists || tool.ServerID != req.CLIServiceID || srv.Kind != "cli") {
		return fault.WithCode(fault.New(fault.NotFound, "No matching controlled CLI service", nil), "cli_service_not_found")
	}
	plan.tool = tool
	audit.ServiceID = tool.ServerID
	if serverExists {
		audit.Protocol = srv.Kind
	}
	tool.Enabled = tool.Enabled && serverExists && srv.Enabled
	d := snapshot.AuthorizeWithoutTrace(id, tool, req.SkillID)
	audit.Decision, audit.RuleID = d.Effect, d.RuleID
	if !serverExists || (req.ApprovalID == "" && d.Effect == policy.EffectDeny) {
		return denied()
	}
	switch srv.Kind {
	case "cli", "mcp", "http":
	default:
		plan.serviceFailure = true
		return fault.WithCode(fault.New(fault.Invalid, "Unknown service protocol", nil), "service_kind_invalid")
	}
	var hash string
	var err error
	if req.ApprovalID != "" || d.Effect == policy.EffectApprove {
		if g.opts.Approvals == nil {
			return fault.WithCode(fault.New(fault.Forbidden, "Approval backend is unavailable", nil), "approval_unavailable")
		}
		req.Arguments = maps.Clone(req.Arguments)
		maps.DeleteFunc(req.Arguments, func(k string, _ any) bool { return argbind.IsReservedContextField(k) })
		var resolve func(string, string) string
		if g.opts.Managed != nil {
			resolve = g.opts.Managed.ResolveCommand
		}
		target := approval.TargetFingerprint(srv, resolve)
		hash, err = approval.Hash(approval.Binding{
			Subject:      id.Principal.Subject,
			Agent:        scopeEv.Agent,
			RepoID:       scopeEv.RepoID,
			GitCommonDir: scopeEv.GitCommonDir,
			Root:         scopeEv.Root,
			Protocol:     srv.Kind,
			SkillID:      req.SkillID,
			Arguments:    req.Arguments,
		}, tool, target)
		if err != nil {
			return err
		}
	}
	plan.tool, plan.server, plan.arguments, plan.decision, plan.hash = tool, srv, req.Arguments, d, hash
	plan.catalog = snapshot.PreparedCatalog
	if req.ApprovalID != "" {
		return g.retry(ctx, req.ApprovalID, plan, audit)
	}
	return nil
}

func denied() error {
	return fault.WithCode(fault.New(fault.Forbidden, "工具已禁用或没有调用权限", nil), "policy_denied")
}
func missingManaged() error {
	return fault.New(fault.Unavailable, "Service requires a host-managed executor", nil)
}

func redactUpstreamFault(fe *fault.Error, credentials Credentials, srv registry.Server) error {
	copyErr := *fe
	if redacted, err := credentials.redact(copyErr.Message, srv); err == nil {
		if text, ok := redacted.(string); ok {
			copyErr.Message = text
			copyErr.PublicMessage = text
		}
	}
	return &copyErr
}

func isServiceFailure(fe *fault.Error, phase string) bool {
	if phase == "credentials" {
		return false
	}
	switch fe.Code {
	case "tool_execution_error", "tool_rejected", "tool_permission_denied":
		return false
	case "tool_auth_failed", "tool_missing":
		return true
	}
	return fe.Kind != fault.Invalid && fe.Kind != fault.Unprocessable
}

func (c Credentials) redact(data any, s registry.Server) (any, error) {
	// The SDK accepts JSON-encodable Go values. Normalize typed containers so
	// their fields receive the same treatment as decoded wire objects.
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("encode value for redaction: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	secrets := []string{c.BearerToken}
	if c.ExtraSecrets != nil {
		secrets = append(secrets, c.ExtraSecrets()...)
	}
	return remote.RedactResponse(value, s, c.Lookup, secrets...), nil
}

func usesManaged(s registry.Server, t registry.Tool, c Credentials) bool {
	return s.Kind == "cli" || s.Kind == "http" && t.Adapter != "" ||
		s.Kind == "mcp" && (s.Transport == "stdio" || s.OAuth && c.BearerToken == "" && s.Headers["Authorization"] == "")
}

func checkInvokeEnvironment(s registry.Server, t registry.Tool, c Credentials) error {
	if usesManaged(s, t, c) {
		// The host owns credential handling for managed tools. It reports
		// dispatch only once its executor has started.
		return nil
	}
	if c.BearerToken != "" {
		s.Headers = maps.Clone(s.Headers)
		maps.DeleteFunc(s.Headers, func(k, _ string) bool { return strings.EqualFold(k, "Authorization") })
	}
	return remote.CheckEnvironment(s, c.Lookup)
}

func (g *Runtime) call(ctx context.Context, id Identity, s registry.Server, t registry.Tool, args map[string]any, c Credentials, mcpGeneration remote.MCPGeneration) (any, error) {
	if usesManaged(s, t, c) {
		if g.opts.Managed == nil {
			return nil, missingManaged()
		}
		return g.opts.Managed.Call(ctx, id, registry.CloneServer(s), registry.CloneTool(t), c, args)
	}
	lookup := c.Lookup
	if lookup == nil {
		lookup = func(string) string { return "" }
	}
	if s.Kind == "mcp" && c.Transport == nil {
		connection := remote.MCPConnection{
			Base: g.opts.UpstreamTransport, Principal: id.Principal.Subject, Generation: mcpGeneration,
			Bearer: c.BearerToken, Implementation: g.opts.UpstreamImplementation,
		}
		return remote.InvokeMCP(ctx, s, t, args, false, func(ctx context.Context) (remote.SessionHandle, error) {
			return g.mcpPool.Open(ctx, s, lookup, connection)
		})
	}
	// A custom RoundTripper can resolve credentials internally. Its identity
	// and request behavior cannot be captured by the session fingerprint.
	transport := c.Transport
	if transport == nil {
		transport = g.opts.UpstreamTransport
	}
	if c.BearerToken != "" {
		s.Headers = maps.Clone(s.Headers)
		maps.DeleteFunc(s.Headers, func(k, _ string) bool { return strings.EqualFold(k, "Authorization") })
		transport = &oauth2.Transport{Base: transport, Source: oauth2.StaticTokenSource(&oauth2.Token{AccessToken: c.BearerToken})}
	}
	if s.Kind == "http" {
		return remote.CallHTTP(ctx, transport, s, t, args, lookup)
	}
	if err := remote.CheckEnvironment(s, lookup); err != nil {
		return nil, err
	}
	return remote.InvokeMCP(ctx, s, t, args, false, func(ctx context.Context) (remote.SessionHandle, error) {
		session, err := remote.ConnectMCP(ctx, transport, s, mcp.NewClient(&g.opts.UpstreamImplementation, nil), nil, lookup)
		if err != nil {
			return remote.SessionHandle{}, err
		}
		return remote.SessionHandle{Session: session, Release: func() { _ = session.Close() }}, nil
	})
}

func (g *Runtime) retry(ctx context.Context, id string, plan *invocation, audit *request.AuditMeta) error {
	a, err := g.opts.Approvals.Lookup(ctx, id)
	if err != nil {
		return err
	}
	audit.ApprovalID = id
	if a.Binding != plan.hash {
		return invalidApproval()
	}
	switch a.Status {
	case "pending", "approved":
	case "executing":
		return fault.WithCode(fault.New(fault.Forbidden, "审批单已被领取", nil), "approval_already_used")
	default:
		return invalidApproval()
	}
	if plan.decision.Effect == policy.EffectDeny {
		if err := g.opts.Approvals.Revoke(ctx, id, plan.hash); err != nil {
			return err
		}
		// Return the policy outcome after the host commits the revocation.
		plan.refusal = denied()
		return nil
	}
	audit.Decision, audit.RuleID = policy.EffectApprove, a.RuleID
	if a.Status == "pending" {
		plan.result = InvokeResult{ToolID: plan.tool.ID, Protocol: plan.server.Kind, Status: "approval_pending", Approval: &a.Challenge}
		return nil
	}
	if timed, ok := g.opts.Approvals.(approval.TimedBackend); ok {
		plan.leaseDeadline = time.Now().Add(timed.ExecutionLeaseDuration())
	}
	lease, err := g.opts.Approvals.Claim(ctx, id, plan.hash)
	if err == nil && lease == "" {
		err = invalidApproval()
	}
	if err == nil {
		plan.lease = lease
	}
	return err
}

func invalidApproval() error {
	return fault.WithCode(fault.New(fault.Forbidden, "审批单无效、已过期或与当前调用不匹配", nil), "approval_invalid")
}

func validateInvokeArguments(snapshot *catalog.Snapshot, t registry.Tool, req InvokeRequest) error {
	var validate func(any) error
	var err error
	if snapshot != nil {
		validate, err = snapshot.InputValidator(t.ID)
	} else {
		schema, compileErr := registry.CompileSchema(t.InputSchema)
		err = compileErr
		if err == nil {
			validate = func(v any) error {
				if err := schema.Validate(v); err != nil {
					return catalog.ArgumentError(err, t.InputSchema)
				}
				return nil
			}
		}
	}
	if err != nil {
		return fault.New(fault.Internal, "工具 schema 无效", err)
	}
	if err := validate(req.Arguments); err != nil {
		e := &fault.Error{Kind: fault.Invalid, Code: "invalid_tool_arguments", Message: "参数不符合工具 schema", Cause: err}
		if d, ok := errors.AsType[*catalog.ArgumentDiagnostic](err); ok {
			e.PublicMessage = d.PublicMessage()
		}
		return e
	}
	return nil
}
