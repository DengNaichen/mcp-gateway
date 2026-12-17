#!/usr/bin/env python3
"""Verify foundation, policy, governance, routing, upstream and maintenance package boundaries using Go's actual dependency graph."""
import json
from pathlib import Path
import re
import subprocess

root = Path(__file__).resolve().parents[1]
catalog_deps = {"github.com/DengNaichen/mcp-gateway/core/catalog", "github.com/DengNaichen/mcp-gateway/core/registry", "github.com/DengNaichen/mcp-gateway/core/routing"}
output = subprocess.check_output(
    ["go", "list", "-json", "./core/...", "./internal/catalog", "./internal/argbind", "./internal/httpfault", "./internal/remote", "./internal/store", "./internal/secrets", "./internal/activity", "./internal/model", "./internal/scope", "./internal/governance", "./internal/cliexec", "./internal/tracetask", "./internal/antigravitytrace", "./internal/upstream", "./internal/maintenance", "./internal/maintenance/sandbox", "./internal/access", "./internal/market", "./internal/demo", "./internal/procutil", "./internal/input", "./internal/jsonutil", "./internal/mcputil", "./internal/contractmock", "./internal/retry", "./internal/apitypes", "./internal/apiclient", "./internal/buildinfo", "./internal/i18n", "./internal/workspace", "./internal/clientconfig", "./internal/clientplugin", "./internal/clientplugin/github", "./internal/uitext", "./internal/sailpalette", "./internal/pluginapitest"],
    cwd=root, text=True,
)
allowed = {
    "github.com/DengNaichen/mcp-gateway/core/registry": set(),
    "github.com/DengNaichen/mcp-gateway/core/catalog": catalog_deps - {"github.com/DengNaichen/mcp-gateway/core/catalog"},
    "github.com/DengNaichen/mcp-gateway/internal/store": {"github.com/DengNaichen/mcp-gateway/core/registry"},
    "github.com/DengNaichen/mcp-gateway/core/policy": set(),
    "github.com/DengNaichen/mcp-gateway/internal/governance": {
        "github.com/DengNaichen/mcp-gateway/core/approval", "github.com/DengNaichen/mcp-gateway/core/request", "github.com/DengNaichen/mcp-gateway/core/fault", "github.com/DengNaichen/mcp-gateway/core/policy",
        "github.com/DengNaichen/mcp-gateway/core/registry", "github.com/DengNaichen/mcp-gateway/internal/argbind", "github.com/DengNaichen/mcp-gateway/internal/store",
    },
    "github.com/DengNaichen/mcp-gateway/internal/cliexec": {"github.com/DengNaichen/mcp-gateway/core/registry", "github.com/DengNaichen/mcp-gateway/internal/procutil", "github.com/DengNaichen/mcp-gateway/core/fault", "github.com/DengNaichen/mcp-gateway/internal/input"},
    "github.com/DengNaichen/mcp-gateway/core/routing": {"github.com/DengNaichen/mcp-gateway/core/registry"},
    "github.com/DengNaichen/mcp-gateway/core/tooltrace": set(),
    "github.com/DengNaichen/mcp-gateway/internal/tracetask": set(),
    "github.com/DengNaichen/mcp-gateway/internal/antigravitytrace": {"github.com/DengNaichen/mcp-gateway/internal/argbind", "github.com/DengNaichen/mcp-gateway/core/tooltrace", "github.com/DengNaichen/mcp-gateway/internal/workspace", "github.com/DengNaichen/mcp-gateway/internal/buildinfo"},
    "github.com/DengNaichen/mcp-gateway/internal/upstream": catalog_deps | {"github.com/DengNaichen/mcp-gateway/core/ingest", "github.com/DengNaichen/mcp-gateway/internal/catalog", "github.com/DengNaichen/mcp-gateway/internal/remote", "github.com/DengNaichen/mcp-gateway/internal/procutil", "github.com/DengNaichen/mcp-gateway/core/fault", "github.com/DengNaichen/mcp-gateway/internal/input", "github.com/DengNaichen/mcp-gateway/internal/jsonutil", "github.com/DengNaichen/mcp-gateway/internal/sailpalette", "github.com/DengNaichen/mcp-gateway/internal/retry"},
}
remote_deps = {"github.com/DengNaichen/mcp-gateway/internal/retry", "github.com/DengNaichen/mcp-gateway/core/registry", "github.com/DengNaichen/mcp-gateway/core/fault", "github.com/DengNaichen/mcp-gateway/internal/input"}
runtime_deps = remote_deps | catalog_deps | {"github.com/DengNaichen/mcp-gateway/core/approval", "github.com/DengNaichen/mcp-gateway/core/policy", "github.com/DengNaichen/mcp-gateway/core/request",
                                           "github.com/DengNaichen/mcp-gateway/core/tooltrace", "github.com/DengNaichen/mcp-gateway/internal/argbind", "github.com/DengNaichen/mcp-gateway/internal/remote"}
