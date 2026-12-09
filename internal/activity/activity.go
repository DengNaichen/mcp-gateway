package activity

import (
	"encoding/json"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/DengNaichen/mcp-gateway/core/request"
	"github.com/DengNaichen/mcp-gateway/internal/store"
)

type Event struct {
	ID         string          `json:"id"`
	Time       time.Time       `json:"time"`
	Kind       string          `json:"kind"`
	Status     string          `json:"status"`
	Title      string          `json:"title"`
	DurationMS int64           `json:"duration_ms"`
	Detail     json.RawMessage `json:"detail,omitempty"`
	RepoID     string          `json:"repo_id,omitempty"`
	ServiceID  string          `json:"service_id,omitempty"`
	Protocol   string          `json:"protocol,omitempty"`
	Action     string          `json:"action,omitempty"`
	Decision   string          `json:"decision,omitempty"`
	RuleID     string          `json:"rule_id,omitempty"`
	ApprovalID string          `json:"approval_id,omitempty"`
	SkillID    string          `json:"skill_id,omitempty"`
}

type Repository interface {
	Recent(int) ([]store.ActivityRow, error)
	Find(store.ActivityFilter) ([]store.ActivityRow, error)
	Follow(store.ActivityFilter) (store.ActivityTail, error)
	ByID(string) (store.ActivityRow, error)
	Insert(store.ActivityRow) error
	LatestAgent() (*store.ActivityRow, error)
}

const (
	recentEventLimit   = 100
	PulseBucketCount   = 48
	PulseBucketMinutes = 15
	pulseWindow        = time.Duration(PulseBucketCount*PulseBucketMinutes) * time.Minute
)

type Service struct {
	mu          sync.RWMutex
	revision    uint64
	latestAgent *Event
	events      []Event
	slots       map[int64]*PulseBucket
	repo        Repository
	encode      func(any) (json.RawMessage, error)
}

func eventFromRow(row store.ActivityRow) Event {
	ev := Event(row)
	ev.Detail = slices.Clone(ev.Detail)
	return ev
}

func New(repo Repository, encode func(any) (json.RawMessage, error)) (*Service, error) {
	rows, err := repo.Recent(recentEventLimit)
	if err != nil {
		return nil, err
	}
	latest, err := repo.LatestAgent()
	if err != nil {
		return nil, err
	}
	if encode == nil {
		encode = func(detail any) (json.RawMessage, error) { return json.Marshal(detail) }
	}
	s := &Service{slots: make(map[int64]*PulseBucket), repo: repo, encode: encode, events: make([]Event, 0, min(len(rows), recentEventLimit))}
	if latest != nil {
		ev := eventFromRow(*latest)
		s.latestAgent = &ev
	}
	for _, row := range rows {
		s.events = append(s.events, eventFromRow(row))
	}
	end := PulseSlot(time.Now()).Add(pulseSlotDuration)
	start := end.Add(-pulseWindow)
	filter := store.ActivityFilter{Since: &start, Before: &end, Limit: 256}
	for {
		page, err := repo.Find(filter)
		if err != nil {
			return nil, err
		}
		for _, row := range page {
			s.count(Event(row))
		}
		if len(page) < filter.Limit {
			break
		}
		last := page[len(page)-1]
		filter.Before, filter.BeforeID = &last.Time, last.ID
	}
	return s, nil
}

func (s *Service) LatestAgent() *Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.latestAgent == nil {
		return nil
	}
	ev := *s.latestAgent
	ev.Detail = slices.Clone(ev.Detail)
	return &ev
}

func (s *Service) Revision() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.revision
}

// Timeline captures both bootstrap activity fields and their revision under one lock.
func (s *Service) Timeline(now time.Time) ([]Event, []PulseBucket, uint64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.recent(), s.pulse(now), s.revision
}

func (s *Service) Recent() []Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.recent()
}

func (s *Service) recent() []Event {
	out := make([]Event, len(s.events))
	copy(out, s.events)
	for i := range out {
		out[i].Detail = slices.Clone(out[i].Detail)
	}
	return out
}

const pulseSlotDuration = time.Duration(PulseBucketMinutes) * time.Minute

func PulseSlot(now time.Time) time.Time { return now.Truncate(pulseSlotDuration) }

// Pulse returns 48 15-minute activity buckets covering the 12 hours ending at
// the end of the 15-minute slot containing now.
func (s *Service) Pulse(now time.Time) []PulseBucket {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pulse(now)
}

func (s *Service) pulse(now time.Time) []PulseBucket {
	end := PulseSlot(now).Add(pulseSlotDuration)
	start := end.Add(-pulseWindow)

	buckets := make([]PulseBucket, PulseBucketCount)
	for i := range buckets {
		slot := start.Add(time.Duration(i) * pulseSlotDuration)
		if stored := s.slots[slot.Unix()]; stored != nil {
			buckets[i] = stored.clone()
		}
		buckets[i].Start, buckets[i].End = slot, slot.Add(pulseSlotDuration)
	}
	return buckets
}

func (s *Service) Record(kind, status, title string, started time.Time, detail any) {
	s.RecordAudit(kind, status, title, started, request.AuditMeta{}, detail)
}

func (s *Service) RecordAudit(kind, status, title string, started time.Time, meta request.AuditMeta, detail any) {
	b, err := s.encode(detail)
	if err != nil {
		slog.Error("encode activity", "error", err)
		return
	}

	now := time.Now().UTC()
	e := Event{ID: uuid.NewString(), Time: now, Kind: kind, Status: status, Title: title, DurationMS: time.Since(started).Milliseconds(), Detail: slices.Clone(b),
		RepoID: meta.RepoID, ServiceID: meta.ServiceID, Protocol: meta.Protocol,
		Action: meta.Action, Decision: meta.Decision, RuleID: meta.RuleID, ApprovalID: meta.ApprovalID, SkillID: meta.SkillID,
	}
	s.publish(e)
	if err := s.repo.Insert(store.ActivityRow(e)); err != nil {
		slog.Error("persist activity log", "error", err)
		return
	}
	s.observeAgent(e)
}

// Publish adds a row to the in-memory timeline and pulse.
func (s *Service) Publish(row store.ActivityRow) {
	e := eventFromRow(row)
	s.publish(e)
	s.observeAgent(e)
}

func (s *Service) observeAgent(e Event) {
	if e.Kind != "agent" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if last := s.latestAgent; last == nil || e.Time.After(last.Time) || e.Time.Equal(last.Time) && e.ID > last.ID {
		s.latestAgent = &e
	}
}

func (s *Service) publish(e Event) {
	s.mu.Lock()
	s.revision++
	s.events = append([]Event{e}, s.events...)
	if len(s.events) > recentEventLimit {
		s.events = s.events[:recentEventLimit]
	}
	s.count(e)
	cutoff := PulseSlot(time.Now()).Add(pulseSlotDuration - pulseWindow).Unix()
	for slot := range s.slots {
		if slot < cutoff {
			delete(s.slots, slot)
		}
	}
	s.mu.Unlock()
}
