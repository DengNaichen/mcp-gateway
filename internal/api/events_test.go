package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/request"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func eventIDs(events []apitypes.Event) []string {
	out := make([]string, 0, len(events))
	for _, e := range events {
		out = append(out, e.ID)
	}
	return out
}

func queryEvents(t *testing.T, f *gatewayFixture, token string, query url.Values) apitypes.EventPage {
	t.Helper()
	return decodeM1Response[apitypes.EventPage](t, f.call(t, "GET", "/api/events/query?"+query.Encode(), token, ""), 200)
}

func TestEventQueryFiltersByKindApprovalAndRule(t *testing.T) {
	f := newGatewayFixture(t)
	record := func(kind string, meta request.AuditMeta) {
		f.svcs.Activity.RecordAudit(kind, "success", kind+" event", time.Now(), meta, nil)
	}
	record("discover", request.AuditMeta{})
	record("invoke", request.AuditMeta{RuleID: "pol-1", ApprovalID: "apv_1"})
	// This assertion depends on distinct event timestamps.
	time.Sleep(20 * time.Millisecond)
	record("approval", request.AuditMeta{RuleID: "pol-1", ApprovalID: "apv_1"})
	record("invoke", request.AuditMeta{RuleID: "pol-2", ApprovalID: "apv_2"})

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
	f := newGatewayFixture(t)
	record := func(title string) {
		f.svcs.Activity.RecordAudit("invoke", "success", title, time.Now(), request.AuditMeta{ServiceID: "svc"}, nil)
	}
	titles := func(page apitypes.EventPage) []string {
		out := []string{}
		for _, e := range page.Items {
			out = append(out, e.Title)
		}
		return out
	}
	record("one")
	time.Sleep(20 * time.Millisecond)
	record("two")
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

func TestEventByIDReturnsDetail(t *testing.T) {
	f := newGatewayFixture(t)
	record := func() string {
		f.svcs.Activity.RecordAudit("invoke", "error", "Audit event", time.Now(), request.AuditMeta{ServiceID: "svc", RuleID: "pol-1"}, map[string]string{"note": "full detail"})
		return f.svcs.Activity.Recent()[0].ID
	}
	initial := eventIDs(queryEvents(t, f, "", url.Values{}).Items)
	own, other := record(), record()

	got := decodeM1Response[apitypes.Event](t, f.call(t, "GET", "/api/events/"+own, "", ""), 200)
	if got.ID != own || got.RuleID != "pol-1" || string(got.Detail) != `{"note":"full detail"}` {
		t.Fatalf("event: %+v", got)
	}
	if e := decodeM1Response[apitypes.Error](t, f.call(t, "GET", "/api/events/missing", "", ""), 404); e.Code != "event_not_found" {
		t.Fatalf("GET missing: %+v", e)
	}
	if ids := eventIDs(queryEvents(t, f, "", url.Values{}).Items); !slices.Equal(ids, append([]string{other, own}, initial...)) {
		t.Fatalf("reads recorded activity: %v", ids)
	}
}

// Verify through the public filter so these assertions also cover desktop and CLI reads.
func configEvents(t *testing.T, h http.Handler) []apitypes.Event {
	t.Helper()
	out := httptest.NewRecorder()
	h.ServeHTTP(out, httptest.NewRequest("GET", "http://localhost/api/events/query?kind=config&limit=500", nil))
	return decodeM1Response[apitypes.EventPage](t, out, 200).Items
}
func requireConfigEvent(t *testing.T, events []apitypes.Event, object, id, op string) {
	t.Helper()
	for _, ev := range events {
		var c struct {
			Object    string `json:"object_type"`
			ID        string `json:"object_id"`
			Operation string `json:"operation"`
		}
		if err := json.Unmarshal(ev.Detail, &c); err != nil {
			t.Fatal(err)
		}
		if ev.Kind == "config" && c.Object == object && c.ID == id && c.Operation == op {
			return
		}
	}
	t.Fatalf("missing %s %s %s", op, object, id)
}
