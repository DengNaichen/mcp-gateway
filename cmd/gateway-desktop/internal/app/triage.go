package app

import (
	"github.com/DengNaichen/mcp-gateway/internal/i18n"
)

// serviceTriageBucket groups the readiness kinds into the four buckets the
// services list sorts and filters by, ordered by how urgently they need action.
type ServiceTriageBucket uint8

const (
	TriageAttention ServiceTriageBucket = iota
	TriagePending
	TriageReady
	TriageDisabled
	TriageBucketCount
)

// triageBucketLabelKeys lists the label keys per triage bucket in bucket order.
var triageBucketLabelKeys = [TriageBucketCount]string{
	"readiness.bucket.attention",
	"readiness.unverified.badge",
	"readiness.ready.status",
	"common.disabled",
}

func (b ServiceTriageBucket) Label() string { return i18n.T(triageBucketLabelKeys[b]) }

func (r ServiceReadiness) TriageBucket() ServiceTriageBucket {
	switch {
	case r.Kind == ReadinessDisabled || r.Kind == readinessDemo:
		return TriageDisabled
	case r.HasError():
		return TriageAttention
	case r.NeedsAttention():
		return TriagePending
	default:
		return TriageReady
	}
}

// RowAction is the single in-row fix offered by the services list, or
// readinessActionNone when the service needs nothing.
func (r ServiceReadiness) RowAction() (ReadinessActionKind, string) {
	switch r.AlertAction {
	case ReadinessActionFillCreds:
		return ReadinessActionFillCreds, i18n.T("readiness.row_action.fill_creds")
	case ReadinessActionOAuthSignIn:
		return ReadinessActionOAuthSignIn, i18n.T("readiness.row_action.oauth_sign_in")
	case ReadinessActionProbe:
		if r.Kind == ReadinessUnverified {
			return ReadinessActionProbe, i18n.T("common.test_connection")
		}
		return ReadinessActionProbe, i18n.T("readiness.row_action.retest")
	case ReadinessActionEnableReadOnly:
		return ReadinessActionEnableReadOnly, i18n.T("readiness.row_action.enable_read_only")
	}
	return ReadinessActionNone, ""
}

// Probeable reports whether a bulk "test all" should include this service.
func (r ServiceReadiness) Probeable() bool {
	return r.AlertAction == ReadinessActionProbe
}

// servicesNeedingAttention counts real services in the 需处理 bucket.
func (u *Core) ServicesNeedingAttention() int {
	if u.State == nil {
		return 0
	}
	n := 0
	for _, s := range u.State.Registry.Servers {
		if s.Demo {
			continue
		}
		if u.ReadinessForServer(s).TriageBucket() == TriageAttention {
			n++
		}
	}
	return n
}
