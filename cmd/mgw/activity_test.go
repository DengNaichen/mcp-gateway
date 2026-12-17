package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestEventsFollow(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var requests atomic.Int32
	// b commits between the cursor snapshot and history query. c has an
	// earlier timestamp, but committed later. The opaque cursor delivers it.
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("kind") != "invoke" || q.Get("limit") != "2" {
			t.Errorf("missing filters: %s", q)
		}
		switch n := requests.Add(1); n {
		case 1:
			if q.Get("after") == "" {
				t.Error("missing cursor request")
			}
			fmt.Fprint(w, `{"next_cursor":"seq:1"}`)
		case 2:
			if q.Get("after") != "" {
				t.Error("expected history")
			}
			fmt.Fprint(w, `{"items":[{"id":"b"},{"id":"a"}]}`)
		case 3:
			if q.Get("after") != "seq:1" {
				t.Error(q)
			}
			fmt.Fprint(w, `{"items":[{"id":"b"},{"id":"c"}],"has_more":true,"next_cursor":"seq:3"}`)
		case 4:
			w.WriteHeader(http.StatusServiceUnavailable)
		case 5:
			if q.Get("after") != "seq:3" {
				t.Error(q)
			}
			fmt.Fprint(w, `{"items":[{"id":"d"}],"next_cursor":"seq:4"}`)
		case 6:
			if q.Get("after") != "seq:4" {
				t.Error(q)
			}
			cancel()
			<-r.Context().Done()
		default:
			t.Error("extra follow request")
		}
	}))
	defer host.Close()
	var out bytes.Buffer
	err := execute(ctx, []string{"-url", host.URL, "events", "list", "--follow", "--kind", "invoke", "--limit", "2", "--interval", "1ms"}, strings.NewReader(""), &out, &bytes.Buffer{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("follow: %v", err)
	}
	var ids []string
	for line := range strings.SplitSeq(strings.TrimSpace(out.String()), "\n") {
		var e struct{ ID string }
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, e.ID)
	}
	if !reflect.DeepEqual(ids, []string{"a", "b", "c", "d"}) {
		t.Fatal(ids)
	}
}

func TestTraces(t *testing.T) {
	discover := `{"id":"d","kind":"discover","repo_id":"r","status":"selected","duration_ms":7,"title":"Find issues","detail":{"trace":{"group":"turn1","root":{"span_id":"1","name":"discover","attributes":{"gateway.agent":"codex"}},"steps":[{"span_id":"2","parent_span_id":"1","name":"routing.bm25","start":"2026-01-01T00:00:00Z","end":"2026-01-01T00:00:00.005Z","attributes":{"gateway.candidates":22,"gen_ai.usage.input_tokens":99}}]}}}`
	invoke := `{"id":"i","kind":"invoke","duration_ms":8,"status":"error","detail":{"error":"upstream failed","trace":{"group":"turn1","root":{"span_id":"3","name":"invoke"},"steps":[{"span_id":"4","parent_span_id":"3","name":"upstream.call","error":true}]}}}`
	history := `{"items":[` + invoke + "," + discover + `,{"id":"u"}]}`
	out, _, err := runHTTP(t, t.Context(), []string{"traces", "list", "--limit", "3", "--q", "issue"}, "", get("/events/query?limit=3&q=issue", history))
	var list struct {
		Turns     []turn
		Ungrouped int
	}
	if err != nil || json.Unmarshal([]byte(out), &list) != nil || list.Ungrouped != 1 || len(list.Turns) != 1 || list.Turns[0] != (turn{"turn1", "Find issues", "codex", "r", 4, 15, "error"}) {
		t.Fatalf("%s %v", out, err)
	}
	for _, id := range []string{"turn1", "i"} {
		first := get("/events/"+id, invoke)
		if id == "turn1" {
			first.status = 404
			first.reply = "{}"
		}
		out, _, err := runHTTP(t, t.Context(), []string{"-o", "table", "traces", "show", id}, "", first, get("/events/query?limit=100", `{"items":[`+invoke+`],"has_more":true,"next_cursor":"older"}`), get("/events/query?before=older&limit=100", `{"items":[`+discover+`]}`))
		for _, want := range []string{"  routing.bm25", "22", "99", "  upstream.call", "upstream failed"} {
			if err != nil || !strings.Contains(out, want) {
				t.Fatalf("trace missing %s: %s %v", want, out, err)
			}
		}
	}
}

