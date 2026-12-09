package governance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"

	"github.com/DengNaichen/mcp-gateway/core/approval"
	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/policy"
	"github.com/DengNaichen/mcp-gateway/core/request"
	"github.com/DengNaichen/mcp-gateway/internal/store"
)

type Approval = store.Approval

const (
	pendingTTL     = 30 * time.Minute
	approvedTTL    = 5 * time.Minute
	executionLease = 2 * time.Minute // Longer than the upstream invocation timeout.
)

func forbiddenApproval(code, message string) error {
	return fault.WithCode(fault.New(fault.Forbidden, message, nil), code)
}

func invalidApproval() error {
	return forbiddenApproval("approval_invalid", "审批单无效、已过期或与当前调用不匹配")
}

func (s *Service) Approvals(status, beforeID string, limit int) ([]Approval, int, error) {
	switch status {
	case "", "pending", "approved", "executing", "consumed", "denied", "expired":
	default:
		return nil, 0, invalid("未知审批状态")
	}
	if beforeID != "" && status == "" {
		return nil, 0, invalid("before_id 需要指定审批状态")
	}
	if limit <= 0 {
		limit = 100
	}
	return s.opts.Storage.ListApprovals(status, beforeID, min(limit, 500), time.Now())
}

func (s *Service) ApprovalSnapshot(limit int, now time.Time) ([]Approval, int, uint64, error) {
	return s.opts.Storage.ApprovalSnapshot(limit, now)
}

// Approval returns one approval by ID.
func (s *Service) Approval(id string) (Approval, error) {
	a, err := s.opts.Storage.ApprovalByID(id, time.Now())
	if errors.Is(err, store.ErrNotFound) {
		return Approval{}, fault.WithCode(fault.New(fault.NotFound, "审批单不存在", nil), "approval_not_found")
	}
	if err != nil {
		return Approval{}, err
	}
	return a.Approval, nil
}

func (s *Service) DecideApproval(id, decision, note string) (Approval, error) {
	a, err := s.opts.Storage.ApprovalByID(id, time.Now())
	if errors.Is(err, store.ErrNotFound) {
		return Approval{}, invalidApproval()
	}
	if err != nil {
		return Approval{}, err
	}
	by := "local"
	// Notes can quote arguments or configured credentials.
	raw, err := json.Marshal(note)
	if err != nil {
		return Approval{}, err
	}
	raw, err = s.opts.RedactAuditDetail(raw)
	if err != nil {
		return Approval{}, err
	}
	if err = json.Unmarshal(raw, &note); err != nil {
		return Approval{}, err
	}
	a, err = s.opts.Storage.Decide(id, decision, by, note, time.Now(), approvedTTL)
	if errors.Is(err, store.ErrNotFound) {
		return Approval{}, invalidApproval()
	}
	if err != nil {
		return Approval{}, err
	}
	s.opts.RecordAudit("approval", decision, a.Action, time.Now(), request.AuditMeta{
		ApprovalID: id, RuleID: a.RuleID, Decision: policy.EffectApprove, RepoID: a.RepoID, Protocol: a.Protocol, ServiceID: a.ServiceID, Action: a.Action,
	}, nil)
	return a.Approval, nil
}

func approvalChallenge(a store.ApprovalRow, status string, now time.Time) (approval.Prompt, error) {
	deadline, message := a.PendingExpiresAt, "请在桌面端审批，然后携带 approval_id 以相同参数重试。"
	if a.Status == "approved" {
		deadline, message = a.ExpiresAt, "审批已通过，请携带 approval_id 以相同参数重试。"
	}
	expires, err := time.Parse(time.RFC3339Nano, deadline)
	if err != nil {
		return approval.Prompt{}, err
	}
	return approval.Prompt{Status: status, Challenge: approval.Challenge{
		ApprovalID: a.ID, Summary: a.Summary, Message: message, ExpiresIn: max(0, int(math.Ceil(expires.Sub(now).Seconds()))),
	}}, nil
}

func (s *Service) Request(_ context.Context, r approval.Request) (approval.Prompt, error) {
	raw, err := json.Marshal(r.Arguments)
	if err != nil {
		return approval.Prompt{}, err
	}
	raw, err = s.opts.RedactAuditDetail(raw)
	if err != nil {
		return approval.Prompt{}, err
	}
	draft := Approval{Agent: r.Agent, RequesterSession: r.RequesterSession, RepoID: r.RepoID, RepoName: r.RepoName, Protocol: r.Protocol, ServiceID: r.ServiceID, Action: r.Action, ReadOnly: r.ReadOnly, RuleID: r.RuleID, Reason: r.Reason}
	summary := draft.Action + " " + string(raw)
	if r := []rune(summary); len(r) > 240 {
		summary = string(r[:239]) + "…"
	}
	now := time.Now()
	draft.ID = "apv_" + uuid.NewString()
	draft.ArgsRedacted, draft.Summary = string(raw), summary
	a, err := s.opts.Storage.FindOrCreateApproval(store.ApprovalRow{RequestHash: r.Binding, Approval: draft}, now, pendingTTL)
	if errors.Is(err, store.ErrPendingLimit) {
		return approval.Prompt{}, fault.WithCode(fault.New(fault.RateLimited, "待审批请求过多", nil), "rate_limited")
	}
	if err != nil {
		return approval.Prompt{}, err
	}
	return approvalChallenge(a, "approval_required", now)
}

func (s *Service) Lookup(_ context.Context, id string) (approval.Record, error) {
	a, err := s.opts.Storage.ApprovalByID(id, time.Now())
	if errors.Is(err, store.ErrNotFound) {
		return approval.Record{}, invalidApproval()
	}
	if err != nil {
		return approval.Record{}, err
	}
	record := approval.Record{Status: a.Status, RuleID: a.RuleID, Binding: a.RequestHash}
	if a.Status == "pending" {
		p, err := approvalChallenge(a, "approval_pending", time.Now())
		if err != nil {
			return approval.Record{}, err
		}
		record.Challenge = p.Challenge
	}
	return record, nil
}
func (*Service) ExecutionLeaseDuration() time.Duration { return executionLease }

func (s *Service) Claim(_ context.Context, id, hash string) (string, error) {
	lease := uuid.NewString()
	err := s.opts.Storage.ClaimApprovedForExecution(id, hash, time.Now(), lease, executionLease)
	if errors.Is(err, store.ErrApprovalState) {
		err = forbiddenApproval("approval_already_used", "审批单已无法领取")
	}
	if err != nil {
		return "", err
	}
	return lease, nil
}
func (s *Service) Revoke(_ context.Context, id, hash string) error {
	return s.opts.Storage.RevokeApproved(id, hash, time.Now())
}
func (s *Service) Consume(_ context.Context, id, lease string) error {
	if err := s.opts.Storage.MarkConsumed(id, lease, time.Now()); err != nil {
		return fmt.Errorf("finalize approval: %w", err)
	}
	return nil
}
