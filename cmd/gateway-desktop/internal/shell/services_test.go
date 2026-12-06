package shell

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/instance"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/services"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"

	"github.com/egoist/mygo/ui"
)

func TestReposAndBootstrap401SurfacesErrorWithoutStickingBusy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"authentication required"}`))
	}))
	defer srv.Close()

	boot := apitypes.Bootstrap{
		MCPURL: "http://127.0.0.1:8788/mcp",
		Registry: apitypes.Registry{
			Servers: []apitypes.Server{
				{ID: "svc-1", Name: "Svc", Kind: "http", Transport: "http", Endpoint: "https://api.example.com", Enabled: true},
			},
		},
	}

	// Repos mutation 401 -> BusyCount=0, error surfaced, UI remains responsive.
	uiRepos := NewDesktopUI(appstate.NewCore(&instance.Connection{UIURL: srv.URL, MCPURL: boot.MCPURL, Mode: instance.ModeAttached}))
	uiRepos.State = &boot
	uiRepos.Loading = false
	uiRepos.ViewMode = appstate.ViewRepos
	uiRepos.market.MarketState().Loaded = true

	tester := ui.NewTester(uiRepos.View, 1280, 820)
	if err := tester.Click("启用仓库隔离拦截"); err != nil {
		t.Fatalf("click enforce toggle: %v", err)
	}
	waitAsyncIdle(t, tester, uiRepos)
	if uiRepos.BusyCount != 0 || uiRepos.State == nil {
		t.Fatalf("expected Repos HTTP 401 to clear BusyCount and preserve State (busy=%d stateNil=%v)", uiRepos.BusyCount, uiRepos.State == nil)
	}

	// Initial bootstrap 401 -> sets BootError cleanly so the boot retry screen renders.
	uiBoot := NewDesktopUI(appstate.NewCore(&instance.Connection{UIURL: srv.URL, MCPURL: boot.MCPURL, Mode: instance.ModeAttached}))
	uiBoot.Refresh()
	deadline := time.Now().Add(3 * time.Second)
	for {
		leave := uiBoot.EnterHeadlessFrame()
		done := !uiBoot.Refreshing && !uiBoot.Loading
		bootErr := uiBoot.BootError
		leave()
		if done && bootErr != "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected initial bootstrap 401 to populate BootError")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestDesktopUIStateIsolationAndServiceToolIntent(t *testing.T) {
	a := NewDesktopUI(appstate.NewCore(nil))
	b := NewDesktopUI(appstate.NewCore(nil))

	a.services.ServicesState().ListQuery = "github"
	if b.services.ServicesState().ListQuery != "" {
		t.Fatalf("expected isolated per-instance servicesState, got %q", b.services.ServicesState().ListQuery)
	}

	a.OpenServiceTool("github.list_prs", "github")
	if a.CurrentView() != appstate.ViewServices || a.ActiveServiceID() != "github" {
		t.Fatalf("expected GitHub service detail, got %s / %s", a.CurrentView(), a.ActiveServiceID())
	}
	if toolID := a.ConsumeServiceTool(); toolID != "github.list_prs" {
		t.Fatalf("unexpected pending service tool: %q", toolID)
	}
	if again := a.ConsumeServiceTool(); again != "" {
		t.Fatal("expected pending service tool intent to be consumed once")
	}
}

const testGHDigest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func ghTestServer() apitypes.Server {
	return apitypes.Server{ID: "gh", Name: "GitHub CLI", Kind: "cli", Command: "/opt/homebrew/bin/gh", CommandSHA256: testGHDigest, Env: services.GhPresetEnv(), Enabled: true}
}

func ghTestTools() []apitypes.Tool {
	return []apitypes.Tool{
		{ID: "gh.pr.view", ServerID: "gh", Name: "pr.view", Description: "View a pull request on GitHub", ReadOnly: true, Enabled: true},
		{ID: "gh.pr.list", ServerID: "gh", Name: "pr.list", Description: "List pull requests on GitHub", ReadOnly: true, Enabled: true},
		{ID: "gh.pr.merge", ServerID: "gh", Name: "pr.merge", Description: "Merge a pull request on GitHub", Enabled: true},
	}
}

func TestGHPresetBuildsControlledCLIPayload(t *testing.T) {
	add := services.DefaultServiceAddFormState()
	add.Open(0)
	add.ApplyGHPreset()
	if add.Tab != services.ServiceAddTabCLI || add.Id != "gh" || add.CliCommand != "gh" {
		t.Fatalf("preset did not fill the CLI form: %+v", add)
	}
	payload, err := add.BuildCLIServerPayload()
	if err != nil {
		t.Fatal(err)
	}
	want := apitypes.Server{ID: "gh", Name: "GitHub CLI", Kind: "cli", Command: "gh", Env: map[string]string{"GH_TOKEN": "${GH_TOKEN}"}, Enabled: true}
	if !reflect.DeepEqual(payload, want) {
		t.Fatalf("payload = %+v, want %+v", payload, want)
	}

	add.CliSHA = strings.ToUpper(testGHDigest)
	if payload, err = add.BuildCLIServerPayload(); err != nil || payload.CommandSHA256 != testGHDigest {
		t.Fatalf("explicit digest must be normalized: %+v err=%v", payload, err)
	}
	add.CliSHA = "deadbeef"
	if _, err := add.BuildCLIServerPayload(); err == nil {
		t.Fatal("short digest must be rejected")
	}

	paste := services.DefaultServiceAddFormState()
	paste.PasteText = `{"id":"gh","name":"GitHub CLI","kind":"cli","command":"/usr/local/bin/gh","command_sha256":"` + testGHDigest + `"}`
	paste.ParsePasteJSON()
	if paste.Tab != services.ServiceAddTabCLI || paste.CliCommand != "/usr/local/bin/gh" || paste.CliSHA != testGHDigest {
		t.Fatalf("gateway CLI JSON must open the CLI form: %+v", paste)
	}
}

func TestServiceConnFormPreservesCLIPin(t *testing.T) {
	orig := ghTestServer()
	var st services.ServiceConnFormState
	st.HydrateConnForm(orig)
	st.ConnName = "GitHub (gh)"
	st.ConnEndpoint = "https://should-not-apply"
	st.ConnHeadersText = `{"X":"${Y}"}`
	out, err := st.BuildServerFromConnForm(orig)
	if err != nil {
		t.Fatal(err)
	}
	if out.Name != "GitHub (gh)" || out.Command != orig.Command || out.CommandSHA256 != testGHDigest ||
		!reflect.DeepEqual(out.Env, orig.Env) || out.Endpoint != "" || out.Transport != "" || len(out.Headers) != 0 {
		t.Fatalf("CLI pin/env must be preserved and HTTP fields ignored: %+v", out)
	}
}

// TestSubmitAddCLIServiceSavesPinAndKeychainToken covers the one-step gh preset:
// register (server pins the digest), store GH_TOKEN in the gateway keychain,
// then verify the source.
func TestSubmitAddCLIServiceSavesPinAndKeychainToken(t *testing.T) {
	var (
		mu        sync.Mutex
		savedSrv  apitypes.Server
		credPaths []string
		credBody  apitypes.SaveCredentialsRequest
		probed    apitypes.Server
	)
	boot := apitypes.Bootstrap{MCPURL: "http://127.0.0.1:8788/mcp"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/bootstrap":
			_ = json.NewEncoder(w).Encode(boot)
		case r.Method == http.MethodPut && r.URL.Path == "/api/servers":
			_ = json.NewDecoder(r.Body).Decode(&savedSrv)
			pinned := savedSrv
			pinned.Command, pinned.CommandSHA256 = "/opt/homebrew/bin/gh", testGHDigest
			boot.Registry.Servers = []apitypes.Server{pinned}
			boot.Registry.Tools = ghTestTools()
			_ = json.NewEncoder(w).Encode(pinned)
		case r.Method == http.MethodPut && r.URL.Path == "/api/servers/gh/credentials":
			credPaths = append(credPaths, r.URL.Path)
			_ = json.NewDecoder(r.Body).Decode(&credBody)
			_, _ = w.Write([]byte(`{"saved":true}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/setup/source":
			_ = json.NewDecoder(r.Body).Decode(&probed)
			_ = json.NewEncoder(w).Encode(apitypes.ConnectionCheck{Status: "success", Message: "已校验 GitHub CLI 和网关中保存的凭据", ToolCount: 8})
		case r.Method == http.MethodGet && r.URL.Path == "/api/servers/gh/credentials":
			_ = json.NewEncoder(w).Encode(apitypes.ServerCredentials{Persistent: true, Credentials: []apitypes.CredentialStatus{{Name: "GH_TOKEN", Configured: true, Saved: true}}})
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	uiApp := NewDesktopUI(appstate.NewCore(&instance.Connection{UIURL: srv.URL, MCPURL: boot.MCPURL, Mode: instance.ModeAttached}))
	bootCopy := boot
	uiApp.State = &bootCopy
	uiApp.Loading = false
	uiApp.ViewMode = appstate.ViewServices
	uiApp.market.MarketState().Loaded = true
	tester := ui.NewTester(uiApp.View, 1400, 1200)
	waitAsyncIdle(t, tester, uiApp)

	st := uiApp.services.ServicesState()
	st.Add.Open(services.ServiceAddTabCLI)
	st.Add.ApplyGHPreset()
	st.Add.CliToken = "ghp_secret_token_value"
	tester.Frame()
	if !tester.HasText("GitHub CLI（gh）受控接入") || tester.HasText("ghp_secret_token_value") {
		t.Fatal("CLI preset form must render with the token masked")
	}
	if err := tester.Click("钉死并接入"); err != nil {
		t.Fatal(err)
	}
	waitAsyncIdle(t, tester, uiApp)

	mu.Lock()
	if savedSrv.Kind != "cli" || savedSrv.Command != "gh" || savedSrv.Transport != "" || savedSrv.Env["GH_TOKEN"] != "${GH_TOKEN}" {
		t.Fatalf("unexpected registered server: %+v", savedSrv)
	}
	if strings.Contains(fmt.Sprint(savedSrv), "ghp_secret_token_value") {
		t.Fatal("token must never be sent as part of the server definition")
	}
	if len(credPaths) != 1 || credBody.Values["GH_TOKEN"] != "ghp_secret_token_value" {
		t.Fatalf("token must be stored via the credentials endpoint: paths=%v body=%+v", credPaths, credBody)
	}
	if probed.CommandSHA256 != testGHDigest {
		t.Fatalf("probe must use the pinned definition: %+v", probed)
	}
	mu.Unlock()

	if st.Add.Show || st.Add.CliToken != "" || uiApp.ActiveServiceID() != "gh" {
		t.Fatalf("expected modal closed, token cleared and detail opened (active=%q)", uiApp.ActiveServiceID())
	}
	if err := tester.Click("配置"); err != nil {
		t.Fatalf("open CLI configuration: %v", err)
	}
	for _, want := range []string{"/opt/homebrew/bin/gh", testGHDigest, "SHA-256"} {
		if !tester.HasText(want) {
			t.Fatalf("configuration missing %q: %v", want, tester.Texts())
		}
	}
	for _, unwanted := range []string{"同步工具", "浏览器 OAuth 登录", "健康与维护概览", "编辑"} {
		if tester.HasText(unwanted) {
			t.Fatalf("CLI detail must not show %q", unwanted)
		}
	}
}

