package api

import (
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"gatewaylab/internal/activity"
	"gatewaylab/internal/apitypes"
)

func eventIDs(events []apitypes.Event) []string {
	out := make([]string, 0, len(events))
	for _, e := range events {
		out = append(out, e.ID)
	}
	return out
}

func queryEvents(t *testing.T, f *actorFixture, token string, query url.Values) apitypes.EventPage {
	t.Helper()
	return decodeM1Response[apitypes.EventPage](t, f.call(t, "GET", "/api/events/query?"+query.Encode(), token, ""), 200)
}

func TestEventQueryFiltersByKindApprovalAndRule(t *testing.T) {
	f := newActorFixture(t, false)
	record := func(kind string, meta activity.AuditMeta) {
		f.svcs.Activity.RecordAudit(kind, "developer", "success", kind+" event", time.Now(), meta, nil)
	}
	record("discover", activity.AuditMeta{})
	record("invoke", activity.AuditMeta{RuleID: "pol-1", ApprovalID: "apv_1"})
	record("approval", activity.AuditMeta{RuleID: "pol-1", ApprovalID: "apv_1"})
	record("invoke", activity.AuditMeta{RuleID: "pol-2", ApprovalID: "apv_2"})

	for query, want := range map[string][]string{
		"kind=invoke":                     {"invoke", "invoke"},
		"kind=approval":                   {"approval"},
		"approval_id=apv_1":               {"approval", "invoke"},
		"rule_id=pol-2":                   {"invoke"},
		"rule_id=pol-1&kind=invoke":       {"invoke"},
		"approval_id=apv_2&rule_id=pol-1": {},
		"kind=discover&approval_id=apv_1": {},
	} {
		values, err := url.ParseQuery(query)
		if err != nil {
			t.Fatal(err)
		}
		page := queryEvents(t, f, "", values)
		kinds := []string{}
		for _, e := range page.Items {
			kinds = append(kinds, e.Kind)
		}
		if !slices.Equal(kinds, want) {
			t.Errorf("?%s = %v, want %v", query, kinds, want)
		}
	}
}

// TestEventQueryAfterFollowsWithoutDuplicates walks the loop a follower runs:
// show the newest events, then poll with the returned cursor.
func TestEventQueryAfterFollowsWithoutDuplicates(t *testing.T) {
	f := newActorFixture(t, false)
	record := func(title string) {
		f.svcs.Activity.RecordAudit("invoke", "developer", "success", title, time.Now(), activity.AuditMeta{ServiceID: "svc"}, nil)
	}
	titles := func(page apitypes.EventPage) []string {
		out := []string{}
		for _, e := range page.Items {
			out = append(out, e.Title)
		}
		return out
	}
	for _, title := range []string{"one", "two"} {
		record(title)
	}
	shown := queryEvents(t, f, "", url.Values{"service_id": {"svc"}})
	if got := titles(shown); !slices.Equal(got, []string{"two", "one"}) || shown.NextCursor != "" {
		t.Fatalf("initial page: %v cursor=%q", got, shown.NextCursor)
	}
	// The documented cursor form: the event's RFC3339Nano time, "|", its ID.
	cursor := shown.Items[0].Time.Format(time.RFC3339Nano) + "|" + shown.Items[0].ID

	poll := func(limit string) apitypes.EventPage {
		t.Helper()
		page := queryEvents(t, f, "", url.Values{"service_id": {"svc"}, "after": {cursor}, "limit": {limit}})
		if page.NextCursor == "" {
			t.Fatalf("after page without a cursor: %+v", page)
		}
		cursor = page.NextCursor
		return page
	}
	if idle := poll("10"); len(idle.Items) != 0 || idle.HasMore || idle.Items == nil {
		t.Fatalf("idle poll returned %+v", idle)
	}
	if idle := poll("10"); len(idle.Items) != 0 {
		t.Fatalf("second idle poll returned %+v", idle)
	}
	for _, title := range []string{"three", "four", "five"} {
		record(title)
	}
	// A burst larger than the page arrives oldest first and drains in order.
	first := poll("2")
	if got := titles(first); !slices.Equal(got, []string{"three", "four"}) || !first.HasMore {
		t.Fatalf("first burst page: %v has_more=%v", got, first.HasMore)
	}
	second := poll("2")
	if got := titles(second); !slices.Equal(got, []string{"five"}) || second.HasMore {
		t.Fatalf("second burst page: %v has_more=%v", got, second.HasMore)
	}
	if rest := poll("2"); len(rest.Items) != 0 {
		t.Fatalf("drained follower saw %v again", titles(rest))
	}

	// A plain timestamp starts a follower that has shown nothing yet. The
	// cursor it gets back is a commit position, not the timestamp.
	started := time.Now().UTC().Format(time.RFC3339Nano)
	page := queryEvents(t, f, "", url.Values{"after": {started}})
	if len(page.Items) != 0 || !strings.HasPrefix(page.NextCursor, "seq:") {
		t.Fatalf("timestamp start: %+v", page)
	}
	record("six")
	if page = queryEvents(t, f, "", url.Values{"after": {page.NextCursor}}); !slices.Equal(titles(page), []string{"six"}) {
		t.Fatalf("timestamp follower: %v", titles(page))
	}
	// A follow position continues a follow and nothing else.
	for _, query := range []url.Values{
		{"after": {"invalid"}}, {"after": {"2026-01-01T00:00:00Z|"}}, {"after": {"2026-01-01T00:00:00Z|a|b"}},
		{"after": {"seq:"}}, {"after": {"seq:-1"}}, {"after": {"seq:x"}}, {"before": {page.NextCursor}},
	} {
		decodeM1Response[apitypes.Error](t, f.call(t, "GET", "/api/events/query?"+query.Encode(), "", ""), 400)
	}
}

