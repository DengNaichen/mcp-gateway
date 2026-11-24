package gateway

import (
	"encoding/json"
	"os"
	"slices"
	"strings"

	"gatewaylab/internal/cliexec"
)

func (g *Gateway) knownSecrets() []string {
	_, modelKey := g.model.RuntimeConfig()
	values := append([]string{modelKey}, g.upstream.TokenSecrets()...)
	for _, s := range g.registry.Servers() {
		lookup := g.serverLookup(s)
		expand := func(name string) string {
			value := lookup(name)
			values = append(values, value)
			return value
		}
		for _, v := range s.Headers {
			expanded := os.Expand(v, expand)
			for _, candidate := range []string{expanded, strings.TrimPrefix(expanded, "Bearer ")} {
				if len(candidate) >= 8 || expanded != v {
					values = append(values, candidate)
				}
			}
		}
		for _, v := range s.Env {
			if expanded := os.Expand(v, expand); expanded != v {
				values = append(values, expanded)
			}
		}
		if s.Kind == "cli" {
			values = append(values, cliexec.SecretVariants(g.lookupServerSecretOnly(s.ID, "GH_TOKEN"))...)
		}
	}
	slices.SortFunc(values, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
	return slices.Compact(values)
}

func (g *Gateway) redactActivityDetail(detail json.RawMessage) (json.RawMessage, error) {
	return g.upstream.RedactAuditDetail(detail, nil, g.knownSecrets()...)
}
