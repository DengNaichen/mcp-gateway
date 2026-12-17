package api

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func savedCredentials(t *testing.T, f *gatewayFixture, serverID string) []string {
	t.Helper()
	status := decodeM1Response[apitypes.ServerCredentials](t, f.call(t, "GET", "/api/servers/"+serverID+"/credentials", "", ""), 200)
	saved := []string{}
	for _, c := range status.Credentials {
		if c.Saved {
			saved = append(saved, c.Name)
		}
	}
	return saved
}

func managedTool(t *testing.T, f *gatewayFixture, id string) apitypes.Tool {
	t.Helper()
	tools := decodeM1Response[apitypes.ToolList](t, f.call(t, "GET", "/api/tools", "", ""), 200)
	i := slices.IndexFunc(tools.Items, func(tool apitypes.Tool) bool { return tool.ID == id })
	if i < 0 {
		t.Fatalf("tool %s is not registered", id)
	}
	return tools.Items[i]
}

// registerCLISource registers a controlled CLI source backed by a fixture
// executable and returns the IDs of its generated tools.
func registerCLISource(t *testing.T, f *gatewayFixture) []string {
	t.Helper()
	dir := t.TempDir()
	name := "gh"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	server := apitypes.Server{ID: "gh", Name: "GitHub", Kind: "cli", Command: "gh", Enabled: true, Env: map[string]string{"GH_TOKEN": "${GH_TOKEN}"}}
	decodeM1Response[apitypes.Server](t, f.call(t, "PUT", "/api/servers", "", string(mustJSON(t, server))), 200)
	tools := decodeM1Response[apitypes.ToolList](t, f.call(t, "GET", "/api/servers/gh/tools", "", ""), 200)
	if len(tools.Items) == 0 {
		t.Fatal("CLI source generated no tools")
	}
	return itemIDs(tools.Items, toolID)
}

