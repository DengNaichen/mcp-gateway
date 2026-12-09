package apiclient

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

// QueryEvents calls GET /api/events/query.
//
// Without filter.After, events come newest first and NextCursor continues to
// older ones through filter.Before.
//
// With filter.After the query follows the log: events come in the order the
// gateway committed them and NextCursor is always set. Poll with filter.After
// set to the NextCursor of the previous page to receive every event committed
// since exactly once, including one recorded earlier than an event already
// received. Start from an RFC3339Nano timestamp, or from EventCursor of the
// newest event already shown; only a returned NextCursor carries that
// guarantee, so keep following with it rather than with a new EventCursor.
func (c *Client) QueryEvents(ctx context.Context, filter apitypes.EventFilter) (apitypes.EventPage, error) {
	query := url.Values{}
	for _, field := range []struct{ key, value string }{
		{"request_host", filter.RequestHost}, {"since", filter.Since}, {"until", filter.Until},
		{"repo_id", filter.RepoID}, {"service_id", filter.ServiceID},
		{"protocol", filter.Protocol}, {"decision", filter.Decision}, {"status", filter.Status},
		{"q", filter.Query}, {"before", filter.Before}, {"action", filter.Action}, {"skill_id", filter.SkillID},
		{"kind", filter.Kind}, {"rule_id", filter.RuleID}, {"approval_id", filter.ApprovalID}, {"after", filter.After},
	} {
		if field.value != "" {
			query.Set(field.key, field.value)
		}
	}
	if filter.HasTrace {
		query.Set("has_trace", "true")
	}
	if filter.Limit != 0 {
		query.Set("limit", strconv.Itoa(filter.Limit))
	}
	path := "/events/query"
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	var out apitypes.EventPage
	err := c.doJSON(ctx, http.MethodGet, path, nil, &out)
	return out, err
}

// EventCursor addresses e in EventFilter.Before, and in EventFilter.After as
// the point to start following from.
func EventCursor(e apitypes.Event) string {
	return e.Time.UTC().Format(time.RFC3339Nano) + "|" + e.ID
}

// ErrInvalidEventID reports an ID that cannot name an event: it is empty or
// addresses another route under /api/events.
var ErrInvalidEventID = errors.New("invalid event ID")

// GetEvent calls GET /api/events/{id}: one event with its full detail. An ID
// that would reach another route, such as "query", is ErrInvalidEventID
// instead of that route's response decoded as an empty event.
func (c *Client) GetEvent(ctx context.Context, id string) (apitypes.Event, error) {
	if id == "" || id == "query" {
		return apitypes.Event{}, fmt.Errorf("%w: %q", ErrInvalidEventID, id)
	}
	var out apitypes.Event
	err := c.doJSON(ctx, http.MethodGet, "/events/"+pathSegment(id), nil, &out)
	return out, err
}