allowed.update({
    "github.com/DengNaichen/mcp-gateway/core/ingest": {"github.com/DengNaichen/mcp-gateway/core/fault", "github.com/DengNaichen/mcp-gateway/core/registry", "github.com/DengNaichen/mcp-gateway/internal/input"},
    "github.com/DengNaichen/mcp-gateway/core": runtime_deps,
    "github.com/DengNaichen/mcp-gateway/core/mcpserver": runtime_deps | {"github.com/DengNaichen/mcp-gateway/internal/httpfault", "github.com/DengNaichen/mcp-gateway/core", "github.com/DengNaichen/mcp-gateway/internal/mcputil"},
    "github.com/DengNaichen/mcp-gateway/core/approval": {"github.com/DengNaichen/mcp-gateway/core/registry", "github.com/DengNaichen/mcp-gateway/internal/argbind"},
    "github.com/DengNaichen/mcp-gateway/core/request": set(),
    "github.com/DengNaichen/mcp-gateway/internal/catalog": catalog_deps,
    "github.com/DengNaichen/mcp-gateway/internal/argbind": set(),
    "github.com/DengNaichen/mcp-gateway/internal/httpfault": {"github.com/DengNaichen/mcp-gateway/core/fault"},
    "github.com/DengNaichen/mcp-gateway/internal/remote": remote_deps,
})
allowed.update({
    "github.com/DengNaichen/mcp-gateway/internal/secrets": set(),
    "github.com/DengNaichen/mcp-gateway/internal/activity": {"github.com/DengNaichen/mcp-gateway/core/request", "github.com/DengNaichen/mcp-gateway/internal/store", "github.com/DengNaichen/mcp-gateway/core/registry"},
    "github.com/DengNaichen/mcp-gateway/core/openapi": {"github.com/DengNaichen/mcp-gateway/core/registry"},
})
allowed.update({
    "github.com/DengNaichen/mcp-gateway/core/modelclient":{"github.com/DengNaichen/mcp-gateway/core/routing","github.com/DengNaichen/mcp-gateway/core/registry","github.com/DengNaichen/mcp-gateway/internal/retry"},
    "github.com/DengNaichen/mcp-gateway/internal/model": {"github.com/DengNaichen/mcp-gateway/core/modelclient","github.com/DengNaichen/mcp-gateway/core/routing","github.com/DengNaichen/mcp-gateway/core/registry", "github.com/DengNaichen/mcp-gateway/internal/store", "github.com/DengNaichen/mcp-gateway/internal/secrets", "github.com/DengNaichen/mcp-gateway/internal/retry"},
    "github.com/DengNaichen/mcp-gateway/internal/scope": {"github.com/DengNaichen/mcp-gateway/core/request", "github.com/DengNaichen/mcp-gateway/internal/argbind", "github.com/DengNaichen/mcp-gateway/core/registry", "github.com/DengNaichen/mcp-gateway/internal/store", "github.com/DengNaichen/mcp-gateway/internal/workspace", "github.com/DengNaichen/mcp-gateway/internal/buildinfo"},
})
allowed.update({
    "github.com/DengNaichen/mcp-gateway/internal/maintenance": {
        "github.com/DengNaichen/mcp-gateway/internal/maintenance/sandbox", "github.com/DengNaichen/mcp-gateway/core/registry",
        "github.com/DengNaichen/mcp-gateway/internal/store", "github.com/DengNaichen/mcp-gateway/internal/procutil", "github.com/DengNaichen/mcp-gateway/internal/input", "github.com/DengNaichen/mcp-gateway/internal/jsonutil", "github.com/DengNaichen/mcp-gateway/internal/mcputil", "github.com/DengNaichen/mcp-gateway/internal/contractmock", "github.com/DengNaichen/mcp-gateway/internal/secrets",
    },
    "github.com/DengNaichen/mcp-gateway/internal/maintenance/sandbox": {"github.com/DengNaichen/mcp-gateway/core/registry", "github.com/DengNaichen/mcp-gateway/internal/procutil", "github.com/DengNaichen/mcp-gateway/internal/input", "github.com/DengNaichen/mcp-gateway/internal/secrets"},
})
allowed.update({
    "github.com/DengNaichen/mcp-gateway/internal/access": {"github.com/DengNaichen/mcp-gateway/core/registry", "github.com/DengNaichen/mcp-gateway/internal/input", "github.com/DengNaichen/mcp-gateway/core/fault", "github.com/DengNaichen/mcp-gateway/internal/secrets"},
    "github.com/DengNaichen/mcp-gateway/internal/market": catalog_deps | {"github.com/DengNaichen/mcp-gateway/internal/catalog", "github.com/DengNaichen/mcp-gateway/internal/input", "github.com/DengNaichen/mcp-gateway/core/fault", "github.com/DengNaichen/mcp-gateway/internal/i18n"},
    "github.com/DengNaichen/mcp-gateway/internal/demo": {"github.com/DengNaichen/mcp-gateway/core/registry"},
    "github.com/DengNaichen/mcp-gateway/internal/procutil": set(),
    "github.com/DengNaichen/mcp-gateway/internal/input": set(),
    "github.com/DengNaichen/mcp-gateway/internal/jsonutil": set(),
    "github.com/DengNaichen/mcp-gateway/internal/mcputil": set(),
    "github.com/DengNaichen/mcp-gateway/internal/contractmock": {"github.com/DengNaichen/mcp-gateway/internal/input", "github.com/DengNaichen/mcp-gateway/internal/mcputil"},
    "github.com/DengNaichen/mcp-gateway/core/fault": set(),
    "github.com/DengNaichen/mcp-gateway/internal/retry": set(),
    "github.com/DengNaichen/mcp-gateway/internal/apitypes": set(),
    "github.com/DengNaichen/mcp-gateway/internal/apiclient": {"github.com/DengNaichen/mcp-gateway/internal/apitypes"},
    "github.com/DengNaichen/mcp-gateway/internal/buildinfo": set(),
    "github.com/DengNaichen/mcp-gateway/internal/i18n": set(),
    "github.com/DengNaichen/mcp-gateway/internal/workspace": {"github.com/DengNaichen/mcp-gateway/internal/argbind", "github.com/DengNaichen/mcp-gateway/internal/buildinfo"},
    "github.com/DengNaichen/mcp-gateway/internal/clientconfig": {"github.com/DengNaichen/mcp-gateway/internal/buildinfo", "github.com/DengNaichen/mcp-gateway/internal/i18n", "github.com/DengNaichen/mcp-gateway/internal/workspace", "github.com/DengNaichen/mcp-gateway/internal/argbind"},
    "github.com/DengNaichen/mcp-gateway/internal/clientplugin": {"github.com/DengNaichen/mcp-gateway/internal/argbind", "github.com/DengNaichen/mcp-gateway/internal/procutil", "github.com/DengNaichen/mcp-gateway/internal/buildinfo", "github.com/DengNaichen/mcp-gateway/internal/clientconfig", "github.com/DengNaichen/mcp-gateway/internal/i18n", "github.com/DengNaichen/mcp-gateway/internal/workspace", "github.com/DengNaichen/mcp-gateway/internal/clientplugin/github", "github.com/DengNaichen/mcp-gateway/plugins"},
    "github.com/DengNaichen/mcp-gateway/internal/clientplugin/github": set(),
    "github.com/DengNaichen/mcp-gateway/internal/uitext": set(),
    "github.com/DengNaichen/mcp-gateway/internal/sailpalette": set(),
    "github.com/DengNaichen/mcp-gateway/internal/pluginapitest": {"github.com/DengNaichen/mcp-gateway/internal/buildinfo"},
})
stdlib = set(subprocess.check_output(["go", "list", "std"], cwd=root, text=True).splitlines())
decoder = json.JSONDecoder()
while output.strip():
    package, end = decoder.raw_decode(output.lstrip())
    output = output.lstrip()[end:]
    internal = {p for p in package.get("Deps", []) if p.startswith("github.com/DengNaichen/mcp-gateway/")}
    unexpected = internal - allowed[package["ImportPath"]]
    assert not unexpected, f'{package["ImportPath"]} depends on {sorted(unexpected)}'
    if package["ImportPath"] in {"github.com/DengNaichen/mcp-gateway/core/routing", "github.com/DengNaichen/mcp-gateway/core/policy"}:
        forbidden = {"database/sql", "net/http", "os", "log/slog", "sync", "sync/atomic"}
        assert not forbidden.intersection(package.get("Imports", [])), f'{package["ImportPath"]} must stay pure'
    if package["ImportPath"] in {"github.com/DengNaichen/mcp-gateway/internal/uitext", "github.com/DengNaichen/mcp-gateway/internal/sailpalette", "github.com/DengNaichen/mcp-gateway/internal/tracetask"}:
        external = set(package.get("Imports", [])) - stdlib
        assert not external, f'{package["ImportPath"]} imports non-standard packages {sorted(external)}'
    if package["ImportPath"] == "github.com/DengNaichen/mcp-gateway/internal/governance":
        assert "net/http" not in package.get("Imports", []), "governance must stay independent of HTTP transport"
    if package["ImportPath"] == "github.com/DengNaichen/mcp-gateway/core/policy":
        external = set(package.get("Imports", [])) - stdlib
        assert not external, f"policy imports non-standard packages {sorted(external)}"
    print(f'{package["ImportPath"]} -> {", ".join(sorted(internal)) or "no internal dependencies"}')