// A non-admin follower receives its own events and nothing else, also when the
// cursor it follows with was advanced past other actors' events.
func TestEventQueryAfterHonorsActorRestriction(t *testing.T) {
	f := newActorFixture(t, true)
	record := func(actor, title string) {
		f.svcs.Activity.RecordAudit("invoke", actor, "success", title, time.Now(), activity.AuditMeta{ServiceID: "svc"}, nil)
	}
	titles := func(page apitypes.EventPage) []string {
		out := []string{}
		for _, e := range page.Items {
			out = append(out, e.Title)
		}
		return out
	}
	record("watcher", "mine-1")
	record("owner", "theirs-1")
	page := queryEvents(t, f, observerTestToken, url.Values{"after": {"2000-01-01T00:00:00Z"}, "service_id": {"svc"}})
	if got := titles(page); !slices.Equal(got, []string{"mine-1"}) {
		t.Fatalf("restricted follow: %v", got)
	}
	record("owner", "theirs-2")
	record("watcher", "mine-2")
	record("owner", "theirs-3")
	// actor is forced to the caller, whatever the query asks for.
	page = queryEvents(t, f, observerTestToken, url.Values{"after": {page.NextCursor}, "service_id": {"svc"}, "actor": {"owner"}})
	if got := titles(page); !slices.Equal(got, []string{"mine-2"}) {
		t.Fatalf("restricted follow after other actors' events: %v", got)
	}
	if page = queryEvents(t, f, observerTestToken, url.Values{"after": {page.NextCursor}, "service_id": {"svc"}}); len(page.Items) != 0 {
		t.Fatalf("restricted follow, drained: %v", titles(page))
	}
	all := queryEvents(t, f, adminTestToken, url.Values{"after": {"seq:0"}, "service_id": {"svc"}})
	if got := titles(all); !slices.Equal(got, []string{"mine-1", "theirs-1", "theirs-2", "mine-2", "theirs-3"}) {
		t.Fatalf("admin follow: %v", got)
	}
}

func TestEventByIDReturnsDetailAndHonorsActorRestriction(t *testing.T) {
	f := newActorFixture(t, true)
	record := func(actor string) string {
		f.svcs.Activity.RecordAudit("invoke", actor, "error", "Audit event", time.Now(), activity.AuditMeta{ServiceID: "svc", RuleID: "pol-1"}, map[string]string{"note": "full detail"})
		return f.svcs.Activity.Recent()[0].ID
	}
	own, other := record("watcher"), record("owner")

	got := decodeM1Response[apitypes.Event](t, f.call(t, "GET", "/api/events/"+own, adminTestToken, ""), 200)
	if got.ID != own || got.Actor != "watcher" || got.RuleID != "pol-1" || string(got.Detail) != `{"note":"full detail"}` {
		t.Fatalf("event: %+v", got)
	}
	if mine := decodeM1Response[apitypes.Event](t, f.call(t, "GET", "/api/events/"+own, observerTestToken, ""), 200); mine.ID != own {
		t.Fatalf("own event: %+v", mine)
	}
	for _, tc := range []struct{ id, token string }{{other, observerTestToken}, {"missing", observerTestToken}, {"missing", adminTestToken}} {
		if e := decodeM1Response[apitypes.Error](t, f.call(t, "GET", "/api/events/"+tc.id, tc.token, ""), 404); e.Code != "event_not_found" {
			t.Fatalf("GET %s: %+v", tc.id, e)
		}
	}
	decodeM1Response[apitypes.Error](t, f.call(t, "GET", "/api/events/"+own, "", ""), 401)
	if ids := eventIDs(queryEvents(t, f, adminTestToken, url.Values{}).Items); !slices.Equal(ids, []string{other, own}) {
		t.Fatalf("reads recorded activity: %v", ids)
	}
}
