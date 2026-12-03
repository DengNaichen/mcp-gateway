package shell

import (
	"testing"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/instance"
	"gatewaylab/internal/apitypes"

	"github.com/egoist/mygo/ui"
)

func TestCatalogRendersControlledCLIToolsIsomorphically(t *testing.T) {
	app := NewDesktopUI(appstate.NewCore(&instance.Connection{UIURL: "http://127.0.0.1:1", Mode: instance.ModeAttached}))
	boot := apitypes.Bootstrap{MCPURL: "http://127.0.0.1:8788/mcp"}
	boot.Registry.Servers = []apitypes.Server{ghTestServer()}
	boot.Registry.Tools = ghTestTools()
	boot.Policies.Rules = []apitypes.PolicyRule{{ID: "pol-merge", Effect: "approve", Enabled: true, RepoKey: "*", ServiceID: "gh", ToolIDs: []string{"gh.pr.merge"}, Access: "rw"}}
	app.State = &boot
	app.Loading = false
	st := app.catalog.CatalogState()
	st.SelectedToolID = "gh.pr.merge"
	st.DetailTab = 1
	render := func() *ui.Tester {
		return ui.NewTester(func(c *ui.Context) {
			defer app.EnterHeadlessFrame()()
			app.catalog.RenderCatalog(c)
		}, 1500, 1400)
	}
	tester := render()
	for _, want := range []string{"pr.view", "pr.list", "pr.merge", "需审批", "受控 CLI 工具契约由网关生成并锁定"} {
		if !tester.HasText(want) {
			t.Fatalf("catalog missing %q: %v", want, tester.Texts())
		}
	}
	if tester.HasText("保存契约") {
		t.Fatal("controlled CLI contracts must not be editable from the catalog")
	}
	st.DetailTab = 0
	tester = render()
	if !tester.HasText("CLI 子命令") || !tester.HasText("gh pr merge") {
		t.Fatalf("catalog overview must show the CLI subcommand: %v", tester.Texts())
	}
}
