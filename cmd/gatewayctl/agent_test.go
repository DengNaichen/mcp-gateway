package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gatewaylab/internal/buildinfo"
)

func TestGatewayAuthPrecedence(t *testing.T) {
	var want string
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != want || r.Header.Get("X-Gateway-Admin-Token") != "" {
			t.Errorf("unexpected token source for %s", r.URL.Path)
		}
		fmt.Fprint(w, `{}`)
	}))
	defer host.Close()
	t.Setenv("GATEWAY_URL", host.URL)
	t.Setenv("GATEWAY_TOKEN", "")
	t.Setenv("GATEWAY_ADMIN_TOKEN", "generic")
	t.Setenv("GATEWAY_DEV_ADMIN_TOKEN", "dev")
	check := func(args string) {
		t.Helper()
		if err := runWithArgs(append([]string{"-scope", "off"}, strings.Fields(args)...), io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	agents := []string{"list", "search tools", "schema t", "call t", "exec -- repo view"}
	for _, cmd := range agents {
		check(cmd)
	}
	want = "Bearer generic"
	if buildinfo.Current().Channel == "dev" {
		want = "Bearer dev"
	}
	check("auth status")
	t.Setenv("GATEWAY_DEV_ADMIN_TOKEN", "")
	want = "Bearer generic"
	check("auth status")
	t.Setenv("GATEWAY_TOKEN", "shared")
	t.Setenv("EXPLICIT_BEARER", "explicit")
	for _, cmd := range append(agents, "auth status") {
		want = "Bearer shared"
		check(cmd)
		want = "Bearer explicit"
		check("-token EXPLICIT_BEARER " + cmd)
	}
}
func TestCallApprovalExit(t *testing.T) {
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/invoke" {
			t.Errorf("path %s", r.URL.Path)
		}
		w.WriteHeader(202)
		fmt.Fprint(w, `{"status":"approval_required","approval":{"approval_id":"approval-42"}}`)
	}))
	defer host.Close()
	out, stderr, code := execGatewayctl(t, []string{"-url", host.URL, "-scope", "off", "call", "svc.write"})
	if code != 75 || stderr != "" || !strings.Contains(string(out), `"approval_id": "approval-42"`) {
		t.Fatalf("exit %d, stdout %s, stderr %s", code, out, stderr)
	}
}

func TestDataCommandsPreserveWireJSON(t *testing.T) {
	const body = `{"id":"item","data":{"issue":9007199254740993},"extension":["kept"]}`
	for _, tc := range []struct{ args, method, path string }{
		{"list", "GET", "/catalog?actor=developer&agent=gatewayctl"},
		{"search tools", "POST", "/discover?agent=gatewayctl"},
		{"schema item", "GET", "/tools/item/schema?actor=developer&agent=gatewayctl"},
		{"call item --approval a", "POST", "/invoke?agent=gatewayctl"},
	} {
		step := send(tc.method, tc.path, "", body)
		if strings.HasPrefix(tc.args, "call") {
			step.body = `{"actor":"developer","tool_id":"item","arguments":{},"approval_id":"a"}`
		}
		out, _, err := runHTTP(t, t.Context(), append([]string{"-scope", "off"}, strings.Fields(tc.args)...), "", step)
		var compact bytes.Buffer
		if err != nil || json.Compact(&compact, []byte(out)) != nil || compact.String() != body {
			t.Fatalf("%s: %s %v", tc.args, out, err)
		}
	}
}
