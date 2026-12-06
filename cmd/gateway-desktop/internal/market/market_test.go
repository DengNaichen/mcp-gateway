package market

import (
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func TestBuildMarketViewModel(t *testing.T) {
	state := &apitypes.Bootstrap{
		Registry: apitypes.Registry{
			Servers: []apitypes.Server{
				{ID: "github", Demo: false},
				{ID: "demo", Demo: true},
			},
		},
	}
	items := []apitypes.MarketServer{
		{ID: "m-gh", ServerID: "github", Title: "GitHub", Transport: "http", Featured: true},
		{ID: "m-pg", ServerID: "pg", Title: "Postgres", Transport: "stdio", Featured: true},
		{ID: "m-reg", ServerID: "demo", Title: "Remote Demo", Transport: "http", Featured: false},
	}

	vmAll := buildMarketViewModel(state, &MarketPageState{Items: items})
	if len(vmAll.featuredFiltered) != 2 || len(vmAll.registryFiltered) != 1 {
		t.Fatalf("unexpected all vm: %+v", vmAll)
	}

	if !vmAll.featuredFiltered[0].Installed {
		t.Fatalf("expected installed card to retain its state: %+v", vmAll)
	}

	vmQuery := buildMarketViewModel(state, &MarketPageState{filter: 2, query: "postgres", Items: items})
	if len(vmQuery.featuredFiltered) != 1 || vmQuery.featuredFiltered[0].ID != "m-pg" {
		t.Fatalf("unexpected query vm: %+v", vmQuery)
	}
}
