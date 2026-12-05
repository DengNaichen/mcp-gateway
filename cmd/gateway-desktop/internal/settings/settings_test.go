package settings

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/instance"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

const secretURL = "https://user:pw@llm.example.com/v1?api_key=topsecret"

type fakeGateway struct {
	mu       sync.Mutex
	boot     apitypes.Bootstrap
	saves    []apitypes.SaveModelProfileRequest
	activate []string
	deleted  []string
}

func (g *fakeGateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.URL.Path == "/api/bootstrap":
		_ = json.NewEncoder(w).Encode(g.boot)
	case r.URL.Path == "/api/model-profiles" && r.Method == http.MethodPut:
		var req apitypes.SaveModelProfileRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		g.saves = append(g.saves, req)
		_ = json.NewEncoder(w).Encode(req.ModelProfile)
	case strings.HasSuffix(r.URL.Path, "/activate"):
		id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/model-profiles/"), "/activate")
		g.activate = append(g.activate, id)
		for i := range g.boot.Profiles {
			g.boot.Profiles[i].Active = g.boot.Profiles[i].ID == id
		}
		_ = json.NewEncoder(w).Encode(apitypes.ModelProfile{ID: id, Active: true})
	case strings.HasPrefix(r.URL.Path, "/api/model-profiles/") && r.Method == http.MethodDelete:
		g.deleted = append(g.deleted, strings.TrimPrefix(r.URL.Path, "/api/model-profiles/"))
		_, _ = w.Write([]byte(`{}`))
	default:
		_, _ = w.Write([]byte(`{}`))
	}
}

func (g *fakeGateway) snapshot() (saves []apitypes.SaveModelProfileRequest, activate, deleted []string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]apitypes.SaveModelProfileRequest(nil), g.saves...), append([]string(nil), g.activate...), append([]string(nil), g.deleted...)
}

func twoProfiles(persistent bool) apitypes.Bootstrap {
	return apitypes.Bootstrap{
		MCPURL:                "http://127.0.0.1:8789/mcp",
		CredentialsPersistent: persistent,
		Profiles: []apitypes.ModelProfile{
			{ID: "p1", BaseURL: secretURL, Model: "router-large", MaxTools: 6, TimeoutSeconds: 45, Active: true, KeyConfigured: true},
			{ID: "p2", BaseURL: "http://127.0.0.1:11434/v1", Model: "qwen3-8b", MaxTools: 4, TimeoutSeconds: 60},
		},
	}
}

func newTestPage(t *testing.T, boot apitypes.Bootstrap) (*Page, *ui.Tester, *fakeGateway) {
	t.Helper()
	gw := &fakeGateway{boot: boot}
	srv := httptest.NewServer(gw)
	t.Cleanup(srv.Close)
	core := appstate.NewCore(&instance.Connection{UIURL: srv.URL, MCPURL: boot.MCPURL, ListenAddr: "127.0.0.1:8789", DataDir: t.TempDir()})
	if err := core.RefreshSync(); err != nil {
		t.Fatalf("RefreshSync: %v", err)
	}
	page := &Page{Core: core}
	tester := ui.NewTester(func(c *ui.Context) {
		defer core.EnterHeadlessFrame()()
		theme.ApplySailTheme(c)
		page.RenderSettings(c)
	}, 1000, 760)
	tester.Advance(20 * time.Millisecond)
	return page, tester, gw
}

// waitFor advances frames until cond holds, for async API round trips.
// cond runs under the headless frame lock, like UpdateUI callbacks.
func waitFor(t *testing.T, page *Page, tester *ui.Tester, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	holds := func() bool {
		defer page.EnterHeadlessFrame()()
		return cond()
	}
	for !holds() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s; texts=%v", what, tester.Texts())
		}
		time.Sleep(5 * time.Millisecond)
		tester.Advance(10 * time.Millisecond)
	}
	tester.Frame()
}

func TestEmptyModelStateFlagsAttention(t *testing.T) {
	i18n.WithLang(i18n.LangEN, func() {
		page, tester, _ := newTestPage(t, apitypes.Bootstrap{CredentialsPersistent: true})
		for _, want := range []string{"No model configured", "Add model profile"} {
			if !tester.HasText(want) {
				t.Fatalf("missing %q; texts=%v", want, tester.Texts())
			}
		}
		if !ModelNeedsAttention(page.Core) {
			t.Fatal("empty profiles should flag the settings entry")
		}
		if err := tester.Click("Add model profile"); err != nil {
			t.Fatal(err)
		}
		if !page.model.open || page.model.profile.ID != "" || page.model.maxTools != "6" || page.model.timeout != "45" {
			t.Fatalf("new profile form = %+v", page.model)
		}
	})
}

func TestProfilesHideURLSecretsAndWarnWithoutKeychain(t *testing.T) {
	i18n.WithLang(i18n.LangEN, func() {
		page, tester, _ := newTestPage(t, twoProfiles(false))
		for _, want := range []string{"router-large", "qwen3-8b", "llm.example.com/v1", "This run only", "No key", "Current"} {
			if !tester.HasText(want) {
				t.Fatalf("missing %q; texts=%v", want, tester.Texts())
			}
		}
		if !tester.HasText(i18n.T("settings.model.keychain_warning")) {
			t.Fatal("expected the keychain warning")
		}
		for _, text := range tester.Texts() {
			if strings.Contains(text, "topsecret") || strings.Contains(text, "pw@") {
				t.Fatalf("URL secret rendered: %q", text)
			}
		}
		if !ModelNeedsAttention(page.Core) {
			t.Fatal("in-memory key should flag the settings entry")
		}
	})
}

