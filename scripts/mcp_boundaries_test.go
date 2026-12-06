package main_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestMCPBoundaries(t *testing.T) {
	// Read the checker source inside the test process so Go's test cache
	// invalidates whenever check-mcp-boundaries.go changes.
	if _, err := os.ReadFile("check-mcp-boundaries.go"); err != nil {
		t.Fatalf("read checker source: %v", err)
	}
	checker := filepath.Join(t.TempDir(), "check-mcp-boundaries.exe")
	if out, err := exec.Command("go", "build", "-o", checker, "check-mcp-boundaries.go").CombinedOutput(); err != nil {
		t.Fatalf("build checker: %v\n%s", err, out)
	}

	modRoot := createStubModule(t)

	t.Run("idiomatic decoupled code passes without rigid naming", func(t *testing.T) {
		dir := writeFixturePackage(t, modRoot, "pass_idiomatic", map[string]string{
			"helpers.go": `package api
import "github.com/DengNaichen/mcp-gateway/internal/apitypes"
func wireTool() apitypes.Tool { return apitypes.Tool{} }
func wireUpLocalIndex() string { return "ok" }
func discoveryPresentation() any { return nil }
func metaToolSchema(props map[string]any, req ...string) map[string]any { return props }
`,
			"demo.go": `package api
import (
	"context"
	"encoding/json"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)
func registerDemo(s *mcp.Server) {
	s.AddTool(&mcp.Tool{Name: "demo"}, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var m map[string]any
		_ = json.Unmarshal(req.Params.Arguments, &m)
		return nil, nil
	})
}
`,
			"mcp.go": `package api
import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/internal/mcputil"
)

const packDesc = "Pack identifier"

type referenceCard struct {
	ID      string ` + "`json:\"id\"`" + `
	Model   string ` + "`json:\"model\"`" + `
	Enabled bool   ` + "`json:\"enabled\"`" + `
}

func decodeMCPArgs(raw []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func presentCard(id string) referenceCard { return referenceCard{ID: id + wireUpLocalIndex()} }

func register(s *mcp.Server, gw *core.Runtime) {
	s.AddTool(&mcp.Tool{
		Name: "read_card",
		InputSchema: metaToolSchema(map[string]any{
			"pack": map[string]any{"type": "string", "description": packDesc},
		}),
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var in struct {
			Pack string ` + "`json:\"pack\"`" + `
		}
		if err := decodeMCPArgs(req.Params.Arguments, &in); err != nil {
			return toolError(err)
		}
		out := gw.Invoke()
		view := presentCard(out.ID)
		return mcputil.Result(view)
	})
}

func toolError(err error) (*mcp.CallToolResult, error) {
	payload := map[string]any{"error": err.Error()}
	return &mcp.CallToolResult{IsError: true, StructuredContent: payload}, nil
}
`,
			"mcp_tracking.go": `package api
import "encoding/json"
func middleware(raw []byte) {
	var env map[string]any
	_ = json.Unmarshal(raw, &env)
}
`,
		})
		assertMCPBoundaryPass(t, checker, dir)
	})

	t.Run("empty dir fails closed", func(t *testing.T) {
		dir := writeFixturePackage(t, modRoot, "fail_empty", map[string]string{
			"other.go": "package api\n",
		})
		out, err := exec.Command(checker, "-dir", dir).CombinedOutput()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || !strings.Contains(string(out), "no MCP source files found") {
			t.Fatalf("expected empty dir to fail closed, got err=%v out=%s", err, out)
		}
	})

	t.Run("AddTool outside mcp files is rejected", func(t *testing.T) {
		dir := writeFixturePackage(t, modRoot, "fail_outside_mcp", map[string]string{
			"mcp.go": "package api\n",
			"tools_extra.go": `package api
import (
	"context"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)
func registerExtra(s *mcp.Server) {
	s.AddTool(&mcp.Tool{Name: "sneaky"}, func(_ context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return nil, nil
	})
}
`,
		})
		path := filepath.Join(dir, "tools_extra.go")
		assertMCPBoundaryFail(t, checker, dir, path, "MCP tools must be registered in mcp.go or mcp_*.go so boundary checks apply")
	})

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "generic mcp.AddTool rejected",
			source: `import (
	"context"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/DengNaichen/mcp-gateway/core"
)
func register(s *mcp.Server) {
	mcp.AddTool[core.DiscoverRequest, core.InvokeResult](s, &mcp.Tool{Name: "t"}, func(_ context.Context, _ *mcp.CallToolRequest, _ core.DiscoverRequest) (*mcp.CallToolResult, core.InvokeResult, error) {
		return nil, core.InvokeResult{}, nil
	})
}`,
			want: "use (*mcp.Server).AddTool with decodeMCPArgs instead of generic mcp.AddTool",
		},
		{
			name: "raw domain value in mcputil.Result",
			source: `import (
	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/internal/mcputil"
)
func run(gw *core.Runtime) {
	out := gw.Invoke()
	_, _ = mcputil.Result(out)
}`,
			want: "mcputil.Result must not pass domain or HTTP wire type core.InvokeResult directly",
		},
		{
			name: "nested domain field inside local struct passed to mcputil.Result",
			source: `import (
	"github.com/DengNaichen/mcp-gateway/internal/mcputil"
	"github.com/DengNaichen/mcp-gateway/core/registry"
)
type wrapper struct { Tool registry.Tool }
func run(t registry.Tool) {
	_, _ = mcputil.Result(wrapper{Tool: t})
}`,
			want: "mcputil.Result must not pass domain or HTTP wire type registry.Tool directly",
		},
		{
			name: "inferred domain return value in StructuredContent",
			source: `import (
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/DengNaichen/mcp-gateway/core"
)
func run(gw *core.Runtime) *mcp.CallToolResult {
	out := gw.Invoke()
	return &mcp.CallToolResult{StructuredContent: out}
}`,
			want: "StructuredContent must not pass domain or HTTP wire type core.InvokeResult directly",
		},
		{
			name: "aliased apitypes in StructuredContent",
			source: `import (
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	dto "github.com/DengNaichen/mcp-gateway/internal/apitypes"
)
func run(t *dto.Tool) *sdk.CallToolResult {
	return &sdk.CallToolResult{StructuredContent: t}
}`,
			want: "StructuredContent must not pass domain or HTTP wire type apitypes.Tool directly",
		},
		{
			name: "helper returning apitypes called from MCP",
			source: `import "github.com/modelcontextprotocol/go-sdk/mcp"
func run() *mcp.CallToolResult {
	return &mcp.CallToolResult{StructuredContent: wireTool()}
}`,
			want: "wireTool returns HTTP control-plane apitypes and must not be called from MCP",
		},
		{
			name: "HTTP discoveryPresentation called from MCP",
			source: `func run() any {
	return discoveryPresentation()
}`,
			want: "discoveryPresentation is an HTTP control-plane helper and must not be called from MCP",
		},
		{
			name: "struct embedding domain type regardless of struct name",
			source: `import "github.com/DengNaichen/mcp-gateway/core/registry"
type toolResponse struct { *registry.Tool }`,
			want: "toolResponse must not embed domain or HTTP wire type registry.Tool",
		},
		{
			name: "decodeMCPArgs into gateway struct",
			source: `import "github.com/DengNaichen/mcp-gateway/core"
func run(raw []byte) error {
	var in core.DiscoverRequest
	return decodeMCPArgs(raw, &in)
}`,
			want: "decodeMCPArgs must not decode into domain or HTTP wire type core.DiscoverRequest",
		},
		{
			name: "decodeMCPArgs into apitypes struct",
			source: `import "github.com/DengNaichen/mcp-gateway/internal/apitypes"
func run(raw []byte) error {
	var in apitypes.Tool
	return decodeMCPArgs(raw, &in)
}`,
			want: "decodeMCPArgs must not decode into domain or HTTP wire type apitypes.Tool",
		},
		{
			name: "raw json.Unmarshal in local func var passed to AddTool",
			source: `import (
	"context"
	codec "encoding/json"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)
func register(s *mcp.Server) {
	h := func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var in struct{ Q string }
		return nil, codec.Unmarshal(req.Params.Arguments, &in)
	}
	s.AddTool(&mcp.Tool{Name: "t"}, h)
}`,
			want: "use decodeMCPArgs instead of json.Unmarshal in MCP files",
		},
		{
			name: "raw json.NewDecoder in handler factory",
			source: `import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)
func makeHandler() mcp.ToolHandler {
	return func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var in struct{ Q string }
		return nil, json.NewDecoder(bytes.NewReader(req.Params.Arguments)).Decode(&in)
	}
}
func register(s *mcp.Server) { s.AddTool(&mcp.Tool{Name: "t"}, makeHandler()) }`,
			want: "use decodeMCPArgs instead of json.NewDecoder in MCP files",
		},
		{
			name:   "reserved hook field in struct tag",
			source: "type customInput struct { Ctx string `json:\"_gw_ctx\"` }",
			want:   `customInput must not declare reserved hook field "_gw_ctx"`,
		},
		{
			name: "reserved hook prefix in metaToolSchema",
			source: `var _ = metaToolSchema(map[string]any{
	"_gw_ctx_dev": map[string]any{"type": "string", "description": "Hook token"},
})`,
			want: `metaToolSchema must not declare reserved hook property "_gw_ctx_dev"`,
		},
		{
			name: "missing schema property description",
			source: `var _ = metaToolSchema(map[string]any{
	"intent": map[string]any{"type": "string"},
})`,
			want: `metaToolSchema property "intent" requires a non-empty description`,
		},
		{
			name: "blank schema property description",
			source: `var _ = metaToolSchema(map[string]any{
	"intent": map[string]any{"type": "string", "description": "   "},
})`,
			want: `metaToolSchema property "intent" requires a non-empty description`,
		},
	}

	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pkgName := "fail_" + string(rune('a'+i))
			dir := writeFixturePackage(t, modRoot, pkgName, map[string]string{
				"helpers.go": `package api
import "github.com/DengNaichen/mcp-gateway/internal/apitypes"
func wireTool() apitypes.Tool { return apitypes.Tool{} }
func discoveryPresentation() any { return nil }
func metaToolSchema(props map[string]any, req ...string) map[string]any { return props }
func decodeMCPArgs(raw []byte, dst any) error { return nil }
`,
				"mcp_case.go": "package api\n" + tc.source + "\n",
			})
			path := filepath.Join(dir, "mcp_case.go")
			assertMCPBoundaryFail(t, checker, dir, path, tc.want)
		})
	}
}

