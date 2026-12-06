package desktop

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/instance"
	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func TestClientSnapshotStubSkipsDiskScan(t *testing.T) {
	d := &desktopService{
		desktop: &desktopApp{loginPath: "/usr/bin"},
		local: &localServices{
			Runtime: &instance.Connection{MCPURL: "http://127.0.0.1:8789/mcp"},
		},
	}
	stub := d.clientSnapshotStub(d.local)
	if loaded, ok := stub["loaded"].(bool); !ok || loaded {
		t.Fatalf("clientSnapshotStub loaded = %v, want false", stub["loaded"])
	}
	full, err := d.ClientAction(t.Context(), "refresh", "", "")
	if err != nil {
		t.Fatalf("ClientAction(refresh) error = %v", err)
	}
	if loaded, ok := full["loaded"].(bool); !ok || !loaded {
		t.Fatalf("ClientAction(refresh) loaded = %v, want true", full["loaded"])
	}
}

func TestBootstrapBridgeOmitsUnchangedSnapshot(t *testing.T) {
	const tag = `"catalog-1"`
	tools := make([]apitypes.Tool, 655)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", tag)
		if r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_ = json.NewEncoder(w).Encode(apitypes.Bootstrap{Registry: apitypes.Registry{Tools: tools}})
	}))
	t.Cleanup(up.Close)
	d := &desktopService{local: &localServices{Client: apiclient.New(up.URL)}}
	first, err := d.Bootstrap(t.Context(), "")
	if err != nil || first.Boot == nil || len(first.Boot.Registry.Tools) != 655 || first.ETag != tag {
		t.Fatal("bridge did not return the initial snapshot and ETag")
	}
	refresh, err := d.Bootstrap(t.Context(), first.ETag)
	if err != nil || refresh.Boot != nil || refresh.ETag != tag {
		t.Fatalf("unchanged refresh = %+v, %v", refresh, err)
	}
	ipc, err := json.Marshal(refresh)
	if err != nil || strings.Contains(string(ipc), "boot") {
		t.Fatalf("unchanged IPC payload = %s, %v", ipc, err)
	}
}
