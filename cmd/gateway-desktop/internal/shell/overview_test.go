package shell

import (
	"testing"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/logs"

	"github.com/egoist/mygo/ui"
)

func TestOverviewApprovalStripAndHandoff(t *testing.T) {
	pinApprovalClock(t)

	empty := approvalBootstrap()
	u := NewDesktopUI(appstate.NewCore(nil))
	u.State = &empty
	u.Loading = false
	tester := ui.NewTester(u.View, 1360, 900)
	if tester.HasText("前往处理") {
		t.Fatal("approval strip must not render without pending approvals")
	}

	older := testPendingApproval("apv-0", "carol", -5*time.Minute, time.Minute)
	boot := approvalBootstrap(older, testPendingApproval("apv-1", "alice", -time.Minute, 5*time.Minute))
	u = NewDesktopUI(appstate.NewCore(nil))
	u.State = &boot
	u.Loading = false
	tester = ui.NewTester(u.View, 1360, 900)
	for _, want := range []string{"2 条待处理审批", "alice / alpha-repo / gh / gh.pr.merge", "剩余 5m 0s", "前往处理"} {
		if !tester.HasText(want) {
			t.Fatalf("approval strip missing %q: %v", want, tester.Texts())
		}
	}
	if err := tester.Click("前往处理"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	st := u.logs.LogsState()
	if u.CurrentView() != appstate.ViewLogs || st.DecisionIdx != logs.LogsDecisionApproveIdx {
		t.Fatalf("handoff should land on Logs filtered to approve: view=%s decision=%d", u.CurrentView(), st.DecisionIdx)
	}
	if st.Approvals.SelectedID != "apv-1" || st.SelectedID != "ev-approve" {
		t.Fatalf("handoff should select the latest approval and its event: approval=%q event=%q", st.Approvals.SelectedID, st.SelectedID)
	}
}
