package main

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gatewaylab/internal/buildinfo"
)

func TestGatewayAuthPrecedence(t *testing.T) {
	var want string
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+want {
			t.Error("wrong bearer token source")
		}
		fmt.Fprint(w, `{"servers":[],"tools":[]}`)
	}))
	defer host.Close()
	t.Setenv("GATEWAY_URL", host.URL)
	t.Setenv("GATEWAY_DEV_ADMIN_TOKEN", "")
	t.Setenv("GATEWAY_TOKEN", "")
	check := func(flags ...string) {
		t.Helper()
		var out bytes.Buffer
		if err := runWithArgs(append(flags, "list"), &out); err != nil {
			t.Fatal(err)
		}
	}
	want = "generic"
	t.Setenv("GATEWAY_ADMIN_TOKEN", want)
	check()
	t.Setenv("GATEWAY_DEV_ADMIN_TOKEN", "dev")
	if buildinfo.Current().Channel == "dev" {
		want = "dev"
	}
	check()
	want = "shared"
	t.Setenv("GATEWAY_TOKEN", want)
	check()
	want = "explicit"
	t.Setenv("EXPLICIT_BEARER", want)
	check("-token", "EXPLICIT_BEARER")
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
