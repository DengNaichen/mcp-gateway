package tui

import (
	"slices"
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func TestTriageOrdersBucketsAndNames(t *testing.T) {
	servers := []apitypes.Server{
		{ID: "z", Name: "zeta", Kind: "mcp", Enabled: true},
		{ID: "a", Name: "Alpha", Kind: "mcp", Enabled: true},
		{ID: "off", Name: "Off", Enabled: false},
		{ID: "bad", Name: "Bad", Kind: "mcp", Enabled: true},
		{ID: "demo", Name: "Demo", Demo: true, Enabled: true},
	}
	tools := []apitypes.Tool{{ID: "z.t", ServerID: "z", Enabled: true}, {ID: "a.t", ServerID: "a", Enabled: true}, {ID: "bad.t", ServerID: "bad", Enabled: true}}
	setup := apitypes.SetupStatus{SourceReadiness: map[string]apitypes.ServiceReadiness{
		"z":   {Status: apitypes.ReadinessReady},
		"a":   {Status: apitypes.ReadinessReady},
		"bad": {Status: apitypes.ReadinessConnectionFailed},
		"off": {Status: apitypes.ReadinessDisabled},
	}}
	b := triage(servers, tools, setup)
	names := func(rows []serviceRow) []string {
		var out []string
		for _, r := range rows {
			out = append(out, r.Server.ID)
		}
		return out
	}
	if got := names(b[bucketAttention]); !slices.Equal(got, []string{"bad"}) {
		t.Fatalf("attention = %v", got)
	}
	if got := names(b[bucketReady]); !slices.Equal(got, []string{"a", "z"}) {
		t.Fatalf("ready = %v, want case-insensitive name order", got)
	}
	if got := names(b[bucketDisabled]); !slices.Equal(got, []string{"off"}) {
		t.Fatalf("disabled = %v; demo services are not listed", got)
	}
}
