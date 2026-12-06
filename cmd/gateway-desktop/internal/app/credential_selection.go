package app

import (
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

type CredentialSelection struct {
	CredentialServerID string
	CredentialState    apitypes.ServerCredentials
}