# SQLite ownership stays in store as the remaining domains are extracted.
def domain_dir(name):
    return root / ("core" if name in {"registry", "policy", "routing", "fault", "openapi"} else "internal") / name

for path in sorted(p for name in ("gateway", "secrets", "activity", "openapi", "model", "scope", "policy", "governance", "cliexec", "routing", "upstream", "maintenance", "maintenance/sandbox", "access", "market", "demo", "input", "jsonutil", "mcputil", "procutil", "contractmock", "fault", "apiclient", "buildinfo", "workspace", "clientconfig", "clientplugin", "catalog", "remote")
                   for p in domain_dir(name).glob("*.go")):
    if path.name.endswith("_test.go"):
        continue
    assert not re.search(r'\b(?:SELECT|INSERT INTO|UPDATE|DELETE FROM|CREATE TABLE|ALTER TABLE|PRAGMA)\b', path.read_text()), f"SQL outside store: {path.relative_to(root)}"
print("PASS: foundation/policy/governance/routing/upstream/maintenance dependency direction; SQL stays in store")

# Domain errors carry classifications; only transport adapters choose HTTP status.
for name in ("gateway", "openapi", "model", "scope", "policy", "governance", "cliexec", "routing", "maintenance", "maintenance/sandbox", "access", "market", "demo", "input", "jsonutil", "mcputil", "procutil", "contractmock", "fault", "retry", "buildinfo", "workspace", "clientconfig", "clientplugin"):
    for path in domain_dir(name).glob("*.go"):
        if path.name.endswith("_test.go"):
            continue
        assert not re.search(r'\b(?:appError|problem)\b|http\.Status[A-Z]', path.read_text()), f"transport error in {path.relative_to(root)}"
