package api

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func TestSetupAndBootstrapExposeServiceReadiness(t *testing.T) {
	t.Setenv("TEST_API_READINESS", "")
	g, svcs, _ := testGateway(t)
	s := registry.Server{
		ID: "readiness", Name: "Readiness", Kind: "mcp", Transport: "http", Endpoint: "http://127.0.0.1:1", Enabled: true,
		Headers: map[string]string{"Authorization": "Bearer ${TEST_API_READINESS}"},
	}
	if err := g.SaveServer(s); err != nil {
		t.Fatal(err)
	}
	handler := Handler(g, svcs)
	call := func(method, path string) *httptest.ResponseRecorder {
		t.Helper()
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, httptest.NewRequestWithContext(t.Context(), method, "http://localhost"+path, nil))
		return out
	}
	synced := call(http.MethodPost, "/api/servers/readiness/sync")
	if synced.Code < 400 {
		t.Fatalf("sync with missing credentials returned %d: %s", synced.Code, synced.Body)
	}
	setup := decodeM1Response[apitypes.SetupStatus](t, call(http.MethodGet, "/api/setup/status"), http.StatusOK)
	boot := decodeM1Response[apitypes.Bootstrap](t, call(http.MethodGet, "/api/bootstrap"), http.StatusOK)
	r := setup.SourceReadiness[s.ID]
	if r.Status != apitypes.ReadinessMissingCredentials || r.Action != apitypes.ReadinessFillCredentials ||
		!slices.Equal(r.MissingVars, []string{"TEST_API_READINESS"}) || !reflect.DeepEqual(r, boot.Setup.SourceReadiness[s.ID]) {
		t.Fatalf("setup readiness = %+v, bootstrap readiness = %+v", r, boot.Setup.SourceReadiness[s.ID])
	}
	if check := setup.SourceChecks[s.ID]; check.Status != "error" || check.Stale || check.CheckedAt.IsZero() {
		t.Fatalf("sync did not persist its connection result: %+v", check)
	}
}
