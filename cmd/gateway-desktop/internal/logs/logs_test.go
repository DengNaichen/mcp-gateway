package logs

import (
	"encoding/json"
	"testing"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func TestLogsParseEventDetail(t *testing.T) {
	now := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	toolByID := map[string]apitypes.Tool{
		"srv.read": {
			ID:          "srv.read",
			Name:        "read",
			ServerID:    "srv",
			Description: "Read item",
			ReadOnly:    true,
		},
		"srv.write": {
			ID:          "srv.write",
			Name:        "write",
			ServerID:    "srv",
			Description: "Write item",
			ReadOnly:    false,
		},
	}

	tests := []struct {
		name  string
		ev    apitypes.Event
		check func(t *testing.T, got appstate.LogsParsedDetail)
	}{
		{
			name: "emptyDetail",
			ev:   apitypes.Event{ID: "ev-1", Time: now, Kind: "discover", Status: "selected"},
			check: func(t *testing.T, got appstate.LogsParsedDetail) {
				if got.DetailJSON != "{}" {
					t.Fatalf("DetailJSON = %q, want {}", got.DetailJSON)
				}
				if got.Scope != nil || len(got.Tools) != 0 || got.FullEventJSON == "" {
					t.Fatalf("unexpected parsed fields: %+v", got)
				}
			},
		},
		{
			name: "invalidJSONDetailPreservedRaw",
			ev:   apitypes.Event{ID: "ev-2", Time: now, Detail: json.RawMessage(`not-json`)},
			check: func(t *testing.T, got appstate.LogsParsedDetail) {
				if got.DetailJSON != "not-json" {
					t.Fatalf("DetailJSON = %q, want not-json", got.DetailJSON)
				}
				if got.Scope != nil || got.Model != "" {
					t.Fatalf("unexpected structured fields on invalid JSON: %+v", got)
				}
			},
		},
		{
			name: "fullStructuredPayloadAndScopeFallbacks",
			ev: apitypes.Event{
				ID:     "ev-3",
				Time:   now,
				Kind:   "discover",
				Status: "selected",
				Detail: json.RawMessage(`{
					"model": " gpt-5 ",
					"summary": " routed ",
					"question": " which repo? ",
					"error": " boom ",
					"eligible": 12,
					"prompt_tokens": 100,
					"output_tokens": 25,
					"tool_id": "srv.write",
					"client": "claude",
					"method": "tools/call",
					"tool": "discover_tools",
					"servers": [" srv ", "", "other"],
					"fields": [" id ", "  "],
					"scope": {
						"agent": "codex",
						"cwd": "/repo/app",
						"context_status": "scope_required"
					},
					"tools": [
						"srv.read",
						"unknown.ping",
						{"tool_id": "srv.write", "reason": "matched write", "read_only": false},
						{"id": "extra.fn", "name": "fn", "reason": "custom"}
					]
				}`),
			},
			check: func(t *testing.T, got appstate.LogsParsedDetail) {
				if got.Model != "gpt-5" || got.Summary != "routed" || got.Question != "which repo?" || got.Error != "boom" {
					t.Fatalf("unexpected scalar strings: %+v", got)
				}
				if got.Eligible == nil || *got.Eligible != 12 ||
					got.PromptTokens == nil || *got.PromptTokens != 100 ||
					got.OutputTokens == nil || *got.OutputTokens != 25 {
					t.Fatalf("unexpected numeric fields: %+v", got)
				}
				if got.ToolID != "srv.write" || got.Client != "claude" || got.Method != "tools/call" || got.AgentToolName != "discover_tools" {
					t.Fatalf("unexpected protocol fields: %+v", got)
				}
				if len(got.Servers) != 2 || got.Servers[0] != "srv" || got.Servers[1] != "other" {
					t.Fatalf("Servers = %v", got.Servers)
				}
				if len(got.Fields) != 1 || got.Fields[0] != "id" {
					t.Fatalf("Fields = %v", got.Fields)
				}
				if got.Scope == nil || got.Scope.Agent != "codex" || got.Scope.Root != "/repo/app" || got.Scope.Status != "scope_required" {
					t.Fatalf("Scope = %+v", got.Scope)
				}
				if len(got.Tools) != 4 {
					t.Fatalf("Tools len = %d, want 4", len(got.Tools))
				}
				if got.Tools[0].ServerID != "srv" || !got.Tools[0].HasReadOnly || !got.Tools[0].ReadOnly {
					t.Fatalf("Tools[0] = %+v", got.Tools[0])
				}
				if got.Tools[1].ServerID != "unknown" || got.Tools[1].Name != "ping" {
					t.Fatalf("Tools[1] = %+v", got.Tools[1])
				}
				if got.Tools[2].ID != "srv.write" || got.Tools[2].Description != "Write item" || got.Tools[2].ReadOnly {
					t.Fatalf("Tools[2] = %+v", got.Tools[2])
				}
				if got.Tools[3].ServerID != "extra" || got.Tools[3].Reason != "custom" {
					t.Fatalf("Tools[3] = %+v", got.Tools[3])
				}
			},
		},
		{
			name: "emptyScopeFieldsReturnsNilScope",
			ev:   apitypes.Event{ID: "ev-4", Time: now, Detail: json.RawMessage(`{"scope":{"kind":"git"}}`)},
			check: func(t *testing.T, got appstate.LogsParsedDetail) {
				if got.Scope != nil {
					t.Fatalf("expected nil Scope when only kind is set, got %+v", got.Scope)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := appstate.LogsParseEventDetail(tt.ev, toolByID)
			tt.check(t, got)
		})
	}
}

func TestLogsMatchedBoundRepoAndReplayKey(t *testing.T) {
	state := &apitypes.Bootstrap{
		Scopes: apitypes.ScopeOverview{
			Observed: []apitypes.ObservedRepo{
				{Root: "/ws/obs-wt", Kind: "git", GitCommonDir: "/ws/obs/.git"},
			},
			Repositories: []apitypes.Repository{
				{ID: "repo-id", Name: "ByID", RootPaths: []string{"/ws/byid"}},
				{ID: "repo-git", Name: "ObsGit", GitCommonDirs: []string{"/ws/obs/.git"}},
				{ID: "repo-dotgit", Name: "DotGit", GitCommonDirs: []string{"/ws/dotgit/.git"}},
				{ID: "repo-short", Name: "Short", RootPaths: []string{"/ws"}},
				{ID: "repo-long", Name: "Long", RootPaths: []string{"/ws/app"}},
			},
		},
	}

	tests := []struct {
		name      string
		state     *apitypes.Bootstrap
		scope     appstate.LogsParsedScope
		wantID    string
		wantReply string
	}{
		{
			name:      "nilState",
			state:     nil,
			scope:     appstate.LogsParsedScope{RepoID: "repo-id"},
			wantID:    "",
			wantReply: "repo-id",
		},
		{
			name:      "exactRepoID",
			state:     state,
			scope:     appstate.LogsParsedScope{RepoID: "repo-id"},
			wantID:    "repo-id",
			wantReply: "repo-id",
		},
		{
			name:      "observedGitCommonDirMatch",
			state:     state,
			scope:     appstate.LogsParsedScope{RepoID: "*", Root: "/ws/obs-wt"},
			wantID:    "repo-git",
			wantReply: "repo-git",
		},
		{
			name:      "dotGitFallbackMatch",
			state:     state,
			scope:     appstate.LogsParsedScope{Kind: "git", Root: "/ws/dotgit"},
			wantID:    "repo-dotgit",
			wantReply: "repo-dotgit",
		},
		{
			name:      "longestRootPrefixMatch",
			state:     state,
			scope:     appstate.LogsParsedScope{Root: "/ws/app/sub"},
			wantID:    "repo-long",
			wantReply: "repo-long",
		},
		{
			name:      "unmatchedWildcardFallsBackToStar",
			state:     state,
			scope:     appstate.LogsParsedScope{Root: "/elsewhere"},
			wantID:    "",
			wantReply: "*",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := appstate.LogsMatchedBoundRepo(tt.state, tt.scope)
			gotID := ""
			if got != nil {
				gotID = got.ID
			}
			if gotID != tt.wantID {
				t.Fatalf("logsMatchedBoundRepo() ID = %q, want %q", gotID, tt.wantID)
			}
			if reply := appstate.LogsResolveReplayRepoKey(tt.state, tt.scope); reply != tt.wantReply {
				t.Fatalf("logsResolveReplayRepoKey() = %q, want %q", reply, tt.wantReply)
			}
		})
	}
}

func TestLogsMatchesFilters(t *testing.T) {
	evDeny := apitypes.Event{ID: "1", Kind: "invoke", Protocol: "cli", Decision: "deny", RuleID: "policy:pol-1", ServiceID: "gh", RepoID: "repo-1", Title: "gh pr merge"}
	evAllow := apitypes.Event{ID: "2", Kind: "invoke", Protocol: "mcp", Decision: "allow", ServiceID: "github", Title: "list_issues"}
	evApprove := apitypes.Event{ID: "3", Kind: "invoke", Protocol: "http", Decision: "approve", ApprovalID: "apv-7f3a21", ServiceID: "gh", RepoID: "repo-1"}

	cases := []struct {
		name string
		ev   apitypes.Event
		st   LogsPageState
		want bool
	}{
		{"protocolAndDecision", evDeny, LogsPageState{ProtocolIdx: 3, DecisionIdx: 3}, true},
		{"protocolMismatch", evDeny, LogsPageState{ProtocolIdx: 1}, false},
		{"decisionMismatch", evAllow, LogsPageState{DecisionIdx: 2}, false},
		{"repoMatch", evApprove, LogsPageState{RepoKey: "repo-1"}, true},
		{"repoMismatch", evAllow, LogsPageState{RepoKey: "repo-1"}, false},
		// Unbound means RepoID == "", independent of any scope status in Detail.
		{"unboundMatchesEmptyRepoID", evAllow, LogsPageState{RepoKey: LogsRepoUnbound}, true},
		{"unboundRejectsBoundRepo", evDeny, LogsPageState{RepoKey: LogsRepoUnbound}, false},
		{"serviceMatch", evDeny, LogsPageState{serviceID: "gh"}, true},
		{"serviceMismatch", evAllow, LogsPageState{serviceID: "gh"}, false},
		{"searchRuleID", evDeny, LogsPageState{Query: "POL-1"}, true},
		{"searchApprovalID", evApprove, LogsPageState{Query: "apv-7f3a"}, true},
		{"searchMiss", evAllow, LogsPageState{Query: "nothing"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := LogsMatchesFilters(tc.ev, &tc.st); got != tc.want {
				t.Fatalf("logsMatchesFilters() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLogsServerFilter(t *testing.T) {
	if _, active := logsServerFilter(&LogsPageState{}); active {
		t.Fatal("empty filters must render Bootstrap.Events without querying")
	}
	f, active := logsServerFilter(&LogsPageState{ProtocolIdx: 3, DecisionIdx: 2, RepoKey: "repo-1", serviceID: "gh", Query: " merge "})
	if !active || f.Protocol != "cli" || f.Decision != "approve" || f.RepoID != "repo-1" || f.ServiceID != "gh" || f.Query != "merge" || f.Limit != logsQueryPageSize {
		t.Fatalf("unexpected filter: %+v active=%v", f, active)
	}
	f, active = logsServerFilter(&LogsPageState{RepoKey: LogsRepoUnbound})
	if !active || f.RepoID != "" {
		t.Fatalf("unbound filter must not be sent as repo_id: %+v active=%v", f, active)
	}
}

func TestLogsPrepareEventsViewAndPendingEvent(t *testing.T) {
	events := []apitypes.Event{
		{ID: "e1", Kind: "discover", Status: "selected", Title: "first"},
		{ID: "e2", Kind: "invoke", Status: "error", Title: "second"},
		{ID: "e3", Kind: "discover", Status: "failed", Title: "third"},
	}
	st := &LogsPageState{ProtocolIdx: 1, DecisionIdx: 1, timelineLimit: 1}
	logsApplyPendingEvent(events, st, "e3")
	if st.SelectedID != "e3" {
		t.Fatalf("selectedID = %q, want e3", st.SelectedID)
	}
	if st.ProtocolIdx != 0 || st.DecisionIdx != 0 {
		t.Fatalf("expected incompatible filters to reset, got protocol=%d decision=%d", st.ProtocolIdx, st.DecisionIdx)
	}
	if st.timelineLimit < 3 {
		t.Fatalf("expected timelineLimit to expand for e3, got %d", st.timelineLimit)
	}

	filtered, errCount, active := logsPrepareEventsView(events, st)
	if len(filtered) != 3 || errCount != 2 {
		t.Fatalf("filtered=%d errCount=%d, want 3, 2", len(filtered), errCount)
	}
	if active == nil || active.ID != "e3" {
		t.Fatalf("active = %+v, want e3", active)
	}

	st.SelectedID = "missing"
	_, _, fallback := logsPrepareEventsView(events, st)
	if fallback == nil || fallback.ID != "e1" || st.SelectedID != "e1" {
		t.Fatalf("expected fallback to first event e1, got %+v (selected=%q)", fallback, st.SelectedID)
	}
}

func TestConfigOnlyFilter(t *testing.T) {
	st := &LogsPageState{configOnly: true}
	filter, active := logsServerFilter(st)
	if !active || !st.hasActiveFilters() || filter.Kind != "config" || !LogsMatchesFilters(apitypes.Event{Kind: "config"}, st) || LogsMatchesFilters(apitypes.Event{Kind: "invoke"}, st) {
		t.Fatal(filter)
	}
	st.resetFilters()
	all, active := logsServerFilter(st)
	if active || st.hasActiveFilters() || logsQueryKey(filter, "head") == logsQueryKey(all, "head") {
		t.Fatal("reset reused filtered event page")
	}
}