for path in (root / "internal" / "apiclient").glob("*.go"):
    if path.name.endswith("_test.go"):
        continue
    assert not re.search(r'\b(?:appError|problem)\b', path.read_text()), f"transport error in {path.relative_to(root)}"
print("PASS: policy domain errors contain no HTTP status mapping")

# Provider protocols have one implementation, in core/modelclient. Keep composition and
# policy packages from silently growing a second request builder/parser.
provider_function = re.compile(
    r"^func (?:resolveDecisionProtocol|postDecisions|buildDecisionsCalls|"
    r"(?:openAI|gemini|systemOne)(?:Choice)?Calls?|parse(?:OpenAI|Map)(?:Answers(?:Range)?|Choice))\(",
    re.MULTILINE,
)
for name in ("gateway", "routing", "model"):
    for path in domain_dir(name).glob("*.go"):
        if not path.name.endswith("_test.go"):
            assert not provider_function.search(path.read_text()), f"provider implementation outside core/modelclient: {path.relative_to(root)}"
print("PASS: provider request/parsing implementation stays in core/modelclient")

# Maintenance owns its state and depends on injected capabilities, never Gateway.
for path in sorted((root / "internal/maintenance").rglob("*.go")):
    if path.name.endswith("_test.go"):
        continue
    source = path.read_text()
    assert not re.search(r"\*Gateway\b|\bappError\b|\bproblem\(|\.HandleFunc\(", source), path
print("PASS: maintenance/sandbox contain no Gateway or HTTP handler coupling")

