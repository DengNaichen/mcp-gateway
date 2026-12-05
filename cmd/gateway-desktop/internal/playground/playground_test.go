package playground

import (
	"testing"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func TestBuildPlaygroundViewModelAndReplayHandoff(t *testing.T) {
	state := &apitypes.Bootstrap{
		Registry: apitypes.Registry{
			Servers: []apitypes.Server{
				{ID: "gh", Name: "GitHub", Enabled: true},
				{ID: "demo", Name: "Demo", Enabled: true, Demo: true},
				{ID: "off", Name: "Disabled", Enabled: false},
			},
			Tools: []apitypes.Tool{
				{ID: "gh.list", ServerID: "gh", Name: "list", Enabled: true},
				{ID: "gh.merge", ServerID: "gh", Name: "merge", Enabled: true},
				{ID: "demo.ping", ServerID: "demo", Name: "ping", Enabled: true},
				{ID: "off.fn", ServerID: "off", Name: "fn", Enabled: true},
			},
		},
		Scopes: apitypes.ScopeOverview{
			Repositories: []apitypes.Repository{
				{ID: "r1", Name: "MyRepo"},
				{ID: "r2", Name: "MyRepo"},
			},
			Rules: []apitypes.ScopeRule{
				{
					RepoKey: "r1",
					Grants: []apitypes.ServiceGrant{
						{ServerID: "gh", Access: "rw", ToolIDs: []string{"gh.list"}},
					},
				},
			},
		},
	}

	st := &PlaygroundState{
		serviceScopeLabel: "全部已启用服务",
		simRepoLabel:      "管理员全量",
	}

	vm := buildPlaygroundViewModel(state, st)
	if vm.eligibleCount != 2 {
		t.Fatalf("eligibleCount = %d, want 2 (gh.list + gh.merge)", vm.eligibleCount)
	}
	if len(vm.scopeOptions) != 2 {
		t.Fatalf("scopeOptions = %v, want 2 (all + GitHub)", vm.scopeOptions)
	}
	if len(vm.repoOptions) != 4 {
		t.Fatalf("repoOptions = %v, want 4 with disambiguated duplicate name", vm.repoOptions)
	}

	// Simulate repo scope r1 restricting gh to only gh.list.
	st.SimRepoKey = "r1"
	vmScoped := buildPlaygroundViewModel(state, st)
	if vmScoped.eligibleCount != 1 {
		t.Fatalf("scoped eligibleCount = %d, want 1", vmScoped.eligibleCount)
	}

	// Replay handoff resets demo and result state.
	st.includeDemo = true
	st.result = &apitypes.DiscoverResult{Status: "selected"}
	pgApplyReplayHandoff(st, state, appstate.PlaygroundReplayIntent{
		Intent:   "list issues",
		RepoKey:  "r2",
		HasScope: true,
	})
	if st.Intent != "list issues" || st.SimRepoKey != "r2" || st.includeDemo || st.result != nil {
		t.Fatalf("unexpected state after replay handoff: %+v", st)
	}
}