func TestActivateSwitchesProfile(t *testing.T) {
	i18n.WithLang(i18n.LangEN, func() {
		page, tester, gw := newTestPage(t, twoProfiles(true))
		if ModelNeedsAttention(page.Core) {
			t.Fatal("persistent keys and a profile need no attention")
		}
		page.activateProfile(page.State.Profiles[1])
		waitFor(t, page, tester, "activation", func() bool { return page.model.activating == "" })
		if _, act, _ := gw.snapshot(); len(act) != 1 || act[0] != "p2" {
			t.Fatalf("activate calls = %v", act)
		}
		if !page.State.Profiles[1].Active {
			t.Fatal("state not refreshed after activation")
		}
	})
}

func TestEditKeepsSavedURLWhenRedactedPrefillUntouched(t *testing.T) {
	i18n.WithLang(i18n.LangEN, func() {
		page, tester, gw := newTestPage(t, twoProfiles(true))
		page.openProfile(page.State.Profiles[0])
		tester.Frame()
		if page.model.baseURL != "https://llm.example.com/v1" {
			t.Fatalf("prefilled URL = %q", page.model.baseURL)
		}
		page.model.apiKey = "sk-new"
		page.model.maxTools = "8"
		tester.Frame()
		if err := tester.Click("Save"); err != nil {
			t.Fatal(err)
		}
		waitFor(t, page, tester, "save", func() bool { return !page.model.open })
		saves, _, _ := gw.snapshot()
		if len(saves) != 1 {
			t.Fatalf("saves = %d", len(saves))
		}
		got := saves[0]
		if got.ID != "p1" || got.BaseURL != secretURL || got.APIKey != "sk-new" || got.MaxTools != 8 || !got.SkipPing || got.KeepActive {
			t.Fatalf("save request = %+v", got)
		}
		if page.model.apiKey != "" {
			t.Fatal("key left in form state after save")
		}
	})
}

func TestNewProfileKeepsActiveChoiceAndValidatesRanges(t *testing.T) {
	i18n.WithLang(i18n.LangEN, func() {
		page, tester, gw := newTestPage(t, twoProfiles(true))
		page.openProfile(apitypes.ModelProfile{})
		page.model.baseURL = "https://api.example.com/v1"
		page.model.model = "small"
		page.model.maxTools = "50"
		tester.Frame()
		if err := tester.Click("Save"); err != nil {
			t.Fatal(err)
		}
		if !tester.HasText(i18n.T("settings.profile.err_range")) {
			t.Fatalf("expected range error; texts=%v", tester.Texts())
		}
		if saves, _, _ := gw.snapshot(); len(saves) != 0 {
			t.Fatalf("invalid form was sent: %+v", saves)
		}

		page.model.maxTools = "12"
		if err := tester.Click("Save"); err != nil {
			t.Fatal(err)
		}
		waitFor(t, page, tester, "save", func() bool { return !page.model.open })
		saves, _, _ := gw.snapshot()
		if len(saves) != 1 || saves[0].ID != "" || !saves[0].KeepActive || saves[0].BaseURL != "https://api.example.com/v1" {
			t.Fatalf("save request = %+v", saves)
		}
	})
}

func TestDeleteNeedsConfirmation(t *testing.T) {
	i18n.WithLang(i18n.LangEN, func() {
		page, tester, gw := newTestPage(t, twoProfiles(true))
		page.openProfile(page.State.Profiles[1])
		tester.Frame()
		if err := tester.Click("Delete"); err != nil {
			t.Fatal(err)
		}
		if _, _, del := gw.snapshot(); len(del) != 0 {
			t.Fatal("deleted without confirmation")
		}
		if err := tester.Click("Confirm delete"); err != nil {
			t.Fatal(err)
		}
		waitFor(t, page, tester, "delete", func() bool { return !page.model.open })
		if _, _, del := gw.snapshot(); len(del) != 1 || del[0] != "p2" {
			t.Fatalf("deleted = %v", del)
		}
	})
}

func TestGatewayTabAndDiagnosticsCarryNoSecrets(t *testing.T) {
	i18n.WithLang(i18n.LangEN, func() {
		page, tester, _ := newTestPage(t, twoProfiles(true))
		if err := tester.Click("Gateway"); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"http://127.0.0.1:8789/mcp", "127.0.0.1:8789", page.Runtime.DataDir} {
			if !tester.HasText(want) {
				t.Fatalf("missing %q; texts=%v", want, tester.Texts())
			}
		}
		if err := tester.Click("About"); err != nil {
			t.Fatal(err)
		}
		if err := tester.Click("Copy"); err != nil {
			t.Fatal(err)
		}
		diag := tester.Clipboard()
		if !strings.Contains(diag, "model profiles 2") {
			t.Fatalf("diagnostics = %q", diag)
		}
		for _, leak := range []string{"llm.example.com", "topsecret", "router-large", "11434"} {
			if strings.Contains(diag, leak) {
				t.Fatalf("diagnostics leak %q: %q", leak, diag)
			}
		}
	})
}
