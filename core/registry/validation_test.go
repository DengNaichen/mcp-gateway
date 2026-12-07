package registry

import (
	"errors"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// FuzzValidateMapping checks the promise that a mapping accepted by
// ValidateMapping defines a path parameter for every {variable} in the path.
func FuzzValidateMapping(f *testing.F) {
	f.Add("/items/{id}", "id")
	f.Add("/items/{id}/sub/{other}", "id")
	f.Add("/items/{id}", "")
	f.Add("/{a}{b}", "a")
	f.Add("/{{id}}", "id")
	f.Add("/{ id }", " id ")
	f.Add("/{}", "")
	f.Add("/plain", "unused")
	f.Add("/{é}/{\x00}", "é")
	f.Fuzz(func(t *testing.T, path, name string) {
		tool := Tool{
			Path: path,
			HTTP: &HTTPMapping{
				Parameters: []HTTPParameter{{Name: name, In: "path", Style: "simple"}},
				Responses:  map[string]HTTPResponse{"200": {MediaType: "empty"}},
			},
		}
		if err := ValidateMapping(tool); err != nil {
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("unexpected error class: %v", err)
			}
			return
		}
		for _, match := range PathVariable.FindAllStringSubmatch(path, -1) {
			if match[1] != name || strings.ContainsAny(match[1], "{}") {
				t.Fatalf("accepted path %q with unmapped variable %q (mapped %q)", path, match[1], name)
			}
		}
	})
}

func TestCompileSchemaRejectsExternalResources(t *testing.T) {
	for _, ref := range []string{"file:///schema-test/definition.json", "https://schemas.invalid/definition.json", "definition.json"} {
		t.Run(ref, func(t *testing.T) {
			_, err := CompileSchema(map[string]any{"$id": "https://schemas.invalid/root.json", "$ref": ref})
			load, ok := errors.AsType[*jsonschema.LoadURLError](err)
			if !ok {
				t.Fatalf("expected external resource rejection, got %v", err)
			}
			if _, ok := errors.AsType[*jsonschema.UnsupportedURLSchemeError](load.Err); !ok {
				t.Fatalf("expected rejection before I/O, got %v", load.Err)
			}
		})
	}
}

func TestCompileSchemaResolvesInlineReference(t *testing.T) {
	schema, err := CompileSchema(map[string]any{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"$defs":   map[string]any{"name": map[string]any{"type": "string"}},
		"$ref":    "#/$defs/name",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate("name"); err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(17); err == nil {
		t.Fatal("inline string constraint was ignored")
	}
}
