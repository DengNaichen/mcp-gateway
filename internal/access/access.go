package access

import (
	"net"
	"slices"
	"strings"

	"gatewaylab/internal/registry"
)

func LoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func ActorName(actor string) string {
	if actor == "" {
		return "developer"
	}
	return actor
}

func Allowed(t registry.Tool, actor string) bool {
	return t.Enabled && (slices.Contains(t.Actors, "*") || slices.Contains(t.Actors, ActorName(actor)))
}
