package activity

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/store"

	"github.com/google/uuid"
)

type blockedRepository struct {
	entered chan struct{}
	release chan struct{}
}

func (r *blockedRepository) Recent(int) ([]store.ActivityRow, error) { return nil, nil }
func (r *blockedRepository) Find(store.ActivityFilter) ([]store.ActivityRow, error) {
	return nil, nil
}
func (r *blockedRepository) Follow(store.ActivityFilter) (store.ActivityTail, error) {
	return store.ActivityTail{}, nil
}
func (r *blockedRepository) ByID(string) (store.ActivityRow, error) {
	return store.ActivityRow{}, store.ErrNotFound
}
func (r *blockedRepository) LatestAgent() (*store.ActivityRow, error) {
	return nil, nil
}
func (r *blockedRepository) Insert(store.ActivityRow) error {
	close(r.entered)
	<-r.release
	return nil
}

func TestRecordPublishesWithoutHoldingLockDuringDatabaseWrite(t *testing.T) {
	repo := &blockedRepository{make(chan struct{}), make(chan struct{})}
	s, err := New(repo, nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		s.Record("invoke", "ok", "hello", time.Now(), map[string]string{"value": "original"})
		close(done)
	}()
	<-repo.entered
	defer func() { close(repo.release); <-done }()
	recent := make(chan []Event, 1)
	go func() { recent <- s.Recent() }()
	select {
	case events := <-recent:
		if len(events) != 1 {
			t.Fatalf("cache: %+v", events)
		}
		if _, err := uuid.Parse(events[0].ID); err != nil {
			t.Fatalf("ID is not UUID: %v", err)
		}
		events[0].Detail[0] = '!'
		if s.Recent()[0].Detail[0] == '!' {
			t.Fatal("cache exposes mutable event detail")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("activity read blocked on database write")
	}
}

func TestRecordRetentionAndReload(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s, err := New(store.Activity(db), nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 104; i++ {
		s.Record("invoke", "ok", "event", time.Now(), i)
	}
	// SQLite breaks ties by UUID. Give the newest event its own clock tick
	// so the reload assertion compares an unambiguous head.
	time.Sleep(20 * time.Millisecond)
	s.Record("invoke", "ok", "event", time.Now(), 104)
	events := s.Recent()
	if len(events) != 100 {
		t.Fatalf("retention: %d", len(events))
	}
	seen := map[string]bool{}
	for _, e := range events {
		if seen[e.ID] {
			t.Fatal("duplicate ID")
		}
		seen[e.ID] = true
	}
	reloaded, err := New(store.Activity(db), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Recent(); len(got) != 100 || got[0].ID != events[0].ID {
		t.Fatal("persisted activity differs")
	}
	pulse := reloaded.Pulse(time.Now())
	if len(pulse) != PulseBucketCount {
		t.Fatalf("pulse buckets = %d, want %d", len(pulse), PulseBucketCount)
	}
	totalPulse := 0
	for _, b := range pulse {
		totalPulse += b.Total
	}
	if totalPulse != 105 {
		t.Fatalf("pulse total = %d, want 105 (beyond recent 100 cap)", totalPulse)
	}
	if latest := reloaded.LatestAgent(); latest != nil {
		t.Fatalf("expected nil latest agent, got %+v", latest)
	}
	reloaded.Record("agent", "ok", "discover", time.Now(), map[string]string{"intent": "search"})
	reloaded.Record("invoke", "ok", "call", time.Now(), nil)
	latest := reloaded.LatestAgent()
	if latest == nil || latest.Kind != "agent" || latest.Title != "discover" {
		t.Fatalf("latest agent mismatch: %+v", latest)
	}
}

func TestQueryCapsPageSizeAndContinuesPastRecentCache(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := store.Activity(db)
	now := time.Now()
	for i := range 501 {
		e := store.ActivityRow{ID: uuid.NewString(), Time: now.Add(time.Duration(i) * time.Nanosecond), Detail: []byte("null")}
		if err := repo.Insert(e); err != nil {
			t.Fatal(err)
		}
	}
	s, err := New(repo, nil)
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.Query(Filter{})
	if err != nil || len(first.Items) != 100 || !first.HasMore {
		t.Fatalf("default page: items=%d, hasMore=%v, err=%v", len(first.Items), first.HasMore, err)
	}
	full, err := s.Query(Filter{Limit: 999})
	if err != nil || len(full.Items) != 500 || !full.HasMore {
		t.Fatalf("capped page: items=%d, hasMore=%v, err=%v", len(full.Items), full.HasMore, err)
	}
	last, err := s.Query(Filter{Before: full.NextCursor})
	if err != nil || len(last.Items) != 1 || last.HasMore || !now.Equal(last.Items[0].Time) {
		t.Fatalf("oldest row after cursor: %+v, %v", last, err)
	}
}

// delayedRepository parks the insert of the event titled hold, after the
// event took its time and before it is committed.
type delayedRepository struct {
	store.ActivityRepository
	hold             string
	entered, release chan struct{}
}

func (r *delayedRepository) Insert(row store.ActivityRow) error {
	if row.Title == r.hold {
		close(r.entered)
		<-r.release
	}
	return r.ActivityRepository.Insert(row)
}

func eventTitles(page EventPage) []string {
	out := []string{}
	for _, e := range page.Items {
		out = append(out, e.Title)
	}
	return out
}

// An event takes its time before it is inserted, so it can be committed after
// an event with a later time. A follower that has already read the later one
// must still receive it on the next poll.
func TestFollowDeliversAnEventCommittedAfterALaterOne(t *testing.T) {
	for name, fromEvent := range map[string]bool{"from a timestamp": false, "from the cursor of an event": true} {
		t.Run(name, func(t *testing.T) {
			db, err := store.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			repo := &delayedRepository{ActivityRepository: store.Activity(db), hold: "first", entered: make(chan struct{}), release: make(chan struct{})}
			s, err := New(repo, nil)
			if err != nil {
				t.Fatal(err)
			}
			query := func(f Filter) EventPage {
				t.Helper()
				page, err := s.Query(f)
				if err != nil {
					t.Fatal(err)
				}
				return page
			}
			began := time.Now().UTC().Format(time.RFC3339Nano)
			time.Sleep(time.Millisecond)
			committed := make(chan struct{})
			go func() {
				s.Record("invoke", "ok", "first", time.Now(), nil)
				close(committed)
			}()
			<-repo.entered
			// Ensure distinct timestamps even on coarse Windows clocks.
			time.Sleep(20 * time.Millisecond)
			s.Record("invoke", "ok", "second", time.Now(), nil)

			// Polled while "first" is still uncommitted.
			page := query(Filter{After: began})
			if got := eventTitles(page); !slices.Equal(got, []string{"second"}) {
				t.Fatalf("first poll: %v", got)
			}
			if fromEvent {
				// A follower that starts from the newest event it has shown.
				if page = query(Filter{After: Cursor(page.Items[0])}); len(page.Items) != 0 {
					t.Fatalf("poll after the newest event: %v", eventTitles(page))
				}
			}
			close(repo.release)
			<-committed

			page = query(Filter{After: page.NextCursor})
			if got := eventTitles(page); !slices.Equal(got, []string{"first"}) {
				t.Fatalf("the event committed after a later one was skipped: %v", got)
			}
			if page = query(Filter{After: page.NextCursor}); len(page.Items) != 0 || page.NextCursor == "" {
				t.Fatalf("drained follower: %v cursor=%q", eventTitles(page), page.NextCursor)
			}
			// History stays ordered by time.
			if got := eventTitles(query(Filter{})); !slices.Equal(got, []string{"second", "first"}) {
				t.Fatalf("history: %v", got)
			}
		})
	}
}

func TestQueryCursorForms(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s, err := New(store.Activity(db), nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Record("invoke", "ok", "one", time.Now(), nil)
	one := s.Recent()[0]
	for _, after := range []string{"seq:0", "seq:1", "seq:99", Cursor(one), one.Time.Format(time.RFC3339Nano), "2026-01-01T00:00:00Z"} {
		page, err := s.Query(Filter{After: after})
		if err != nil || !strings.HasPrefix(page.NextCursor, "seq:") {
			t.Errorf("after=%q: %+v, %v", after, page, err)
		}
	}
	for _, f := range []Filter{
		{After: "seq:"}, {After: "seq:-1"}, {After: "seq:one"}, {After: "seq:1|" + one.ID}, {After: "1"}, {After: "2026-01-01T00:00:00Z|"},
		// A follow position is not a time: it cannot bound older events.
		{Before: "seq:1"}, {Before: "invalid"}, {Limit: -1},
	} {
		if _, err := s.Query(f); !errors.Is(err, ErrInvalidQuery) {
			t.Errorf("%+v: err=%v, want ErrInvalidQuery", f, err)
		}
	}
	// A page that is not following pages back in time with a time cursor.
	s.Record("invoke", "ok", "two", time.Now(), nil)
	page, err := s.Query(Filter{Limit: 1})
	if err != nil || !page.HasMore || page.NextCursor != Cursor(s.Recent()[0]) {
		t.Fatalf("history page: %+v, %v", page, err)
	}
	if older, err := s.Query(Filter{Before: page.NextCursor}); err != nil || !slices.Equal(eventTitles(older), []string{"one"}) || older.NextCursor != "" {
		t.Fatalf("older page: %+v, %v", older, err)
	}
}
