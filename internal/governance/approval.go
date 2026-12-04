package governance

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"

	"gatewaylab/internal/activity"
	"gatewaylab/internal/fault"
	"gatewaylab/internal/policy"
	"gatewaylab/internal/registry"
	"gatewaylab/internal/store"
	"gatewaylab/internal/workspace"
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

func (s *Service) Approvals(status string, limit int) ([]Approval, int, error) {
	switch status {
	case "", "pending", "approved", "executing", "consumed", "denied", "expired":
	default:
		return nil, 0, invalid("未知审批状态")
	}
	if limit <= 0 {
		limit = 100
	}
	return s.opts.Storage.ListApprovals(status, min(limit, 500), time.Now())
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
	s.opts.RecordAudit("approval", decision, a.Action, time.Now(), activity.AuditMeta{
		ApprovalID: id, RuleID: a.RuleID, Decision: policy.EffectApprove, RepoID: a.RepoID, Protocol: a.Protocol, ServiceID: a.ServiceID, Action: a.Action,
	}, nil)
	return a.Approval, nil
}

type ApprovalBinding struct {
	Agent        string
	RepoID       string
	GitCommonDir string
	Root         string
	Protocol     string
	SkillID      string
	Arguments    map[string]any
}

func ApprovalHash(binding ApprovalBinding, t registry.Tool, targetFingerprint func() string) (string, error) {
	args, err := workspace.CanonicalArgsHash(binding.Arguments, "")
	if err != nil {
		return "", err
	}
	schema, err := json.Marshal(t.InputSchema)
	if err != nil {
		return "", err
	}
	// Unregistered repositories have no repo ID. Bind verified filesystem
	// identity too, so the empty ID cannot be replayed in another workspace.
	anchor := ""
	if binding.RepoID == "" {
		anchor = binding.GitCommonDir
		if anchor == "" {
			anchor = binding.Root
		}
	}
	parts := []string{binding.Agent, binding.RepoID, anchor, binding.Protocol, t.ServerID, t.ID, fmt.Sprintf("%x", sha256.Sum256(schema)), args, targetFingerprint()}
	if binding.Protocol == "http" {
		// The request an HTTP tool builds against that target.
		def, err := json.Marshal(struct {
			Method  string                `json:"method,omitempty"`
			Path    string                `json:"path,omitempty"`
			Adapter string                `json:"adapter,omitempty"`
			HTTP    *registry.HTTPMapping `json:"http,omitempty"`
		}{
			Method:  t.Method,
			Path:    t.Path,
			Adapter: t.Adapter,
			HTTP:    t.HTTP,
		})
		if err != nil {
			return "", err
		}
		parts = append(parts, fmt.Sprintf("%x", sha256.Sum256(def)))
	}
	if binding.SkillID != "" {
		parts = append(parts, binding.SkillID)
	}
	b, err := json.Marshal(parts)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(b)), nil
}

type ApprovalChallenge struct {
	ApprovalID string `json:"approval_id"`
	ExpiresIn  int    `json:"expires_in"`
	Message    string `json:"message"`
	Summary    string `json:"summary"`
}

type ApprovalPrompt struct {
	Action    string
	Protocol  string
	Status    string
	Challenge ApprovalChallenge
}

func approvalChallenge(a store.ApprovalRow, status string, now time.Time) (*ApprovalPrompt, error) {
	deadline, message := a.PendingExpiresAt, "请在桌面端审批，然后携带 approval_id 以相同参数重试。"
	if a.Status == "approved" {
		deadline, message = a.ExpiresAt, "审批已通过，请携带 approval_id 以相同参数重试。"
	}
	expires, err := time.Parse(time.RFC3339Nano, deadline)
	if err != nil {
		return nil, err
	}
	return &ApprovalPrompt{Action: a.Action, Protocol: a.Protocol, Status: status, Challenge: ApprovalChallenge{
		ApprovalID: a.ID, Summary: a.Summary, Message: message, ExpiresIn: max(0, int(math.Ceil(expires.Sub(now).Seconds()))),
	}}, nil
}

