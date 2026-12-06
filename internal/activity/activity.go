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
	pulseLoadLimit     = 2000
	PulseBucketCount   = 48
	PulseBucketMinutes = 15
	pulseWindow        = time.Duration(PulseBucketCount*PulseBucketMinutes) * time.Minute
)

// PulseBucket aggregates gateway activity over a 15-minute window.
type PulseBucket struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	Total int       `json:"total"`
	Error int       `json:"error"`
}

type pulseEntry struct {
	time   time.Time
	status string
}

type Service struct {
	mu          sync.RWMutex
	revision    uint64
	latestAgent *Event
	events      []Event
	history     []pulseEntry
	repo        Repository
	encode      func(any) (json.RawMessage, error)
}

func eventFromRow(row store.ActivityRow) Event {
	ev := Event(row)
	ev.Detail = slices.Clone(ev.Detail)
	return ev
}

func New(repo Repository, encode func(any) (json.RawMessage, error)) (*Service, error) {
	rows, err := repo.Recent(pulseLoadLimit)
	if err != nil {
		return nil, err
	}
	latest, err := repo.LatestAgent()
	if err != nil {
		return nil, err
	}
	cutoff := time.Now().Add(-pulseWindow - time.Duration(PulseBucketMinutes)*time.Minute)
	if encode == nil {
		encode = func(detail any) (json.RawMessage, error) { return json.Marshal(detail) }
	}
	s := &Service{repo: repo, encode: encode, events: make([]Event, 0, min(len(rows), recentEventLimit))}
	if latest != nil {
		ev := eventFromRow(*latest)
		s.latestAgent = &ev
	}
	for i, row := range rows {
		if i < recentEventLimit {
			s.events = append(s.events, eventFromRow(row))
		}
		if !row.Time.Before(cutoff) {
			s.history = append(s.history, pulseEntry{time: row.Time, status: row.Status})
		}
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
		bStart := start.Add(time.Duration(i) * pulseSlotDuration)
		buckets[i] = PulseBucket{
			Start: bStart,
			End:   bStart.Add(pulseSlotDuration),
		}
	}

	for _, entry := range s.history {
		if entry.time.Before(start) || !entry.time.Before(end) {
			continue
		}
		idx := int(entry.time.Sub(start) / pulseSlotDuration)
		if idx < 0 || idx >= PulseBucketCount {
			continue
		}
		buckets[idx].Total++
		if entry.status == "error" || entry.status == "failed" {
			buckets[idx].Error++
		}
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
	now, status := e.Time, e.Status
	cutoff := now.Add(-pulseWindow - time.Duration(PulseBucketMinutes)*time.Minute)
	s.mu.Lock()
	s.revision++
	s.events = append([]Event{e}, s.events...)
	if len(s.events) > recentEventLimit {
		s.events = s.events[:recentEventLimit]
	}
	s.history = append([]pulseEntry{{time: now, status: status}}, s.history...)
	kept := s.history[:0]
	for _, item := range s.history {
		if !item.time.Before(cutoff) {
			kept = append(kept, item)
		}
	}
	s.history = kept
	s.mu.Unlock()
}