func TestMaintenanceAndEventFilters(t *testing.T) {
	for _, tc := range []struct {
		args string
		step exchange
	}{
		{"maintenance status", get("/maintenance", `{"sources":[],"runs":[]}`)},
		{"maintenance run svc", send("POST", "/maintenance/sources/svc/run", `{"force":false}`, "{}")},
		{"maintenance show r", get("/maintenance/runs/r", `{"changes":[]}`)},
		{"maintenance artifact r logs", get("/maintenance/runs/r/artifacts/logs", `{"content":"log entry"}`)},
		{"maintenance cancel r", send("POST", "/maintenance/runs/r/cancel", "{}", "{}")},
		{"maintenance publish r", send("POST", "/maintenance/runs/r/publish", "{}", "{}")},
		{"maintenance dismiss r", send("POST", "/maintenance/runs/r/dismiss", "{}", "{}")},
		{"maintenance rollback r", send("POST", "/maintenance/runs/r/rollback", "{}", "{}")},
		{"events list --kind invoke --decision deny --repo r --service s --protocol cli --approval-id a --rule-id p --q find --limit 4 --before older", get("/events/query?approval_id=a&before=older&decision=deny&kind=invoke&limit=4&protocol=cli&q=find&repo_id=r&rule_id=p&service_id=s", `{"items":[]}`)},
		{"events list --kind config --limit 4", get("/events/query?kind=config&limit=4", `{"items":[]}`)},
		{"events show e", get("/events/e", `{"id":"e"}`)},
	} {
		t.Run(tc.args, func(t *testing.T) {
			out, _, err := runHTTP(t, t.Context(), strings.Fields(tc.args), "", tc.step)
			if err != nil || !json.Valid([]byte(out)) {
				t.Fatalf("%s %v", out, err)
			}
		})
	}
}

func TestEventsFollowRejectsBefore(t *testing.T) {
	for _, args := range []string{"events follow --before c", "events list --before c --follow"} {
		_, _, err := runHTTP(t, t.Context(), strings.Fields(args), "")
		if err == nil || !strings.Contains(err.Error(), "--before") {
			t.Fatalf("%s: %v", args, err)
		}
	}
}

func TestEventsFollowInterruptExitsZero(t *testing.T) {
	ready := make(chan struct{})
	host := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(ready)
		<-r.Context().Done()
	}))
	defer host.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	args := []string{"-url", host.URL, "events", "follow"}
	if runtime.GOOS == "windows" {
		// os.Process.Signal(os.Interrupt) isn't implemented on Windows.
		// Exercise the same follow cancellation path via its context.
		done := make(chan error, 1)
		go func() { done <- execute(ctx, args, strings.NewReader(""), io.Discard, io.Discard) }()
		select {
		case <-ready:
			cancel()
		case <-ctx.Done():
			t.Error("follow failed to reach the gateway")
		}
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("cancel follow: %v", err)
		}
		return
	}
	cmd := mgwSubprocess(t, ctx, args)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ready:
		if err := cmd.Process.Signal(os.Interrupt); err != nil {
			t.Error(err)
		}
	case <-ctx.Done():
		t.Error("follow failed to reach the gateway")
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("SIGINT exit: %v", err)
	}
}

func TestTraceScanBounds(t *testing.T) {
	missing := get("/events/turn", "{}")
	missing.status = 404
	gap := `{"items":[{"id":"other"}],"has_more":true,"next_cursor":"older"}`
	match := `{"items":[{"id":"found","detail":{"trace":{"group":"turn"}}}],"has_more":true,"next_cursor":"gap"}`
	out, note, err := runHTTP(t, t.Context(), strings.Fields("traces show turn"), "", missing,
		get("/events/query?limit=100", gap), get("/events/query?before=older&limit=100", match), get("/events/query?before=gap&limit=100", gap))
	if err != nil || note != "" || !strings.Contains(out, "found") {
		t.Fatalf("scan through first gap and stop after match: %s %s %v", out, note, err)
	}
	out, note, err = runHTTP(t, t.Context(), strings.Fields("traces show turn --max-pages 1"), "", missing, get("/events/query?limit=100", match))
	if err != nil || !strings.Contains(note, "--max-pages") || !strings.Contains(out, "found") {
		t.Fatalf("capped scan: %s %s %v", out, note, err)
	}
}