func (s *Service) RequestApproval(draft Approval, hash string, redactedArgs any) (*ApprovalPrompt, error) {
	raw, err := json.Marshal(redactedArgs)
	if err != nil {
		return nil, err
	}
	raw, err = s.opts.RedactAuditDetail(raw)
	if err != nil {
		return nil, err
	}
	summary := draft.Action + " " + string(raw)
	if r := []rune(summary); len(r) > 240 {
		summary = string(r[:239]) + "…"
	}
	now := time.Now()
	draft.ID = "apv_" + uuid.NewString()
	draft.ArgsRedacted, draft.Summary = string(raw), summary
	a, err := s.opts.Storage.FindOrCreateApproval(store.ApprovalRow{RequestHash: hash, Approval: draft}, now, pendingTTL)
	if errors.Is(err, store.ErrPendingLimit) {
		return nil, fault.WithCode(fault.New(fault.RateLimited, "待审批请求过多", nil), "rate_limited")
	}
	if err != nil {
		return nil, err
	}
	return approvalChallenge(a, "approval_required", now)
}

// RetryApproval rechecks a live approval and claims its execution lease.
// The caller holds the publication read lock across this entire operation.
func (s *Service) RetryApproval(id, hash string, t registry.Tool, server registry.Server, authorize func(registry.Tool) policy.Decision, audit *activity.AuditMeta) (*ApprovalPrompt, string, error) {
	a, err := s.opts.Storage.ApprovalByID(id, time.Now())
	if errors.Is(err, store.ErrNotFound) {
		return nil, "", invalidApproval()
	}
	if err != nil {
		return nil, "", err
	}
	audit.ApprovalID = a.ID
	if a.RequestHash != hash {
		return nil, "", invalidApproval()
	}
	switch a.Status {
	case "pending", "approved":
		// Both live states remain subject to the current policy.
	case "executing":
		return nil, "", forbiddenApproval("approval_already_used", "审批单已被领取")
	default:
		return nil, "", invalidApproval()
	}
	if server.Kind == "cli" {
		current := s.opts.Snapshot()
		if !slices.ContainsFunc(current.Servers, func(s registry.Server) bool {
			return s.ID == server.ID && s.Kind == "cli" && s.CommandSHA256 == server.CommandSHA256
		}) {
			return nil, "", invalidApproval()
		}
		t.Enabled = slices.ContainsFunc(current.Servers, func(s registry.Server) bool { return s.ID == server.ID && s.Enabled }) &&
			slices.ContainsFunc(current.Tools, func(candidate registry.Tool) bool {
				return candidate.ID == t.ID && candidate.ServerID == t.ServerID && candidate.Enabled
			})
	}
	d := authorize(t)
	audit.Decision, audit.RuleID = d.Effect, d.RuleID
	if d.Effect == policy.EffectDeny || !t.Enabled {
		if err := s.opts.Storage.RevokeApproved(id, hash, time.Now()); err != nil {
			return nil, "", err
		}
		return nil, "", forbiddenApproval("policy_denied", "当前策略禁止调用此工具")
	}
	audit.Decision, audit.RuleID = policy.EffectApprove, a.RuleID
	if a.Status == "pending" {
		out, err := approvalChallenge(a, "approval_pending", time.Now())
		return out, "", err
	}
	now := time.Now()
	lease := uuid.NewString()
	err = s.opts.Storage.ClaimApprovedForExecution(a.ID, hash, now, lease, executionLease)
	if errors.Is(err, store.ErrApprovalState) {
		err = forbiddenApproval("approval_already_used", "审批单已无法领取")
	}
	return nil, lease, err
}

func (s *Service) ConsumeApproval(id, lease string) error {
	if err := s.opts.Storage.MarkConsumed(id, lease, time.Now()); err != nil {
		return fmt.Errorf("finalize approval: %w", err)
	}
	return nil
}
