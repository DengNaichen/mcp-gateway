package scripts_test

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
	checker := filepath.Join(t.TempDir(), "check-mcp-boundaries.exe")
	if out, err := exec.Command("go", "build", "-o", checker, "check-mcp-boundaries.go").CombinedOutput(); err != nil {
		t.Fatalf("build checker: %v\n%s", err, out)
	}

	t.Run("real API", func(t *testing.T) {
		assertMCPBoundaryPass(t, checker, "../internal/api")
	})
	t.Run("allowed code and skipped files", func(t *testing.T) {
		dir := t.TempDir()
		writeMCPFixture(t, dir, "mcp.go", `
import (
    "encoding/json"
    "github.com/modelcontextprotocol/go-sdk/mcp"
    "gatewaylab/internal/mcputil"
    "gatewaylab/internal/registry"
)
type mcpToolView struct { ID string `+"`json:\"tool_id\"`"+` }
type mcpInvokeInput struct { Arguments map[string]any `+"`json:\"arguments\"`"+` }
func decodeMCPArgs(raw []byte, dst any) error { return json.Unmarshal(raw, dst) }
func callInvoke(raw []byte) (*mcp.CallToolResult, error) {
    in := new(mcpInvokeInput)
    if err := decodeMCPArgs(raw, in); err != nil { return toolError(err) }
    var tool registry.Tool
    return mcputil.Result(&mcpToolView{ID: tool.ID})
}
func toolError(err error) (*mcp.CallToolResult, error) {
    payload := map[string]any{"message": err.Error()}
    return &mcp.CallToolResult{IsError: true, StructuredContent: payload}, nil
}`)
		for _, name := range []string{"mcp_tracking.go", "mcp_future_test.go", "wire.go"} {
			writeMCPFixture(t, dir, name, `func ignored() { wireTool(nil) }`)
		}
		assertMCPBoundaryPass(t, checker, dir)
	})

	t.Run("empty dir fails closed", func(t *testing.T) {
		dir := t.TempDir()
		out, err := exec.Command(checker, "-dir", dir).CombinedOutput()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || !strings.Contains(string(out), "no MCP source files found") {
			t.Fatalf("expected empty dir to fail closed, got err=%v out=%s", err, out)
		}
	})

	for _, tc := range []struct {
		name, source, want string
	}{
		{
			name: "raw result",
			source: `import "gatewaylab/internal/mcputil"
import "gatewaylab/internal/registry"
func callTool(tool registry.Tool) { mcputil.Result(tool) }`,
			want: "mcputil.Result requires an mcp*Presentation call or mcp* composite literal",
		},
		{
			name: "HTTP wire structured content",
			source: `import "github.com/modelcontextprotocol/go-sdk/mcp"
func callTool() *mcp.CallToolResult {
    return &mcp.CallToolResult{StructuredContent: wireTool(nil)}
}`,
			want: "wireTool is an HTTP presentation helper",
		},
		{
			name:   "HTTP discovery presentation",
			source: `func present() any { return discoveryPresentation(nil, false) }`,
			want:   "discoveryPresentation is an HTTP presentation helper",
		},
		{
			name: "raw structured content",
			source: `import "github.com/modelcontextprotocol/go-sdk/mcp"
import "gatewaylab/internal/apitypes"
func callTool() *mcp.CallToolResult {
    return &mcp.CallToolResult{StructuredContent: &apitypes.Tool{}}
}`,
			want: "StructuredContent must use an MCP output view",
		},
		{
			name: "typed raw structured content",
			source: `import sdk "github.com/modelcontextprotocol/go-sdk/mcp"
import catalog "gatewaylab/internal/registry"
func callTool(tool *catalog.Tool) *sdk.CallToolResult {
    return &sdk.CallToolResult{StructuredContent: tool}
}`,
			want: "StructuredContent must use an MCP output view",
		},
		{
			name: "embedded domain type",
			source: `import "gatewaylab/internal/registry"
type mcpToolView struct { *registry.Tool }`,
			want: "mcpToolView embeds external type registry.Tool",
		},
		{
			name:   "telemetry field",
			source: "type mcpInvokeResult struct { PromptTokens int `json:\"prompt_tokens,omitempty\"` }",
			want:   `mcpInvokeResult uses banned output JSON field "prompt_tokens"`,
		},
		{
			name:   "control plane field",
			source: "type mcpToolView struct { HTTP any `json:\"http\"` }",
			want:   `mcpToolView uses banned output JSON field "http"`,
		},
		{
			name: "raw decode in inline handler",
			source: `import (
    "context"
    codec "encoding/json"
    "github.com/modelcontextprotocol/go-sdk/mcp"
)
func register(s *mcp.Server) {
    s.AddTool(&mcp.Tool{Name: "discover_tools"}, func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
        var in mcpDiscoverInput
        return nil, codec.Unmarshal(req.Params.Arguments, &in)
    })
}`,
			want: "use decodeMCPArgs instead of json.Unmarshal in MCP tool handlers",
		},
		{
			name: "raw decode in named callback",
			source: `import (
    "context"
    "encoding/json"
    "github.com/modelcontextprotocol/go-sdk/mcp"
)
func register(s *mcp.Server) { s.AddTool(&mcp.Tool{Name: "discover_tools"}, discover) }
func discover(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
    var in mcpDiscoverInput
    return nil, json.Unmarshal(req.Params.Arguments, &in)
}`,
			want: "use decodeMCPArgs instead of json.Unmarshal in MCP tool handlers",
		},
		{
			name: "raw decode in callback variable",
			source: `import (
    "context"
    "encoding/json"
    "github.com/modelcontextprotocol/go-sdk/mcp"
)
func register(s *mcp.Server) {
    handler := func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
        var in mcpDiscoverInput
        return nil, json.Unmarshal(req.Params.Arguments, &in)
    }
    s.AddTool(&mcp.Tool{Name: "discover_tools"}, handler)
}`,
			want: "use decodeMCPArgs instead of json.Unmarshal in MCP tool handlers",
		},
		{
			name: "domain decode target",
			source: `import "gatewaylab/internal/gateway"
func (s *server) callDiscover(raw []byte) error {
    var in gateway.DiscoverRequest
    return decodeMCPArgs(raw, &in)
}`,
			want: "decodeMCPArgs requires a dedicated mcp*Input target",
		},
		{
			name: "wire decode target",
			source: `import "gatewaylab/internal/apitypes"
func callDiscover(raw []byte) error {
    in := apitypes.DiscoverRequest{}
    return decodeMCPArgs(raw, &in)
}`,
			want: "decodeMCPArgs requires a dedicated mcp*Input target",
		},
		{
			name:   "input actor tag",
			source: "type mcpDiscoverInput struct { Actor string `json:\"actor,omitempty\"` }",
			want:   `mcpDiscoverInput uses banned input JSON field "actor"`,
		},
		{
			name:   "input hook tag",
			source: "type mcpInvokeInput struct { Context any `json:\"_gw_ctx\"` }",
			want:   `mcpInvokeInput uses banned input JSON field "_gw_ctx"`,
		},
		{
			name: "schema scope property",
			source: `var schema = metaToolSchema(map[string]any{
    "sim_scope": map[string]any{"type": "string", "description": "Simulated scope"},
})`,
			want: `metaToolSchema uses banned input property "sim_scope"`,
		},
		{
			name: "schema hook property prefix",
			source: `var schema = metaToolSchema(map[string]any{
    "_gw_ctx_trace": map[string]any{"type": "string", "description": "Trace context"},
})`,
			want: `metaToolSchema uses banned input property "_gw_ctx_trace"`,
		},
		{
			name: "missing schema description",
			source: `var schema = metaToolSchema(map[string]any{
    "intent": map[string]any{"type": "string"},
})`,
			want: `metaToolSchema property "intent" requires a non-empty string literal description`,
		},
		{
			name: "blank schema description",
			source: `var schema = metaToolSchema(map[string]any{
    "intent": map[string]any{"type": "string", "description": "  "},
})`,
			want: `metaToolSchema property "intent" requires a non-empty string literal description`,
		},
		{
			name: "dynamic schema description",
			source: `const intentDescription = "A goal"
var schema = metaToolSchema(map[string]any{
    "intent": map[string]any{"type": "string", "description": intentDescription},
})`,
			want: `metaToolSchema property "intent" requires a non-empty string literal description`,
		},
		{
			name: "raw decoder in handler",
			source: `import (
    "bytes"
    "encoding/json"
)
func callDiscover(raw []byte) error {
    var in mcpDiscoverInput
    return json.NewDecoder(bytes.NewReader(raw)).Decode(&in)
}`,
			want: "use decodeMCPArgs instead of json.NewDecoder in MCP tool handlers",
		},
		{
			name: "hardcoded server name",
			source: `import "github.com/modelcontextprotocol/go-sdk/mcp"
var server = mcp.NewServer(&mcp.Implementation{Name: "gateway-lab"}, nil)`,
			want: `mcp.NewServer must not hardcode the implementation name "gateway-lab"`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeMCPFixture(t, dir, "mcp_future.go", tc.source)
			out, err := exec.Command(checker, "-dir", dir).Output()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 {
				t.Fatalf("expected exit code 1, got %v\n%s", err, out)
			}
			diagnostic := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(path) + `:\d+: ` + regexp.QuoteMeta(tc.want))
			if !diagnostic.Match(exit.Stderr) {
				t.Fatalf("expected %s with file and line on stderr, got:\n%s", tc.want, exit.Stderr)
			}
		})
	}
}

func assertMCPBoundaryPass(t *testing.T, checker, dir string) {
	t.Helper()
	out, err := exec.Command(checker, "-dir", dir).CombinedOutput()
	if err != nil || !strings.HasPrefix(string(out), "PASS:") {
		t.Fatalf("expected checker to pass: %v\n%s", err, out)
	}
}

func writeMCPFixture(t *testing.T, dir, name, source string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("package api\n"+source+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
