package services

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
	"time"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/instance"
	"gatewaylab/internal/apitypes"
)

func TestSaveMaintenanceConfigPreservesRepositoryProviderAndModel(t *testing.T) {
	nextRun := time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)
	existingSource := apitypes.MaintenanceSource{
		ServerID:        "svc-billing",
		Format:          "openapi",
		Files:           []string{"/specs/old.yaml"},
		URLs:            []string{"https://example.com/old.yaml"},
		OperationIDs:    []string{"listInvoices"},
		Instructions:    "Keep endpoints concise.",
		Enabled:         true,
		AutoPublish:     false,
		IntervalMinutes: 30,
		TimeoutSeconds:  600,
		Provider:        "openai",
		Model:           "gpt-5.4",
		Repository: &apitypes.RepositorySource{
			URL:              "https://github.com/acme/billing-api",
			Ref:              "main",
			Files:            []string{"api/openapi.yaml"},
			Project:          "billing",
			EventsEnabled:    true,
			WebhookSecretEnv: "BILLING_WEBHOOK_SECRET",
		},
		NextRunAt: nextRun,
	}

	var (
		mu        sync.Mutex
		savedBody apitypes.MaintenanceSource
		saveCalls int
	)

	boot := apitypes.Bootstrap{
		MCPURL: "http://127.0.0.1:8788/mcp",
		Registry: apitypes.Registry{
			Servers: []apitypes.Server{
				{ID: "svc-billing", Name: "Billing API", Kind: "http", Transport: "http", Endpoint: "https://api.acme.dev", Enabled: true},
			},
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/bootstrap":
			_ = json.NewEncoder(w).Encode(boot)
		case r.Method == http.MethodGet && r.URL.Path == "/api/maintenance":
			_ = json.NewEncoder(w).Encode(apitypes.MaintenanceStatus{
				Sources: []apitypes.MaintenanceSource{existingSource},
			})
		case r.Method == http.MethodPut && r.URL.Path == "/api/maintenance/sources":
			var in apitypes.MaintenanceSource
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				t.Fatalf("decode saved maintenance source: %v", err)
			}
			mu.Lock()
			savedBody = in
			saveCalls++
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(apitypes.Saved{Saved: true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	uiApp := &Page{Core: appstate.NewCore(&instance.Connection{UIURL: srv.URL, MCPURL: boot.MCPURL, Mode: instance.ModeAttached})}
	uiApp.State = &boot
	uiApp.Loading = false

	st := uiApp.ServicesState()
	server := boot.Registry.Servers[0]
	uiApp.loadMaintenanceOverview(st, server)

	deadline := time.Now().Add(3 * time.Second)
	for {
		leave := uiApp.EnterHeadlessFrame()
		done := uiApp.BusyCount == 0 && !st.maintLoading && st.maintOverview != nil
		leave()
		if done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for loadMaintenanceOverview")
		}
		time.Sleep(5 * time.Millisecond)
	}

	// Edit only the form fields exposed in the desktop UI.
	st.maintURLsText = "https://example.com/new.yaml"
	st.maintIntervalStr = "45"
	st.maintEnabled = false

	uiApp.SaveMaintenanceConfig(st, server, false, false)

	deadline = time.Now().Add(3 * time.Second)
	for {
		leave := uiApp.EnterHeadlessFrame()
		done := uiApp.BusyCount == 0 && !st.MaintBusy
		leave()
		if done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for saveMaintenanceConfig")
		}
		time.Sleep(5 * time.Millisecond)
	}

	mu.Lock()
	defer mu.Unlock()
	if saveCalls != 1 {
		t.Fatalf("expected 1 PUT /api/maintenance/sources call, got %d", saveCalls)
	}
	if savedBody.Provider != "openai" || savedBody.Model != "gpt-5.4" {
		t.Fatalf("expected Provider/Model preserved, got provider=%q model=%q", savedBody.Provider, savedBody.Model)
	}
	if !reflect.DeepEqual(savedBody.Repository, existingSource.Repository) {
		t.Fatalf("expected Repository preserved: got %+v, want %+v", savedBody.Repository, existingSource.Repository)
	}
	if !savedBody.NextRunAt.Equal(nextRun) {
		t.Fatalf("expected NextRunAt preserved: got %v, want %v", savedBody.NextRunAt, nextRun)
	}
	if savedBody.IntervalMinutes != 45 || savedBody.Enabled || !reflect.DeepEqual(savedBody.URLs, []string{"https://example.com/new.yaml"}) {
		t.Fatalf("expected edited form fields applied, got %+v", savedBody)
	}
}
