package desktop

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
)

func TestMarketIconBridge(t *testing.T) {
	pngBytes := []byte("\x89PNG\r\n\x1a\nfake")
	svgBytes := []byte(`<svg viewBox="0 0 16 16"></svg>`)

	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/market/icon" {
			http.NotFound(w, r)
			return
		}
		switch r.URL.Query().Get("id") {
		case "notion":
			w.Header().Set("Content-Type", "image/png; charset=binary")
			_, _ = w.Write(pngBytes)
		case "playwright":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write(svgBytes)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not found"}`))
		}
	}))
	t.Cleanup(up.Close)

	d := &desktopService{local: &localServices{Client: apiclient.New(up.URL)}}

	gotPNG, err := d.MarketIcon(t.Context(), "notion", "")
	wantPNG := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
	if err != nil || gotPNG != wantPNG {
		t.Fatalf("MarketIcon(notion) = %q, %v; want %q", gotPNG, err, wantPNG)
	}

	gotSVG, err := d.MarketIcon(t.Context(), "playwright", "")
	wantSVG := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(svgBytes)
	if err != nil || gotSVG != wantSVG {
		t.Fatalf("MarketIcon(playwright) = %q, %v; want %q", gotSVG, err, wantSVG)
	}

	gotMissing, err := d.MarketIcon(t.Context(), "custom-local", "")
	if err != nil || gotMissing != "" {
		t.Fatalf("MarketIcon(custom-local) = %q, %v; want empty with nil error", gotMissing, err)
	}
}
