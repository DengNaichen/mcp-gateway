#!/usr/bin/env python3
"""Select CI jobs and Go tests from the changes in a GitHub Actions run."""

import argparse
from fnmatch import fnmatchcase
import json
import os
from pathlib import Path
import re
import subprocess
import sys


DOCS = (
    "AGENTS.md", "README.md", "README.zh-CN.md", "CONTRIBUTING.md", "SECURITY.md", "CODE_OF_CONDUCT.md",
    ".github/PULL_REQUEST_TEMPLATE.md", ".github/ISSUE_TEMPLATE/*",
    "docs/*.md", "evals/*.md",
    ".agents/skills/*.md", "LICENSE", ".gitignore", ".env.example", ".env.tpl", ".env.release.tpl",
    "cmd/gateway-desktop/assets/README.md", "cmd/gateway-desktop/frontend/src/assets/clients/README.md",
    "landing/README.md", "scripts/check-doc-links.py",
)
TOOLING = (
    "scripts/build-channel.mjs", "scripts/release-policy*.mjs", "scripts/release-collect*.mjs", "mygo.config.ts",
    "scripts/install-windows.nsh", "scripts/verify-*-package*", "scripts/verify-cross-packages.py",
    ".agents/skills/*/scripts/*", "package.json", "Makefile", "start.sh", "scripts/precommit-go",
    "scripts/generate-*.cjs", "scripts/measure-tool-context.py", "evals/*.json", "examples/*",
    ".agents/plugins/marketplace.json", ".claude-plugin/marketplace.json", ".cursor-plugin/marketplace.json",
)
CONTRACT_TEST_PACKAGES = {
    "internal/buildinfo/profiles.json": ("internal/buildinfo", "internal/api", "internal/clientplugin", "cmd/mgw"),
    "scripts/check-sdk-consumer.sh": ("core/mcpserver",),
    "docs/api/openapi.json": ("internal/api", "internal/apiclient"),
    "plugins/contract/*.json": ("cmd/mgw", "internal/api", "internal/clientplugin"),
}


def comparison_base(base, event):
    if event == "pull_request":
        parents = subprocess.check_output(["git", "rev-list", "--parents", "-n", "1", "HEAD"], text=True).split()
        if len(parents) == 3:
            return parents[1]
    return base


def changed_paths(base):
    if not re.fullmatch(r"[0-9a-f]{40}|[0-9a-f]{64}", base):
        return []
    exists = subprocess.run(["git", "cat-file", "-e", f"{base}^{{commit}}"], stderr=subprocess.DEVNULL)
    if exists.returncode:
        return []
    diff = subprocess.check_output(["git", "diff", "--name-only", "--no-renames", "-z", base, "HEAD", "--"])
    return [os.fsdecode(path) for path in diff.split(b"\0") if path]


# Sources the prototypes derive generated files and copy from (see prototypes/README.md).
PROTOTYPE_SOURCES = ("docs/api/openapi.json", "internal/sailpalette/", "internal/i18n/locales/")


