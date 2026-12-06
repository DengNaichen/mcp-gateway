# Security Policy

## Reporting a Vulnerability

**Please do not report security vulnerabilities through public GitHub issues or pull requests.**

Report vulnerabilities privately using [GitHub Private Vulnerability Reporting](https://github.com/DengNaichen/mcp-gateway/security/advisories/new).

Please include as much of the following as possible:

- Affected version, channel (`Stable` or `Dev`), and operating system.
- The component or boundary affected (for example: credential storage/redaction, `gateway-hook` / `scope.key` repository isolation, static policies or approval enforcement, controlled CLI execution, Pi sandbox, OAuth flow, or local loopback `/api/*` and `/mcp` endpoints).
- Clear steps to reproduce or a minimal proof of concept.
- Potential impact and any suggested mitigation.

## Response Process

We will acknowledge receipt of your report, investigate and validate the issue, and coordinate a fix and disclosure timeline with you before publishing an advisory.

## Supported Versions

Security fixes are applied to `main` and released as new versions on the **Stable** channel. Please upgrade to the latest release before reporting an issue if possible.

| Version | Supported |
| --- | --- |
| Latest release (`main`) | Yes |
| Older releases | No |

## Security Architecture

For details on MCP Gateway's trust boundaries, credential redaction invariants, and repository isolation guarantees, see [docs/design/security-model.md](docs/design/security-model.md).
