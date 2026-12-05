package approval

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/argbind"
)

type Binding struct {
	Subject      string
	Agent        string
	RepoID       string
	GitCommonDir string
	Root         string
	Protocol     string
	SkillID      string
	Arguments    map[string]any
}

func Hash(binding Binding, t registry.Tool, target string) (string, error) {
	args, err := argbind.CanonicalArgsHash(binding.Arguments, "")
	if err != nil {
		return "", err
	}
	schema, err := json.Marshal(t.InputSchema)
	if err != nil {
		return "", err
	}
	// Unregistered repositories have no repo ID. Bind verified filesystem
	// identity too, so the empty ID cannot be replayed in another workspace.
	anchor := ""
	if binding.RepoID == "" {
		anchor = binding.GitCommonDir
		if anchor == "" {
			anchor = binding.Root
		}
	}
	parts := []string{binding.Agent, binding.RepoID, anchor, binding.Protocol, t.ServerID, t.ID, fmt.Sprintf("%x", sha256.Sum256(schema)), args, target}
	if binding.Protocol == "http" {
		// The request an HTTP tool builds against that target.
		def, err := json.Marshal(struct {
			Method  string                `json:"method,omitempty"`
			Path    string                `json:"path,omitempty"`
			Adapter string                `json:"adapter,omitempty"`
			HTTP    *registry.HTTPMapping `json:"http,omitempty"`
		}{
			Method:  t.Method,
			Path:    t.Path,
			Adapter: t.Adapter,
			HTTP:    t.HTTP,
		})
		if err != nil {
			return "", err
		}
		parts = append(parts, fmt.Sprintf("%x", sha256.Sum256(def)))
	}
	if binding.SkillID != "" {
		parts = append(parts, binding.SkillID)
	}
	if binding.Subject != "" {
		parts = append([]string{"principal-v1", binding.Subject}, parts...)
	}
	b, err := json.Marshal(parts)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(b)), nil
}
