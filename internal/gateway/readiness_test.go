package gateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/store"
)

func TestEvaluateServiceReadiness(t *testing.T) {
	at := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	passed := &ConnectionCheck{Status: "success", CheckedAt: at}
	failed := &ConnectionCheck{Status: "error", CheckedAt: at}
	stale := &ConnectionCheck{Status: "success", CheckedAt: at, Stale: true}
	staleFailed := &ConnectionCheck{Status: "error", CheckedAt: at, Stale: true}
	latest := &ServiceInvokeFailure{Time: at.Add(time.Minute), ToolID: "svc.read"}
	old := &ServiceInvokeFailure{Time: at, ToolID: "svc.read"}
	open := []registry.Tool{{Enabled: true, ReadOnly: true}}
	closed := []registry.Tool{{ReadOnly: true}}
	writeOnly := []registry.Tool{{ReadOnly: false}}
	none := ServerCredentialInfo{}
	missing := ServerCredentialInfo{Credentials: []CredentialStatus{{Name: "TOKEN"}}}
	signIn := ServerCredentialInfo{OAuth: &OAuthStatus{Enabled: true}}
	signedIn := ServerCredentialInfo{OAuth: &OAuthStatus{Enabled: true, Authorized: true}}
	plain := registry.Server{ID: "svc", Enabled: true}

	for _, tt := range []struct {
		name    string
		server  registry.Server
		tools   []registry.Tool
		check   *ConnectionCheck
		creds   ServerCredentialInfo
		failure *ServiceInvokeFailure
		status  ReadinessStatus
		action  ReadinessAction
	}{
		{"ready", plain, open, passed, none, nil, ReadinessReady, ReadinessNoAction},
		{"disabled before missing credentials", registry.Server{ID: "svc"}, open, passed, missing, nil, ReadinessDisabled, ReadinessNoAction},
		{"demo", registry.Server{ID: "svc", Demo: true}, nil, nil, none, nil, ReadinessDemo, ReadinessNoAction},
		{"missing credentials before check and invoke failures", plain, open, failed, missing, latest, ReadinessMissingCredentials, ReadinessFillCredentials},
		{"OAuth needed before failed check", plain, open, failed, signIn, nil, ReadinessOAuthRequired, ReadinessSignIn},
		{"OAuth authorized", plain, open, passed, signedIn, nil, ReadinessReady, ReadinessNoAction},
		{"failed check before invoke failure", plain, open, failed, none, latest, ReadinessConnectionFailed, ReadinessTestConnection},
		{"invoke failed after passing check", plain, open, passed, none, latest, ReadinessInvokeFailed, ReadinessTestConnection},
		{"passing check supersedes failure", plain, open, passed, none, old, ReadinessReady, ReadinessNoAction},
		{"stale pass does not supersede failure", plain, open, stale, none, old, ReadinessInvokeFailed, ReadinessTestConnection},
		{"invoke failed without check", plain, open, nil, none, latest, ReadinessInvokeFailed, ReadinessTestConnection},
		{"unchecked", plain, open, nil, none, nil, ReadinessUnverified, ReadinessTestConnection},
		{"stale pass", plain, open, stale, none, nil, ReadinessUnverified, ReadinessTestConnection},
		{"stale failure", plain, open, staleFailed, none, nil, ReadinessUnverified, ReadinessTestConnection},
		{"no tool definitions", plain, nil, passed, none, nil, ReadinessNoOpenTools, ReadinessNoAction},
		{"open the read-only tools", plain, closed, passed, none, nil, ReadinessNoOpenTools, ReadinessOpenReadOnly},
		{"inspect writable tools", plain, writeOnly, passed, none, nil, ReadinessNoOpenTools, ReadinessOpenTools},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := evaluateServiceReadiness(tt.server, tt.tools, tt.check, tt.creds, tt.failure)
			if got.Status != tt.status || got.Action != tt.action {
				t.Fatalf("got %+v, want status %q and action %q", got, tt.status, tt.action)
			}
			if len(tt.creds.Credentials) > 0 && !slices.Equal(got.MissingVars, []string{"TOKEN"}) {
				t.Fatalf("missing variables = %v", got.MissingVars)
			}
			if tt.failure == old && tt.check == passed && got.InvokeFailure != nil {
				t.Fatalf("passing check left a superseded failure: %+v", got.InvokeFailure)
			}
		})
	}
}

