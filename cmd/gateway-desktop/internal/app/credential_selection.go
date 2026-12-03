package app

import (
	"gatewaylab/internal/apitypes"
)

type CredentialSelection struct {
	CredentialServerID string
	CredentialState    apitypes.ServerCredentials
}
