package activity

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/store"
)

var (
	ErrInvalidQuery = errors.New("invalid activity query")
	ErrNotFound     = errors.New("activity event not found")
)

// Filter selects audit events.
//
// Without After, events come newest first. Before takes an RFC3339Nano
// timestamp or a "time|id" cursor, is exclusive, and NextCursor continues to
// older events through it.
//
// With After, the query follows the log: events come in the order they were
// committed, so a burst larger than one page drains in order, and NextCursor
// is always set. Pass it back as the next After to read exactly the events
// committed since, each once. After also takes an RFC3339Nano timestamp or a
// "time|id" cursor as a starting point: the follow then begins at the first
// event committed with a later time. Only the returned NextCursor is safe to
// keep following with, because an event can be committed after one that
// carries a later time.
type Filter struct {
	RepoID, ServiceID, Protocol, Decision, Status, Query, Before, Action, SkillID string
	RequestHost, Since, Until                                                     string
	Kind, RuleID, ApprovalID, After                                               string
	HasTrace                                                                      bool
	Limit                                                                         int
}

type EventPage struct {
	Items      []Event
	NextCursor string
	HasMore    bool
}

// Cursor addresses e in Filter.Before, and in Filter.After as a starting point.
func Cursor(e Event) string { return e.Time.Format(time.RFC3339Nano) + "|" + e.ID }

func parseCursor(value string) (time.Time, string, error) {
	stamp, id, compound := strings.Cut(value, "|")
	parsed, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil || compound && (id == "" || strings.Contains(id, "|")) {
		return time.Time{}, "", ErrInvalidQuery
	}
	return parsed, id, nil
}

// followPrefix marks the NextCursor of an After page: a position in commit
// order rather than a time.
const followPrefix = "seq:"

func followCursor(position int64) string {
	return followPrefix + strconv.FormatInt(position, 10)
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
		RepoID: f.RepoID, ServiceID: f.ServiceID,
		Protocol: f.Protocol, Decision: f.Decision, Status: f.Status, Query: f.Query,
		Action: f.Action, SkillID: f.SkillID,
		Kind: f.Kind, RuleID: f.RuleID, ApprovalID: f.ApprovalID, HasTrace: f.HasTrace, Limit: limit,
	}
	filter.RequestHost = f.RequestHost
	for _, dest := range []struct {
		raw   string
		field **time.Time
	}{{f.Since, &filter.Since}, {f.Until, &filter.Until}} {
		if dest.raw == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339Nano, dest.raw)
		if err != nil {
			return EventPage{}, ErrInvalidQuery
		}
		*dest.field = &t
	}
	if f.Before != "" {
		parsed, id, err := parseCursor(f.Before)
		if err != nil {
			return EventPage{}, err
		}
		filter.Before, filter.BeforeID = &parsed, id
	}
	if f.After != "" {
		return s.follow(filter, f.After)
	}
	filter.Limit = limit + 1
	rows, err := s.repo.Find(filter)
	if err != nil {
		return EventPage{}, err
	}
	page := EventPage{Items: make([]Event, 0, min(len(rows), limit)), HasMore: len(rows) > limit}
	for _, row := range rows[:min(len(rows), limit)] {
		page.Items = append(page.Items, eventFromRow(row))
	}
	if page.HasMore {
		page.NextCursor = Cursor(page.Items[len(page.Items)-1])
	}
	return page, nil
}

func (s *Service) follow(filter store.ActivityFilter, after string) (EventPage, error) {
	if position, ok := strings.CutPrefix(after, followPrefix); ok {
		parsed, err := strconv.ParseInt(position, 10, 64)
		if err != nil || parsed < 0 {
			return EventPage{}, ErrInvalidQuery
		}
		filter.AfterSeq = parsed
	} else {
		parsed, id, err := parseCursor(after)
		if err != nil {
			return EventPage{}, err
		}
		filter.After, filter.AfterID = &parsed, id
	}
	tail, err := s.repo.Follow(filter)
	if err != nil {
		return EventPage{}, err
	}
	page := EventPage{Items: make([]Event, 0, len(tail.Rows)), HasMore: tail.More, NextCursor: followCursor(tail.Next)}
	for _, row := range tail.Rows {
		page.Items = append(page.Items, eventFromRow(row))
	}
	return page, nil
}
