# Contributing to MCP Gateway

Thank you for your interest in contributing to MCP Gateway. This guide covers local setup, repository conventions, and the checks expected before opening a pull request.

## Prerequisites

- **Go** 1.27.4 or later (see [go.mod](go.mod))
- **Node.js** 22.12 or later (for the Svelte desktop frontend, prototypes, and `scripts/*.mjs`)
- **Python 3** (for repository verification scripts)
- **golangci-lint** `v2.15.0` (matches CI and local git hooks):

```sh
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
```

If network access to the default Go proxy is restricted, set `GOPROXY=https://goproxy.cn,direct`.

## Getting Started

1. Fork the repository and clone your fork.
2. Create a topic branch from `main` using `<type>/<short-name>` (for example `feat/oauth-pkce`, `fix/scope-matching`, `docs/contributing`).
3. Download dependencies and verify your local environment:

```sh
make setup
CGO_ENABLED=0 go test ./...
```

Common local development commands:

```sh
make dev            # Launch the Dev desktop app (embedded gateway on 127.0.0.1:8789)
./start.sh          # Start the headless Dev gateway
make build          # Build bin/dev/{gateway,mgw-dev,gateway-sshlogs,gateway-hook}
```

Local source runs use the **Dev** channel (`127.0.0.1:8789`) and are isolated from official **Stable** releases (`127.0.0.1:8788`).

## Architecture & Contracts

Before making non-trivial changes, review the relevant design documents:

- [System Architecture](docs/design/architecture.md): package dependency DAG, lock ordering, SQLite storage, and Dev/Stable channel isolation.
- [Call Flow & Tracing Boundaries](docs/design/call-flow-and-tracing.md): dual MCP meta-tool (`discover_tools` / `invoke_tool`) input/output contracts and tracing spans.
- [Security Model](docs/design/security-model.md): local loopback, repository scope signing, policy/Skill/CLI trust boundaries, and credential redaction invariants.
- [Control Plane HTTP API](docs/api/README.md) & [OpenAPI 3.1 Spec](docs/api/openapi.json): REST contract shared by the desktop app and `mgw tui`.

### Key Rules

- **Package layering**: `core/*` and `internal/*` dependency rules are enforced by `depguard` in [.golangci.yml](.golangci.yml) and [scripts/check-foundation.py](scripts/check-foundation.py).
- **Control plane boundary**: the desktop app (`cmd/gateway-desktop`) and terminal UI (`cmd/mgw/tui`) talk to the backend exclusively over `/api/*`.
- **Markdown links**: use repository-relative paths for all local Markdown links.

## Checks Before Opening a PR

Run the checks that match your changes:

```sh
# Go formatting, lint, package boundaries, and unit tests
golangci-lint fmt
golangci-lint run
python3 scripts/check-foundation.py
CGO_ENABLED=0 go test -count=1 ./...

# Markdown link check (always run when editing docs)
python3 scripts/check-doc-links.py
```

If you modify `cmd/gateway-desktop/frontend/`, `prototypes/`, `docs/api/openapi.json`, `internal/sailpalette/`, or `internal/i18n/locales/`:

```sh
python3 .agents/skills/prototype/scripts/verify-prototype.py
```

If you modify `landing/`:

```sh
cd landing && node --test functions/*.test.cjs && npm ci && npm run check && npm run build
```

### Optional Git Hooks

The repository ships a [lefthook.yml](lefthook.yml) configuration (fast incremental Go format/lint on `pre-commit` and boundary checks on `pre-push`). You can install it with:

```sh
go tool -modfile=tools/go.mod lefthook install
```

## Commits & Pull Requests

- Target `main`. The repository keeps a linear history (PRs are merged by rebase or squash).
- Use concise commit titles in the format `<type>(<scope>): <summary>` (e.g., `fix(api): validate upstream timeout`).
- Keep commits focused and compilable; avoid `wip` or `fixup` commits in the final branch.
- Fill out the pull request template with a clear summary of **why** the change is needed and the exact verification commands you ran.
- Keep PRs scoped to one logical change. For large design changes or new subsystems, open an issue first to align on approach.

## Reporting Issues & Security Vulnerabilities

- For bugs and feature requests, use the GitHub [issue templates](.github/ISSUE_TEMPLATE/config.yml).
- **Do not** report security vulnerabilities in public issues. Follow [SECURITY.md](SECURITY.md) instead.

## License

By contributing to MCP Gateway, you agree that your contributions will be licensed under the [GNU General Public License v3.0](LICENSE).
