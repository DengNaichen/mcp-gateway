package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestWALReadersAndWriter(t *testing.T) {
	s := openTestStore(t)
	checkPragmas(t, s.DB)
	// Pin and inspect every reader connection so DSN options are tested on
	// fresh connections as well as the first one.
	for range s.reader.Stats().MaxOpenConnections {
		conn, err := s.reader.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		checkPragmas(t, conn)
		if _, err := conn.ExecContext(t.Context(), "DELETE FROM activity"); err == nil {
			t.Fatal("write on reader connection succeeded")
		}
	}
}

func checkPragmas(t *testing.T, db interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}) {
	t.Helper()
	for pragma, want := range map[string]string{
		"journal_mode": "wal", "synchronous": "1", "cache_size": "-16000", "busy_timeout": "5000", "foreign_keys": "1",
	} {
		var got string
		if err := db.QueryRowContext(t.Context(), "PRAGMA "+pragma).Scan(&got); err != nil || got != want {
			t.Fatalf("%s = %s, want %s (%v)", pragma, got, want, err)
		}
	}
}

func TestWALReadersWhileWriterIsOpen(t *testing.T) {
	s := openTestStore(t)
	repo := Activity(s)
	now := time.Now()
	if _, err := s.FindOrCreateApproval(ApprovalRow{Approval: Approval{ID: "approval", ArgsRedacted: "{}"}}, now, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := s.Tx(func(tx DBTX) error {
		e := ActivityRow{ID: "uncommitted", Kind: "invoke", Time: now, Detail: []byte(`{"trace":{}}`)}
		if err := Activity(tx).Insert(e); err != nil {
			return err
		}
		done := make(chan error, 1)
		go func() {
			_, err := repo.ByID(e.ID)
			if !errors.Is(err, ErrNotFound) {
				done <- fmt.Errorf("uncommitted activity visible: %v", err)
				return
			}
			if a, err := s.ApprovalByID("approval", now); err != nil || a.Status != "pending" {
				done <- fmt.Errorf("ApprovalByID: %v, %w", a.Status, err)
				return
			}
			if rows, pending, err := s.ListApprovals("", "", 1, now); err != nil || len(rows) != 1 || pending != 1 {
				done <- fmt.Errorf("ListApprovals: %v, pending %d, %w", rows, pending, err)
				return
			}
			done <- nil
		}()
		select {
		case err := <-done:
			return err
		case <-time.After(3 * time.Second):
			return errors.New("read blocked behind writer")
		}
	}); err != nil {
		t.Fatal(err)
	}
	if row, err := repo.ByID("uncommitted"); err != nil || row.ID != "uncommitted" {
		t.Fatalf("committed activity: %v, %v", row, err)
	}
}

func TestWALConcurrentActivityFollow(t *testing.T) {
	s := openTestStore(t)
	repo := Activity(s)
	var writers sync.WaitGroup
	for w := range 4 {
		writers.Go(func() {
			for i := range 25 {
				err := repo.Insert(ActivityRow{ID: fmt.Sprintf("%d-%d", w, i), Kind: "invoke",
					Time: time.Unix(int64(25-i), 0), Detail: []byte(`{"trace":{}}`)})
				if err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	defer writers.Wait()
	seen := map[string]bool{}
	filter := ActivityFilter{HasTrace: true, Limit: 7}
	deadline := time.Now().Add(5 * time.Second)
	for len(seen) < 100 && time.Now().Before(deadline) {
		tail, err := repo.Follow(filter)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range tail.Rows {
			if seen[row.ID] {
				t.Fatalf("duplicate event %s", row.ID)
			}
			seen[row.ID] = true
		}
		filter.AfterSeq = tail.Next
		if len(tail.Rows) == 0 {
			time.Sleep(time.Millisecond)
		}
	}
	if len(seen) != 100 || filter.AfterSeq != 100 {
		t.Fatalf("follow returned %d events through sequence %d", len(seen), filter.AfterSeq)
	}
}

func TestV14BackfillsActivityTrace(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	legacy, err := sql.Open("sqlite", filepath.Join(dir, "gateway.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacy.Exec(`
DROP INDEX activity_by_kind_time_id;
DROP INDEX activity_by_trace_time_id;
ALTER TABLE activity DROP COLUMN has_trace;
DROP INDEX approvals_pending_first;
DROP INDEX approvals_pending_expiry;
DROP INDEX approvals_approved_expiry;
DROP INDEX approvals_lease_expiry;
DROP INDEX approvals_status_created;
CREATE INDEX approvals_status_created ON approvals(status,created_at DESC);
INSERT INTO activity(id,time,kind,status,title,duration_ms,detail) VALUES
('old-trace','2026-01-01T00:00:00.000000000Z','invoke','success','',0,'{"trace":{"root":{}}}'),
('old-plain','2026-01-01T00:00:00.000000000Z','invoke','success','',0,'{}'),
('old-config','2026-01-01T00:00:00.000000000Z','config','success','',0,'{"trace":{}}');
PRAGMA user_version=13;
`)
	if closeErr := legacy.Close(); err != nil || closeErr != nil {
		t.Fatalf("create v13 fixture: %v, %v", err, closeErr)
	}
	for attempt := range 2 {
		s, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		repo := Activity(s)
		if attempt == 0 {
			if err := repo.Insert(ActivityRow{ID: "new-trace", Kind: "schema", Time: time.Now(), Detail: []byte(`{"trace":{}}`)}); err != nil {
				t.Fatal(err)
			}
		}
		traced, err := repo.Find(ActivityFilter{HasTrace: true, Limit: 5})
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, row := range traced {
			ids = append(ids, row.ID)
		}
		if !reflect.DeepEqual(ids, []string{"new-trace", "old-trace"}) {
			t.Fatalf("attempt %d trace ids = %v", attempt, ids)
		}
		all, err := repo.Recent(5)
		if err != nil || len(all) != 4 || string(traced[1].Detail) != `{"trace":{"root":{}}}` {
			t.Fatalf("migration changed rows: %v, %v", all, err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