// TestPatchServerKeepsOmittedFieldsAndSavedCredentials is the property a
// partial update exists for: a caller that sends one field cannot clear the
// others or delete the credentials they reference.
func TestPatchServerKeepsOmittedFieldsAndSavedCredentials(t *testing.T) {
	f := newGatewayFixture(t)
	source := apitypes.Server{
		ID: "api", Name: "API", Description: "original", Kind: "http", Endpoint: "https://api.example.com", Enabled: true,
		Headers:      map[string]string{"Authorization": "Bearer ${TOKEN_A}", "X-Tenant": "${TOKEN_B}"},
		Env:          map[string]string{"REGION": "${TOKEN_C}"},
		RedactFields: []string{"user.email"}, RedactEmails: true,
	}
	decodeM1Response[apitypes.Server](t, f.call(t, "PUT", "/api/servers", "", string(mustJSON(t, source))), 200)
	decodeM1Response[apitypes.Saved](t, f.call(t, "PUT", "/api/servers/api/credentials", "",
		`{"values":{"TOKEN_A":"secret-a","TOKEN_B":"secret-b","TOKEN_C":"secret-c"}}`), 200)
	patch := func(body string) apitypes.Server {
		t.Helper()
		return decodeM1Response[apitypes.Server](t, f.call(t, "PATCH", "/api/servers/api", "", body), 200)
	}
	current := func() apitypes.Server {
		t.Helper()
		return decodeM1Response[apitypes.Server](t, f.call(t, "GET", "/api/servers/api", "", ""), 200)
	}
	all := []string{"TOKEN_A", "TOKEN_B", "TOKEN_C"}

	want := source
	want.Enabled = false
	if got := patch(`{"enabled":false}`); !reflect.DeepEqual(got, want) || !reflect.DeepEqual(current(), want) {
		t.Fatalf("disable changed other fields:\n got  %+v\n want %+v", got, want)
	}
	if got := savedCredentials(t, f, "api"); !slices.Equal(got, all) {
		t.Fatalf("disabling the source deleted saved credentials: %v", got)
	}

	want.Name, want.Description, want.Enabled = "Renamed", "", true
	// A null field reads as omitted, so it keeps the headers too.
	if got := patch(`{"name":"Renamed","description":"","enabled":true,"headers":null}`); !reflect.DeepEqual(got, want) {
		t.Fatalf("scalar patch:\n got  %+v\n want %+v", got, want)
	}
	if got := patch(`{}`); !reflect.DeepEqual(got, want) {
		t.Fatalf("empty patch changed the source: %+v", got)
	}
	if got := savedCredentials(t, f, "api"); !slices.Equal(got, all) {
		t.Fatalf("scalar patches deleted saved credentials: %v", got)
	}

	// Replacing headers prunes exactly the credential they stop referencing.
	want.Headers = map[string]string{"Authorization": "Bearer ${TOKEN_A}"}
	if got := patch(`{"headers":{"Authorization":"Bearer ${TOKEN_A}"}}`); !reflect.DeepEqual(got, want) {
		t.Fatalf("header patch:\n got  %+v\n want %+v", got, want)
	}
	if got := savedCredentials(t, f, "api"); !slices.Equal(got, []string{"TOKEN_A", "TOKEN_C"}) {
		t.Fatalf("after dropping X-Tenant: %v", got)
	}
	// The pruned credential is deleted, not hidden: bringing its reference
	// back finds it unset.
	patch(`{"headers":{"Authorization":"Bearer ${TOKEN_A}","X-Tenant":"${TOKEN_B}"}}`)
	if got := savedCredentials(t, f, "api"); !slices.Equal(got, []string{"TOKEN_A", "TOKEN_C"}) {
		t.Fatalf("re-adding X-Tenant revived its credential: %v", got)
	}
	patch(`{"headers":{"Authorization":"Bearer ${TOKEN_A}"}}`)
	// An explicit empty map clears the field and its credential.
	want.Env = nil
	if got := patch(`{"env":{},"redact_fields":["a.b","c"]}`); len(got.Env) != 0 || !slices.Equal(got.RedactFields, []string{"a.b", "c"}) || !reflect.DeepEqual(got.Headers, want.Headers) {
		t.Fatalf("env patch: %+v", got)
	}
	if got := savedCredentials(t, f, "api"); !slices.Equal(got, []string{"TOKEN_A"}) {
		t.Fatalf("after clearing env: %v", got)
	}

	before := current()
	for body, wantMessage := range map[string]string{
		`{"enabld":false}`:            `"enabld"`,
		`{"id":"other"}`:              `"id"`,
		`{"demo":true}`:               `"demo"`,
		`{"endpoint":"not a url"}`:    "",
		`{"headers":{"X":"literal"}}`: "",
		`{"kind":"cli"}`:              "",
		`{"enabled":"yes"}`:           "",
		`[]`:                          "",
		``:                            "",
		// The body is an object and its members are the exact field names:
		// a null body is not "no change", and ENABLED is not enabled.
		`null`:                                "JSON 对象",
		`"enabled"`:                           "",
		`{"ENABLED":false}`:                   `"ENABLED"`,
		`{"Enabled":false}`:                   `"Enabled"`,
		`{"enabled":true,"Name":"Shadow"}`:    `"Name"`,
		`{"redact_Emails":false}`:             `"redact_Emails"`,
		`{"enabled":false} {"enabled":false}`: "",
	} {
		e := decodeM1Response[apitypes.Error](t, f.call(t, "PATCH", "/api/servers/api", "", body), 400)
		if !strings.Contains(e.Error, wantMessage) {
			t.Fatalf("PATCH %s: %+v does not name %s", body, e, wantMessage)
		}
	}
	if after := current(); !reflect.DeepEqual(after, before) {
		t.Fatalf("a rejected patch changed the source:\n before %+v\n after  %+v", before, after)
	}
	if got := savedCredentials(t, f, "api"); !slices.Equal(got, []string{"TOKEN_A"}) {
		t.Fatalf("a rejected patch changed credentials: %v", got)
	}
	if e := decodeM1Response[apitypes.Error](t, f.call(t, "PATCH", "/api/servers/missing", "", `{"enabled":false}`), 404); e.Code != "server_not_found" {
		t.Fatalf("missing source: %+v", e)
	}
	if got := itemIDs(decodeM1Response[apitypes.ServerList](t, f.call(t, "GET", "/api/servers", "", ""), 200).Items, serverID); slices.Contains(got, "missing") {
		t.Fatalf("patching a missing source created it: %v", got)
	}
}

