# MCP Gateway

English | [简体中文](README.zh-CN.md)

A local MCP gateway for coding agents. Built with a Go + SQLite backend, a MyGo WebView desktop console (Svelte frontend), and `mgw config` for remote or headless configuration. By default, the gateway retrieves candidate tools in-process via BM25F from authorized tools (with optional Decisions routing), exposes a fixed pair of MCP meta-tools (`discover_tools` and `invoke_tool`), and enforces tool access through `gateway-hook` repository scoping, static policies, human approvals, controlled CLI execution, plugins for 6 major clients, native OpenAPI mapping, browser OAuth 2.0, and Pi auto-maintenance.

Stable builds share limited tool-call diagnostics with Toolroom by default. In the desktop app, turn this off under **Settings → General → Privacy**. See the [telemetry data and headless opt-out](examples/call-telemetry/README.md#公开诊断入口).

## Install Release

On Windows, download `mcp-gateway-setup-…-amd64.exe` or `mcp-gateway-setup-…-arm64.exe` for your architecture from [GitHub Releases](https://github.com/DengNaichen/mcp-gateway/releases). The installer installs the desktop app for the current user and adds `mgw` to your user `PATH`. Open a new PowerShell or Windows Terminal session to use `mgw`.

Run under a regular user account on macOS or Linux; re-run to upgrade in place. The install script refuses to run as `root`.

```sh
curl -fsSL https://github.com/DengNaichen/mcp-gateway/releases/latest/download/install.sh | sh
```

- **macOS**: Installs and launches `MCP Gateway.app`, and adds `mgw` to `~/.local/bin`.
- **Linux**: Installs the headless server, hooks, and CLI (`mgw`). Pass `--service` to register a systemd user service listening on `127.0.0.1:8788` in local loopback guardrail mode:

```sh
curl -fsSL https://github.com/DengNaichen/mcp-gateway/releases/latest/download/install.sh | sh -s -- --service
```

Uninstall on either platform with `--uninstall` (database and configuration are preserved by default):

```sh
curl -fsSL https://github.com/DengNaichen/mcp-gateway/releases/latest/download/install.sh | sh -s -- --uninstall
```

## Run from Source

Building the backend from source requires Go 1.27.4 or later. Building or running the Svelte desktop app and running `scripts/*.mjs` require Node.js 22.12+. If network access is restricted, set `GOPROXY=https://goproxy.cn,direct`.

```sh
make setup          # Download Go dependencies
make dev            # Launch the Dev native desktop app (embedded gateway, default 127.0.0.1:8789)
./start.sh          # Start the headless Dev gateway (override port with -addr)
make build          # Build bin/dev/{gateway,mgw-dev,gateway-sshlogs,gateway-hook}
go test ./...       # Run unit tests
```

Local source runs and daily builds use the Dev channel (`127.0.0.1:8789`), while official releases use the Stable channel (`127.0.0.1:8788`). Their app identifiers, data directories, and client config keys are completely isolated so both can be installed and run side by side—see [System Architecture](docs/design/architecture.md).

### Embed the gateway or run a headless data plane

The SDK requires Go 1.27.4 or later and uses the gateway module's versions. Set `GATEWAY_REV` to the release tag or commit you intend to embed, then run:

```sh
go get "github.com/DengNaichen/mcp-gateway/core@${GATEWAY_REV}"
```

Pass verified identities, immutable snapshots, per-service credentials, a synchronous audit sink and a host-owned tracer to `core.New`. Supply a shared approval backend for tools that require review. Mount `mcpserver.Handler` behind authentication, or call `mcpserver.RegisterTools` on your own MCP server and serve it with `mcpserver.HTTPHandler`. The latter lets gateway tools share an endpoint with your resources and prompts. [Runnable example](core/mcpserver/example_test.go) · [HTTP and approval integration tests](core/mcpserver/runtime_test.go)

For a single principal and a static catalog, `go run ./cmd/gateway-core -listen 127.0.0.1:8080 < snapshot.json` serves the same tools. Set `GATEWAY_CORE_TOKEN` for bearer authentication. The snapshot format and trust boundaries are described in the [architecture guide](docs/design/architecture.md).

## Connect Local Agents

The gateway's MCP Streamable HTTP endpoint is `http://127.0.0.1:8789/mcp` (`8788` for Stable releases). Management APIs live under `/api/*`, and the root path `/` returns a 404 JSON pointing to `/mcp` and `/api/health`.

```json
{
  "mcpServers": {
    "mcp-gateway-dev": {
      "type": "http",
      "url": "http://127.0.0.1:8789/mcp"
    }
  }
}
```

The gateway exposes two fixed MCP meta-tools without relying on dynamic per-client tool list injection:

- `discover_tools({intent, context?, services?})`: Searches the most relevant tool definitions (with full `input_schema`) within the current identity and repository authorization scope.
- `invoke_tool({tool_id, arguments, approval_id?})`: Re-validates toggles, permissions, policies, and JSON Schema before executing the upstream call.

Use the desktop app's **Clients** page or `mgw plugin` to install official plugins (configuring both the MCP endpoint and `gateway-hook` repository signing) for Codex CLI, Claude Code, Cursor, OpenCode v2, Pi, and Antigravity (the **Clients** page also guides manual setup for Gemini for Mac via `mgw mcp-stdio`):

```sh
mgw plugin install -client claude
mgw plugin status
```

For client config details, CLI subcommands, `mgw config`, and Decisions model profiles, see [Clients, CLI & Config TUI Guide](docs/guides/clients-and-cli.md).

## Console Overview

The desktop app (`cmd/gateway-desktop`, Svelte frontend hosted in a MyGo WebView) organizes the sidebar into three groups:

**Workspace**

- **Overview**: Onboarding wizard, 12-hour request activity trend, and recent MCP request status.
- **Services**: Manage MCP stdio / Streamable HTTP (including browser OAuth), HTTP / OpenAPI, and controlled CLI upstreams, with a built-in MCP Marketplace tab, global tool search (`⌘K`), tool inspection, Keychain/DPAPI credential setup, and Skill allowlists.
- **Repos**: Manage repository anchors, repository authorization matrices, static policy rules (`deny` / `approve`), and the `enforce` isolation toggle.
- **Clients**: Install, update, and uninstall official plugins and user-level MCP configurations for the 6 plugin-managed clients, guide manual Gemini for Mac setup, and check `mgw` CLI status.

**Observability & Debugging**

- **Traces**: Per-task waterfall view of tool discovery, schema lookup, and upstream calls, with history pagination and OTLP export support.
- **Logs**: Pinned pending approval requests and request audit logs filterable by protocol, decision, repository, and service.
- **Playground**: Test routing results with natural-language intents (optionally simulating a repository scope) and run trial tool calls.

**Settings** (sidebar footer, `⌘,`)

- **Settings**: Routing model profiles (switch, edit, test, credential status), theme, language, open at login, local gateway addresses, version, and update checks.

In headless or SSH environments, run `mgw config` to configure `Services`, `Repos`, and `Models` interactively in the terminal.

## Documentation

### Guides (`docs/guides/`)

- [Clients, CLI & TUI](docs/guides/clients-and-cli.md): Plugins for 6 clients, MCP setup, `mgw`, TUI, and Decisions model profiles.
- [Upstream Services](docs/guides/upstreams.md): MCP stdio / OAuth, native OpenAPI mapping, controlled `gh` CLI, `gateway-sshlogs`, and the MCP Marketplace.
- [Repository Scopes & Guardrails](docs/guides/scopes-and-guardrails.md): Repository bindings, `gateway-hook`, static policies, approval queues, Skill allowlists, and Keychain credential redaction.
- [Maintenance & Pi Sandbox](docs/guides/maintenance.md): Deterministic OpenAPI / MCP sync, webhooks, Pi + Docker coding sandbox, independent acceptance, and rollback.

### Design & Contracts (`docs/design/`, `docs/api/`)

- [System Architecture](docs/design/architecture.md): Three-layer plane, package dependency DAG, lock ordering, SQLite storage, and Dev / Stable channel isolation.
- [Call Flow & Tracing Boundaries](docs/design/call-flow-and-tracing.md): End-to-end sequence, dual MCP meta-tool input/output boundaries, and OTel / tooltrace spans.
- [Routing Strategy](docs/design/routing.md): Default local BM25F discovery and three-step Decisions routing strategy.
- [Security Model](docs/design/security-model.md): Local loopback, `scope.key`, trust boundaries for policies / Skills / controlled CLI, and redaction invariants.
- [Control Plane HTTP API](docs/api/README.md): REST endpoint documentation and contract-tested [OpenAPI 3.1 spec](docs/api/openapi.json).

## Contributing & Security

- [Contributing Guide](CONTRIBUTING.md): local setup, architecture boundaries, pre-PR checks, and commit conventions.
- [Security Policy](SECURITY.md): how to privately report security vulnerabilities.
- [Code of Conduct](CODE_OF_CONDUCT.md) · [License (GPL-3.0)](LICENSE)
