package upstream

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/jsonutil"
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

func Fingerprint(s Server, lookup func(string) string) (string, error) {
	if lookup == nil {
		lookup = os.Getenv
	}
	values := map[string]string{}
	for k, v := range s.Headers {
		values["header:"+k] = os.Expand(v, lookup)
	}
	for k, v := range s.Env {
		values["env:"+k] = os.Expand(v, lookup)
	}
	sum, err := jsonutil.Digest([]any{s, values})
	if err != nil {
		return "", fmt.Errorf("encode connection fingerprint: %w", err)
	}
	return sum, nil
}
