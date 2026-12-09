package store

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestApprovalLeaseRecoveryAfterRestart(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)
	a, err := s.FindOrCreateApproval(ApprovalRow{Approval: Approval{ID: "apv_fixture", ArgsRedacted: "{}"}, RequestHash: "hash"}, now, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	// Approval just before the pending deadline gets a fresh five minutes.
	approvedAt := now.Add(30*time.Minute - time.Nanosecond)
	a, err = s.Decide(a.ID, "approved", "admin", "reviewed", approvedAt, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	claimedAt := approvedAt.Add(5*time.Minute - time.Nanosecond)
	if err := s.ClaimApprovedForExecution(a.ID, "hash", claimedAt, "lease", time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkConsumed(a.ID, "wrong lease", claimedAt); !errors.Is(err, ErrApprovalState) {
		t.Fatalf("wrong lease: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	deadline := claimedAt.Add(time.Minute)
	before, err := s.ApprovalByID(a.ID, deadline.Add(-time.Nanosecond))
	if err != nil || before.Status != "executing" {
		t.Fatalf("before deadline: %+v %v", before, err)
	}
	rows, pending, err := s.ListApprovals("consumed", "", 1, deadline)
	if err != nil || pending != 0 || len(rows) != 1 || rows[0].ConsumedAt != activityTimestamp(deadline) || !strings.Contains(rows[0].DecisionNote, "lease expired") {
		t.Fatalf("lease recovery: %+v %d %v", rows, pending, err)
	}
	if err := s.MarkConsumed(a.ID, "lease", deadline.Add(time.Minute)); err != nil {
		t.Fatalf("late finalization of same lease: %v", err)
	}
	if err := s.ClaimApprovedForExecution(a.ID, "hash", deadline, "another lease", time.Minute); !errors.Is(err, ErrApprovalState) {
		t.Fatalf("reused recovered lease: %v", err)
	}
}

func TestV12PreservesApprovalRows(t *testing.T) {
	s := openTestStore(t)
	// Recreate the v11 approval schema in a disposable database.
	if _, err := s.Exec(`
DROP INDEX approvals_agent_status;
DROP INDEX activity_by_trace_time_id;
ALTER TABLE activity DROP COLUMN has_trace;
ALTER TABLE activity ADD COLUMN actor TEXT NOT NULL DEFAULT 'developer';
ALTER TABLE approvals ADD COLUMN actor TEXT NOT NULL DEFAULT 'developer';
CREATE INDEX approvals_actor_status ON approvals(actor,status);
INSERT INTO approvals(id,status,request_hash,agent,protocol,service_id,action,args_redacted,summary,created_at,pending_expires_at,decided_by)
VALUES('apv_history','consumed','old-hash','codex','http','svc','svc.write','{}','saved approval','','','local');
PRAGMA user_version=11;
`); err != nil {
		t.Fatal(err)
	}
	if err := migrateDatabase(s.DB); err != nil {
		t.Fatal(err)
	}
	got, err := s.ApprovalByID("apv_history", time.Now())
	if err != nil || got.Status != "consumed" || got.Agent != "codex" || got.DecidedBy != "local" || got.Summary != "saved approval" {
		t.Fatalf("historical approval changed: %+v, %v", got, err)
	}
}

func TestListApprovalsOrderAndExpiry(t *testing.T) {
	s := openTestStore(t)
	now := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)
	add := func(id string, created time.Time, ttl time.Duration) {
		t.Helper()
		_, err := s.FindOrCreateApproval(ApprovalRow{Approval: Approval{ID: id, ArgsRedacted: "{}"}, RequestHash: id}, created, ttl)
		if err != nil {
			t.Fatal(err)
		}
	}
	add("expired-pending", now, 2*time.Minute)
	add("pending-a", now, 10*time.Minute)
	add("pending-z", now, 10*time.Minute)
	add("expired-approved", now.Add(time.Minute), 10*time.Minute)
	add("denied", now.Add(time.Minute), 10*time.Minute)
	if _, err := s.Decide("expired-approved", "approved", "local", "", now.Add(time.Minute), time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Decide("denied", "denied", "local", "", now.Add(time.Minute), 0); err != nil {
		t.Fatal(err)
	}

	boundary := now.Add(2 * time.Minute)
	row, err := s.ApprovalByID("expired-pending", boundary)
	if err != nil || row.Status != "expired" {
		t.Fatalf("point lookup at deadline: %v, %v", row.Status, err)
	}
	// A later caller supplying an earlier timestamp still sees the materialized expiration.
	row, err = s.ApprovalByID("expired-approved", now)
	if err != nil || row.Status != "expired" {
		t.Fatalf("expiration did not persist: %v, %v", row.Status, err)
	}

	for _, tc := range []struct {
		status string
		limit  int
		ids    []string
	}{
		{"", 4, []string{"pending-z", "pending-a", "expired-approved", "denied"}},
		{"", 1, []string{"pending-z"}},
		{"pending", 5, []string{"pending-z", "pending-a"}},
		{"expired", 5, []string{"expired-approved", "expired-pending"}},
	} {
		rows, pending, err := s.ListApprovals(tc.status, "", tc.limit, boundary)
		if err != nil || pending != 2 || len(rows) != len(tc.ids) {
			t.Fatalf("status %q, limit %d: %v, pending %d, %v", tc.status, tc.limit, rows, pending, err)
		}
		for i, row := range rows {
			if row.ID != tc.ids[i] {
				t.Fatalf("status %q, item %d: got %q, want %q", tc.status, i, row.ID, tc.ids[i])
			}
		}
	}
}

func TestApprovalSnapshotTransitions(t *testing.T) {
	s := openTestStore(t)
	now := time.Date(2026, 10, 10, 0, 1, 0, 0, time.UTC)
	var previous uint64
	expect := func(at time.Time, status string, pending int, changed bool) {
		t.Helper()
		rows, count, revision, err := s.ApprovalSnapshot(1, at)
		if err != nil || len(rows) != 1 || rows[0].Status != status || count != pending || (revision > previous) != changed {
			t.Fatalf("snapshot: rows=%+v pending=%d revision=%d previous=%d error=%v", rows, count, revision, previous, err)
		}
		previous = revision
	}
	create := func(id string, at time.Time) ApprovalRow {
		t.Helper()
		a, err := s.FindOrCreateApproval(ApprovalRow{Approval: Approval{ID: id, ArgsRedacted: "{}"}, RequestHash: id}, at, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	decide := func(id, decision string) {
		t.Helper()
		if _, err := s.Decide(id, decision, "admin", "", now, time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	claim := func(id string) {
		t.Helper()
		if err := s.ClaimApprovedForExecution(id, id, now, "lease", time.Minute); err != nil {
			t.Fatal(err)
		}
	}

	create("first", now)
	expect(now, "pending", 1, true)
	create("first", now)
	expect(now, "pending", 1, false)
	decide("first", "approved")
	expect(now, "approved", 0, true)
	claim("first")
	expect(now, "executing", 0, true)
	if err := s.MarkConsumed("first", "lease", now); err != nil {
		t.Fatal(err)
	}
	expect(now, "consumed", 0, true)

	create("lease-expiry", now)
	decide("lease-expiry", "approved")
	claim("lease-expiry")
	expect(now, "executing", 0, true)
	expect(now.Add(time.Minute-time.Nanosecond), "executing", 0, false)
	expect(now.Add(time.Minute), "consumed", 0, true)

	now = now.Add(2 * time.Minute)
	create("older", now)
	decide("older", "approved")
	now = now.Add(30 * time.Second)
	create("newer", now)
	decide("newer", "approved")
	expect(now, "approved", 0, true)
	// The earlier deadline is outside the one-row page. Expiry still changes
	// the snapshot revision and keeps the newer approval in the response.
	expect(now.Add(30*time.Second), "approved", 0, true)
	if err := s.RevokeApproved("newer", "newer", now.Add(30*time.Second)); err != nil {
		t.Fatal(err)
	}
	expect(now.Add(30*time.Second), "denied", 0, true)
}

func TestPendingQueueBeyondBootstrapPreview(t *testing.T) {
	s := openTestStore(t)
	now := time.Now()
	for i := range 51 {
		id := fmt.Sprintf("queued-%02d", i)
		_, err := s.FindOrCreateApproval(ApprovalRow{Approval: Approval{ID: id, Agent: fmt.Sprint(i % 3), ArgsRedacted: "{}"}, RequestHash: id}, now, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
	}
	preview, total, _, err := s.ApprovalSnapshot(50, now)
	if err != nil || total != 51 || len(preview) != 50 {
		t.Fatalf("preview=%d total=%d err=%v", len(preview), total, err)
	}
	last, _, err := s.ListApprovals("pending", preview[49].ID, 50, now)
	if err != nil || len(last) != 1 || last[0].ID != "queued-00" {
		t.Fatalf("tail=%v err=%v", last, err)
	}
}
