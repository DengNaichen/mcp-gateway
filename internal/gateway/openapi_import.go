package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/openapi"
	"github.com/DengNaichen/mcp-gateway/internal/upstream"
)

// maxOpenAPIDocument bounds both pasted and downloaded specs.
const maxOpenAPIDocument = 4 << 20

type ImportOpenAPIResult struct {
	Imported           int
	Endpoint           string
	ClearedCredentials []string
	OAuthCleared       bool
}

// ImportOpenAPI registers an HTTP server and the tools generated from its
// OpenAPI 3.0/3.1 document. The document is spec when given, otherwise it is
// downloaded from specURL. operationIDs optionally limits the operations.
func (g *Gateway) ImportOpenAPI(ctx context.Context, server registry.Server, spec []byte, specURL string, operationIDs []string) (ImportOpenAPIResult, error) {
	switch server.Kind {
	case "", "http":
		server.Kind = "http"
	case "mcp", "cli":
		return ImportOpenAPIResult{}, invalid("OpenAPI import is only available for HTTP services")
	default:
		return ImportOpenAPIResult{}, invalid("Unknown service protocol")
	}
	spec = bytes.TrimSpace(spec)
	if len(spec) == 0 && strings.TrimSpace(specURL) != "" {
		fetched, err := upstream.FetchDocument(ctx, strings.TrimSpace(specURL), maxOpenAPIDocument)
		if err != nil {
			return ImportOpenAPIResult{}, err
		}
		spec = fetched
	}
	if len(spec) == 0 {
		return ImportOpenAPIResult{}, invalid("请提供 OpenAPI JSON/YAML 内容或文档 URL")
	}
	if len(spec) > maxOpenAPIDocument {
		return ImportOpenAPIResult{}, invalid("OpenAPI 文档超过 4 MB 上限")
	}
	if server.Endpoint == "" {
		endpoint, err := openapi.DocumentEndpoint(spec, specURL)
		if err != nil {
			return ImportOpenAPIResult{}, invalid(err.Error())
		}
		server.Endpoint = endpoint
	}
	if err := validateHTTPServer(server); err != nil {
		return ImportOpenAPIResult{}, err
	}
	tools, err := openapi.ImportOpenAPI(server.ID, spec, operationIDs)
	if err != nil {
		return ImportOpenAPIResult{}, err
	}
	for _, tool := range tools {
		if err := validateImportedTool(server.ID, tool); err != nil {
			return ImportOpenAPIResult{}, fmt.Errorf("保存工具 %s 失败: %w", tool.ID, err)
		}
	}
	// Shares the lock of every other server writer: a partial update reads the
	// definition and saves the merged result under it, so an import cannot land
	// in between and be half overwritten.
	g.publicationConfigMu.Lock()
	var join func()
	defer func() {
		g.publicationConfigMu.Unlock()
		if join != nil {
			join()
		}
	}()
	// Re-importing over an existing server can repoint it: commit through the
	// same target check as every other server save.
	previous, _ := g.oauthServer(server.ID)
	if previous.ID != "" {
		server.Demo = previous.Demo
	}
	saved, cancel, err := g.commitServer(previous, server, nil, false, func(persist func(registry.Registry) error) error {
		return g.registry.UpdateWithCommit(func(current registry.Registry) (registry.Registry, error) {
			updated := registry.Registry{
				Servers: slices.Clone(current.Servers),
				Tools:   slices.Clone(current.Tools),
			}
			if i := slices.IndexFunc(updated.Servers, func(old registry.Server) bool { return old.ID == server.ID }); i >= 0 {
				server.Demo = updated.Servers[i].Demo
				updated.Servers[i] = server
			} else {
				updated.Servers = append(updated.Servers, server)
			}
			for _, tool := range tools {
				tool.Defaults = &registry.ToolDefaults{Description: tool.Description, ReadOnly: tool.ReadOnly}
				if i := slices.IndexFunc(updated.Tools, func(old registry.Tool) bool { return old.ID == tool.ID }); i >= 0 {
					updated.Tools[i] = tool
				} else {
					updated.Tools = append(updated.Tools, tool)
				}
			}
			return updated, nil
		}, persist)
	})
	join = cancel
	if err != nil {
		return ImportOpenAPIResult{}, err
	}
	return ImportOpenAPIResult{Imported: len(tools), Endpoint: server.Endpoint, ClearedCredentials: saved.ClearedCredentials, OAuthCleared: saved.OAuthCleared}, nil
}

func validateHTTPServer(s registry.Server) error {
	if !registry.ValidID(s.ID) || s.Name == "" || s.Kind != "http" {
		return &registry.ValidationError{Message: "请提供合法 ID、名称及协议类型 http/mcp"}
	}
	if s.Transport != "" && s.Transport != "http" {
		return &registry.ValidationError{Message: "支持的 MCP 传输为 http 或 stdio"}
	}
	if err := registry.ValidateURL(s.Endpoint); err != nil {
		return err
	}
	for _, value := range s.Headers {
		if !strings.Contains(value, "${") || !strings.Contains(value, "}") {
			return &registry.ValidationError{Message: "请求头的凭据请使用 ${ENV_VAR} 环境变量引用"}
		}
	}
	for _, value := range s.Env {
		if !strings.Contains(value, "${") || !strings.Contains(value, "}") {
			return &registry.ValidationError{Message: "环境变量值请使用 ${ENV_VAR} 引用，由网关启动环境提供"}
		}
	}
	return nil
}

func validateImportedTool(serverID string, t registry.Tool) error {
	if t.ServerID != serverID {
		return &registry.ValidationError{Message: "server_id 不存在"}
	}
	if err := registry.ValidateMapping(t); err != nil {
		return err
	}
	if !registry.ValidID(t.ID) || t.Name == "" || t.Description == "" {
		return &registry.ValidationError{Message: "工具需要合法 ID、名称和描述"}
	}
	if _, err := registry.CompileSchema(t.InputSchema); err != nil {
		return &registry.ValidationError{Message: "input_schema 无效", Cause: err}
	}
	if _, err := json.Marshal(t); err != nil {
		return fmt.Errorf("encode tool: %w", err)
	}
	return nil
}
