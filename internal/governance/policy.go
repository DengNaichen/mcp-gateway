package governance

import (
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"gatewaylab/internal/policy"
	"gatewaylab/internal/registry"
	"gatewaylab/internal/store"
)

func (s *Service) Evaluate(in policy.Input) policy.Decision {
	if in.Available && in.SkillID != "" {
		in.Skill = s.skillAdmission(in.SkillID)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return policy.Evaluate(in, s.rules)
}

func (s *Service) Rules() []policy.Rule {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rules := make([]policy.Rule, len(s.rules))
	for i, rule := range s.rules {
		rule.ToolIDs = slices.Clone(rule.ToolIDs)
		rules[i] = rule
	}
	return rules
}

func (s *Service) ValidatePolicyRule(rule policy.Rule) error {
	if rule.ID != "" {
		if err := ValidatePolicyRuleID(rule.ID); err != nil {
			return err
		}
	}
	if rule.Effect != policy.EffectDeny && rule.Effect != policy.EffectApprove {
		return invalid("effect 必须是 deny 或 approve")
	}
	if rule.Access != "*" && rule.Access != "ro" && rule.Access != "rw" {
		return invalid("access 必须是 *、ro 或 rw")
	}
	if rule.RepoKey != "*" && !s.opts.HasRepository(rule.RepoKey) {
		return invalid("指定的仓库不存在")
	}
	reg := s.opts.Snapshot()
	if rule.ServiceID != "*" && !slices.ContainsFunc(reg.Servers, func(s registry.Server) bool { return s.ID == rule.ServiceID }) {
		return invalid("指定的服务不存在")
	}
	for _, id := range rule.ToolIDs {
		if !slices.ContainsFunc(reg.Tools, func(t registry.Tool) bool {
			return t.ID == id && (rule.ServiceID == "*" || t.ServerID == rule.ServiceID)
		}) {
			return invalid("指定的工具不存在或不属于所选服务: " + id)
		}
	}

	return nil
}

func ValidatePolicyRuleID(id string) error {
	if !registry.ValidID(id) {
		return invalid("策略规则 ID 无效")
	}
	return nil
}

// SavePolicyRule persists a validated rule. The caller serializes policy writes
// through cache publication and orders them against approval retries.
func (s *Service) SavePolicyRule(rule policy.Rule) (policy.Rule, error) {
	create := rule.ID == ""
	rule.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if create {
		rule.ID = "pol-" + uuid.NewString()[:12]
	}
	if err := s.opts.ConfigAudit.Mutation(s.opts.Storage.DB, store.PoliciesTable, rule.ID, "update", func(tx store.DBTX) error {
		repo := store.PolicyRules[policy.Rule](tx)
		if create {
			return repo.Insert(rule.ID, rule)
		}
		return repo.Put(rule.ID, rule)
	}); err != nil {
		return policy.Rule{}, fmt.Errorf("save policy rule: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	saved := rule
	saved.ToolIDs = slices.Clone(rule.ToolIDs)
	i := slices.IndexFunc(s.rules, func(r policy.Rule) bool { return r.ID == rule.ID })
	if i < 0 {
		s.rules = append(s.rules, saved)
	} else {
		s.rules[i] = saved
	}
	return rule, nil
}

// DeletePolicyRule removes a rule after ID validation, under the same
// caller-held lock as SavePolicyRule.
func (s *Service) DeletePolicyRule(id string) error {
	if err := s.opts.ConfigAudit.Mutation(s.opts.Storage.DB, store.PoliciesTable, id, "delete", func(tx store.DBTX) error { return store.PolicyRules[policy.Rule](tx).Delete(id) }); err != nil {
		return fmt.Errorf("delete policy rule: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rules = slices.DeleteFunc(s.rules, func(r policy.Rule) bool { return r.ID == id })
	return nil
}
