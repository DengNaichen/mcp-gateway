package app

import (
	"testing"
)

func TestServiceReadinessTriage(t *testing.T) {
	cases := []struct {
		name      string
		r         ServiceReadiness
		bucket    ServiceTriageBucket
		action    ReadinessActionKind
		label     string
		probeable bool
	}{
		{"missing creds", ServiceReadiness{Kind: ReadinessMissingCreds, AlertAction: ReadinessActionFillCreds}, TriageAttention, ReadinessActionFillCreds, "填写凭据", false},
		{"conn error", ServiceReadiness{Kind: ReadinessConnError, AlertAction: ReadinessActionProbe}, TriageAttention, ReadinessActionProbe, "重新测试", true},
		{"invoke error", ServiceReadiness{Kind: ReadinessInvokeError, AlertAction: ReadinessActionProbe}, TriageAttention, ReadinessActionProbe, "重新测试", true},
		{"unverified", ServiceReadiness{Kind: ReadinessUnverified, AlertAction: ReadinessActionProbe}, TriagePending, ReadinessActionProbe, "测试连接", true},
		{"no open tools with ro", ServiceReadiness{Kind: ReadinessNoOpenTools, AlertAction: ReadinessActionEnableReadOnly}, TriagePending, ReadinessActionEnableReadOnly, "开放只读", false},
		{"no tools synced", ServiceReadiness{Kind: ReadinessNoOpenTools}, TriagePending, ReadinessActionNone, "", false},
		{"ready", ServiceReadiness{Kind: ReadinessReady}, TriageReady, ReadinessActionNone, "", false},
		{"disabled", ServiceReadiness{Kind: ReadinessDisabled, MissingVars: []string{"X"}}, TriageDisabled, ReadinessActionNone, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.r.TriageBucket(); got != tc.bucket {
				t.Fatalf("bucket = %v, want %v", got, tc.bucket)
			}
			action, label := tc.r.RowAction()
			if action != tc.action || label != tc.label {
				t.Fatalf("action = (%v, %q), want (%v, %q)", action, label, tc.action, tc.label)
			}
			if got := tc.r.Probeable(); got != tc.probeable {
				t.Fatalf("probeable = %v, want %v", got, tc.probeable)
			}
		})
	}
}
