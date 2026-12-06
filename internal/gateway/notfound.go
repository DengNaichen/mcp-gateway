package gateway

import "github.com/DengNaichen/mcp-gateway/core/fault"

// ServerNotFound is the error for a server ID that is not registered.
func ServerNotFound() error {
	return fault.WithCode(fault.New(fault.NotFound, "未找到指定的上游服务", nil), "server_not_found")
}

func cliToolProtected(message string) error {
	return fault.WithCode(fault.New(fault.Invalid, message, nil), "cli_tool_protected")
}

// ToolNotFound is the error for a tool ID that is not registered.
func ToolNotFound() error {
	return fault.WithCode(fault.New(fault.NotFound, "工具不存在", nil), "tool_not_found")
}
