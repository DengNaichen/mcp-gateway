package governance

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"gatewaylab/internal/activity"
	"gatewaylab/internal/fault"
	"gatewaylab/internal/policy"
	"gatewaylab/internal/registry"
	"gatewaylab/internal/store"
)

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	storage, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = storage.Close() })
	return storage
}

func TestPolicyRuleCacheFollowsCommittedChanges(t *testing.T) {
	storage := openTestStore(t)
	tool := registry.Tool{ID: "svc.run", ServerID: "svc"}
	rule := policy.Rule{ID: "existing", Effect: policy.EffectDeny, Enabled: true, RepoKey: "repo", ServiceID: "svc", ToolIDs: []string{tool.ID}, Access: "*"}
	if err := store.PolicyRules[policy.Rule](storage.DB).Put(rule.ID, rule); err != nil {
		t.Fatal(err)
	}

	auditFailure := errors.New("config audit unavailable")
	failAudit := true
	var changes []store.ConfigChange
	var publishes int
	s, err := New(Options{
		Storage:       storage,
		HasRepository: func(id string) bool { return id == "repo" },
		Snapshot: func() registry.Registry {
			return registry.Registry{Servers: []registry.Server{{ID: "svc"}}, Tools: []registry.Tool{tool}}
		},
		ConfigAudit: store.ConfigAudit{
			Prepare: func() func(store.ConfigChange) (store.ActivityRow, error) {
				return func(change store.ConfigChange) (store.ActivityRow, error) {
					if failAudit {
						return store.ActivityRow{}, auditFailure
					}
					changes = append(changes, change)
					return store.ActivityRow{ID: "config", Kind: "config", Time: time.Now(), Action: change.Operation, Detail: json.RawMessage("{}")}, nil
				}
			},
			Publish: func(store.ActivityRow) { publishes++ },
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	in := policy.Input{Available: true, RepoID: "repo", ServiceID: tool.ServerID, ToolID: tool.ID}
	s.Rules()[0].ToolIDs[0] = "mutated"
	if got := s.Evaluate(in); got.Effect != policy.EffectDeny || got.RuleID != "policy:"+rule.ID {
		t.Fatalf("loaded rule decision = %+v", got)
	}

	rule.Effect = policy.EffectApprove
	if err := s.ValidatePolicyRule(rule); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SavePolicyRule(rule); !errors.Is(err, auditFailure) {
		t.Fatalf("save with failed audit = %v", err)
	}
	persisted, err := store.PolicyRules[policy.Rule](storage.DB).Get(rule.ID)
	if err != nil || persisted.Effect != policy.EffectDeny || s.Evaluate(in).Effect != policy.EffectDeny || publishes != 0 {
		t.Fatalf("failed audit affected policy: stored=%+v, err=%v, cache=%+v, publishes=%d", persisted, err, s.Rules(), publishes)
	}

	failAudit = false
	saved, err := s.SavePolicyRule(rule)
	if err != nil {
		t.Fatal(err)
	}
	saved.ToolIDs[0] = "mutated"
	if got := s.Evaluate(in); got.Effect != policy.EffectApprove || got.RuleID != "policy:"+rule.ID {
		t.Fatalf("updated rule decision = %+v", got)
	}
	if len(changes) != 1 || changes[0].Object != "policy_rule" || changes[0].Operation != "update" ||
		len(changes[0].Fields) != 1 || changes[0].Fields[0] != "effect" || publishes != 1 {
		t.Fatalf("config audit changes = %+v, publishes=%d", changes, publishes)
	}
}

func TestSkillAdmissionTracksSavedAllowlist(t *testing.T) {
	s, err := New(Options{Storage: openTestStore(t)})
	if err != nil {
		t.Fatal(err)
	}
	in := policy.Input{Available: true, RepoID: "repo", ServiceID: "svc", SkillID: "review"}
	if got := s.Evaluate(in); got.Effect != policy.EffectDeny || got.RuleID != "skill:review" {
		t.Fatalf("unregistered Skill decision = %+v", got)
	}
	skill := registry.Skill{ID: in.SkillID, Enabled: true, AllowedRepos: []string{"*"}, AllowedServices: []string{"svc"}}
	if err := ValidateSkill(skill); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSkill(skill); err != nil {
		t.Fatal(err)
	}
	if got := s.Evaluate(in); got.Effect != policy.EffectAllow {
		t.Fatalf("admitted Skill decision = %+v", got)
	}

	skill.AllowedRepos = []string{"*", "repo"}
	if err := ValidateSkill(skill); err == nil {
		t.Fatal("mixed wildcard allowlist accepted")
	}
	skill.AllowedRepos = []string{"another-repo"}
	if err := ValidateSkill(skill); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSkill(skill); err != nil {
		t.Fatal(err)
	}
	if got := s.Evaluate(in); got.Effect != policy.EffectDeny || got.RuleID != "skill:review" {
		t.Fatalf("restricted Skill decision = %+v", got)
	}
}

func TestApprovalChallengeDecisionAndExecution(t *testing.T) {
	var recorded activity.AuditMeta
	s, err := New(Options{
		Storage: openTestStore(t),
		RedactAuditDetail: func(raw json.RawMessage) (json.RawMessage, error) {
			return bytes.ReplaceAll(raw, []byte("secret"), []byte("[redacted]")), nil
		},
		RecordAudit: func(kind, status, title string, _ time.Time, meta activity.AuditMeta, detail any) {
			if kind != "approval" || status != "approved" || title != "svc.run" || detail != nil {
				t.Errorf("decision audit = %q, %q, %q, %v", kind, status, title, detail)
			}
			recorded = meta
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	draft := Approval{Agent: "agent", RepoID: "repo", Protocol: "http", ServiceID: "svc", Action: "svc.run", RuleID: "policy:original"}
	const hash = "request-hash"
	prompt, err := s.RequestApproval(draft, hash, map[string]string{"arg": "secret"})
	if err != nil || prompt == nil || prompt.Status != "approval_required" || prompt.Challenge.Summary != `svc.run {"arg":"[redacted]"}` {
		t.Fatalf("request approval = %+v, %v", prompt, err)
	}
	id := prompt.Challenge.ApprovalID
	authorize := func(registry.Tool) policy.Decision { return policy.Decision{Effect: policy.EffectAllow} }
	tool, server := registry.Tool{ID: draft.Action, Enabled: true}, registry.Server{Kind: draft.Protocol}
	var audit activity.AuditMeta
	prompt, lease, err := s.RetryApproval(id, hash, tool, server, authorize, &audit)
	if err != nil || prompt == nil || prompt.Status != "approval_pending" || lease != "" {
		t.Fatalf("retry pending approval = %+v, %q, %v", prompt, lease, err)
	}

	approved, err := s.DecideApproval(id, "approved", "secret")
	if err != nil || approved.Status != "approved" || approved.DecisionNote != "[redacted]" {
		t.Fatalf("decide approval = %+v, %v", approved, err)
	}
	wantAudit := activity.AuditMeta{
		ApprovalID: id, RepoID: draft.RepoID, Protocol: draft.Protocol, ServiceID: draft.ServiceID,
		Action: draft.Action, RuleID: draft.RuleID, Decision: policy.EffectApprove,
	}
	if recorded != wantAudit {
		t.Fatalf("decision audit = %+v, want %+v", recorded, wantAudit)
	}
	prompt, lease, err = s.RetryApproval(id, hash, tool, server, authorize, &audit)
	if err != nil || prompt != nil || lease == "" || audit.ApprovalID != id || audit.RuleID != draft.RuleID {
		t.Fatalf("claim approval = %+v, %q, %v, audit=%+v", prompt, lease, err, audit)
	}
	_, _, err = s.RetryApproval(id, hash, tool, server, authorize, &audit)
	var fe *fault.Error
	if !errors.As(err, &fe) || fe.Code != "approval_already_used" {
		t.Fatalf("replay approval = %v", err)
	}
	if err := s.ConsumeApproval(id, lease); err != nil {
		t.Fatal(err)
	}
	consumed, err := s.Approval(id)
	if err != nil || consumed.Status != "consumed" || consumed.ConsumedAt == "" {
		t.Fatalf("read consumed approval = %+v, %v", consumed, err)
	}
}
