package governance

import (
	"bytes"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/approval"
	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/policy"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/request"
	"github.com/DengNaichen/mcp-gateway/internal/store"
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
	if got := testDecision(s, in); got.Effect != policy.EffectDeny || got.RuleID != "policy:"+rule.ID {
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
	if err != nil || persisted.Effect != policy.EffectDeny || testDecision(s, in).Effect != policy.EffectDeny || publishes != 0 {
		t.Fatalf("failed audit affected policy: stored=%+v, err=%v, cache=%+v, publishes=%d", persisted, err, s.Rules(), publishes)
	}

	failAudit = false
	saved, err := s.SavePolicyRule(rule)
	if err != nil {
		t.Fatal(err)
	}
	saved.ToolIDs[0] = "mutated"
	if got := testDecision(s, in); got.Effect != policy.EffectApprove || got.RuleID != "policy:"+rule.ID {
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
	if got := testDecision(s, in); got.Effect != policy.EffectDeny || got.RuleID != "skill:review" {
		t.Fatalf("unregistered Skill decision = %+v", got)
	}
	skill := registry.Skill{ID: in.SkillID, Enabled: true, AllowedRepos: []string{"*"}, AllowedServices: []string{"svc"}}
	if err := ValidateSkill(skill); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveSkill(skill); err != nil {
		t.Fatal(err)
	}
	if got := testDecision(s, in); got.Effect != policy.EffectAllow {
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
	if got := testDecision(s, in); got.Effect != policy.EffectDeny || got.RuleID != "skill:review" {
		t.Fatalf("restricted Skill decision = %+v", got)
	}
}

func TestApprovalChallengeDecisionAndExecution(t *testing.T) {
	var recorded request.AuditMeta
	s, err := New(Options{
		Storage: openTestStore(t),
		RedactAuditDetail: func(raw json.RawMessage) (json.RawMessage, error) {
			return bytes.ReplaceAll(raw, []byte("secret"), []byte("[redacted]")), nil
		},
		RecordAudit: func(kind, status, title string, _ time.Time, meta request.AuditMeta, detail any) {
			if kind != "approval" || status != "approved" || title != "svc.run" || detail != nil {
				t.Errorf("decision audit = %q, %q, %q, %v", kind, status, title, detail)
			}
			recorded = meta
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	draft := approval.Request{Binding: "request-hash", Arguments: map[string]string{"arg": "secret"}, Agent: "agent", RepoID: "repo", Protocol: "http", ServiceID: "svc", Action: "svc.run", RuleID: "policy:original"}
	const hash = "request-hash"
	prompt, err := s.Request(t.Context(), draft)
	if err != nil || prompt.Status != "approval_required" || prompt.Challenge.Summary != `svc.run {"arg":"[redacted]"}` {
		t.Fatalf("request approval = %+v, %v", prompt, err)
	}
	id := prompt.Challenge.ApprovalID
	pending, err := s.Lookup(t.Context(), id)
	if err != nil || pending.Binding != hash || pending.Status != "pending" || pending.Challenge.ApprovalID != id {
		t.Fatalf("pending: %+v, %v", pending, err)
	}
	approved, err := s.DecideApproval(id, "approved", "secret")
	if err != nil || approved.Status != "approved" || approved.DecisionNote != "[redacted]" {
		t.Fatalf("decide approval = %+v, %v", approved, err)
	}
	wantAudit := request.AuditMeta{
		ApprovalID: id, RepoID: draft.RepoID, Protocol: draft.Protocol, ServiceID: draft.ServiceID,
		Action: draft.Action, RuleID: draft.RuleID, Decision: policy.EffectApprove,
	}
	if recorded != wantAudit {
		t.Fatalf("decision audit = %+v, want %+v", recorded, wantAudit)
	}
	lease, err := s.Claim(t.Context(), id, hash)
	if err != nil || lease == "" {
		t.Fatalf("lease: %q, %v", lease, err)
	}
	_, err = s.Claim(t.Context(), id, hash)
	var fe *fault.Error
	if !errors.As(err, &fe) || fe.Code != "approval_already_used" {
		t.Fatalf("replay approval = %v", err)
	}
	if err := s.Consume(t.Context(), id, lease); err != nil {
		t.Fatal(err)
	}
	consumed, err := s.Approval(id)
	if err != nil || consumed.Status != "consumed" || consumed.ConsumedAt == "" {
		t.Fatalf("read consumed approval = %+v, %v", consumed, err)
	}
}

func testDecision(s *Service, in policy.Input) policy.Decision {
	in.ScopeMode = policy.ScopeCompatUnscoped
	if in.SkillID != "" {
		in.Skill = s.SkillAdmission(in.SkillID)
	}
	return policy.Evaluate(in, s.Rules())
}

func TestSkillsCacheHydratesAndFollowsConcurrentWrites(t *testing.T) {
	storage := openTestStore(t)
	skill := registry.Skill{ID: "cached", Enabled: true, AllowedRepos: []string{"*"}, AllowedServices: []string{"svc"}}
	if err := store.Skills[registry.Skill](storage.DB).Put(skill.ID, skill); err != nil {
		t.Fatal(err)
	}
	s, err := New(Options{Storage: storage})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Skills()
	if err != nil || len(got) != 1 || !s.SkillAdmission(skill.ID).Enabled {
		t.Fatalf("skill hydration: %+v %v", got, err)
	}
	got[0].AllowedRepos[0] = "mutated"
	if s.SkillAdmission(skill.ID).AllowedRepos[0] != "*" {
		t.Fatal("skill list exposed cache storage")
	}

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 100 {
				admission := s.SkillAdmission(skill.ID)
				if admission.Enabled {
					if len(admission.AllowedServices) != 1 || admission.AllowedServices[0] != "svc" {
						t.Error("partial skill admission")
						return
					}
					admission.AllowedServices[0] = "mutated"
				}
				if skills, err := s.Skills(); err != nil || len(skills) > 1 {
					t.Errorf("skill list: %+v %v", skills, err)
					return
				}
			}
		})
	}
	defer wg.Wait()
	for range 10 {
		if err := s.DeleteSkill(skill.ID); err != nil {
			t.Fatal(err)
		}
		if s.SkillAdmission(skill.ID).Enabled {
			t.Fatal("deleted skill is still admitted")
		}
		saved, err := s.SaveSkill(skill)
		if err != nil {
			t.Fatal(err)
		}
		saved.AllowedRepos[0] = "mutated"
		if admitted := s.SkillAdmission(skill.ID); !admitted.Enabled || admitted.AllowedRepos[0] != "*" {
			t.Fatalf("saved skill admission: %+v", admitted)
		}
	}
}
