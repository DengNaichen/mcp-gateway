package app

import (
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"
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
	switch r.Kind {
	case ReadinessMissingCreds:
		return ReadinessActionFillCreds, i18n.T("readiness.row_action.fill_creds")
	case ReadinessOAuthRequired:
		return ReadinessActionOAuthSignIn, i18n.T("readiness.row_action.oauth_sign_in")
	case ReadinessConnError, ReadinessInvokeError:
		return ReadinessActionProbe, i18n.T("readiness.row_action.retest")
	case ReadinessUnverified:
		return ReadinessActionProbe, i18n.T("common.test_connection")
	case ReadinessNoOpenTools:
		if r.AlertAction == ReadinessActionEnableReadOnly {
			return ReadinessActionEnableReadOnly, i18n.T("readiness.row_action.enable_read_only")
		}
	}
	return ReadinessActionNone, ""
}

// Probeable reports whether a bulk "test all" should include this service.
func (r ServiceReadiness) Probeable() bool {
	return r.Kind == ReadinessUnverified || r.Kind == ReadinessConnError || r.Kind == ReadinessInvokeError
}

// servicesNeedingAttention counts real services in the 需处理 bucket.
func (u *Core) ServicesNeedingAttention() int {
	if u.State == nil {
		return 0
	}
	toolsByServer := map[string][]apitypes.Tool{}
	for _, t := range u.State.Registry.Tools {
		toolsByServer[t.ServerID] = append(toolsByServer[t.ServerID], t)
	}
	n := 0
	for _, s := range u.State.Registry.Servers {
		if s.Demo {
			continue
		}
		if u.ReadinessForServer(s, toolsByServer[s.ID]).TriageBucket() == TriageAttention {
			n++
		}
	}
	return n
}