func TestLatestServiceInvokesUsesStructuredEvidence(t *testing.T) {
	now := time.Now()
	r := registry.Registry{
		Servers: []registry.Server{{ID: "svc"}, {ID: "svc.nested"}, {ID: "legacy"}},
		Tools:   []registry.Tool{{ID: "custom-tool-id", ServerID: "svc"}},
	}
	events := []store.ActivityRow{
		{ServiceID: "svc", Status: "pending", Time: now},
		{ServiceID: "svc", Status: "error", Time: now, Detail: []byte(`{"error":"any language","service_failure":false}`)},
		{ServiceID: "svc", Status: "error", Time: now, Detail: []byte(`{"error":"untyped historical rejection"}`)},
		{Status: "error", Title: "custom-tool-id", Time: now.Add(-time.Minute), Detail: []byte(`{"error":"a service failure","service_failure":true}`)},
		{Status: "error", Time: now, Detail: []byte(`{"tool":"svc.nested.removed","trace":{"steps":[{"name":"upstream.call","error":true}]}}`)},
		{Status: "success", Title: "legacy.read", Time: now},
		{Status: "error", Title: "legacy.read", Time: now.Add(-time.Minute), Detail: []byte(`{"service_failure":true}`)},
	}
	got := latestServiceInvokes(r, events)
	if len(got) != 2 || got["svc"].ToolID != "custom-tool-id" || got["svc.nested"].ToolID != "svc.nested.removed" {
		t.Fatalf("recent failures = %+v", got)
	}
}

func TestSetupReadinessTracksCredentialAndInvocationLifecycle(t *testing.T) {
	const env = "TEST_READINESS_TOKEN"
	t.Setenv(env, "")
	g, _, err := New(t.TempDir(), "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.Close() })
	var fails atomic.Bool
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fails.Load() {
			respond(w, http.StatusBadGateway, map[string]string{"error": "private upstream detail"})
			return
		}
		respond(w, http.StatusOK, map[string]string{"result": "ok"})
	}))
	defer up.Close()
	s := registry.Server{ID: "svc", Name: "Service", Kind: "http", Endpoint: up.URL, Enabled: true,
		Headers: map[string]string{"Authorization": "Bearer ${" + env + "}", "Other": "${" + env + "}/suffix"}}
	var sourceErr *SetupSourceError
	if _, err := g.TestSource(t.Context(), s); !errors.As(err, &sourceErr) || !sourceErr.Saved {
		t.Fatalf("expected the source to be saved with a failed check, got %v", err)
	}
	tool := registry.Tool{ID: "svc.read", ServerID: s.ID, Name: "read", Description: "Read", Enabled: true, ReadOnly: true,
		InputSchema: objectSchema(map[string]any{"id": map[string]any{"type": "string"}}, "id")}
	if err := g.SaveTool(tool); err != nil {
		t.Fatal(err)
	}
	expect := func(want ReadinessStatus) ServiceReadiness {
		t.Helper()
		setup, err := g.Setup()
		if err != nil {
			t.Fatal(err)
		}
		r := setup.SourceReadiness[s.ID]
		if r.Status != want {
			t.Fatalf("status = %q, want %q, readiness = %+v", r.Status, want, r)
		}
		return r
	}
	if got := expect(ReadinessMissingCredentials).MissingVars; !slices.Equal(got, []string{env}) {
		t.Fatalf("missing variables = %v", got)
	}
	if err := g.SetServerCredentials(s.ID, map[string]string{env: "readiness-credential-sentinel"}); err != nil {
		t.Fatal(err)
	}
	expect(ReadinessUnverified)
	if _, err := g.TestSource(t.Context(), s); err != nil {
		t.Fatal(err)
	}
	expect(ReadinessReady)
	if _, err := g.Runtime.Invoke(t.Context(), core.InvokeRequest{ToolID: tool.ID}); err == nil {
		t.Fatal("schema validation unexpectedly succeeded")
	}
	expect(ReadinessReady)

	fails.Store(true)
	req := core.InvokeRequest{ToolID: tool.ID, Arguments: map[string]any{"id": "a"}}
	if _, err := g.Runtime.Invoke(t.Context(), req); err == nil {
		t.Fatal("upstream call unexpectedly succeeded")
	}
	failure := expect(ReadinessInvokeFailed).InvokeFailure
	if failure == nil || failure.ToolID != tool.ID || failure.Detail != "Upstream tool call failed" {
		t.Fatalf("invoke failure = %+v", failure)
	}
	if _, err := g.Runtime.Invoke(t.Context(), core.InvokeRequest{ToolID: tool.ID}); err == nil {
		t.Fatal("schema validation unexpectedly succeeded")
	}
	expect(ReadinessInvokeFailed)
	fails.Store(false)
	if _, err := g.Runtime.Invoke(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	expect(ReadinessReady)
}

