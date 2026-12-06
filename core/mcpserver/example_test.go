package mcpserver_test

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/mcpserver"
	"github.com/DengNaichen/mcp-gateway/core/policy"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/routing"
	"github.com/DengNaichen/mcp-gateway/core/tooltrace"
)

func ExampleRegisterTools() {
	ctx := context.Background()
	tracer := tooltrace.New()
	defer func() { _ = tracer.Close() }()
	snapshot := core.Snapshot{Routing: routing.Options{Local: true}, MaxTools: 5}
	rt, err := core.New(core.Options{
		ResolveIdentity: func(context.Context) (core.Identity, error) {
			// This private in-memory transport has one trusted caller.
			return core.Identity{Principal: policy.Principal{Subject: "local-reader"}}, nil
		},
		ReadSnapshot: func(ctx context.Context, _ core.Identity, _ string, use func(context.Context, core.Snapshot) error) error {
			return use(ctx, snapshot)
		},
		Credentials: func(context.Context, core.Identity, registry.Server) (core.Credentials, error) {
			return core.Credentials{}, nil
		},
		Audit: func(_ context.Context, e core.Event) {
			slog.Info("gateway request", "kind", e.Kind, "status", e.Status)
		},
		Tracer: tracer,
	})
	if err != nil {
		panic(err)
	}

	server := mcp.NewServer(&mcp.Implementation{Name: "host", Version: "1"}, &mcp.ServerOptions{
		Instructions: "Discover authorized tools before invoking one.",
	})
	mcpserver.RegisterTools(server, rt, mcpserver.Options{})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	host, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		panic(err)
	}
	defer func() { _ = host.Close() }()
	client := mcp.NewClient(&mcp.Implementation{Name: "reader", Version: "1"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		panic(err)
	}
	defer func() { _ = session.Close() }()
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		panic(err)
	}
	for _, tool := range tools.Tools {
		fmt.Println(tool.Name)
	}
	// Unordered output:
	// discover_tools
	// invoke_tool
}
