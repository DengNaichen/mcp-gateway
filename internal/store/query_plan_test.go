package store

import (
	"strings"
	"testing"
	"time"
)

func TestActivityQueryPlans(t *testing.T) {
	s := openTestStore(t)
	assertQueryPlan(t, s, latestAgentActivity, "SEARCH activity USING INDEX activity_by_kind_time_id")
	q, args := (ActivityFilter{Kind: "invoke", Limit: 20}).findQuery()
	assertQueryPlan(t, s, q, "SEARCH activity USING INDEX activity_by_kind_time_id", args...)
	now := time.Now()
	q, args = (ActivityFilter{Since: &now, Limit: 256}).findQuery()
	assertQueryPlan(t, s, q, "SEARCH activity USING INDEX activity_by_time_id", args...)
	q, args = (ActivityFilter{RequestHost: "agent:codex", Since: &now, Until: &now, Limit: 20}).findQuery()
	assertQueryPlan(t, s, q, "SEARCH activity USING INDEX activity_by_host_time_id", args...)
	q, args = (ActivityFilter{HasTrace: true, Limit: 20}).findQuery()
	assertQueryPlan(t, s, q, "SEARCH activity USING INDEX activity_by_trace_time_id", args...)
}

func TestApprovalQueryPlans(t *testing.T) {
	s := openTestStore(t)
	// The unfiltered list walks the ordering index and stops at LIMIT.
	assertQueryPlan(t, s, allApprovalsQuery, "SCAN approvals USING INDEX approvals_pending_first", 50)
	assertQueryPlan(t, s, approvalsByStatusQuery, "SEARCH approvals USING INDEX approvals_status_created", "pending", 50)
	plan := assertQueryPlan(t, s, hasExpiredApprovalsQuery, "SEARCH approvals USING COVERING INDEX approvals_pending_expiry", activityTimestamp(time.Now()))
	for _, index := range []string{"approvals_approved_expiry", "approvals_lease_expiry"} {
		if !strings.Contains(plan, "SEARCH approvals USING COVERING INDEX "+index) {
			t.Fatalf("expiry check does not use %s:\n%s", index, plan)
		}
	}
}

func assertQueryPlan(t *testing.T, s *Store, query, want string, args ...any) string {
	t.Helper()
	rows, err := s.reader.Query("EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var result []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		result = append(result, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	plan := strings.Join(result, "\n")
	t.Logf("%s\n%s", want, plan)
	if !strings.Contains(plan, want) || strings.Contains(plan, "TEMP B-TREE") {
		t.Fatalf("expected %q and no temporary sort, got:\n%s", want, plan)
	}
	return plan
}
