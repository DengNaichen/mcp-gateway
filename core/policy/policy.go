// Package policy evaluates a tool request against availability, repository grants,
// and explicit policy rules.
package policy

import (
	"fmt"
	"slices"
	"strings"
)

const (
	EffectAllow   = "allow"
	EffectApprove = "approve"
	EffectDeny    = "deny"
)

type ScopeMode string

const (
	ScopeBypass         ScopeMode = "bypass"
	ScopeCompatUnscoped ScopeMode = "compat_unscoped"
	ScopeEnforced       ScopeMode = "enforced"
)

type Rule struct {
	Claims    *Claims  `json:"claims,omitempty"`
	ID        string   `json:"id"`
	Effect    string   `json:"effect"`
	Enabled   bool     `json:"enabled"`
	RepoKey   string   `json:"repo_key"`
	ServiceID string   `json:"service_id"`
	ToolIDs   []string `json:"tool_ids,omitempty"`
	Access    string   `json:"access"`
	Reason    string   `json:"reason,omitempty"`
	UpdatedAt string   `json:"updated_at"`
}

// Principal carries claims verified by the host. Subject must be unique across issuers and tenants.
type Principal struct {
	Subject    string            `json:"subject"`
	Roles      []string          `json:"roles"`
	Attributes map[string]string `json:"attributes"`
}

