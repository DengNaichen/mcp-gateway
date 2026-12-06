package app

import (
	"slices"
	"strings"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/clientplugin"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"
)

type scopeAgentMeta struct {
	ID   string
	Name string
}

var scopeAgents = []scopeAgentMeta{
	{ID: "codex", Name: "Codex CLI"},
	{ID: "claude", Name: "Claude Code"},
	{ID: "cursor", Name: "Cursor"},
	{ID: "opencode", Name: "OpenCode v2"},
	{ID: "pi", Name: "Pi"},
	{ID: "antigravity", Name: "Antigravity"},
}

var scopeAgentNames = func() []string {
	out := make([]string, len(scopeAgents))
	for i, a := range scopeAgents {
		out[i] = a.Name
	}
	return out
}()

func AgentDisplayName(id string) string {
	if id == clientplugin.GeminiAgent {
		return "Gemini for Mac"
	}
	for _, a := range scopeAgents {
		if a.ID == id {
			return a.Name
		}
	}
	if id == "" || id == "*" {
		return ""
	}
	return id
}

func agentIndex(id string) int {
	for i, a := range scopeAgents {
		if a.ID == id {
			return i
		}
	}
	return 0
}

func FindScopeRule(rules []apitypes.ScopeRule, repoKey string) (*apitypes.ScopeRule, bool) {
	for i := range rules {
		if rules[i].RepoKey == repoKey {
			return &rules[i], true
		}
	}
	return nil, false
}

func ResolveEffectiveScopeRule(scopes apitypes.ScopeOverview, repoKey string) (grants []apitypes.ServiceGrant, matchedRepo, sourceLabel string) {
	if repoKey != "" && repoKey != "*" {
		if r, ok := FindScopeRule(scopes.Rules, repoKey); ok {
			return r.Grants, repoKey, i18n.T("ops.repo-default")
		}
	}
	if r, ok := FindScopeRule(scopes.Rules, "*"); ok {
		if len(r.Grants) == 0 {
			return r.Grants, "*", i18n.T("ops.no-permission")
		}
		return r.Grants, "*", i18n.T("ops.global-default")
	}
	return nil, "*", i18n.T("ops.no-permission")
}

func ScopeGrantAllowsTool(grants []apitypes.ServiceGrant, t apitypes.Tool) bool {
	for _, g := range grants {
		if g.ServerID != t.ServerID {
			continue
		}
		if strings.ToLower(strings.TrimSpace(g.Access)) != "rw" && !t.ReadOnly {
			return false
		}
		if len(g.ToolIDs) > 0 && !slices.Contains(g.ToolIDs, t.ID) {
			return false
		}
		return true
	}
	return false
}
