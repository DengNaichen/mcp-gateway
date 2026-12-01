package apiclient

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"gatewaylab/internal/apitypes"
)

// QueryEvents calls GET /api/events/query.
//
// To follow new activity without duplicates, start from EventCursor of the
// newest event already shown (or an RFC3339Nano timestamp), then poll with
// filter.After set to the NextCursor of the previous page. An After page lists
// events oldest first and always returns a NextCursor.
func (c *Client) QueryEvents(ctx context.Context, filter apitypes.EventFilter) (apitypes.EventPage, error) {
	query := url.Values{}
	for _, field := range []struct{ key, value string }{
		{"actor", filter.Actor}, {"repo_id", filter.RepoID}, {"service_id", filter.ServiceID},
		{"protocol", filter.Protocol}, {"decision", filter.Decision}, {"status", filter.Status},
		{"q", filter.Query}, {"before", filter.Before}, {"action", filter.Action}, {"skill_id", filter.SkillID},
		{"kind", filter.Kind}, {"rule_id", filter.RuleID}, {"approval_id", filter.ApprovalID}, {"after", filter.After},
	} {
		if field.value != "" {
			query.Set(field.key, field.value)
		}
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

// EventCursor addresses e in EventFilter.Before and EventFilter.After.
func EventCursor(e apitypes.Event) string {
	return e.Time.UTC().Format(time.RFC3339Nano) + "|" + e.ID
}

// GetEvent calls GET /api/events/{id}: one event with its full detail.
func (c *Client) GetEvent(ctx context.Context, id string) (apitypes.Event, error) {
	var out apitypes.Event
	err := c.doJSON(ctx, http.MethodGet, "/events/"+url.PathEscape(id), nil, &out)
	return out, err
}
