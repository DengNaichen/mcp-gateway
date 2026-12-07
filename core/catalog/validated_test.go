package catalog

import (
	"testing"

	"github.com/DengNaichen/mcp-gateway/core/registry"
)

func TestValidatedSnapshotRejectsAmbiguousDefinitions(t *testing.T) {
	srv := registry.Server{ID: "one", Kind: "http"}
	tool := registry.Tool{ID: "one.read", ServerID: "one"}
	valid := registry.Registry{Servers: []registry.Server{srv}, Tools: []registry.Tool{tool}}
	if _, err := NewValidatedSnapshot(valid); err != nil {
		t.Fatal(err)
	}
	for name, r := range map[string]registry.Registry{"duplicate service": {Servers: []registry.Server{srv, srv}}, "duplicate tool": {Servers: valid.Servers, Tools: []registry.Tool{tool, tool}}, "missing service": {Tools: valid.Tools}} {
		if _, err := NewValidatedSnapshot(r); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