// Reference calculation used by the pre-cache setup endpoint.
func latestServiceInvokes(r registry.Registry, events []store.ActivityRow) map[string]ServiceInvokeFailure {
	owners := make(map[string]string, len(r.Tools))
	for _, tool := range r.Tools {
		owners[tool.ID] = tool.ServerID
	}
	out := make(map[string]ServiceInvokeFailure)
	seen := make(map[string]bool)
	// Find returns rows newest first. Rejections and approval challenges
	// provide no service evidence and must not erase an earlier failure.
	for _, event := range events {
		if event.Status != "success" && event.Status != "error" {
			continue
		}
		if event.ServiceID != "" && seen[event.ServiceID] {
			continue
		}
		toolID := strings.TrimSpace(event.Title)
		var detail invokeReadinessDetail
		if event.Status == "error" || toolID == "" {
			err := json.Unmarshal(event.Detail, &detail)
			if event.Status == "error" && (err != nil || !detail.failedService()) {
				continue
			}
		}
		if toolID == "" {
			toolID = detail.ToolID
			if toolID == "" {
				toolID = detail.Tool
			}
		}
		serviceID := event.ServiceID
		if serviceID == "" {
			serviceID = owners[toolID]
			if serviceID == "" {
				// A historical row may predate the service ID column and
				// refer to a tool that has since been removed.
				for _, s := range r.Servers {
					if len(s.ID) > len(serviceID) && strings.HasPrefix(toolID, s.ID+".") {
						serviceID = s.ID
					}
				}
			}
		}
		if serviceID == "" || seen[serviceID] {
			continue
		}
		seen[serviceID] = true
		if event.Status == "error" {
			out[serviceID] = ServiceInvokeFailure{Time: event.Time, ToolID: toolID, Detail: strings.TrimSpace(detail.Error)}
		}
	}
	return out
}

