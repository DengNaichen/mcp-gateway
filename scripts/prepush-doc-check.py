#!/usr/bin/env python3
"""Git pre-push hook & coding-agent gate for documentation drift.

Inspects files changed relative to the base ref (default: origin/main..HEAD).
When changes touch high-signal contract/architecture/entrypoint paths without
touching their corresponding docs, exits non-zero with structured instructions
for the active coding agent to review the docs and either update them or pass
an explicit HEAD-bound no-op reason:

    DOCS_NOOP="<head-short-sha>: <brief reason>" git push
"""

from __future__ import annotations

import argparse
import os
import re
import subprocess
import sys
from dataclasses import dataclass


@dataclass(frozen=True)
class DocRule:
    prefixes: tuple[str, ...]
    docs: tuple[str, ...]


# High-signal code -> doc mappings. Keep this focused on boundaries where code
# alone does not express intent, invariants, or user-facing entrypoints.
DOC_RULES: tuple[DocRule, ...] = (
    DocRule(
        prefixes=("cmd/mgw/",),
        docs=("docs/guides/clients-and-cli.md",),
    ),
    DocRule(
        prefixes=(
            "cmd/gateway-desktop/frontend/src/lib/shell/",
            "cmd/gateway-desktop/frontend/src/pages/",
        ),
        docs=("README.md", "README.zh-CN.md"),
    ),
    DocRule(
        prefixes=(
            "core/",
            "internal/store/database.go",
            "scripts/check-foundation.py",
        ),
        docs=("docs/design/architecture.md",),
    ),
    DocRule(
        prefixes=("core/routing/", "internal/model/"),
        docs=("docs/design/routing.md",),
    ),
    DocRule(
        prefixes=(
            "core/mcpserver/",
            "core/tooltrace/",
            "internal/antigravitytrace/",
        ),
        docs=("docs/design/call-flow-and-tracing.md",),
    ),
    DocRule(
        prefixes=(
            "core/policy/",
            "internal/scope/",
            "internal/secrets/",
            "internal/governance/",
            "internal/cliexec/",
        ),
        docs=(
            "docs/design/security-model.md",
            "docs/guides/scopes-and-guardrails.md",
        ),
    ),
    DocRule(
        prefixes=(
            "internal/upstream/",
            "internal/market/",
            "internal/openapi/",
        ),
        docs=("docs/guides/upstreams.md",),
    ),
    DocRule(
        prefixes=("internal/maintenance/",),
        docs=("docs/guides/maintenance.md",),
    ),
    DocRule(
        prefixes=("docs/api/openapi.json",),
        docs=("docs/api/README.md",),
    ),
    DocRule(
        prefixes=("plugins/antigravity/",),
        docs=("plugins/antigravity/README.md",),
    ),
    DocRule(
        prefixes=("plugins/mcp-gateway/",),
        docs=("plugins/mcp-gateway/README.md",),
    ),
    DocRule(
        prefixes=("plugins/opencode/",),
        docs=("plugins/opencode/README.md",),
    ),
    DocRule(
        prefixes=("plugins/pi/",),
        docs=("plugins/pi/README.md",),
    ),
    DocRule(
        prefixes=("internal/clientplugin/",),
        docs=("plugins/mcp-gateway/README.md", "docs/guides/clients-and-cli.md"),
    ),
    DocRule(
        prefixes=(
            ".github/workflows/release.yml",
            ".github/workflows/plugin-release.yml",
        ),
        docs=(".agents/skills/release/SKILL.md",),
    ),
)

PLACEHOLDER_REASONS: frozenset[str] = frozenset(
    {"", "n/a", "na", "none", "noop", "no-op", "skip", "todo", "ok", "checked"}
)


def _matches_prefix(path: str, prefix: str) -> bool:
    if prefix.endswith("/"):
        return path.startswith(prefix)
    return path == prefix


