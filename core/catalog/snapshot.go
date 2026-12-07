// Package catalog prepares immutable tool catalogs for the core runtime.
package catalog

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"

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

// NewValidatedSnapshot checks catalog identity and references before publication.
// Validators are compiled lazily on first use.
func NewValidatedSnapshot(r registry.Registry) (*Snapshot, error) {
	servers := make(map[string]bool, len(r.Servers))
	for _, s := range r.Servers {
		if !registry.ValidID(s.ID) || servers[s.ID] {
			return nil, fmt.Errorf("invalid or duplicate server ID %q", s.ID)
		}
		switch s.Kind {
		case "http", "mcp", "cli":
		default:
			return nil, fmt.Errorf("server %q has unknown kind %q", s.ID, s.Kind)
		}
		servers[s.ID] = true
	}
	tools := make(map[string]bool, len(r.Tools))
	for _, t := range r.Tools {
		if !registry.ValidID(t.ID) || tools[t.ID] {
			return nil, fmt.Errorf("invalid or duplicate tool ID %q", t.ID)
		}
		if !servers[t.ServerID] {
			return nil, fmt.Errorf("tool %q references unknown server %q", t.ID, t.ServerID)
		}
		tools[t.ID] = true
	}
	return NewSnapshot(r), nil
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
						return ArgumentError(err, tool.InputSchema)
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

type ArgumentViolation struct {
	Path    string `json:"path"`
	Keyword string `json:"keyword"`
}

type ArgumentDiagnostic struct {
	message    string
	violations []ArgumentViolation
}

func (d *ArgumentDiagnostic) Error() string { return d.message }

func (d *ArgumentDiagnostic) PublicMessage() string {
	if len(d.violations) == 0 {
		return "arguments violate the input schema"
	}
	v := d.violations[0]
	return v.Path + " violates its input schema (" + v.Keyword + ")"
}

func (d *ArgumentDiagnostic) Violations() []ArgumentViolation { return slices.Clone(d.violations) }

// ArgumentError projects validation locations onto schema-declared property
// names. Unknown keys and values supplied by the caller never enter the projection.
func ArgumentError(err error, schema map[string]any) error {
	e, ok := errors.AsType[*jsonschema.ValidationError](err)
	if !ok {
		return errors.New(err.Error())
	}
	diagnostic := &ArgumentDiagnostic{message: err.Error()}
	var visit func(*jsonschema.ValidationError)
	visit = func(e *jsonschema.ValidationError) {
		if len(diagnostic.violations) == 16 {
			return
		}
		if len(e.Causes) != 0 {
			for _, cause := range e.Causes {
				visit(cause)
			}
			return
		}
		keywords := e.ErrorKind.KeywordPath()
		if len(keywords) == 0 {
			return
		}
		path, node := schemaArgumentPath(e.InstanceLocation, schema)
		if required, ok := e.ErrorKind.(*kind.Required); ok && node != nil {
			for _, key := range required.Missing {
				props, _ := node["properties"].(map[string]any)
				if _, declared := props[key]; declared {
					path += "." + key
					break
				}
			}
		}
		item := ArgumentViolation{Path: path, Keyword: keywords[0]}
		if !slices.Contains(diagnostic.violations, item) {
			diagnostic.violations = append(diagnostic.violations, item)
		}
	}
	visit(e)
	return diagnostic
}

func schemaArgumentPath(location []string, schema map[string]any) (string, map[string]any) {
	names := []string{"arguments"}
	for _, field := range location {
		props, _ := schema["properties"].(map[string]any)
		if child, found := props[field]; found {
			names = append(names, field)
			schema, _ = child.(map[string]any)
			continue
		}
		if items, ok := schema["items"].(map[string]any); ok {
			if _, err := strconv.ParseUint(field, 10, 64); err == nil {
				names[len(names)-1] += "[]"
				schema = items
				continue
			}
		}
		return strings.Join(names, "."), nil
	}
	return strings.Join(names, "."), schema
}
