package backend

import (
	"context"
	"testing"
)

func TestValidateListenAddrLoopbackOnly(t *testing.T) {
	allowed := []string{
		"127.0.0.1:8788",
		"127.0.0.1:0",
		"[::1]:8788",
		"localhost:8788",
		"LOCALHOST:8788",
	}
	for _, addr := range allowed {
		if err := ValidateListenAddr(addr); err != nil {
			t.Errorf("validateListenAddr(%q) unexpected error: %v", addr, err)
		}
	}

	rejected := []string{
		"0.0.0.0:8788",
		"[::]:8788",
		":8788",
		"192.168.1.10:8788",
		"example.com:8788",
		"not-a-host-port",
	}
	for _, authFile := range []string{"", "/tmp/access.json"} {
		t.Run("auth_file="+authFile, func(t *testing.T) {
			t.Setenv("GATEWAY_AUTH_FILE", authFile)
			for _, addr := range rejected {
				if err := ValidateListenAddr(addr); err == nil {
					t.Errorf("validateListenAddr(%q) with GATEWAY_AUTH_FILE=%q succeeded, want error", addr, authFile)
				}
			}
		})
	}
}

func TestStartOrAttachGatewayRejectsWildcardEvenWithAuthFileEnv(t *testing.T) {
	t.Setenv("GATEWAY_AUTH_FILE", "/tmp/access.json")
	rt, conflict, err := StartOrAttachGateway(context.Background(), "0.0.0.0:0", t.TempDir())
	if err == nil {
		if rt != nil {
			_ = rt.Shutdown(context.Background())
		}
		t.Fatalf("startOrAttachGateway(0.0.0.0:0) succeeded, want loopback error (conflict=%v)", conflict)
	}
}