func TestPatchServerOnControlledCLISourceKeepsPinAndTools(t *testing.T) {
	f := newGatewayFixture(t)
	tools := registerCLISource(t, f)
	decodeM1Response[apitypes.Saved](t, f.call(t, "POST", "/api/servers/gh/tools", "", string(mustJSON(t, apitypes.EnableToolsRequest{IDs: tools[:2]}))), 200)
	decodeM1Response[apitypes.Saved](t, f.call(t, "PUT", "/api/servers/gh/credentials", "", `{"values":{"GH_TOKEN":"gh-secret"}}`), 200)
	before := decodeM1Response[apitypes.Server](t, f.call(t, "GET", "/api/servers/gh", "", ""), 200)

	got := decodeM1Response[apitypes.Server](t, f.call(t, "PATCH", "/api/servers/gh", "", `{"enabled":false,"description":"paused"}`), 200)
	want := before
	want.Enabled, want.Description = false, "paused"
	if !reflect.DeepEqual(got, want) || got.CommandSHA256 == "" {
		t.Fatalf("CLI patch:\n got  %+v\n want %+v", got, want)
	}
	if saved := savedCredentials(t, f, "gh"); !slices.Equal(saved, []string{"GH_TOKEN"}) {
		t.Fatalf("CLI patch deleted the saved token: %v", saved)
	}
	list := decodeM1Response[apitypes.ToolList](t, f.call(t, "GET", "/api/tools?server_id=gh&enabled=true", "", ""), 200)
	if got := itemIDs(list.Items, toolID); !slices.Equal(got, tools[:2]) {
		t.Fatalf("CLI patch changed tool enablement: %v, want %v", got, tools[:2])
	}
	// The CLI source shape stays enforced on a partial update.
	decodeM1Response[apitypes.Error](t, f.call(t, "PATCH", "/api/servers/gh", "", `{"env":{}}`), 400)
	decodeM1Response[apitypes.Error](t, f.call(t, "PATCH", "/api/servers/gh", "", `{"kind":"http","endpoint":"https://example.com"}`), 400)
}

func TestPatchToolChangesOneToolAtomically(t *testing.T) {
	f := newGatewayFixture(t)
	patch := func(id, body string) *httptest.ResponseRecorder {
		return f.call(t, "PATCH", "/api/tools/"+id, "", body)
	}
	before := map[string]apitypes.Tool{}
	for _, id := range []string{"svc.observe", "svc.develop", "svc.deploy"} {
		before[id] = managedTool(t, f, id)
	}

	want := before["svc.deploy"]
	want.Enabled = false
	if got := decodeM1Response[apitypes.Tool](t, patch("svc.deploy", `{"enabled":false}`), 200); !reflect.DeepEqual(got, want) {
		t.Fatalf("disable:\n got  %+v\n want %+v", got, want)
	}
	for _, id := range []string{"svc.observe", "svc.develop"} {
		if got := managedTool(t, f, id); !reflect.DeepEqual(got, before[id]) {
			t.Fatalf("patching svc.deploy changed %s: %+v", id, got)
		}
	}
	want.Description, want.ReadOnly, want.Tags, want.Enabled = "ship a release", true, []string{"release", "write"}, true
	got := decodeM1Response[apitypes.Tool](t, patch("svc.deploy", `{"description":"ship a release","read_only":true,"tags":["release","write"],"enabled":true}`), 200)
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(managedTool(t, f, "svc.deploy"), want) {
		t.Fatalf("metadata patch:\n got  %+v\n want %+v", got, want)
	}
	if got := decodeM1Response[apitypes.Tool](t, patch("svc.deploy", `{"tags":[]}`), 200); len(got.Tags) != 0 {
		t.Fatalf("clearing tags: %+v", got)
	}

	current := managedTool(t, f, "svc.deploy")
	for body, wantMessage := range map[string]string{
		`{"enabld":true}`:        `"enabld"`,
		`{"name":"renamed"}`:     `"name"`,
		`{"input_schema":{}}`:    `"input_schema"`,
		`{"server_id":"other"}`:  `"server_id"`,
		`{"description":""}`:     "",
		`{"read_only":"always"}`: "",
		``:                       "",
		`null`:                   "JSON 对象",
		`{"ENABLED":false}`:      `"ENABLED"`,
		`{"Read_Only":true}`:     `"Read_Only"`,
	} {
		e := decodeM1Response[apitypes.Error](t, patch("svc.deploy", body), 400)
		if !strings.Contains(e.Error, wantMessage) {
			t.Fatalf("PATCH %s: %+v does not name %s", body, e, wantMessage)
		}
	}
	if after := managedTool(t, f, "svc.deploy"); !reflect.DeepEqual(after, current) {
		t.Fatalf("a rejected patch changed the tool: %+v", after)
	}
	if e := decodeM1Response[apitypes.Error](t, patch("svc.missing", `{"enabled":true}`), 404); e.Code != "tool_not_found" {
		t.Fatalf("missing tool: %+v", e)
	}

	// Concurrent single-tool toggles all land; a set-replacing update would
	// have each caller overwrite the others.
	ids := []string{"svc.observe", "svc.develop", "svc.deploy"}
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Go(func() {
			if out := patch(id, `{"enabled":false}`); out.Code != 200 {
				t.Errorf("concurrent disable %s: %d %s", id, out.Code, out.Body)
			}
		})
	}
	wg.Wait()
	disabled := decodeM1Response[apitypes.ToolList](t, f.call(t, "GET", "/api/tools?server_id=svc&enabled=false", "", ""), 200)
	if got := itemIDs(disabled.Items, toolID); !slices.Equal(got, []string{"svc.deploy", "svc.develop", "svc.observe"}) {
		t.Fatalf("concurrent disables lost an update: %v", got)
	}
}

