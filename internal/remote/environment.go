package remote

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/registry"
)

type Server = registry.Server
type Tool = registry.Tool
type HTTPParameter = registry.HTTPParameter
type HTTPMapping = registry.HTTPMapping
type HTTPResponse = registry.HTTPResponse

func noRedirect(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }
func closeBody(resp *http.Response) {
	if err := resp.Body.Close(); err != nil {
		slog.Debug("close upstream response", "error", err)
	}
}

func CheckEnvironment(s Server, lookup func(string) string) error {
	if s.Transport != "stdio" && s.Kind != "cli" {
		s.Env = nil
	}
	return CheckProcessEnvironment(s, lookup)
}

// CheckProcessEnvironment also validates the variables passed to a subprocess,
// including HTTP adapters implemented by a local executable.
func CheckProcessEnvironment(s Server, lookup func(string) string) error {
	if lookup == nil {
		lookup = func(string) string { return "" }
	}
	sources := []map[string]string{s.Headers, s.Env}
	for _, values := range sources {
		for _, value := range values {
			missing := []string{}
			os.Expand(value, func(key string) string {
				v := lookup(key)
				if v == "" {
					missing = append(missing, key)
				}
				return v
			})
			if len(missing) > 0 {
				return fault.NewDetailed(fault.Unavailable, "credential_missing", "Upstream credentials are not configured", 0, fmt.Errorf("missing credential references: %s", strings.Join(missing, ", ")))
			}
		}
	}
	return nil
}

var ErrInvalid = errors.New("invalid upstream definition")

func invalid(message string) error {
	return &fault.Error{Kind: fault.Invalid, Message: message, Sentinel: ErrInvalid}
}
