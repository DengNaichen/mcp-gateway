package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/DengNaichen/mcp-gateway/core/catalog"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func TestAuditLedgerPersistsSafeDiagnostics(t *testing.T) {
	f := newGatewayFixture(t)
	const argument = "private argument supplied by caller"
	const downstream = "private upstream response"
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, downstream, http.StatusTooManyRequests)
	}))
	t.Cleanup(up.Close)
	server := registry.Server{ID: "audit", Name: "Audit", Kind: "http", Endpoint: up.URL, Enabled: true}
	if err := f.svcs.Registry.SaveServer(server); err != nil {
		t.Fatal(err)
	}
	tool := registry.Tool{ID: "audit.lookup", ServerID: "audit", Name: "lookup", Description: "lookup records", ReadOnly: true, Enabled: true, Revision: "test-revision", InputSchema: objectSchema(map[string]any{
		"record": map[string]any{"type": "integer"},
	})}
	if err := f.svcs.Registry.SaveTool(tool); err != nil {
		t.Fatal(err)
	}
	latest := func(kind string) map[string]json.RawMessage {
		t.Helper()
		res := f.call(t, "GET", "/api/events/query?limit=1&kind="+kind, "", "")
		page := decodeM1Response[apitypes.EventPage](t, res, 200)
		if len(page.Items) != 1 {
			t.Fatalf("expected one %s event, got %d", kind, len(page.Items))
		}
		raw := page.Items[0].Detail
		if strings.Contains(string(raw), argument) || strings.Contains(string(raw), downstream) {
			t.Fatalf("audit contains private payload: %s", raw)
		}
		var detail map[string]json.RawMessage
		if err := json.Unmarshal(raw, &detail); err != nil {
			t.Fatal(err)
		}
		return detail
	}
	check := func(detail map[string]json.RawMessage, want map[string]string) {
		t.Helper()
		for key, value := range want {
			if got := string(detail[key]); got != value {
				t.Errorf("audit %s = %s, want %s", key, got, value)
			}
		}
	}

	discovered := decodeM1Response[apitypes.DiscoverResult](t, f.call(t, "POST", "/api/discover", "", `{"intent":"lookup records","services":["audit"]}`), 200)
	if len(discovered.Tools) != 1 || discovered.Tools[0].InputSchema["properties"] == nil {
		t.Fatalf("REST discovery omitted the schema: %+v", discovered.Tools)
	}
	detail := latest("discover")
	check(detail, map[string]string{"services": `["audit"]`})
	if tools := string(detail["tools"]); !strings.Contains(tools, `"id":"audit.lookup"`) || strings.Contains(tools, "input_schema") {
		t.Errorf("expected slim discovery selection, got %s", tools)
	}

	invoke := func(args string) *httptest.ResponseRecorder {
		return f.call(t, "POST", "/api/invoke", "", `{"tool_id":"audit.lookup","arguments":`+args+`}`)
	}
	decodeM1Response[apitypes.Error](t, invoke(`{"record":"`+argument+`"}`), 400)
	detail = latest("invoke")
	check(detail, map[string]string{
		"error_code": `"invalid_tool_arguments"`, "error_class": `"local_validation"`,
		"phase": `"validation"`, "dispatched": "false", "revision": `"test-revision"`,
	})
	var violations []catalog.ArgumentViolation
	want := []catalog.ArgumentViolation{{Path: "arguments.record", Keyword: "type"}}
	if err := json.Unmarshal(detail["validation"], &violations); err != nil || !slices.Equal(violations, want) {
		t.Fatalf("validation = %+v, err %v", violations, err)
	}
	decodeM1Response[apitypes.Error](t, invoke(`{"`+argument+`":0}`), 400)
	latest("invoke")

	res := invoke(`{"record":42}`)
	if res.Code < 400 {
		t.Fatalf("expected the upstream rate limit, got %d", res.Code)
	}
	check(latest("invoke"), map[string]string{
		"error_code": `"upstream_rate_limited"`, "error_class": `"rate_limit"`,
		"phase": `"dispatch"`, "dispatched": "true", "read_only": "true", "upstream_status": "429",
	})

	server.Headers = map[string]string{"Authorization": "Bearer ${AUDIT_TEST_MISSING_CREDENTIAL}"}
	if err := f.svcs.Registry.SaveServer(server); err != nil {
		t.Fatal(err)
	}
	res = invoke(`{"record":42}`)
	if res.Code < 400 {
		t.Fatalf("expected missing credentials, got %d", res.Code)
	}
	detail = latest("invoke")
	check(detail, map[string]string{
		"error_code": `"credential_missing"`, "error_class": `"auth"`,
		"phase": `"credentials"`, "dispatched": "false", "service_failure": "false",
	})
	if strings.Contains(string(detail["trace"]), "upstream.call") {
		t.Errorf("local credential rejection created an upstream span: %s", detail["trace"])
	}
}