func TestDeleteToolRemovesOneTool(t *testing.T) {
	f := newGatewayFixture(t)
	before := managedTool(t, f, "svc.observe")
	if got := decodeM1Response[apitypes.Deleted](t, f.call(t, "DELETE", "/api/tools/svc.deploy", "", ""), 200); !got.Deleted {
		t.Fatalf("delete: %+v", got)
	}
	left := decodeM1Response[apitypes.ToolList](t, f.call(t, "GET", "/api/servers/svc/tools", "", ""), 200)
	if got := itemIDs(left.Items, toolID); !slices.Equal(got, []string{"svc.develop", "svc.observe"}) {
		t.Fatalf("tools after delete: %v", got)
	}
	if got := managedTool(t, f, "svc.observe"); !reflect.DeepEqual(got, before) {
		t.Fatalf("delete changed a sibling: %+v", got)
	}
	decodeM1Response[apitypes.Server](t, f.call(t, "GET", "/api/servers/svc", "", ""), 200)
	for _, id := range []string{"svc.deploy", "svc.missing"} {
		if e := decodeM1Response[apitypes.Error](t, f.call(t, "DELETE", "/api/tools/"+id, "", ""), 404); e.Code != "tool_not_found" {
			t.Fatalf("delete %s: %+v", id, e)
		}
	}
	decodeM1Response[apitypes.Error](t, f.call(t, "POST", "/api/invoke", "", `{"tool_id":"svc.deploy","arguments":{}}`), 404)
}

// Tools of a controlled CLI source are generated with the source: a caller
// may toggle one, and may not edit or remove one.
func TestControlledCLIToolsAllowOnlyEnablement(t *testing.T) {
	f := newGatewayFixture(t)
	tools := registerCLISource(t, f)
	id := tools[0]
	before := managedTool(t, f, id)
	if before.Enabled {
		t.Fatalf("generated tool starts enabled: %+v", before)
	}
	want := before
	want.Enabled = true
	if got := decodeM1Response[apitypes.Tool](t, f.call(t, "PATCH", "/api/tools/"+id, "", `{"enabled":true}`), 200); !reflect.DeepEqual(got, want) {
		t.Fatalf("enable CLI tool:\n got  %+v\n want %+v", got, want)
	}
	for _, body := range []string{`{"description":"edited"}`, `{"read_only":false}`, `{"tags":[]}`, `{"enabled":false,"description":"edited"}`} {
		if e := decodeM1Response[apitypes.Error](t, f.call(t, "PATCH", "/api/tools/"+id, "", body), 400); e.Code != "cli_tool_protected" {
			t.Fatalf("PATCH %s: %+v", body, e)
		}
	}
	if e := decodeM1Response[apitypes.Error](t, f.call(t, "DELETE", "/api/tools/"+id, "", ""), 400); e.Code != "cli_tool_protected" {
		t.Fatalf("delete CLI tool: %+v", e)
	}
	if got := managedTool(t, f, id); !reflect.DeepEqual(got, want) {
		t.Fatalf("a rejected change reached the CLI tool: %+v", got)
	}
	if got := itemIDs(decodeM1Response[apitypes.ToolList](t, f.call(t, "GET", "/api/servers/gh/tools", "", ""), 200).Items, toolID); !slices.Equal(got, tools) {
		t.Fatalf("CLI tools changed: %v", got)
	}
}

