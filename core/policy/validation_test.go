package policy

import (
	"strings"
	"testing"
)

func TestValidateRuleRequiresExplicitSelectors(t *testing.T) {
	rule := Rule{ID: "block", Effect: EffectDeny, Enabled: true, RepoKey: "*", ServiceID: "*", Access: "*"}
	if err := ValidateRule(rule); err != nil {
		t.Fatal(err)
	}
	for field, change := range map[string]func(*Rule){"repo_key": func(r *Rule) { r.RepoKey = "" }, "service_id": func(r *Rule) { r.ServiceID = "" }, "access": func(r *Rule) { r.Access = "" }, "effect": func(r *Rule) { r.Effect = EffectAllow }} {
		invalid := rule
		change(&invalid)
		err := ValidateRule(invalid)
		if err == nil || !strings.Contains(err.Error(), rule.ID) || !strings.Contains(err.Error(), field) {
			t.Errorf("%s: %v", field, err)
		}
	}
}
