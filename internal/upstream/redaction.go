package upstream

import (
	"encoding/json"

	"github.com/DengNaichen/mcp-gateway/internal/remote"
)

func (u *Service) RedactResponse(data any, s Server) any {
	return remote.RedactResponse(data, s, u.serverLookup(s), u.TokenSecrets()...)
}

// RedactAuditDetail applies the shared redactor to the serialized detail so
// typed structs, slices, and JSON values are all visited before persistence.
func (u *Service) RedactAuditDetail(detail json.RawMessage, servers []Server, extraSecrets ...string) (json.RawMessage, error) {
	r := remote.NewAuditRedactor(servers, u.serverLookup, append(u.TokenSecrets(), extraSecrets...))
	return r.RedactAuditDetail(detail)
}
