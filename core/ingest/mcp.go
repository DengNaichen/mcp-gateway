package ingest

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/registry"
)

// ListMCPTools imports disabled definitions from a session authenticated by the host.
func ListMCPTools(ctx context.Context, session *mcp.ClientSession, id string) ([]registry.Tool, error) {
	if session == nil || !registry.ValidID(id) {
		return nil, fault.New(fault.Invalid, "valid server ID and session required", nil)
	}
	imported := []registry.Tool{}
	for t, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		b, err := json.Marshal(t.InputSchema)
		if err != nil {
			return nil, fmt.Errorf("encode imported schema: %w", err)
		}
		var schema map[string]any
		if err := json.Unmarshal(b, &schema); err != nil {
			return nil, fmt.Errorf("invalid imported input schema: %w", err)
		}
		if _, err := registry.CompileSchema(schema); err != nil {
			return nil, fmt.Errorf("compile imported input schema: %w", err)
		}
		tool := registry.Tool{ID: id + "." + t.Name, ServerID: id, Name: t.Name, Description: t.Description, InputSchema: schema, Tags: []string{}}
		if t.Annotations != nil {
			tool.ReadOnly = t.Annotations.ReadOnlyHint
		}
		if !registry.ValidID(tool.ID) {
			return nil, fault.New(fault.Invalid, "下游工具名称组合后不是有效工具 ID", nil)
		}
		imported = append(imported, tool)
	}
	return imported, nil
}