func TestManagementWrites(t *testing.T) {
	f := newGatewayFixture(t)
	decodeM1Response[apitypes.Tool](t, f.call(t, "PATCH", "/api/tools/svc.deploy", "", `{"enabled":false}`), 200)
	decodeM1Response[apitypes.Server](t, f.call(t, "PATCH", "/api/servers/svc", "", `{"enabled":false}`), 200)
	decodeM1Response[apitypes.Deleted](t, f.call(t, "DELETE", "/api/tools/svc.deploy", "", ""), 200)
}

func TestModelProfileSaveFlags(t *testing.T) {
	f := newGatewayFixture(t)
	put := func(body string) *httptest.ResponseRecorder {
		return f.call(t, "PUT", "/api/model-profiles", "", body)
	}
	profiles := func() apitypes.ModelProfileList {
		t.Helper()
		return decodeM1Response[apitypes.ModelProfileList](t, f.call(t, "GET", "/api/model-profiles", "", ""), 200)
	}
	settings := func() apitypes.SettingsStatus {
		t.Helper()
		return decodeM1Response[apitypes.SettingsStatus](t, f.call(t, "GET", "/api/settings", "", ""), 200)
	}
	startProfiles, startSettings := profiles(), settings()
	// Nothing listens here, so every save below succeeds only by skipping the ping.
	const unreachable = `"base_url":"http://127.0.0.1:1/v1","max_tools":3,"timeout_seconds":5`

	if out := put(`{` + unreachable + `,"model":"offline"}`); out.Code < 500 {
		t.Fatalf("save without skip_ping reached an unreachable model: %d %s", out.Code, out.Body)
	}
	if got := profiles(); !reflect.DeepEqual(got, startProfiles) {
		t.Fatalf("a failed ping saved a profile: %+v", got)
	}

	spare := decodeM1Response[apitypes.ModelProfile](t, put(`{`+unreachable+`,"id":"spare","model":"offline","skip_ping":true,"keep_active":true,"api_key":"spare-key"}`), 200)
	if spare.ID != "spare" || spare.Active || !spare.KeyConfigured || spare.Model != "offline" {
		t.Fatalf("spare profile: %+v", spare)
	}
	got := profiles()
	if got.ActiveID != startProfiles.ActiveID || len(got.Items) != len(startProfiles.Items)+1 || got.Items[len(got.Items)-1].ID != "spare" || settings() != startSettings {
		t.Fatalf("keep_active switched the active profile: %+v settings=%+v", got, settings())
	}
	// Editing the inactive profile keeps it inactive.
	if edited := decodeM1Response[apitypes.ModelProfile](t, put(`{`+unreachable+`,"id":"spare","model":"offline-2","skip_ping":true,"keep_active":true}`), 200); edited.Active || edited.Model != "offline-2" || !edited.KeyConfigured {
		t.Fatalf("edited spare profile: %+v", edited)
	}
	if got := profiles(); got.ActiveID != startProfiles.ActiveID || settings() != startSettings {
		t.Fatalf("editing an inactive profile changed the active one: %+v", got)
	}
	// Editing the active profile with keep_active updates the active settings.
	active := decodeM1Response[apitypes.ModelProfile](t, put(`{`+unreachable+`,"id":"`+startProfiles.ActiveID+`","model":"active-edit","skip_ping":true,"keep_active":true}`), 200)
	if !active.Active || active.ID != startProfiles.ActiveID {
		t.Fatalf("active profile after keep_active edit: %+v", active)
	}
	if got := settings(); got.Model != "active-edit" || got.MaxTools != 3 || profiles().ActiveID != startProfiles.ActiveID {
		t.Fatalf("active settings after keep_active edit: %+v", got)
	}

	// skip_ping alone keeps the default of activating the saved profile.
	switched := decodeM1Response[apitypes.ModelProfile](t, put(`{`+unreachable+`,"id":"spare","model":"offline-2","skip_ping":true}`), 200)
	if !switched.Active || profiles().ActiveID != "spare" || settings().Model != "offline-2" || !settings().KeyConfigured {
		t.Fatalf("skip_ping without keep_active: %+v settings=%+v", switched, settings())
	}
	// Field validation still applies when the ping is skipped.
	for _, body := range []string{
		`{"base_url":"http://127.0.0.1:1/v1","max_tools":3,"timeout_seconds":5,"model":"","skip_ping":true}`,
		`{"base_url":"http://127.0.0.1:1/v1","max_tools":0,"timeout_seconds":5,"model":"m","skip_ping":true}`,
		`{"base_url":"","max_tools":3,"timeout_seconds":5,"model":"m","skip_ping":true,"keep_active":true}`,
	} {
		decodeM1Response[apitypes.Error](t, put(body), 400)
	}
}

