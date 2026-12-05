package repos

import (
	"fmt"
	"testing"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/market"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"

	"github.com/egoist/mygo/ui"
)

func TestRepoMatrixHorizontalScrollKeepsColumnsAligned(t *testing.T) {
	core := &appstate.Core{State: &apitypes.Bootstrap{}}
	app := &Page{Core: core, Market: &market.Page{Core: core}}
	for i := range 8 {
		app.State.Registry.Servers = append(app.State.Registry.Servers, apitypes.Server{ID: fmt.Sprint(i), Name: fmt.Sprintf("Service %d", i)})
	}
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).FillWidth().FillHeight().Padding(20).Children(func() { app.renderReposMatrix(c, app.ReposState(), app.State) })
	}, 800, 600)
	tester.Frame()
	before, ok := tester.Find("Service 7")
	if !ok || before.X < 800 {
		t.Fatal("wide matrix must preserve column width beyond viewport")
	}
	tester.Scroll(400, 80, 1200, 0)
	tester.Frame()
	after, ok := tester.Find("Service 7")
	cell, cellOK := tester.Find("全局默认 * · Service 7")
	if !ok || !cellOK || after.X >= before.X || cell.X < 20 || cell.X+cell.W > 780 {
		t.Fatalf("last column not reachable: header=%+v cell=%+v", after, cell)
	}
	first, _ := tester.Find("全局默认 * · Service 6")
	if cell.X-first.X != repoMatrixMinServiceWidth {
		t.Fatalf("checkbox columns changed width: %+v %+v", first, cell)
	}
	if cell.X < after.X-24 || cell.X > after.X+after.W {
		t.Fatalf("header and checkbox drifted: %+v %+v", after, cell)
	}
}

func TestRepoMatrixCentersHeadersAndFitsDetailsButton(t *testing.T) {
	core := &appstate.Core{State: &apitypes.Bootstrap{}}
	app := &Page{Core: core, Market: &market.Page{Core: core}}
	app.State.Registry.Servers = []apitypes.Server{
		{ID: "github", Name: "GitHub"},
		{ID: "vercel", Name: "Vercel"},
		{ID: "supabase", Name: "Supabase"},
		{ID: "notion", Name: "Notion"},
	}
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).FillWidth().FillHeight().Padding(20).Children(func() { app.renderReposMatrix(c, app.ReposState(), app.State) })
	}, 920, 600)
	// First frame measures scroll viewport width; second frame lays out with adaptive columns.
	tester.Frame()
	tester.Frame()

	details, ok := tester.Find("全局默认 * 详情")
	if !ok || details.X+details.W > 900 {
		t.Fatalf("details button clipped outside viewport: %+v", details)
	}
	for _, name := range []string{"GitHub", "Vercel", "Supabase", "Notion"} {
		hdr, hdrOK := tester.Find(name)
		cell, cellOK := tester.Find("全局默认 * · " + name)
		if !hdrOK || !cellOK {
			t.Fatalf("missing header or cell for %s: hdr=%v cell=%v", name, hdrOK, cellOK)
		}
		// Header text sits to the right of its 15px icon + 5px gap, so group center is (hdr.X - 20 + hdr.X + hdr.W) / 2.
		groupCenter := (hdr.X - 20 + hdr.X + hdr.W) / 2
		cellCenter := cell.X + cell.W/2
		if diff := groupCenter - cellCenter; diff < -2 || diff > 2 {
			t.Fatalf("%s header center (%.1f) and checkbox center (%.1f) misaligned: hdr=%+v cell=%+v", name, groupCenter, cellCenter, hdr, cell)
		}
	}
}

func TestRepoMatrixActionColumnAlignmentAndNoRWBadges(t *testing.T) {
	core := &appstate.Core{State: &apitypes.Bootstrap{}}
	app := &Page{Core: core, Market: &market.Page{Core: core}}
	app.State.Registry.Servers = []apitypes.Server{
		{ID: "github", Name: "GitHub"},
		{ID: "vercel", Name: "Vercel"},
		{ID: "supabase", Name: "Supabase"},
	}
	app.State.Scopes.Repositories = []apitypes.Repository{
		{ID: "mcp-gateway", Name: "mcp-gateway", RemoteHint: "DengNaichen/mcp-gateway"},
		{ID: "roster", Name: "Roster", RemoteHint: "DengNaichen/Roster"},
	}
	app.State.Scopes.Rules = []apitypes.ScopeRule{
		{RepoKey: "mcp-gateway", Grants: []apitypes.ServiceGrant{{ServerID: "github", Access: "rw"}}},
	}

	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).FillWidth().FillHeight().Padding(20).Children(func() {
			app.renderReposMatrix(c, app.ReposState(), app.State)
		})
	}, 1020, 600)
	tester.Frame()
	tester.Frame()

	if tester.HasText("RW") || tester.HasText("RO") {
		t.Fatal("matrix view must not render RW/RO badges")
	}

	hdr, okH := tester.Find("操作")
	globalDetails, okG := tester.Find("全局默认 * 详情")
	repoDetails, okR := tester.Find("mcp-gateway 详情")
	rosterDetails, okR2 := tester.Find("Roster 详情")
	if !okH || !okG || !okR || !okR2 {
		t.Fatalf("missing action column items: hdr=%v global=%v repo=%v roster=%v", okH, okG, okR, okR2)
	}
	if diff := globalDetails.X - repoDetails.X; diff < -1 || diff > 1 {
		t.Fatalf("global details X (%.1f) misaligned with bound repo details X (%.1f)", globalDetails.X, repoDetails.X)
	}
	if diff := repoDetails.X - rosterDetails.X; diff < -1 || diff > 1 {
		t.Fatalf("bound repo details X (%.1f) misaligned with roster details X (%.1f)", repoDetails.X, rosterDetails.X)
	}
	hdrCenter := hdr.X + hdr.W/2
	detailsCenter := globalDetails.X + globalDetails.W/2
	if diff := hdrCenter - detailsCenter; diff < -2 || diff > 2 {
		t.Fatalf("action header center (%.1f) misaligned with details button center (%.1f)", hdrCenter, detailsCenter)
	}
}
