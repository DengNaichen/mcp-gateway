package shell

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/instance"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"

	"github.com/egoist/mygo/ui"
)

func TestPlaygroundPolicySimulation(t *testing.T) {
	var (
		mu   sync.Mutex
		reqs []apitypes.PolicyEvaluateRequest
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodPost || r.URL.Path != "/api/policies/evaluate" {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var in apitypes.PolicyEvaluateRequest
		_ = json.Unmarshal(raw, &in)
		mu.Lock()
		reqs = append(reqs, in)
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(apitypes.PolicyEvaluateResult{
			Effect: "approve", RuleID: "policy:pol-2", Reason: "merge needs review",
			Trace: []apitypes.PolicyTraceStep{
				{Stage: "availability", Matched: true, Effect: "allow", RuleID: "availability"},
				{Stage: "deny"},
				{Stage: "baseline", Matched: true, Effect: "allow", RuleID: "scope:repo-1"},
				{Stage: "approve", Matched: true, Effect: "approve", RuleID: "policy:pol-2", Reason: "merge needs review"},
			},
		})
	}))
	defer srv.Close()

	boot := apitypes.Bootstrap{
		Registry: apitypes.Registry{
			Servers: []apitypes.Server{{ID: "gh", Name: "gh CLI", Enabled: true}, {ID: "demo", Name: "Demo", Enabled: true, Demo: true}},
			Tools: []apitypes.Tool{
				{ID: "gh.pr.merge", ServerID: "gh", Enabled: true},
				{ID: "demo.echo", ServerID: "demo", Enabled: true},
			},
		},
		Scopes: apitypes.ScopeOverview{Repositories: []apitypes.Repository{{ID: "repo-1", Name: "alpha-repo"}}},
	}
	u := NewDesktopUI(appstate.NewCore(&instance.Connection{UIURL: srv.URL, Mode: instance.ModeAttached}))
	u.State = &boot
	u.Loading = false
	ps := u.playground.PlaygroundState().PolicyState()
	ps.RepoLabel = "alpha-repo"
	tester := ui.NewTester(func(c *ui.Context) {
		defer u.EnterHeadlessFrame()()
		u.playground.RenderPlayground(c)
	}, 1400, 1600)
	tester.Frame()

	if ps.ToolID != "gh.pr.merge" {
		t.Fatalf("toolID = %q, want first real enabled tool", ps.ToolID)
	}
	if err := tester.Click("推演裁决"); err != nil {
		t.Fatal(err)
	}
	waitAsyncIdle(t, tester, u)

	mu.Lock()
	if len(reqs) != 1 || reqs[0] != (apitypes.PolicyEvaluateRequest{ToolID: "gh.pr.merge", RepoID: "repo-1"}) {
		t.Fatalf("unexpected evaluate requests: %+v", reqs)
	}
	mu.Unlock()
	for _, want := range []string{"approve", "policy:pol-2", "启用状态", "显式 Deny", "仓库基线", "显式 Approve", "未命中，继续", "approve · policy:pol-2 · merge needs review"} {
		if !tester.HasText(want) {
			t.Fatalf("policy result missing %q: %v", want, tester.Texts())
		}
	}
}