// An ID names the profile a save is for. A new ID with the connection of
// another profile creates a profile; it never updates that other profile or
// stores the supplied key under it.
func TestSavingAModelProfileByIDNeverUpdatesAnother(t *testing.T) {
	f := newGatewayFixture(t)
	profiles := func() apitypes.ModelProfileList {
		t.Helper()
		return decodeM1Response[apitypes.ModelProfileList](t, f.call(t, "GET", "/api/model-profiles", "", ""), 200)
	}
	settings := func() apitypes.SettingsStatus {
		t.Helper()
		return decodeM1Response[apitypes.SettingsStatus](t, f.call(t, "GET", "/api/settings", "", ""), 200)
	}
	profile := func(list apitypes.ModelProfileList, id string) apitypes.ModelProfile {
		t.Helper()
		i := slices.IndexFunc(list.Items, func(p apitypes.ModelProfile) bool { return p.ID == id })
		if i < 0 {
			t.Fatalf("profile %s is not saved: %+v", id, list.Items)
		}
		return list.Items[i]
	}
	save := func(req apitypes.SaveModelProfileRequest) apitypes.ModelProfile {
		t.Helper()
		req.SkipPing, req.KeepActive = true, true
		return decodeM1Response[apitypes.ModelProfile](t, f.call(t, "PUT", "/api/model-profiles", "", string(mustJSON(t, req))), 200)
	}
	start, startSettings := profiles(), settings()
	active := profile(start, start.ActiveID)

	twin := active
	twin.ID, twin.MaxTools = "twin", active.MaxTools+1
	saved := save(apitypes.SaveModelProfileRequest{ModelProfile: twin, KeyUpdate: apitypes.KeyUpdate{APIKey: "twin-key"}})
	if saved.ID != "twin" || saved.Active || !saved.KeyConfigured || saved.MaxTools != twin.MaxTools {
		t.Fatalf("saved profile: %+v", saved)
	}
	got := profiles()
	if got.ActiveID != start.ActiveID || len(got.Items) != len(start.Items)+1 || profile(got, start.ActiveID) != active || settings() != startSettings {
		t.Fatalf("saving profile twin changed the active profile:\n got  %+v settings=%+v\n want %+v settings=%+v", got, settings(), active, startSettings)
	}
	// Clearing the key of the new profile leaves the active one's key alone.
	if cleared := save(apitypes.SaveModelProfileRequest{ModelProfile: twin, KeyUpdate: apitypes.KeyUpdate{ClearKey: true}}); cleared.ID != "twin" || cleared.KeyConfigured {
		t.Fatalf("cleared profile: %+v", cleared)
	}
	if got := profiles(); profile(got, start.ActiveID) != active || settings() != startSettings {
		t.Fatalf("clearing the key of profile twin changed the active profile: %+v", got)
	}

	// Without an ID a save still updates the profile that has the connection.
	unnamed := active
	unnamed.ID, unnamed.MaxTools = "", active.MaxTools+2
	if updated := save(apitypes.SaveModelProfileRequest{ModelProfile: unnamed}); updated.ID != start.ActiveID || !updated.Active || updated.MaxTools != unnamed.MaxTools {
		t.Fatalf("save without an ID: %+v", updated)
	}
	if got := profiles(); len(got.Items) != len(start.Items)+1 || settings().MaxTools != unnamed.MaxTools {
		t.Fatalf("save without an ID created a profile: %+v", got)
	}
}

