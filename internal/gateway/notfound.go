package gateway

import "gatewaylab/internal/fault"

// ServerNotFound is the error for a server ID that is not registered.
func ServerNotFound() error {
	return fault.WithCode(fault.New(fault.NotFound, "未找到指定的上游服务", nil), "server_not_found")
}

// ToolNotFound is the error for a tool ID that is not registered.
func ToolNotFound() error {
	return fault.WithCode(fault.New(fault.NotFound, "工具不存在", nil), "tool_not_found")
}
