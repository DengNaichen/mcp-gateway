package gateway

import (
	"os"

	"github.com/DengNaichen/mcp-gateway/core/routing"
)

const routingProtocol = routing.Protocol

func loadRoutingOptions() (routing.Options, error) {
	return routing.ParseOptions(os.Getenv("GATEWAY_ROUTING"))
}
