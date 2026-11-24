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

// importKnownSecrets collects credentials for rejecting snapshots. Audit
// redaction can be more conservative and also covers expanded literal values.
func (g *Gateway) importKnownSecrets() []string {
	_, modelKey := g.model.RuntimeConfig()
	values := append([]string{modelKey}, g.upstream.TokenSecrets()...)
	for _, prefix := range []string{"server/", "model/"} {
		for _, key := range g.credentials.Prefix(prefix) {
			values = append(values, g.credentials.Get(key))
		}
	}
	for _, server := range g.registry.Servers() {
		if server.OAuth {
			values = append(values, g.upstream.StoredOAuthSecrets(server)...)
		}
		if server.Kind == "cli" {
			continue // Controlled CLI resolves only stored credentials.
		}
		for _, name := range serverReferences(server) {
			if !isSystemEnv(name) {
				values = append(values, serverProcessEnv(name))
			}
		}
	}
	values = slices.DeleteFunc(values, func(value string) bool { return len(value) < 8 })
	slices.Sort(values)
	return slices.Compact(values)
}

func isSystemEnv(name string) bool {
	name = strings.ToUpper(name)
	switch name {
	case "HOME", "PATH", "USER", "LOGNAME", "SHELL", "TMPDIR", "TMP", "TEMP",
		"PWD", "OLDPWD", "TERM", "TERM_PROGRAM", "LANG", "LANGUAGE",
		"USERPROFILE", "HOMEDRIVE", "HOMEPATH", "SYSTEMROOT", "COMSPEC",
		"XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_RUNTIME_DIR", "XDG_STATE_HOME":
		return true
	default:
		return strings.HasPrefix(name, "LC_")
	}
}

func (g *Gateway) redactActivityDetail(detail json.RawMessage) (json.RawMessage, error) {
	return g.upstream.RedactAuditDetail(detail, nil, g.knownSecrets()...)
}
