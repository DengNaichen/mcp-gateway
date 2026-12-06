package app

import (
	"strings"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func ServerIsCLI(s apitypes.Server) bool { return s.Kind == "cli" }

// cliCommandSummary renders a controlled CLI action ("gh.pr.view") as the
// subcommand it executes ("gh pr view"). Non-CLI actions are returned as-is.
func CliCommandSummary(serviceID, action string) string {
	action = strings.TrimSpace(action)
	if action == "" {
		return ""
	}
	rest, ok := strings.CutPrefix(action, serviceID+".")
	if !ok || serviceID == "" {
		return action
	}
	return "gh " + strings.ReplaceAll(rest, ".", " ")
}
