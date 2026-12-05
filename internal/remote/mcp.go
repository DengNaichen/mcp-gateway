package remote

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type callHeadersKey struct{}

func withCallHeaders(ctx context.Context, headers map[string]string) context.Context {
	if len(headers) == 0 {
		return ctx
	}
	return context.WithValue(ctx, callHeadersKey{}, headers)
}

func callHeadersFromContext(ctx context.Context) map[string]string {
	headers, _ := ctx.Value(callHeadersKey{}).(map[string]string)
	return headers
}

// mcpParamHeaders extracts per-call Mcp-Param-* HTTP headers for schema properties
// annotated with "x-mcp-header" (for example GitHub Copilot MCP's owner/repo).
func mcpParamHeaders(schema, args map[string]any) map[string]string {
	props, ok := schema["properties"].(map[string]any)
	if !ok || len(args) == 0 {
		return nil
	}
	var headers map[string]string
	for propName, rawProp := range props {
		propMap, ok := rawProp.(map[string]any)
		if !ok {
			continue
		}
		headerName, ok := propMap["x-mcp-header"].(string)
		headerName = strings.TrimSpace(headerName)
		if !ok || headerName == "" || strings.ContainsAny(headerName, "\r\n:") {
			continue
		}
		val, exists := args[propName]
		if !exists || val == nil {
			continue
		}
		strVal := fmt.Sprint(val)
		if strVal == "" || strings.ContainsAny(strVal, "\r\n") {
			continue
		}
		if headers == nil {
			headers = make(map[string]string)
		}
		headers["Mcp-Param-"+headerName] = strVal
	}
	return headers
}

type headerTransport struct {
	headers map[string]string
	expand  func(string) string
	base    http.RoundTripper
}

func (t headerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	for k, v := range t.headers {
		r.Header.Set(k, t.expand(v))
	}
	for k, v := range callHeadersFromContext(req.Context()) {
		r.Header.Set(k, v)
	}
	return t.base.RoundTrip(r)
}

func ConnectMCP(ctx context.Context, transport http.RoundTripper, s Server, client *mcp.Client, handler auth.OAuthHandler, lookup func(string) string) (*mcp.ClientSession, error) {
	if transport == nil {
		transport = http.DefaultTransport
	}
	httpClient := &http.Client{Transport: headerTransport{headers: s.Headers, expand: func(value string) string { return os.Expand(value, lookup) }, base: transport}, CheckRedirect: noRedirect}
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             s.Endpoint,
		HTTPClient:           httpClient,
		OAuthHandler:         handler,
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("connect native mcp server: %w", err)
	}
	return session, nil
}

func CallMCP(ctx context.Context, session *mcp.ClientSession, t Tool, args map[string]any) (any, error) {
	callCtx := withCallHeaders(ctx, mcpParamHeaders(t.InputSchema, args))
	result, err := session.CallTool(callCtx, &mcp.CallToolParams{Name: t.Name, Arguments: args})
	if err != nil {
		return nil, fmt.Errorf("call native mcp tool: %w", err)
	}
	if result.IsError {
		messages := []string{}
		for _, content := range result.Content {
			if text, ok := content.(*mcp.TextContent); ok {
				messages = append(messages, text.Text)
			}
		}
		message := strings.Join(messages, "\n")
		if len(message) > 4000 {
			message = message[:4000]
		}
		return nil, fmt.Errorf("native mcp tool returned an execution error: %s", message)
	}
	if result.StructuredContent != nil {
		return result.StructuredContent, nil
	}
	if len(result.Content) == 1 {
		if content, ok := result.Content[0].(*mcp.TextContent); ok {
			var data any
			if err := json.Unmarshal([]byte(content.Text), &data); err == nil {
				return data, nil
			}
			return map[string]any{"text": content.Text}, nil
		}
	}
	return map[string]any{"content": result.Content}, nil
}