func TestCLIServiceListRowAndCredentialStatus(t *testing.T) {
	app := NewDesktopUI(appstate.NewCore(&instance.Connection{UIURL: "http://127.0.0.1:1", Mode: instance.ModeAttached}))
	server := ghTestServer()

	if services.ServiceProtocolTag(server) != "CLI" || services.ServerTargetText(server) != "/opt/homebrew/bin/gh" {
		t.Fatalf("unexpected CLI tag/target: %q %q", services.ServiceProtocolTag(server), services.ServerTargetText(server))
	}

	for _, tc := range []struct {
		name               string
		saved, environment bool
		status             string
	}{
		{"keychain", true, false, "已托管在钥匙串"},
		{"keychain wins over env", true, true, "已托管在钥匙串"},
		{"host env ignored", false, true, "未托管（宿主机环境变量不生效）"},
		{"missing", false, false, "未配置"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := &services.ServicesPageState{CredentialValues: map[string]string{}, CredentialSelection: appstate.CredentialSelection{CredentialServerID: "gh", CredentialState: apitypes.ServerCredentials{
				Persistent:  true,
				Credentials: []apitypes.CredentialStatus{{Name: "GH_TOKEN", Configured: tc.saved, Saved: tc.saved, Environment: tc.environment}},
			}}}
			tester := ui.NewTester(func(c *ui.Context) { app.services.RenderServerCredentials(c, state, server) }, 1100, 500)
			if !tester.HasText("GH_TOKEN") || !tester.HasText(tc.status) {
				t.Fatalf("missing %q: %v", tc.status, tester.Texts())
			}

			if tester.HasText("浏览器 OAuth 登录") {
				t.Fatal("CLI credentials must not offer OAuth")
			}
		})
	}

	source := apitypes.ServiceReadiness{
		Status: apitypes.ReadinessMissingCredentials, Action: apitypes.ReadinessFillCredentials, MissingVars: []string{"GH_TOKEN"},
	}
	r := appstate.PresentServiceReadiness(server, source, apitypes.ConnectionCheck{}, false)
	if r.Kind != appstate.ReadinessMissingCreds || !strings.Contains(r.AlertDetail, "不读取宿主机环境变量") {
		t.Fatalf("expected CLI-specific missing credential readiness, got kind=%v detail=%q", r.Kind, r.AlertDetail)
	}

	boot := apitypes.Bootstrap{MCPURL: "http://127.0.0.1:8788/mcp"}
	boot.Registry.Servers = []apitypes.Server{server}
	boot.Registry.Tools = ghTestTools()
	boot.Setup.SourceChecks = map[string]apitypes.ConnectionCheck{"gh": {Status: "success", CheckedAt: time.Now()}}
	app.State = &boot
	app.Loading = false
	app.ViewMode = appstate.ViewServices
	app.market.MarketState().Loaded = true
	boot.Setup.SourceReadiness = map[string]apitypes.ServiceReadiness{"gh": {
		Status: apitypes.ReadinessReady, Action: apitypes.ReadinessNoAction,
		Credentials: apitypes.ServerCredentials{Persistent: true, Credentials: []apitypes.CredentialStatus{{Name: "GH_TOKEN", Configured: true, Saved: true}}},
	}}
	st := app.services.ServicesState()
	tester := ui.NewTester(func(c *ui.Context) {
		defer app.EnterHeadlessFrame()()
		app.services.RenderServiceList(c, st)
	}, 1400, 900)
	for _, want := range []string{"GitHub CLI", "CLI", "sha256:0123456789ab"} {
		if !tester.HasText(want) {
			t.Fatalf("service list row missing %q: %v", want, tester.Texts())
		}
	}
}