# Exactly one implementation of each process primitive per target platform.
process_definitions = {}
for path in sorted((root / "internal").rglob("*.go")):
    if path.name.endswith("_test.go"):
        continue
    for name in re.findall(r"^func (ProcessEnvironment|ConfigureProcess|processEnvironment|configureProcess)\(", path.read_text(), re.MULTILINE):
        process_definitions.setdefault(name, []).append(path.relative_to(root).as_posix())
assert process_definitions == {
    "ProcessEnvironment": ["internal/procutil/environment.go"],
    "ConfigureProcess": ["internal/procutil/process_other.go", "internal/procutil/process_unix.go"],
}, process_definitions
print("PASS: process environment and platform cancellation implementations stay in procutil")

# mgw (cmd/mgw/**) may import only these first-party packages.
mgw_allowed = {
    "github.com/DengNaichen/mcp-gateway/internal/argbind",
    "github.com/DengNaichen/mcp-gateway/internal/apiclient", "github.com/DengNaichen/mcp-gateway/internal/apitypes", "github.com/DengNaichen/mcp-gateway/internal/buildinfo",
    "github.com/DengNaichen/mcp-gateway/internal/clientconfig", "github.com/DengNaichen/mcp-gateway/internal/clientplugin", "github.com/DengNaichen/mcp-gateway/internal/uitext",
    "github.com/DengNaichen/mcp-gateway/internal/sailpalette", "github.com/DengNaichen/mcp-gateway/internal/tracetask", "github.com/DengNaichen/mcp-gateway/internal/workspace",
    # Test-only plugin contract snapshots; imports only buildinfo.
    "github.com/DengNaichen/mcp-gateway/internal/pluginapitest",
}
# Reached only through clientconfig and clientplugin, which manage local MCP clients.
mgw_transitive = {"github.com/DengNaichen/mcp-gateway/internal/argbind", "github.com/DengNaichen/mcp-gateway/internal/procutil", "github.com/DengNaichen/mcp-gateway/internal/i18n", "github.com/DengNaichen/mcp-gateway/internal/clientplugin/github", "github.com/DengNaichen/mcp-gateway/plugins"}
mgw_seen = False