def classify(paths, event):
    extended = event in {"schedule", "workflow_dispatch"}
    checks = dict.fromkeys(("landing", "installer", "tooling", "prototypes", "workflows", "tools"), False)
    checks.update(go="none", extended=extended)
    go_paths = []
    landing_check = event != "push"  # Pushes to main build and deploy in landing.yml.
    if extended or not paths:
        checks.update(dict.fromkeys(checks, True), go="full", extended=extended, landing=landing_check)
        return checks, go_paths

    for path in paths:
        if any(fnmatchcase(path, pattern) for pattern in DOCS):
            continue
        if path.startswith(PROTOTYPE_SOURCES + ("cmd/gateway-desktop/frontend/",)):
            # The prototypes generate tokens, API types and copy from these; they also keep their own lanes.
            checks["prototypes"] = True
        if path in (".github/workflows/ci.yml", "scripts/ci-scope.py", "scripts/test-ci-scope.py"):
            checks.update(dict.fromkeys(checks, True), go="full", extended=extended, landing=landing_check)
        elif path.startswith(".github/workflows/") or path == ".github/dependabot.yml":
            checks["workflows"] = True
            if path == ".github/workflows/landing.yml":
                checks["landing"] = landing_check
        elif path.startswith("landing/"):
            checks["landing"] = landing_check
        elif path.startswith(("ui/", "prototypes/", ".agents/skills/prototype/scripts/")):
            checks["prototypes"] = True
        elif path.startswith("tools/") or path == "lefthook.yml":
            checks["tools"] = True
        elif path in ("scripts/install.sh", "scripts/install.test.mjs"):
            checks["installer"] = True
        elif any(fnmatchcase(path, pattern) for pattern in TOOLING):
            checks["tooling"] = True
        elif path.endswith(".go") or any(fnmatchcase(path, pattern) for pattern in CONTRACT_TEST_PACKAGES):
            go_paths.append(path)
        else:
            # Dependencies, mixed-language app data, and new paths use the full default-channel suite.
            checks["go"] = "full"
    if checks["go"] == "none" and go_paths:
        checks["go"] = "changed"
    return checks, go_paths


def list_packages():
    output = subprocess.check_output(
        ["go", "list", "-json=Dir,ImportPath,Deps,TestImports,XTestImports", "./..."],
        text=True,
    )
    decoder = json.JSONDecoder()
    packages = []
    while output := output.lstrip():
        package, end = decoder.raw_decode(output)
        packages.append(package)
        output = output[end:]
    return packages


def affected_packages(paths, packages, root):
    by_dir = {
        Path(package["Dir"]).relative_to(root).as_posix(): package["ImportPath"]
        for package in packages
    }
    sources = set()
    changed = set()
    for path in paths:
        if path.endswith(".go"):
            package = by_dir.get(Path(path).parent.as_posix())
            changed.add(package)
            if not path.endswith("_test.go"):
                sources.add(package)
        else:
            for pattern, directories in CONTRACT_TEST_PACKAGES.items():
                if fnmatchcase(path, pattern):
                    changed.update(by_dir.get(directory) for directory in directories)
    if not changed or None in changed:
        return ["./..."]

    affected = sources | {
        package["ImportPath"]
        for package in packages
        if sources.intersection(package.get("Deps", ()))
    }
    if "github.com/DengNaichen/mcp-gateway/cmd/gateway-hook" in affected:
        # These tests build the Hook through a subprocess, outside the import graph.
        changed.update(("github.com/DengNaichen/mcp-gateway/internal/api", "github.com/DengNaichen/mcp-gateway/internal/clientplugin"))
    for package in packages:
        test_imports = package.get("TestImports", []) + package.get("XTestImports", [])
        if affected.intersection(test_imports):
            changed.add(package["ImportPath"])
    return sorted(changed | affected)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=("classify", "go-test"))
    parser.add_argument("--list", action="store_true", help="print packages without running tests")
    args = parser.parse_args()
    event = os.environ["GITHUB_EVENT_NAME"]
    paths = []
    if event in {"pull_request", "push"} and (args.command == "classify" or os.environ.get("GO_SCOPE") == "changed"):
        paths = changed_paths(comparison_base(os.environ.get("BASE_SHA", ""), event))
    checks, go_paths = classify(paths, event)
    if args.command == "classify":
        for name, value in checks.items():
            print(f"{name}={str(value).lower()}")
        return

    os.environ["CGO_ENABLED"] = "0"
    packages = ["./..."]
    if checks["go"] == "changed":
        packages = affected_packages(go_paths, list_packages(), Path.cwd())
    print("Go test packages: " + " ".join(packages), flush=True)
    if not args.list:
        sys.exit(subprocess.run(["go", "test", *packages]).returncode)


if __name__ == "__main__":
    main()
