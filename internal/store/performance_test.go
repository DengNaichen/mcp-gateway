package store

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func BenchmarkSQLitePerf(b *testing.B) {
	b.Run("ActivityInsert", func(b *testing.B) { benchmarkActivityInsert(b, benchmarkStore(b)) })
	b.Run("ActivityReads", func(b *testing.B) {
		s := benchmarkStore(b)
		repo := Activity(s)
		now := time.Now()
		plain := json.RawMessage(`{"message":"` + strings.Repeat("fixture text ", 80) + `"}`)
		traced := json.RawMessage(`{"trace":{"root":{"name":"invoke"}}}`)
		if err := s.Tx(func(tx DBTX) error {
			writer := Activity(tx)
			for i := range 24000 {
				row := ActivityRow{ID: fmt.Sprint(i), Time: now.Add(time.Duration(i)), Kind: "config", Detail: plain}
				switch {
				case i < 80:
					row.Kind, row.Detail = "invoke", traced
				case i == 80:
					row.Kind = "agent"
				case i%2 == 0:
					row.Kind = "discover"
				}
				if err := writer.Insert(row); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			b.Fatal(err)
		}
		b.Run("HasTrace", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := repo.Find(ActivityFilter{HasTrace: true, Limit: 20}); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run("LatestAgent", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := repo.LatestAgent(); err != nil {
					b.Fatal(err)
				}
			}
		})
	})
	b.Run("ListApprovals", func(b *testing.B) {
		s := benchmarkStore(b)
		now := time.Now()
		if err := s.Tx(func(tx DBTX) error {
			for i := range 3000 {
				status := "consumed"
				if i < 20 {
					status = "pending"
				}
				id := fmt.Sprint(i)
				if _, err := tx.Exec(`INSERT INTO approvals(id,status,request_hash,protocol,service_id,action,args_redacted,summary,created_at,pending_expires_at)
VALUES(?,?,?,'http','svc','svc.write','{}','fixture',?,?)`, id, status, id, activityTimestamp(now.Add(time.Duration(i))), activityTimestamp(now.Add(time.Hour))); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		for b.Loop() {
			if _, _, err := s.ListApprovals("", "", 50, now); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkActivityInsertFullSync(b *testing.B) {
	s := benchmarkStore(b)
	if _, err := s.Exec("PRAGMA synchronous=FULL"); err != nil {
		b.Fatal(err)
	}
	benchmarkActivityInsert(b, s)
}

func benchmarkActivityInsert(b *testing.B, s *Store) {
	b.Helper()
	repo := Activity(s)
	e := ActivityRow{Time: time.Now(), Kind: "invoke", Status: "success", Detail: json.RawMessage(`{"trace":{"root":{"name":"invoke"}}}`)}
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		e.ID = fmt.Sprint(i)
		if err := repo.Insert(e); err != nil {
			b.Fatal(err)
		}
	}
}

func benchmarkStore(b *testing.B) *Store {
	b.Helper()
	s, err := Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := s.Close(); err != nil {
			b.Error(err)
		}
	})
	return s
}
