package telemetry

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func TestComputeGatewayTelemetry(t *testing.T) {
	now := time.Now()
	detailHit, _ := json.Marshal(map[string]any{
		"eligible":      10,
		"prompt_tokens": 120,
		"output_tokens": 30,
		"tools": []map[string]any{
			{"id": "srv.list_items"},
			{"id": "srv.create_item"},
		},
	})
	detailErr, _ := json.Marshal(map[string]any{
		"error": "upstream timeout\ndetail line 2",
	})
	boot := apitypes.Bootstrap{
		Registry: apitypes.Registry{
			Servers: []apitypes.Server{
				{ID: "srv", Name: "Demo Srv", Kind: "http", Endpoint: "http://127.0.0.1:9999", Enabled: true},
				{ID: "demo", Name: "Built-in", Kind: "mcp", Endpoint: "http://127.0.0.1:8788/demo/mcp", Enabled: true, Demo: true},
			},
			Tools: []apitypes.Tool{
				{ID: "srv.list_items", ServerID: "srv", Name: "list_items", Enabled: true, ReadOnly: true},
				{ID: "srv.create_item", ServerID: "srv", Name: "create_item", Enabled: true, ReadOnly: false},
			},
		},
		Events: []apitypes.Event{
			{ID: "1", Time: now, Kind: "discover", Status: "selected", Title: "list items", DurationMS: 42, Detail: detailHit},
			{ID: "2", Time: now.Add(-time.Second), Kind: "discover", Status: "no_match", Title: "drop db", DurationMS: 80},
			{ID: "3", Time: now.Add(-2 * time.Second), Kind: "invoke", Status: "error", Title: "srv.create_item", DurationMS: 120, Detail: detailErr},
		},
	}

	tel := ComputeGatewayTelemetry(boot)
	if tel.DiscoverCount != 2 || tel.InvokeCount != 1 || tel.SelectedCount != 1 || tel.NoMatchCount != 1 || tel.ErrorCount != 1 {
		t.Fatalf("unexpected telemetry counts: %+v", tel)
	}
	if tel.HitRatePct == nil || *tel.HitRatePct != 50 {
		t.Fatalf("unexpected HitRatePct: %v", tel.HitRatePct)
	}
	if tel.CompressionPct == nil || *tel.CompressionPct != 80 {
		t.Fatalf("unexpected CompressionPct: %v", tel.CompressionPct)
	}
	if tel.TotalTokens != 150 {
		t.Fatalf("expected 150 tokens, got %d", tel.TotalTokens)
	}
	if len(tel.TopTools) != 2 || len(tel.AttentionItems) != 2 {
		t.Fatalf("unexpected topTools=%d attention=%d", len(tel.TopTools), len(tel.AttentionItems))
	}
}