# Enforce reverse edges across all buildable production packages, including commands.
output = subprocess.check_output(["go", "list", "-json", "./..."], cwd=root, text=True)
while output.strip():
    package, end = decoder.raw_decode(output.lstrip())
    output = output.lstrip()[end:]
    name = package["ImportPath"]
    imports = set(package.get("Imports", []))
    if name == "github.com/DengNaichen/mcp-gateway/core" or name.startswith("github.com/DengNaichen/mcp-gateway/core/") or name == "github.com/DengNaichen/mcp-gateway/cmd/gateway-core":
        deps = set(package.get("Deps", []))
        forbidden = {"database/sql", "github.com/gofrs/flock", "modernc.org/sqlite",
                     "github.com/mattn/go-sqlite3"}
        unexpected = {p for p in deps if p in forbidden or
                      (p.startswith("github.com/DengNaichen/mcp-gateway/") and not p.startswith("github.com/DengNaichen/mcp-gateway/core/") and
                       p not in {"github.com/DengNaichen/mcp-gateway/core", "github.com/DengNaichen/mcp-gateway/internal/httpfault", "github.com/DengNaichen/mcp-gateway/internal/input", "github.com/DengNaichen/mcp-gateway/internal/mcputil",
                                 "github.com/DengNaichen/mcp-gateway/internal/argbind", "github.com/DengNaichen/mcp-gateway/internal/remote", "github.com/DengNaichen/mcp-gateway/internal/retry"})}
        assert not unexpected, f"{name} links a local control-plane dependency: {sorted(unexpected)}"
    if "github.com/DengNaichen/mcp-gateway/internal/api" in imports:
        assert name.startswith("github.com/DengNaichen/mcp-gateway/cmd/"), f"only commands may import api: {name}"
    if "github.com/DengNaichen/mcp-gateway/internal/gateway" in imports:
        assert name == "github.com/DengNaichen/mcp-gateway/internal/api" or name.startswith("github.com/DengNaichen/mcp-gateway/cmd/"), f"gateway imported outside composition boundary: {name}"
    if "github.com/DengNaichen/mcp-gateway/internal/apitypes" in imports:
        assert name in {"github.com/DengNaichen/mcp-gateway/internal/api", "github.com/DengNaichen/mcp-gateway/internal/apiclient"} or name.startswith("github.com/DengNaichen/mcp-gateway/cmd/"), f"only api, apiclient, and commands may import the wire types: {name}"
    if "github.com/DengNaichen/mcp-gateway/internal/apiclient" in imports:
        assert name.startswith("github.com/DengNaichen/mcp-gateway/cmd/"), f"only commands may import apiclient: {name}"
    if "github.com/DengNaichen/mcp-gateway/internal/clientconfig" in imports:
        assert name in {"github.com/DengNaichen/mcp-gateway/internal/clientplugin", "github.com/DengNaichen/mcp-gateway/scripts"} or name.startswith("github.com/DengNaichen/mcp-gateway/cmd/"), f"clientconfig must stay local-only: {name}"
    if "github.com/DengNaichen/mcp-gateway/internal/clientplugin" in imports:
        assert name == "github.com/DengNaichen/mcp-gateway/scripts" or name.startswith("github.com/DengNaichen/mcp-gateway/cmd/"), f"clientplugin must stay local-only: {name}"
    if name == "github.com/DengNaichen/mcp-gateway/internal/maintenance/sandbox":
        assert "github.com/DengNaichen/mcp-gateway/internal/upstream" not in package.get("Deps", []), "sandbox must not depend on upstream"
    if name == "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop" or name.startswith("github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/"):
        assert "github.com/egoist/mygo/ui" not in imports, f"{name} imports the retired Go UI renderer"
        # The desktop UI reaches the backend over the /api HTTP contract only.
        # depguard additionally limits internal/api to server.go (hosting).
        direct = imports | set(package.get("TestImports", [])) | set(package.get("XTestImports", []))
        internal = {p for p in direct if p.startswith(("github.com/DengNaichen/mcp-gateway/internal/", "github.com/DengNaichen/mcp-gateway/core"))}
        desktop_allowed = {
            "github.com/DengNaichen/mcp-gateway/internal/api", "github.com/DengNaichen/mcp-gateway/internal/apiclient", "github.com/DengNaichen/mcp-gateway/internal/apitypes",
            "github.com/DengNaichen/mcp-gateway/internal/buildinfo", "github.com/DengNaichen/mcp-gateway/internal/clientconfig", "github.com/DengNaichen/mcp-gateway/internal/clientplugin",
            "github.com/DengNaichen/mcp-gateway/internal/i18n", "github.com/DengNaichen/mcp-gateway/internal/sailpalette",
            "github.com/DengNaichen/mcp-gateway/internal/telemetry",
        }
        assert internal <= desktop_allowed, f"gateway-desktop imports backend packages {sorted(internal - desktop_allowed)}; use internal/apitypes over HTTP"
    if name == "github.com/DengNaichen/mcp-gateway/cmd/mgw" or name.startswith("github.com/DengNaichen/mcp-gateway/cmd/mgw/"):
        # mgw-http-contract: mgw and its terminal UI are
        # out-of-process HTTP clients. Direct imports (tests included) stay on
        # the allowlist and no backend package is reachable transitively.
        direct = imports | set(package.get("TestImports", [])) | set(package.get("XTestImports", []))
        first_party = {p for p in direct if p.startswith("github.com/DengNaichen/mcp-gateway/") and not p.startswith("github.com/DengNaichen/mcp-gateway/cmd/mgw")}
        unexpected = first_party - mgw_allowed
        assert not unexpected, f"{name} imports {sorted(unexpected)}; mgw reaches the gateway only through internal/apiclient and internal/apitypes"
        reachable = {p for p in package.get("Deps", []) if p.startswith("github.com/DengNaichen/mcp-gateway/") and not p.startswith("github.com/DengNaichen/mcp-gateway/cmd/mgw")}
        unexpected = reachable - mgw_allowed - mgw_transitive
        assert not unexpected, f"{name} depends on {sorted(unexpected)} transitively; mgw must not link backend packages"
        mgw_seen = True
assert mgw_seen, "mgw-http-contract found no mgw package"
print("PASS: cmd -> api -> gateway reverse edges; apitypes stays at the HTTP edge; desktop and mgw use the HTTP contract; sandbox is independent of upstream")
subprocess.run(["go", "run", "scripts/check-api-boundaries.go"], cwd=root, check=True)
for directory in ("core/mcpserver", "internal/api"):
    subprocess.run(["go", "run", "scripts/check-mcp-boundaries.go", "-dir", directory], cwd=root, check=True)