// Claims restricts a rule or baseline grant to matching principals. Every
// attribute must match, and at least one of the listed roles must match.
type Claims struct {
	Subject    string            `json:"subject,omitempty"`
	Roles      []string          `json:"roles,omitempty"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

func (c *Claims) matches(p Principal) bool {
	if c == nil {
		return true
	}
	if c.Subject != "" && c.Subject != p.Subject {
		return false
	}
	if len(c.Roles) > 0 && !slices.ContainsFunc(c.Roles, func(role string) bool { return slices.Contains(p.Roles, role) }) {
		return false
	}
	for key, want := range c.Attributes {
		if got, ok := p.Attributes[key]; !ok || got != want {
			return false
		}
	}
	return true
}

type BaselineGrant struct {
	Claims   *Claims  `json:"claims"`
	ServerID string   `json:"server_id"`
	Access   string   `json:"access"`
	ToolIDs  []string `json:"tool_ids"`
}

type SkillAdmission struct {
	Enabled         bool     `json:"enabled"`
	AllowedRepos    []string `json:"allowed_repos"`
	AllowedServices []string `json:"allowed_services"`
}

type Input struct {
	Principal       Principal
	Available       bool
	ScopeMode       ScopeMode
	RepoID          string
	BaselineRuleKey string
	BaselineGrants  []BaselineGrant
	ServiceID       string
	ToolID          string
	ReadOnly        bool
	SkillID         string
	Skill           SkillAdmission
}

type Step struct {
	Stage   string `json:"stage"`
	Matched bool   `json:"matched"`
	Effect  string `json:"effect,omitempty"`
	RuleID  string `json:"rule_id,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

type Decision struct {
	Effect string `json:"effect"`
	RuleID string `json:"rule_id"`
	Reason string `json:"reason,omitempty"`
	Trace  []Step `json:"trace"`
}

// Evaluate stops at the first terminal stage. Within the same effect the
// first matching rule wins, so the caller supplies rules in stable order.
func Evaluate(in Input, rules []Rule) Decision {
	stages := 5
	if in.SkillID != "" {
		stages++
	}
	return evaluate(in, rules, make([]Step, 0, stages))
}

// EvaluateWithoutTrace returns the same policy decision without recording steps.
func EvaluateWithoutTrace(in Input, rules []Rule) Decision {
	return evaluate(in, rules, nil)
}

func evaluate(in Input, rules []Rule, trace []Step) Decision {
	if !in.Available {
		return finish(trace, "availability", EffectDeny, "availability", "Tool or service is disabled")
	}
	trace = step(trace, Step{Stage: "availability", Matched: true, Effect: EffectAllow, RuleID: "availability"})
	if in.SkillID != "" {
		ruleID := "skill:" + in.SkillID
		if !in.Skill.Enabled || !admits(in.Skill.AllowedRepos, in.RepoID) || !admits(in.Skill.AllowedServices, in.ServiceID) {
			return finish(trace, "skill", EffectDeny, ruleID, "Declared skill is not admitted for this repository and service")
		}
		trace = step(trace, Step{Stage: "skill", Matched: true, Effect: EffectAllow, RuleID: ruleID})
	}
	if rule := firstMatch(in, rules, EffectDeny); rule != nil {
		return finish(trace, "deny", EffectDeny, "policy:"+rule.ID, rule.Reason)
	}
	trace = step(trace, Step{Stage: "deny"})

	ruleID := "default"
	if in.BaselineRuleKey != "" {
		ruleID = "scope:" + in.BaselineRuleKey
	}
	if in.ScopeMode != ScopeBypass && in.ScopeMode != ScopeCompatUnscoped {
		if !baselineAllows(in) {
			return finish(trace, "baseline", EffectDeny, "scope:"+in.BaselineRuleKey, "Repository grants do not allow this tool")
		}
		trace = step(trace, Step{Stage: "baseline", Matched: true, Effect: EffectAllow, RuleID: ruleID})
	} else {
		trace = step(trace, Step{Stage: "baseline", Reason: string(in.ScopeMode)})
	}

	if rule := firstMatch(in, rules, EffectApprove); rule != nil {
		return finish(trace, "approve", EffectApprove, "policy:"+rule.ID, rule.Reason)
	}
	trace = step(trace, Step{Stage: "approve"})
	return finish(trace, "allow", EffectAllow, ruleID, "")
}

func finish(trace []Step, stage, effect, ruleID, reason string) Decision {
	return Decision{effect, ruleID, reason, step(trace, Step{stage, true, effect, ruleID, reason})}
}

func step(trace []Step, value Step) []Step {
	if trace == nil {
		return nil
	}
	return append(trace, value)
}

func firstMatch(in Input, rules []Rule, effect string) *Rule {
	for i := range rules {
		r := &rules[i]
		if r.Enabled && r.Effect == effect && matches(*r, in) {
			return r
		}
	}
	return nil
}

func matches(r Rule, in Input) bool {
	if !r.Claims.matches(in.Principal) {
		return false
	}
	if r.RepoKey != "*" && (in.RepoID == "" || in.RepoID == "*" || r.RepoKey != in.RepoID) {
		return false
	}
	if r.ServiceID != "*" && r.ServiceID != in.ServiceID {
		return false
	}
	if len(r.ToolIDs) > 0 && !slices.Contains(r.ToolIDs, in.ToolID) {
		return false
	}
	if !(r.Access == "*" || r.Access == "ro" && in.ReadOnly || r.Access == "rw" && !in.ReadOnly) {
		return false
	}
	return true
}

func baselineAllows(in Input) bool {
	for _, grant := range in.BaselineGrants {
		if grant.Claims.matches(in.Principal) && grant.ServerID == in.ServiceID && (grant.Access == "rw" || grant.Access == "ro" && in.ReadOnly) &&
			(len(grant.ToolIDs) == 0 || slices.Contains(grant.ToolIDs, in.ToolID)) {
			return true
		}
	}
	return false
}

func admits(ids []string, id string) bool {
	return slices.Contains(ids, "*") || id != "" && slices.Contains(ids, id)
}

// ValidateRule checks the selectors and effects supported by the evaluator.
func ValidateRule(r Rule) error {
	switch {
	case r.Effect != EffectDeny && r.Effect != EffectApprove:
		return fmt.Errorf("rule %q: effect must be deny or approve", r.ID)
	case strings.TrimSpace(r.RepoKey) == "":
		return fmt.Errorf("rule %q: repo_key is required", r.ID)
	case strings.TrimSpace(r.ServiceID) == "":
		return fmt.Errorf("rule %q: service_id is required", r.ID)
	case r.Access != "ro" && r.Access != "rw" && r.Access != "*":
		return fmt.Errorf("rule %q: access must be ro, rw or *", r.ID)
	}
	return nil
}