func assertMCPBoundaryFail(t *testing.T, checker, dir, path, want string) {
	t.Helper()
	out, err := exec.Command(checker, "-dir", dir).Output()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("expected exit code 1, got %v\nstdout: %s", err, out)
	}
	diagnostic := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(path) + `:\d+: ` + regexp.QuoteMeta(want))
	if !diagnostic.Match(exit.Stderr) {
		t.Fatalf("expected %q with file:line on stderr, got:\n%s", want, exit.Stderr)
	}
}

func createStubModule(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"go.mod": `module github.com/DengNaichen/mcp-gateway

go 1.24

require github.com/modelcontextprotocol/go-sdk v0.0.0

replace github.com/modelcontextprotocol/go-sdk => ./stubsdk
`,
		"stubsdk/go.mod": "module github.com/modelcontextprotocol/go-sdk\n\ngo 1.24\n",
		"stubsdk/mcp/mcp.go": `package mcp
import "context"
type Server struct{}
type Tool struct { Name string; InputSchema any }
type CallToolParams struct { Arguments []byte }
type CallToolRequest struct { Params CallToolParams }
type CallToolResult struct { IsError bool; StructuredContent any }
type ToolHandler func(context.Context, *CallToolRequest) (*CallToolResult, error)
type ToolHandlerFor[In, Out any] func(context.Context, *CallToolRequest, In) (*CallToolResult, Out, error)
func (*Server) AddTool(*Tool, ToolHandler) {}
func AddTool[In, Out any](*Server, *Tool, ToolHandlerFor[In, Out]) {}
`,
		"core/registry/types.go":     "package registry\ntype Tool struct { ID string }\n",
		"internal/apitypes/types.go": "package apitypes\ntype Tool struct { ID string }\n",
		"core/types.go": `package core
type DiscoverRequest struct { Intent string }
type InvokeResult struct { ID string }
type Runtime struct{}
func (*Runtime) Invoke() InvokeResult { return InvokeResult{} }
`,
		"internal/mcputil/result.go": `package mcputil
import "github.com/modelcontextprotocol/go-sdk/mcp"
func Result(any) (*mcp.CallToolResult, error) { return nil, nil }
`,
	}
	for rel, content := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func writeFixturePackage(t *testing.T, modRoot, name string, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(modRoot, "cases", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for file, content := range files {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func assertMCPBoundaryPass(t *testing.T, checker, dir string) {
	t.Helper()
	out, err := exec.Command(checker, "-dir", dir).CombinedOutput()
	if err != nil || !strings.HasPrefix(string(out), "PASS:") {
		t.Fatalf("expected checker to pass: %v\n%s", err, out)
	}
}
