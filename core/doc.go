// Package core embeds the gateway's tool discovery and invocation runtime.
// It ships in the github.com/DengNaichen/mcp-gateway module and requires Go 1.27.4
// or later.
//
// The host supplies verified identities, immutable catalog and policy snapshots,
// request-scoped credentials, a synchronous audit sink and a trace recorder to
// [New]. Registry describes upstream tools, policy evaluates grants, and routing
// selects among authorized candidates. Hosts that require approvals supply an
// approval.Backend shared by their runtime instances.
//
// Use core/mcpserver to register the gateway tools on an MCP server or serve
// them behind the host's HTTP authentication middleware.
package core
