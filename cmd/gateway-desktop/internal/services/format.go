package services

import (
	"errors"
	"strings"

	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func ServerTargetText(s apitypes.Server) string {
	if s.Kind == "cli" {
		if cmd := strings.TrimSpace(s.Command); cmd != "" {
			return cmd
		}
		return "—"
	}
	if s.Kind == "mcp" && s.Transport == "stdio" {
		parts := make([]string, 0, 1+len(s.Args))
		if s.Command != "" {
			parts = append(parts, s.Command)
		}
		parts = append(parts, s.Args...)
		if joined := strings.TrimSpace(strings.Join(parts, " ")); joined != "" {
			return joined
		}
		return "—"
	}
	if s.Endpoint != "" {
		return s.Endpoint
	}
	return "—"
}

func formatAPIError(err error) string {
	if err == nil {
		return ""
	}
	var apiErr *apiclient.APIError
	if errors.As(err, &apiErr) && apiErr.Detail != "" {
		return apiErr.Error() + "\n" + apiErr.Detail
	}
	return err.Error()
}
