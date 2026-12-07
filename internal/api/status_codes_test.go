package api

import (
	"database/sql"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"

	"github.com/DengNaichen/mcp-gateway/core/modelclient"

	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

const invalidJSONMessage = "请求不是有效的 JSON"

// TestUnknownServerReturns404: an ID that names no server is "not found" on
// every per-server route, not a malformed request and not a silent success.
func TestUnknownServerReturns404(t *testing.T) {
	f := newGatewayFixture(t)
	for _, ep := range []struct{ method, path, body string }{
		{"GET", "/api/servers/missing/credentials", ""},
		{"PUT", "/api/servers/missing/credentials", `{"values":{"TOKEN":"secret"}}`},
		{"DELETE", "/api/servers/missing/oauth", ""},
		{"POST", "/api/servers/missing/sync", ""},
		{"POST", "/api/servers/missing/tools", `{"ids":[]}`},
		{"DELETE", "/api/servers/missing", ""},
	} {
		if e := decodeM1Response[apitypes.Error](t, f.call(t, ep.method, ep.path, "", ep.body), 404); e.Code != "server_not_found" || e.Error == "" {
			t.Errorf("%s %s: %+v", ep.method, ep.path, e)
		}
	}
	// A registered server keeps the statuses these routes had before.
	for _, ep := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", "/api/servers/svc/credentials", "", 200},
		{"PUT", "/api/servers/svc/credentials", `{"values":{"UNREFERENCED":"secret"}}`, 400},
		{"DELETE", "/api/servers/svc/oauth", "", 400},
		{"POST", "/api/servers/svc/sync", "", 400},
		{"POST", "/api/servers/svc/tools", `{"ids":["other.tool"]}`, 400},
		{"POST", "/api/servers/svc/tools", `{"ids":["svc.observe"]}`, 200},
	} {
		if got := f.call(t, ep.method, ep.path, "", ep.body); got.Code != ep.status {
			t.Errorf("%s %s %s: %d %s, want %d", ep.method, ep.path, ep.body, got.Code, got.Body, ep.status)
		}
	}
	if got := decodeM1Response[apitypes.Deleted](t, f.call(t, "DELETE", "/api/servers/svc", "", ""), 200); !got.Deleted {
		t.Fatalf("delete: %+v", got)
	}
	if e := decodeM1Response[apitypes.Error](t, f.call(t, "DELETE", "/api/servers/svc", "", ""), 404); e.Code != "server_not_found" {
		t.Fatalf("second delete: %+v", e)
	}
	servers := decodeM1Response[apitypes.ServerList](t, f.call(t, "GET", "/api/servers", "", ""), 200)
	if ids := itemIDs(servers.Items, serverID); slices.Contains(ids, "svc") || slices.Contains(ids, "missing") {
		t.Fatalf("servers after delete: %v", ids)
	}
}

// TestActionRoutesAcceptEmptyBody: an action whose body has only optional
// fields needs no body, and still rejects a body that is not valid JSON.
func TestActionRoutesAcceptEmptyBody(t *testing.T) {
	f := newApprovalFixture(t, false, adminTestToken)
	request := func(value string) string {
		body := fmt.Sprintf(`{"tool_id":"svc.change","arguments":{"value":%q}}`, value)
		return requireChallenge(t, f.call(t, "POST", "/api/invoke", "", body), "approval_required")
	}
	decide := func(id, action, body string) *httptest.ResponseRecorder {
		return f.call(t, "POST", "/api/approvals/"+id+"/"+action, adminTestToken, body)
	}
	approved, denied, noted := request("a"), request("b"), request("c")
	for _, body := range []string{"{", "[]", `{"note":1}`, `{} {}`} {
		decodeM1Response[apitypes.Error](t, decide(approved, "approve", body), 400)
	}
	if a := decodeM1Response[apitypes.Approval](t, decide(approved, "approve", ""), 200); a.Status != "approved" || a.DecisionNote != "" {
		t.Fatalf("approve without a body: %+v", a)
	}
	if a := decodeM1Response[apitypes.Approval](t, decide(denied, "deny", " \n\t"), 200); a.Status != "denied" {
		t.Fatalf("deny with a blank body: %+v", a)
	}
	if a := decodeM1Response[apitypes.Approval](t, decide(noted, "deny", `{"note":"not now"}`), 200); a.Status != "denied" || a.DecisionNote != "not now" {
		t.Fatalf("deny with a note: %+v", a)
	}

	run := func(body string) apitypes.Error {
		t.Helper()
		out := f.call(t, "POST", "/api/maintenance/sources/missing/run", adminTestToken, body)
		if out.Code < 400 {
			t.Fatalf("run of an unknown source: %d %s", out.Code, out.Body)
		}
		return decodeM1Response[apitypes.Error](t, out, out.Code)
	}
	for _, body := range []string{"", "  ", "{}", `{"force":true}`} {
		if e := run(body); e.Error == invalidJSONMessage {
			t.Errorf("run with body %q was rejected as invalid JSON", body)
		}
	}
	if e := run("{"); e.Error != invalidJSONMessage {
		t.Errorf("run with a malformed body: %+v", e)
	}
	// Routes with required fields still need a body.
	for _, ep := range []struct{ method, path string }{{"PUT", "/api/servers"}, {"PUT", "/api/scopes/mode"}, {"PATCH", "/api/servers/svc"}} {
		if e := decodeM1Response[apitypes.Error](t, f.call(t, ep.method, ep.path, adminTestToken, ""), 400); e.Error != invalidJSONMessage {
			t.Errorf("%s %s without a body: %+v", ep.method, ep.path, e)
		}
	}
}

