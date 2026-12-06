package gateway

import (
	"encoding/json"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/cliexec"
	"github.com/DengNaichen/mcp-gateway/internal/remote"
	"github.com/DengNaichen/mcp-gateway/internal/store"
	"github.com/DengNaichen/mcp-gateway/internal/upstream"
)

func (g *Gateway) redactActivityDetail(detail json.RawMessage) (json.RawMessage, error) {
	return g.auditRedactor().RedactAuditDetail(detail)
}

func (g *Gateway) encodeActivityDetail(detail any) (json.RawMessage, error) {
	return g.auditRedactor().MarshalDetail(detail)
}

func (g *Gateway) auditRedactor() remote.AuditRedactor {
	_, modelKey := g.model.RuntimeConfig()
	servers := g.registry.Servers()
	extraSecrets := append(g.upstream.TokenSecrets(), modelKey)
	for _, s := range servers {
		if s.Kind == "cli" {
			extraSecrets = append(extraSecrets, cliexec.SecretVariants(g.lookupServerSecretOnly(s.ID, "GH_TOKEN"))...)
		}
	}
	return g.auditRedactors.Redactor(servers, g.serverLookup, extraSecrets)
}

func (g *Gateway) persistRegistry(r registry.Registry, extra []store.ConfigChange) error {
	audit := g.configAudit
	audit.Prepare = func() func(store.ConfigChange) (store.ActivityRow, error) {
		return g.configRows(append(g.registry.Servers(), r.Servers...))
	}
	return audit.Run(g.db, []store.ConfigTable{store.ServersTable, store.ToolsTable}, extra, func(tx store.DBTX) error { return store.WriteRegistry(tx, r) })
}

func (g *Gateway) prepareConfigAudit() func(store.ConfigChange) (store.ActivityRow, error) {
	return g.configRows(g.registry.Servers())
}
func (g *Gateway) configRows(servers []registry.Server) func(store.ConfigChange) (store.ActivityRow, error) {
	// Domain writers may already hold model, credential or OAuth locks.
	// Snapshot their immutable redaction inputs before entering SQLite.
	values := []string{os.Getenv("GATEWAY_MODEL_API_KEY")}
	for key, value := range g.credentials.AuditSecrets() {
		if strings.HasPrefix(key, "oauth/") {
			values = append(values, upstream.OAuthRedactionSecrets(value)...)
		} else {
			values = append(values, value)
			if strings.HasSuffix(key, "/GH_TOKEN") {
				values = append(values, cliexec.SecretVariants(value)...)
			}
		}
	}
	redactor := remote.NewAuditRedactor(servers, func(s registry.Server) func(string) string {
		if s.Kind == "cli" {
			return func(string) string { return "" }
		}
		return serverProcessEnv
	}, values)
	return func(c store.ConfigChange) (store.ActivityRow, error) {
		// The schema keys, object type and operation are constants. Redact
		// the object ID and field names, preserving the wire schema even
		// if a short credential happens to be a substring of "changed_fields".
		fields := make([]string, len(c.Fields))
		for i, field := range c.Fields {
			fields[i] = redactor.RedactString(field)
		}
		c.ID, c.Fields = redactor.RedactString(c.ID), fields
		raw, err := json.Marshal(c)
		if err != nil {
			return store.ActivityRow{}, err
		}
		return store.ActivityRow{
			ID: uuid.NewString(), Time: time.Now().UTC(), Kind: "config", Status: "success",
			Action: c.Operation, Title: c.Operation + " " + c.Object + " " + c.ID, Detail: raw,
		}, nil
	}
}

func (g *Gateway) registryCommit(object, id string) func(registry.Registry) error {
	return func(r registry.Registry) error {
		return g.persistRegistry(r, []store.ConfigChange{{Object: object, ID: id, Operation: "update"}})
	}
}
func (g *Gateway) SaveTool(t registry.Tool) error {
	g.publicationConfigMu.Lock()
	defer g.publicationConfigMu.Unlock()
	return g.registry.SaveToolWithCommit(t, g.registryCommit("tool", t.ID))
}