func TestReadinessIncrementalMatchesSQLiteAndRestart(t *testing.T) {
	dir := t.TempDir()
	open := func() (*Gateway, Services) {
		t.Helper()
		g, svcs, err := New(dir, "http://localhost")
		if err != nil {
			t.Fatal(err)
		}
		return g, svcs
	}
	g, services := open()
	defer func() { _ = g.Close() }()
	for _, s := range []registry.Server{
		{ID: "svc", Name: "Source", Kind: "http", Endpoint: "http://localhost", Enabled: true},
		{ID: "svc.nested", Name: "Disabled", Kind: "http", Endpoint: "http://localhost"},
	} {
		if err := g.SaveServer(s); err != nil {
			t.Fatal(err)
		}
	}
	var demoID string
	for _, s := range g.registry.ReadOnly().View().Servers {
		if s.Demo {
			demoID = s.ID
			break
		}
	}
	if demoID == "" {
		t.Fatal("missing demo fixture")
	}

	now := time.Now().UTC()
	if err := g.saveCheck("source:svc.nested", "different-config", ConnectionCheck{Status: "success", CheckedAt: now.Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	agent := store.ActivityRow{ID: "agent-new", Kind: "agent", Title: "newest", Time: now.Add(time.Second), Detail: []byte(`{"source":"test"}`)}
	repo := store.Activity(g.storage)
	for _, row := range []store.ActivityRow{agent, {ID: "agent-old", Kind: "agent", Time: now, Detail: []byte("null")}} {
		if err := repo.Insert(row); err != nil {
			t.Fatal(err)
		}
		services.Activity.Publish(row)
	}
	insert := func(id, service, title, status, detail string, at time.Time) {
		t.Helper()
		r := readinessActivity{repo, &g.readiness}
		if err := r.Insert(store.ActivityRow{ID: id, Time: at, Kind: "invoke", ServiceID: service, Title: title, Status: status, Detail: []byte(detail)}); err != nil {
			t.Fatal(err)
		}
	}
	setup := func() SetupStatus {
		t.Helper()
		reg, got, err := g.SetupSnapshot()
		if err != nil {
			t.Fatal(err)
		}
		rows, err := repo.Find(store.ActivityFilter{Kind: "invoke", Limit: readinessInvokeLimit})
		if err != nil {
			t.Fatal(err)
		}
		failures := latestServiceInvokes(reg, rows)
		for _, s := range reg.Servers {
			var want *ServiceInvokeFailure
			if failure, ok := failures[s.ID]; ok && !s.Demo {
				want = &failure
			}
			if !reflect.DeepEqual(got.SourceReadiness[s.ID].InvokeFailure, want) {
				t.Fatalf("%s read failure = %+v, SQLite calculation = %+v", s.ID, got.SourceReadiness[s.ID].InvokeFailure, want)
			}
		}
		latest, err := repo.LatestAgent()
		if err != nil || latest == nil || got.AgentLastRequest == nil || got.AgentLastRequest.ID != latest.ID || latest.ID != agent.ID {
			t.Fatalf("latest agent = %+v, SQLite = %+v, %v", got.AgentLastRequest, latest, err)
		}
		return got
	}

	const failure = `{"error":"unavailable","service_failure":true}`
	insert("svc-error", "svc", "svc.call", "error", failure, now)
	insert("svc-reject", "svc", "svc.call", "error", `{"service_failure":false}`, now.Add(time.Second))
	insert("legacy-error", "", "svc.nested.removed", "error", failure, now)
	insert("demo-error", demoID, "demo.call", "error", failure, now)
	got := setup()
	if got.SourceReadiness["svc"].Status != ReadinessInvokeFailed || got.SourceReadiness["svc.nested"].Status != ReadinessDisabled || got.SourceReadiness[demoID].Status != ReadinessDemo {
		t.Fatalf("readiness after failures: %+v", got.SourceReadiness)
	}
	insert("svc-recovered", "", "svc.call", "success", "null", now.Add(2*time.Second))
	insert("svc-older", "svc", "svc.call", "error", failure, now.Add(time.Second))
	if got := setup().SourceReadiness["svc"]; got.InvokeFailure != nil {
		t.Fatalf("out-of-order failure erased recovery: %+v", got)
	}
	for i := range readinessInvokeLimit {
		insert(fmt.Sprintf("skip-%04d", i), "", "", "pending", "null", now.Add(3*time.Second))
	}
	if got := setup().SourceReadiness["svc.nested"]; got.InvokeFailure != nil {
		t.Fatalf("expired SQL window retained failure: %+v", got)
	}
	insert("fresh-error", "svc", "svc.call", "error", failure, now.Add(4*time.Second))
	before := setup()
	if err := g.Close(); err != nil {
		t.Fatal(err)
	}
	g, _ = open()
	repo = store.Activity(g.storage)
	if after := setup(); !reflect.DeepEqual(before, after) {
		t.Fatalf("cold snapshot differs from incremental readiness: before=%+v after=%+v", before, after)
	}
}