// TestSetupSourceReportsWhetherTheSourceWasSaved: both failures are 400; the
// code says which one left a source behind.
func TestSetupSourceReportsWhetherTheSourceWasSaved(t *testing.T) {
	f := newGatewayFixture(t)
	registered := func(id string) bool {
		return f.call(t, "GET", "/api/servers/"+id, "", "").Code == 200
	}
	// Nothing listens on this port, so the save succeeds and the check fails.
	unreachable := `{"id":"unreachable","name":"Unreachable","kind":"http","endpoint":"http://127.0.0.1:1","enabled":true}`
	e := decodeM1Response[apitypes.Error](t, f.call(t, "POST", "/api/setup/source", "", unreachable), 400)
	requireConfigEvent(t, configEvents(t, f.handler), "server", "unreachable", "create")
	if e.Code != "source_saved_unverified" || e.Error != "配置已保存，连接尚未试通" || e.Detail == "" || !registered("unreachable") {
		t.Fatalf("saved but unverified: %+v registered=%v", e, registered("unreachable"))
	}
	e = decodeM1Response[apitypes.Error](t, f.call(t, "POST", "/api/setup/source", "", `{"id":"rejected","name":"Rejected","kind":"unknown","endpoint":"https://example.com"}`), 400)
	if e.Code != "" || e.Error != "工具来源配置有误" || registered("rejected") {
		t.Fatalf("rejected before saving: %+v registered=%v", e, registered("rejected"))
	}
	svc := decodeM1Response[apitypes.Server](t, f.call(t, "GET", "/api/servers/svc", "", ""), 200)
	if check := decodeM1Response[apitypes.ConnectionCheck](t, f.call(t, "POST", "/api/setup/source", "", string(mustJSON(t, svc))), 200); check.Status != "success" {
		t.Fatalf("reachable source: %+v", check)
	}
}

