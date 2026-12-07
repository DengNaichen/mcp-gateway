package model

import (
	"errors"

	"github.com/DengNaichen/mcp-gateway/core/modelclient"
	"github.com/DengNaichen/mcp-gateway/core/registry"
)

var ErrNotFound = errors.New("model profile not found")

type Settings = modelclient.Settings

func domainError(kind error, message string, cause error) error {
	return &modelclient.Error{Kind: kind, Message: message, Cause: cause}
}
func invalid(msg string) error { return domainError(modelclient.ErrInvalid, msg, nil) }
func validateURL(value string) error {
	err := registry.ValidateURL(value)
	var e *registry.ValidationError
	if errors.As(err, &e) {
		return domainError(modelclient.ErrInvalid, e.Message, e.Cause)
	}
	return err
}