def find_docs_to_review(
    changed_files: list[str],
    rules: tuple[DocRule, ...] = DOC_RULES,
) -> list[tuple[list[str], list[str]]]:
    """Return [(triggering_files, untouched_docs)] for rules needing review.

    If any doc listed in a rule was already modified in changed_files, that
    rule is considered addressed.
    """
    changed_set = set(changed_files)
    findings: list[tuple[list[str], list[str]]] = []

    for rule in rules:
        # Exclude the target docs themselves from triggering their own rule.
        doc_set = set(rule.docs)
        triggers = sorted(
            f
            for f in changed_files
            if f not in doc_set
            and any(_matches_prefix(f, p) for p in rule.prefixes)
        )
        if not triggers:
            continue
        if any(doc in changed_set for doc in rule.docs):
            continue
        findings.append((triggers, list(rule.docs)))

    return findings


def validate_noop(noop_value: str, head_sha: str) -> tuple[bool, str]:
    """Validate DOCS_NOOP='<head-short-sha>: <reason>'."""
    raw = noop_value.strip()
    if not raw:
        return False, ""

    match = re.match(r"^([0-9a-fA-F]{7,40})\s*:\s*(.+)$", raw)
    if not match:
        return (
            False,
            "DOCS_NOOP must have format '<head-short-sha>: <brief reason>'.",
        )

    sha_prefix, reason = match.group(1).lower(), match.group(2).strip()
    if not head_sha.lower().startswith(sha_prefix):
        return (
            False,
            f"DOCS_NOOP commit '{sha_prefix}' does not match current HEAD '{head_sha[:7]}'.",
        )

    if len(reason) < 6 or reason.lower() in PLACEHOLDER_REASONS:
        return (
            False,
            "DOCS_NOOP reason must briefly explain why no doc update is needed.",
        )

    return True, reason


def format_message(
    findings: list[tuple[list[str], list[str]]],
    head_short: str,
    noop_error: str = "",
) -> str:
    lines = [
        "[pre-push doc-check] Branch changes touch documented boundaries without updating their docs.",
        "",
    ]
    if noop_error:
        lines.append(f"Invalid DOCS_NOOP: {noop_error}")
        lines.append("")

    lines.append("Changed files -> docs to review:")
    for triggers, docs in findings:
        shown = triggers[:4]
        suffix = f" (+{len(triggers) - 4} more)" if len(triggers) > 4 else ""
        lines.append(f"  - {', '.join(shown)}{suffix} -> {', '.join(docs)}")

    lines.extend(
        [
            "",
            "Action required (coding agent gate):",
            "1. Read the listed doc(s) and check whether intent, contracts, or user-visible behavior changed.",
            "   Only update what code alone cannot express (intent, invariants, user entrypoints).",
            "2. If a doc needs an update: edit it, commit the change, and re-run `git push`.",
            "3. If no doc update is needed (no-op): re-run `git push` with a HEAD-bound reason:",
            f'     DOCS_NOOP="{head_short}: <brief reason>" git push',
        ]
    )
    return "\n".join(lines) + "\n"


def _git(*args: str) -> str:
    return subprocess.check_output(
        ["git", *args], text=True, stderr=subprocess.DEVNULL
    ).strip()


def _resolve_base(base: str) -> str | None:
    candidates = [base] if base else ["origin/main", "main"]
    for ref in candidates:
        try:
            return _git("merge-base", ref, "HEAD")
        except subprocess.CalledProcessError:
            continue
    return None


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--base",
        default="",
        help="Base git ref to diff against HEAD (defaults to origin/main, then main).",
    )
    args = parser.parse_args(argv)

    try:
        head_sha = _git("rev-parse", "HEAD")
    except subprocess.CalledProcessError:
        return 0

    base_sha = _resolve_base(args.base)
    if not base_sha or base_sha == head_sha:
        return 0

    try:
        diff_out = _git("diff", "--name-only", f"{base_sha}..HEAD")
    except subprocess.CalledProcessError:
        return 0

    changed_files = [line for line in diff_out.splitlines() if line]
    findings = find_docs_to_review(changed_files)
    if not findings:
        return 0

    noop_raw = os.environ.get("DOCS_NOOP", "")
    noop_ok, noop_detail = validate_noop(noop_raw, head_sha)
    if noop_ok:
        sys.stderr.write(
            f"[pre-push doc-check] No-op acknowledged for {head_sha[:7]}: {noop_detail}\n"
        )
        return 0

    sys.stderr.write(
        format_message(
            findings,
            head_short=head_sha[:7],
            noop_error=noop_detail if noop_raw.strip() else "",
        )
    )
    return 1


if __name__ == "__main__":
    raise SystemExit(main())
