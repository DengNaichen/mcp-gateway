// Package catalog prepares immutable tool catalogs for the core runtime.
package catalog

import (
	"errors"
	"fmt"
	"sync"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/routing"
)

type toolEntry struct {
	position  int
	validator func() (func(any) error, error)
}

// Snapshot owns the registry and its derived indexes. Its schema validators
// are compiled lazily, once per tool and snapshot, and can validate concurrently.
type Snapshot struct {
	registry registry.Registry
	servers  map[string]int
	tools    map[string]toolEntry
	bm25     *routing.BM25Index
}

func NewSnapshot(r registry.Registry) *Snapshot {
	r = registry.Clone(r)
	s := &Snapshot{
		registry: r,
		servers:  make(map[string]int, len(r.Servers)),
		tools:    make(map[string]toolEntry, len(r.Tools)),
		bm25:     routing.NewBM25Index(r.Tools),
	}
	for i, server := range r.Servers {
		if _, exists := s.servers[server.ID]; !exists {
			s.servers[server.ID] = i
		}
	}
	for i, tool := range r.Tools {
		if _, exists := s.tools[tool.ID]; !exists {
			s.tools[tool.ID] = toolEntry{position: i, validator: sync.OnceValues(func() (func(any) error, error) {
				schema, err := registry.CompileSchema(tool.InputSchema)
				if err != nil {
					return nil, errors.New(err.Error())
				}
				return func(value any) error {
					if err := schema.Validate(value); err != nil {
						// Validation diagnostics can reference data owned by
						// the compiled schema, such as allowed enum values.
						return errors.New(err.Error())
					}
					return nil
				}, nil
			})}
		}
	}
	return s
}

// View borrows the definitions. Callers must keep the slices and all nested
// values read-only. Use registry.Clone when handing them to a writer.
func (s *Snapshot) View() registry.Registry { return s.registry }

// Server borrows one read-only definition.
func (s *Snapshot) Server(id string) (registry.Server, bool) {
	pos, ok := s.servers[id]
	if !ok {
		return registry.Server{}, false
	}
	return s.registry.Servers[pos], true
}

// Tool borrows one read-only definition.
func (s *Snapshot) Tool(id string) (registry.Tool, bool) {
	entry, ok := s.tools[id]
	if !ok {
		return registry.Tool{}, false
	}
	return s.registry.Tools[entry.position], true
}

// InputValidator returns the shared validator for a tool's input schema.
// Validation errors contain the diagnostic text.
func (s *Snapshot) InputValidator(id string) (func(any) error, error) {
	entry, ok := s.tools[id]
	if !ok {
		return nil, fmt.Errorf("tool %q is not in the catalog", id)
	}
	return entry.validator()
}

func (s *Snapshot) BM25() *routing.BM25Index { return s.bm25 }