func TestSetupModelReportsWhetherSettingsWereSaved(t *testing.T) {
	f := newGatewayFixture(t)
	settings := func() apitypes.SettingsStatus {
		t.Helper()
		return decodeM1Response[apitypes.SettingsStatus](t, f.call(t, "GET", "/api/settings", "", ""), 200)
	}
	start := settings()

	// The model is unreachable: nothing is saved and the provider code stays.
	unreachable := start.Settings
	unreachable.BaseURL, unreachable.Model, unreachable.TimeoutSeconds = "http://127.0.0.1:1/v1", "offline", 5
	out := f.call(t, "POST", "/api/setup/model", "", string(mustJSON(t, unreachable)))
	if e := decodeM1Response[apitypes.Error](t, out, out.Code); out.Code < 500 || e.Code != modelclient.CodeUnavailable || e.Error != "模型连接测试失败，未保存配置" || settings() != start {
		t.Fatalf("unreachable model: %d %+v settings=%+v", out.Code, e, settings())
	}

	// Values rejected before the connection test save nothing either, and
	// keep the message that names the problem.
	rejected := start.Settings
	rejected.MaxTools = 0
	e := decodeM1Response[apitypes.Error](t, f.call(t, "POST", "/api/setup/model", "", string(mustJSON(t, rejected))), 400)
	if e.Code != "model_not_saved" || e.Error != "返回工具数需为 1–12" || settings() != start {
		t.Fatalf("rejected settings: %+v settings=%+v", e, settings())
	}
	rejected = start.Settings
	rejected.BaseURL = "not a url"
	if e := decodeM1Response[apitypes.Error](t, f.call(t, "POST", "/api/setup/model", "", string(mustJSON(t, rejected))), 400); e.Code != "model_not_saved" || e.Error == "" || settings() != start {
		t.Fatalf("rejected base URL: %+v settings=%+v", e, settings())
	}

	// The model answers, but with no enabled tool the routing check cannot
	// pass: the settings are saved and the code says so.
	if err := f.g.EnableTools("svc", nil); err != nil {
		t.Fatal(err)
	}
	prior := len(configEvents(t, f.handler))
	saved := start.Settings
	saved.MaxTools = start.MaxTools + 1
	e = decodeM1Response[apitypes.Error](t, f.call(t, "POST", "/api/setup/model", "", string(mustJSON(t, saved))), 400)
	events := configEvents(t, f.handler)
	requireConfigEvent(t, events[:len(events)-prior], "settings", "1", "update")
	if e.Code != "model_saved_unverified" || e.Error != "配置已保存，模型路由尚未试通" || settings().MaxTools != saved.MaxTools {
		t.Fatalf("saved but unverified: %+v settings=%+v", e, settings())
	}
}

// The values are valid and the connection is unchanged, but the save itself
// fails: nothing is saved, and the code says so.
func TestSetupModelReportsAFailedSaveAsNotSaved(t *testing.T) {
	f := newGatewayFixture(t)
	start := decodeM1Response[apitypes.SettingsStatus](t, f.call(t, "GET", "/api/settings", "", ""), 200)
	db, err := sql.Open("sqlite", filepath.Join(f.svcs.DataDir, "gateway.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TRIGGER fail_settings_update BEFORE UPDATE ON settings BEGIN SELECT RAISE(ABORT, 'inject failure'); END;`); err != nil {
		t.Fatal(err)
	}
	changed := start.Settings
	changed.MaxTools = start.MaxTools + 1
	e := decodeM1Response[apitypes.Error](t, f.call(t, "POST", "/api/setup/model", "", string(mustJSON(t, changed))), 500)
	if e.Code != "model_not_saved" || e.Error == "" {
		t.Fatalf("failed save: %+v", e)
	}
	if after := decodeM1Response[apitypes.SettingsStatus](t, f.call(t, "GET", "/api/settings", "", ""), 200); after != start {
		t.Fatalf("a failed save changed the settings: %+v, want %+v", after, start)
	}
}

func TestErrorCodeFallsBackOnlyWhenTheFailureHasNoCode(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"provider code": {&modelclient.Error{Kind: modelclient.ErrRateLimited, Code: modelclient.CodeRateLimited, Message: "slow down"}, modelclient.CodeRateLimited},
		"fault code":    {fault.WithCode(fault.New(fault.Conflict, "changed", nil), "cli_binary_changed"), "cli_binary_changed"},
		"no code":       {fault.New(fault.Upstream, "failed", nil), "model_not_saved"},
		"unmapped":      {fmt.Errorf("plain failure"), "model_not_saved"},
	} {
		if got := errorCode(tc.err, "model_not_saved"); got != tc.want {
			t.Errorf("%s: errorCode = %q, want %q", name, got, tc.want)
		}
	}
	w := httptest.NewRecorder()
	failWithCode(w, "配置已保存", "detail", "model_saved_unverified", &modelclient.Error{Kind: modelclient.ErrRateLimited, Code: modelclient.CodeRateLimited, Message: "slow down"})
	if e := decodeM1Response[apitypes.Error](t, w, 429); e.Code != "model_saved_unverified" || e.Error != "配置已保存" || e.Detail != "detail" {
		t.Fatalf("failWithCode: %+v", e)
	}
}
