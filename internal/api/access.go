package api

import (
	"net"
	"net/http"
	"strings"

	"github.com/DengNaichen/mcp-gateway/internal/access"
)

func checkLoopbackHost(rawHost string) bool {
	host := rawHost
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	} else if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1] // bracketed IPv6 literal without a port
	}
	return access.LoopbackHost(host)
}

func (g *server) protectAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !checkLoopbackHost(r.Host) {
			fail(w, problem(403, "仅接受本机回环地址请求", nil))
			return
		}
		next.ServeHTTP(w, r)
	})
}
