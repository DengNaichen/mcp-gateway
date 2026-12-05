package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/gateway"
)

const adminTestToken = "admin-test-token-0123456789012345678901"

func TestLoopbackHostProtection(t *testing.T) {
	t.Setenv("GATEWAY_EXECUTION_MODE", "")
	t.Setenv("GATEWAY_CREDENTIAL_STORE", "memory")

	if _, _, err := gateway.New(t.TempDir(), "http://192.168.1.10:8788"); err == nil {
		t.Fatal("expected non-loopback baseURL to be rejected")
	}

	g, svcs, err := gateway.New(t.TempDir(), "http://127.0.0.1:8788")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.Close() })
	h := Handler(g, svcs)

	for _, tc := range []struct {
		host string
		want int
	}{
		{"localhost:8788", http.StatusOK},
		{"127.0.0.1:8788", http.StatusOK},
		{"[::1]:8788", http.StatusOK},
		{"[::1]", http.StatusOK},
		{"example.com:8788", http.StatusForbidden},
		{"192.168.1.10:8788", http.StatusForbidden},
	} {
		req := httptest.NewRequest(http.MethodGet, "http://localhost/api/health", nil)
		req.Host = tc.host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("host %q: status %d, want %d (body: %s)", tc.host, rec.Code, tc.want, rec.Body.String())
		}
	}
}
