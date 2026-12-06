package app

import (
	"slices"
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

// toolMatchesApproveRule reports whether any enabled Approve rule can match the
// tool regardless of repository, i.e. the call may be held for human review.
func ToolMatchesApproveRule(t apitypes.Tool, rules []apitypes.PolicyRule) bool {
	return slices.ContainsFunc(rules, func(r apitypes.PolicyRule) bool {
		if !r.Enabled || r.Effect != "approve" {
			return false
		}
		if r.ServiceID != "*" && r.ServiceID != t.ServerID {
			return false
		}
		if len(r.ToolIDs) > 0 && !slices.Contains(r.ToolIDs, t.ID) {
			return false
		}
		return r.Access == "*" || r.Access == "ro" && t.ReadOnly || r.Access == "rw" && !t.ReadOnly
	})
}
