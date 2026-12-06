package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"
)

// approvalNow is the clock for TTL rendering; tests pin it.
var ApprovalNow = time.Now

const ApprovalStatusPending = "pending"

func parseApprovalTime(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// pendingApprovals returns pending approvals, newest first.
func PendingApprovals(state *apitypes.Bootstrap) []apitypes.Approval {
	if state == nil {
		return nil
	}
	out := make([]apitypes.Approval, 0, len(state.Approvals))
	for _, a := range state.Approvals {
		if a.Status == ApprovalStatusPending {
			out = append(out, a)
		}
	}
	slices.SortStableFunc(out, func(a, b apitypes.Approval) int {
		ta, _ := parseApprovalTime(a.CreatedAt)
		tb, _ := parseApprovalTime(b.CreatedAt)
		return tb.Compare(ta)
	})
	return out
}

// approvalDeadline is the moment the current approval stage lapses: the
// pending window for pending approvals, the use window once approved.
func approvalDeadline(a apitypes.Approval) (time.Time, bool) {
	switch a.Status {
	case ApprovalStatusPending:
		return parseApprovalTime(a.PendingExpiresAt)
	case "approved":
		return parseApprovalTime(a.ExpiresAt)
	}
	return time.Time{}, false
}

func ApprovalExpired(a apitypes.Approval, now time.Time) bool {
	if a.Status == "expired" {
		return true
	}
	deadline, ok := approvalDeadline(a)
	return ok && !now.Before(deadline)
}

// approvalTTLLabel renders the remaining time ("4m 12s left") or "expired".
func ApprovalTTLLabel(a apitypes.Approval, now time.Time) string {
	if ApprovalExpired(a, now) {
		return i18n.T("approval.expired")
	}
	deadline, ok := approvalDeadline(a)
	if !ok {
		return ""
	}
	left := deadline.Sub(now).Round(time.Second)
	var span string
	switch {
	case left >= time.Hour:
		span = fmt.Sprintf("%dh %dm", int(left.Hours()), int(left.Minutes())%60)
	case left >= time.Minute:
		span = fmt.Sprintf("%dm %ds", int(left.Minutes()), int(left.Seconds())%60)
	default:
		span = fmt.Sprintf("%ds", int(left.Seconds()))
	}
	return i18n.T("approval.ttl-left", span)
}

func approvalRepoLabel(a apitypes.Approval) string {
	if a.RepoName != "" {
		return a.RepoName
	}
	if a.RepoID != "" {
		return a.RepoID
	}
	return i18n.T("policy.repo-unbound")
}

// approvalSourceLine is the redacted one-line origin: client / repo / service / action.
func ApprovalSourceLine(a apitypes.Approval) string {
	var parts []string
	if a.Agent != "" {
		parts = append(parts, a.Agent)
	}
	parts = append(parts, approvalRepoLabel(a))
	for _, p := range []string{a.ServiceID, a.Action} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, " / ")
}

// OpenLogsApproval jumps to Logs filtered to decision=approve with the given
// approval selected in the review queue.
func (u *Core) OpenLogsApproval(approvalID string) {
	u.ViewMode = ViewLogs
	u.Nav.openLogsApproval(approvalID)
}
