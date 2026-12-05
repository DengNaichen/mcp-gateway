package api

import (
	"context"
	"testing"

	"github.com/DengNaichen/mcp-gateway/core"
)

func TestDiscoveryAndSchemaReturnInputSchema(t *testing.T) {
	g, svcs, _ := testGateway(t)
	svcs.Maintenance.Start(context.Background())
	approveRun(t, svcs.Maintenance, enqueueTest(t, svcs.Maintenance, false).ID)
	result, err := g.Runtime.Discover(context.Background(), core.DiscoverRequest{Intent: "logs"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Tools) != 1 || result.Tools[0].InputSchema == nil {
		t.Fatalf("discovery did not return the input schema: %+v", result)
	}
	tool, err := g.ToolSchema(context.Background(), "service.logs")
	if err != nil || tool.InputSchema == nil {
		t.Fatalf("schema retrieval: %+v %v", tool, err)
	}
}
