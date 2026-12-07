package catalog

import (
	"errors"
	"strings"
	"testing"

	"github.com/DengNaichen/mcp-gateway/core/registry"
)

func TestPublicArgumentDiagnostic(t *testing.T) {
	schema := map[string]any{"type": "object", "properties": map[string]any{"mode": map[string]any{"enum": []string{"internal-secret"}}}}
	tool := registry.Tool{ID: "svc.read", InputSchema: schema}
	s := NewSnapshot(registry.Registry{Tools: []registry.Tool{tool}})
	check, err := s.InputValidator(tool.ID)
	if err != nil {
		t.Fatal(err)
	}
	diag, ok := errors.AsType[*ArgumentDiagnostic](check(map[string]any{"mode": "user-secret"}))
	if !ok {
		t.Fatal("missing diagnostic")
	}
	msg := diag.PublicMessage()
	if !strings.Contains(msg, "arguments.mode") || !strings.Contains(msg, "enum") || strings.Contains(msg, "secret") {
		t.Fatal(msg)
	}
}
