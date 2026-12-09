package activity

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/store"
)

func TestPulseReloadAndHostQuery(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := store.Activity(db)
	live, err := New(repo, nil)
	if err != nil {
		t.Fatal(err)
	}
	slot := PulseSlot(time.Now()).Add(-time.Hour)
	rows := []store.ActivityRow{
		{Kind: "invoke", Status: "failed", Time: slot.Add(-1), ServiceID: "acct.prod", Detail: []byte(`{"scope":{"agent":"codex"},"server_id":"wrong","read_only":false,"dispatched":true}`)},
		{Kind: "invoke", Status: "pending", Detail: []byte(`{"server_id":"acct.prod","scope":{"agent":"codex"},"read_only":false,"dispatched":false}`)},
		{Kind: "agent", Status: "observed", Detail: []byte(`{"agent":"codex","client":"Codex CLI"}`)},
		{Kind: "agent", Status: "observed", Detail: []byte(`{"client":"codex"}`)},
		{Kind: "discover", Status: "selected", Detail: []byte(`{"eligible":1,"tools":[{"id":"acct.prod.send","name":"Send","server_id":"acct.prod","read_only":false}]}`)},
		{Kind: "discover", Status: "no_match", Detail: []byte(`{"eligible":94,"tools":[]}`)},
		{Kind: "discover", Status: "needs_context"},
		{Kind: "approval", Status: "denied"},
		{Kind: "config", Status: "success"},
	}
	for range 2000 {
		rows = append(rows, store.ActivityRow{Kind: "invoke", Status: "success", ServiceID: "acct.prod"})
	}
	for i, row := range rows {
		if row.Time.IsZero() {
			row.Time = slot
		}
		if row.Detail == nil {
			row.Detail = []byte("null")
		}
		row.ID = fmt.Sprint(i)
		if err := repo.Insert(row); err != nil {
			t.Fatal(err)
		}
		live.Publish(row)
	}
	reload, err := New(repo, nil)
	if err != nil {
		t.Fatal(err)
	}
	pulse := reload.Pulse(slot)
	if !reflect.DeepEqual(live.Pulse(slot), pulse) || len(reload.Recent()) != 100 {
		t.Fatal("restart lost pulse or preview boundary")
	}
	prev, cur := pulse[46], pulse[47]
	if prev.Total != 1 || prev.Error != 1 || prev.Hosts["agent:codex"].Writes != 1 || prev.Services["acct.prod"].Writes != 1 {
		t.Fatal(prev)
	}
	if cur.Total != 2006 || cur.Success != 2003 || cur.Pending != 1 || cur.NoMatch != 1 || cur.NeedsContext != 1 {
		t.Fatal(cur)
	}
	if cur.Hosts["agent:codex"].Calls != 2 || cur.Hosts["client:codex"].Calls != 1 || cur.Services["acct.prod"].Calls != 2001 || cur.Services["acct.prod"].UnknownAccess != 2000 || cur.Services["acct.prod"].Writes != 0 {
		t.Fatal(cur)
	}
	hit := cur.Tools["acct.prod.send"]
	if cur.Paired != 1 || cur.Eligible != 1 || cur.Returned != 1 || hit.Hits != 1 || hit.Name != "Send" || hit.ServerID != "acct.prod" || hit.Access != "write" {
		t.Fatal(cur)
	}
	for host, traffic := range cur.Hosts {
		filter := Filter{RequestHost: host, Since: slot.Format(time.RFC3339Nano), Until: slot.Add(pulseSlotDuration).Format(time.RFC3339Nano), Limit: 500}
		n := 0
		for {
			page, err := reload.Query(filter)
			if err != nil {
				t.Fatal(err)
			}
			n += len(page.Items)
			if !page.HasMore {
				break
			}
			filter.Before = page.NextCursor
		}
		if n != traffic.Calls {
			t.Fatalf("%s: logs=%d, pulse=%d", host, n, traffic.Calls)
		}
	}
}
