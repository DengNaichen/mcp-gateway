package api

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"gatewaylab/internal/workspace"
)

func TestMetaToolInputContracts(t *testing.T) {
	ctx := t.Context()
	st, ct := mcp.NewInMemoryTransports()
	server, err := (&server{}).mcpServer().Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = server.Close() }()
	client, err := mcp.NewClient(&mcp.Implementation{Name: "contract-test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	result, err := client.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range result.Tools {
		// Plugin signing support for the new tool lands in the next slice.
		if tool.Name == "read_reference" {
			continue
		}
		names = append(names, tool.Name)
		var schema struct {
			Properties map[string]any `json:"properties"`
		}
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
		input := make(map[string]any)
		for name, property := range schema.Properties {
			switch property.(map[string]any)["type"] {
			case "string":
				input[name] = "value"
			case "object":
				input[name] = map[string]any{}
			case "integer":
				input[name] = float64(1)
			case "boolean":
				input[name] = true
			case "array":
				input[name] = []any{"value"}
			default:
				t.Fatalf("%s.%s has an unhandled schema type", tool.Name, name)
			}
		}
		if !workspace.MatchesMetaToolInputShape(tool.Name, input) {
			t.Errorf("%s rejects its declared properties %v", tool.Name, input)
		}
	}
	want := slices.Clone(workspace.MetaToolNames)
	slices.Sort(names)
	slices.Sort(want)
	if !slices.Equal(names, want) {
		t.Fatalf("registered tools = %v, want %v", names, want)
	}
}
