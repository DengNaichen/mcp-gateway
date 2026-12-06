package catalog

import (
	"maps"
	"strings"

	"github.com/DengNaichen/mcp-gateway/core/registry"
)

const GitHubMCPEndpoint = "https://api.githubcopilot.com/mcp/"

func IsBuiltinGitHub(s registry.Server) bool {
	return s.ID == "github" && s.Kind == "mcp" && (s.Transport == "http" || s.Transport == "") &&
		(s.Endpoint == GitHubMCPEndpoint || s.Endpoint == strings.TrimSuffix(GitHubMCPEndpoint, "/"))
}

// ApplyBuiltinAuth enforces the curated GitHub connection's OAuth policy on definitions.
func ApplyBuiltinAuth(s *registry.Server) bool {
	if !IsBuiltinGitHub(*s) {
		return false
	}
	changed := !s.OAuth
	s.OAuth = true
	headers := maps.Clone(s.Headers)
	for name := range headers {
		if strings.EqualFold(name, "Authorization") {
			delete(headers, name)
			changed = true
		}
	}
	s.Headers = headers
	if _, ok := s.Env["GITHUB_TOKEN"]; ok {
		s.Env = maps.Clone(s.Env)
		delete(s.Env, "GITHUB_TOKEN")
		changed = true
	}
	return changed
}