// A PATCH that moves the upstream target clears the saved credentials it does
// not supply again, reports only their names, and keeps the ones supplied in
// the write-only "credentials" field.
func TestPatchServerTargetChangeClearsCredentialsOverHTTP(t *testing.T) {
	f := newGatewayFixture(t)
	source := apitypes.Server{ID: "api", Name: "API", Kind: "http", Endpoint: "https://api.example.com", Enabled: true,
		Headers: map[string]string{"Authorization": "Bearer ${TOKEN_A}", "X-Tenant": "${TOKEN_B}"}}
	decodeM1Response[apitypes.SavedServer](t, f.call(t, "PUT", "/api/servers", "", string(mustJSON(t, source))), 200)
	decodeM1Response[apitypes.Saved](t, f.call(t, "PUT", "/api/servers/api/credentials", "", `{"values":{"TOKEN_A":"test-only-a","TOKEN_B":"test-only-b"}}`), 200)

	// Non-target fields keep every credential.
	kept := f.call(t, "PATCH", "/api/servers/api", "", `{"name":"Renamed","redact_emails":true}`)
	if got := decodeM1Response[apitypes.SavedServer](t, kept, 200); len(got.ClearedCredentials) != 0 || strings.Contains(kept.Body.String(), "cleared_credentials") {
		t.Fatalf("non-target patch cleared credentials: %s", kept.Body)
	}
	if got := savedCredentials(t, f, "api"); !slices.Equal(got, []string{"TOKEN_A", "TOKEN_B"}) {
		t.Fatalf("non-target patch: %v", got)
	}

	// Unknown fields stay rejected; credentials is a known, strict field.
	decodeM1Response[apitypes.Error](t, f.call(t, "PATCH", "/api/servers/api", "", `{"endpoint":"https://new.example.com","credential":{"TOKEN_A":"x"}}`), 400)
	decodeM1Response[apitypes.Error](t, f.call(t, "PATCH", "/api/servers/api", "", `{"endpoint":"https://new.example.com","credentials":{"UNRELATED":"x"}}`), 400)
	if got := savedCredentials(t, f, "api"); !slices.Equal(got, []string{"TOKEN_A", "TOKEN_B"}) {
		t.Fatalf("rejected patch changed credentials: %v", got)
	}
	if got := decodeM1Response[apitypes.Server](t, f.call(t, "GET", "/api/servers/api", "", ""), 200); got.Endpoint != source.Endpoint {
		t.Fatalf("rejected patch moved the endpoint: %s", got.Endpoint)
	}

	res := f.call(t, "PATCH", "/api/servers/api", "", `{"endpoint":"https://new.example.com","credentials":{"TOKEN_A":"test-only-new"}}`)
	body := res.Body.String()
	dec := json.NewDecoder(strings.NewReader(body))
	dec.DisallowUnknownFields()
	var got apitypes.SavedServer
	if res.Code != 200 || dec.Decode(&got) != nil {
		t.Fatalf("HTTP %d: %s", res.Code, body)
	}
	if got.Endpoint != "https://new.example.com" || !slices.Equal(got.ClearedCredentials, []string{"TOKEN_B"}) {
		t.Fatalf("retarget response: %+v", got)
	}
	if strings.Contains(body, "test-only") || strings.Contains(body, `"credentials"`) {
		t.Fatalf("response echoes credential values: %s", body)
	}
	if saved := savedCredentials(t, f, "api"); !slices.Equal(saved, []string{"TOKEN_A"}) {
		t.Fatalf("after retarget: %v", saved)
	}
}
