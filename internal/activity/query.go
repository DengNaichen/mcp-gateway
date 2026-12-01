package activity

import (
	"errors"
	"strings"
	"time"

	"gatewaylab/internal/store"
)

var (
	ErrInvalidQuery = errors.New("invalid activity query")
	ErrNotFound     = errors.New("activity event not found")
)

// Filter selects audit events. Before and After each take an RFC3339Nano
// timestamp or a "time|id" cursor and are exclusive.
//
// Without After, events come newest first and NextCursor continues to older
// events through Before. With After, events come oldest first so a follower
// never skips a burst larger than one page, and NextCursor is always set: pass
// it back as the next After to read only events that arrived since.
type Filter struct {
	Actor, RepoID, ServiceID, Protocol, Decision, Status, Query, Before, Action, SkillID string
	Kind, RuleID, ApprovalID, After                                                      string
	Limit                                                                                int
}

type EventPage struct {
	Items      []Event
	NextCursor string
	HasMore    bool
}

// Cursor addresses e in Filter.Before and Filter.After.
func Cursor(e Event) string { return e.Time.Format(time.RFC3339Nano) + "|" + e.ID }

func parseCursor(value string) (time.Time, string, error) {
	stamp, id, compound := strings.Cut(value, "|")
	parsed, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil || compound && (id == "" || strings.Contains(id, "|")) {
		return time.Time{}, "", ErrInvalidQuery
	}
	return parsed, id, nil
}

// Event returns one persisted event, or ErrNotFound.
func (s *Service) Event(id string) (Event, error) {
	row, err := s.repo.ByID(id)
	if errors.Is(err, store.ErrNotFound) {
		return Event{}, ErrNotFound
	}
	if err != nil {
		return Event{}, err
	}
	return eventFromRow(row), nil
}

func (s *Service) Query(f Filter) (EventPage, error) {
	limit := f.Limit
	if limit < 0 {
		return EventPage{}, ErrInvalidQuery
	}
	if limit == 0 {
		limit = recentEventLimit
	}
	limit = min(limit, 500)
	filter := store.ActivityFilter{
		Actor: f.Actor, RepoID: f.RepoID, ServiceID: f.ServiceID,
		Protocol: f.Protocol, Decision: f.Decision, Status: f.Status, Query: f.Query,
		Action: f.Action, SkillID: f.SkillID,
		Kind: f.Kind, RuleID: f.RuleID, ApprovalID: f.ApprovalID, Limit: limit + 1,
	}
	if f.Before != "" {
		parsed, id, err := parseCursor(f.Before)
		if err != nil {
			return EventPage{}, err
		}
		filter.Before, filter.BeforeID = &parsed, id
	}
	if f.After != "" {
		parsed, id, err := parseCursor(f.After)
		if err != nil {
			return EventPage{}, err
		}
		filter.After, filter.AfterID, filter.Ascending = &parsed, id, true
	}
	rows, err := s.repo.Find(filter)
	if err != nil {
		return EventPage{}, err
	}
	page := EventPage{Items: make([]Event, 0, min(len(rows), limit)), HasMore: len(rows) > limit}
	for _, row := range rows[:min(len(rows), limit)] {
		page.Items = append(page.Items, eventFromRow(row))
	}
	switch {
	case filter.Ascending && len(page.Items) == 0:
		page.NextCursor = f.After
	case filter.Ascending || page.HasMore:
		page.NextCursor = Cursor(page.Items[len(page.Items)-1])
	}
	return page, nil
}
