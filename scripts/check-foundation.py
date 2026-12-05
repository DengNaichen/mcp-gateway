#!/usr/bin/env python3
"""Verify foundation, policy, governance, routing, upstream and maintenance package boundaries using Go's actual dependency graph."""
import json
from pathlib import Path
import re
import subprocess

root = Path(__file__).resolve().parents[1]
output = subprocess.check_output(
    ["go", "list", "-json", "./core/...", "./internal/catalog", "./internal/argbind", "./internal/httpfault", "./internal/remote", "./internal/store", "./internal/secrets", "./internal/activity", "./internal/openapi", "./internal/model", "./internal/scope", "./internal/governance", "./internal/cliexec", "./internal/tracetask", "./internal/antigravitytrace", "./internal/upstream", "./internal/maintenance", "./internal/maintenance/sandbox", "./internal/access", "./internal/market", "./internal/demo", "./internal/procutil", "./internal/input", "./internal/jsonutil", "./internal/mcputil", "./internal/contractmock", "./internal/retry", "./internal/apitypes", "./internal/apiclient", "./internal/buildinfo", "./internal/i18n", "./internal/workspace", "./internal/clientconfig", "./internal/clientplugin", "./internal/clientplugin/github", "./internal/uitext", "./internal/sailpalette", "./internal/pluginapitest"],
    cwd=root, text=True,
)
allowed = {
    "gatewaylab/core/registry": set(),
    "gatewaylab/internal/store": {"gatewaylab/core/registry"},
    "gatewaylab/core/policy": set(),
    "gatewaylab/internal/governance": {
        "gatewaylab/core/approval", "gatewaylab/core/request", "gatewaylab/core/fault", "gatewaylab/core/policy",
        "gatewaylab/core/registry", "gatewaylab/internal/argbind", "gatewaylab/internal/store",
    },
    "gatewaylab/internal/cliexec": {"gatewaylab/core/registry", "gatewaylab/internal/procutil", "gatewaylab/core/fault", "gatewaylab/internal/input"},
    "gatewaylab/core/routing": {"gatewaylab/core/registry"},
    "gatewaylab/core/tooltrace": set(),
    "gatewaylab/internal/tracetask": set(),
    "gatewaylab/internal/antigravitytrace": {"gatewaylab/internal/argbind", "gatewaylab/core/tooltrace", "gatewaylab/internal/workspace", "gatewaylab/internal/buildinfo"},
    "gatewaylab/internal/upstream": {"gatewaylab/internal/catalog", "gatewaylab/internal/remote", "gatewaylab/core/registry", "gatewaylab/internal/procutil", "gatewaylab/core/fault", "gatewaylab/internal/input", "gatewaylab/internal/jsonutil", "gatewaylab/internal/sailpalette"},
}
remote_deps = {"gatewaylab/core/registry", "gatewaylab/core/fault", "gatewaylab/internal/input"}
runtime_deps = remote_deps | {"gatewaylab/core/approval", "gatewaylab/core/policy", "gatewaylab/core/request",
                             "gatewaylab/core/routing", "gatewaylab/core/tooltrace", "gatewaylab/internal/argbind", "gatewaylab/internal/remote"}
allowed.update({
    "gatewaylab/core": runtime_deps,
    "gatewaylab/core/mcpserver": runtime_deps | {"gatewaylab/internal/httpfault", "gatewaylab/core", "gatewaylab/internal/mcputil"},
    "gatewaylab/core/approval": {"gatewaylab/core/registry", "gatewaylab/internal/argbind"},
    "gatewaylab/core/request": set(),
    "gatewaylab/internal/catalog": {"gatewaylab/core/registry"},
    "gatewaylab/internal/argbind": set(),
    "gatewaylab/internal/httpfault": {"gatewaylab/core/fault"},
    "gatewaylab/internal/remote": remote_deps,
})
allowed.update({
    "gatewaylab/internal/secrets": set(),
    "gatewaylab/internal/activity": {"gatewaylab/core/request", "gatewaylab/internal/store", "gatewaylab/core/registry"},
    "gatewaylab/internal/openapi": {"gatewaylab/core/registry"},
})
allowed.update({
    "gatewaylab/internal/model": {"gatewaylab/core/registry", "gatewaylab/internal/store", "gatewaylab/internal/secrets", "gatewaylab/internal/retry"},
    "gatewaylab/internal/scope": {"gatewaylab/core/request", "gatewaylab/internal/argbind", "gatewaylab/core/registry", "gatewaylab/internal/store", "gatewaylab/internal/workspace", "gatewaylab/internal/buildinfo"},
})
allowed.update({
    "gatewaylab/internal/maintenance": {
        "gatewaylab/internal/maintenance/sandbox", "gatewaylab/core/registry",
        "gatewaylab/internal/store", "gatewaylab/internal/procutil", "gatewaylab/internal/input", "gatewaylab/internal/jsonutil", "gatewaylab/internal/mcputil", "gatewaylab/internal/contractmock", "gatewaylab/internal/secrets",
    },
    "gatewaylab/internal/maintenance/sandbox": {"gatewaylab/core/registry", "gatewaylab/internal/procutil", "gatewaylab/internal/input", "gatewaylab/internal/secrets"},
})
allowed.update({
    "gatewaylab/internal/access": {"gatewaylab/core/registry", "gatewaylab/internal/input", "gatewaylab/core/fault", "gatewaylab/internal/secrets"},
    "gatewaylab/internal/market": {"gatewaylab/internal/catalog", "gatewaylab/core/registry", "gatewaylab/internal/input", "gatewaylab/core/fault", "gatewaylab/internal/i18n"},
    "gatewaylab/internal/demo": {"gatewaylab/core/registry"},
    "gatewaylab/internal/procutil": set(),
    "gatewaylab/internal/input": set(),
    "gatewaylab/internal/jsonutil": set(),
    "gatewaylab/internal/mcputil": set(),
    "gatewaylab/internal/contractmock": {"gatewaylab/internal/input", "gatewaylab/internal/mcputil"},
    "gatewaylab/core/fault": set(),
    "gatewaylab/internal/retry": set(),
    "gatewaylab/internal/apitypes": set(),
    "gatewaylab/internal/apiclient": {"gatewaylab/internal/apitypes"},
    "gatewaylab/internal/buildinfo": set(),
    "gatewaylab/internal/i18n": set(),
    "gatewaylab/internal/workspace": {"gatewaylab/internal/argbind", "gatewaylab/internal/buildinfo"},
    "gatewaylab/internal/clientconfig": {"gatewaylab/internal/buildinfo", "gatewaylab/internal/i18n"},
    "gatewaylab/internal/clientplugin": {"gatewaylab/internal/argbind", "gatewaylab/internal/procutil", "gatewaylab/internal/buildinfo", "gatewaylab/internal/clientconfig", "gatewaylab/internal/i18n", "gatewaylab/internal/workspace", "gatewaylab/internal/clientplugin/github", "gatewaylab/plugins"},
    "gatewaylab/internal/clientplugin/github": set(),
    "gatewaylab/internal/uitext": set(),
    "gatewaylab/internal/sailpalette": set(),
    "gatewaylab/internal/pluginapitest": {"gatewaylab/internal/buildinfo"},
})
stdlib = set(subprocess.check_output(["go", "list", "std"], cwd=root, text=True).splitlines())
decoder = json.JSONDecoder()
while output.strip():
    package, end = decoder.raw_decode(output.lstrip())
    output = output.lstrip()[end:]
    internal = {p for p in package.get("Deps", []) if p.startswith("gatewaylab/")}
    unexpected = internal - allowed[package["ImportPath"]]
    assert not unexpected, f'{package["ImportPath"]} depends on {sorted(unexpected)}'
    if package["ImportPath"] in {"gatewaylab/core/routing", "gatewaylab/core/policy"}:
        forbidden = {"database/sql", "net/http", "os", "log/slog", "sync", "sync/atomic"}
        assert not forbidden.intersection(package.get("Imports", [])), f'{package["ImportPath"]} must stay pure'
    if package["ImportPath"] in {"gatewaylab/internal/uitext", "gatewaylab/internal/sailpalette", "gatewaylab/internal/tracetask"}:
        external = set(package.get("Imports", [])) - stdlib
        assert not external, f'{package["ImportPath"]} imports non-standard packages {sorted(external)}'
    if package["ImportPath"] == "gatewaylab/internal/governance":
        assert "net/http" not in package.get("Imports", []), "governance must stay independent of HTTP transport"
    if package["ImportPath"] == "gatewaylab/core/policy":
        external = set(package.get("Imports", [])) - stdlib
        assert not external, f"policy imports non-standard packages {sorted(external)}"
    print(f'{package["ImportPath"]} -> {", ".join(sorted(internal)) or "no internal dependencies"}')

# SQLite ownership stays in store as the remaining domains are extracted.
def domain_dir(name):
    return root / ("core" if name in {"registry", "policy", "routing", "fault"} else "internal") / name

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

# Provider protocols have one implementation, in model. Keep composition and
# policy packages from silently growing a second request builder/parser.
provider_function = re.compile(
    r"^func (?:resolveDecisionProtocol|postDecisions|buildDecisionsCalls|"
    r"(?:openAI|gemini|systemOne)(?:Choice)?Calls?|parse(?:OpenAI|Map)(?:Answers(?:Range)?|Choice))\(",
    re.MULTILINE,
)
for name in ("gateway", "routing"):
    for path in domain_dir(name).glob("*.go"):
        if not path.name.endswith("_test.go"):
            assert not provider_function.search(path.read_text()), f"provider implementation outside model: {path.relative_to(root)}"
print("PASS: provider request/parsing implementation stays in model")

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
        process_definitions.setdefault(name, []).append(str(path.relative_to(root)))
assert process_definitions == {
    "ProcessEnvironment": ["internal/procutil/environment.go"],
    "ConfigureProcess": ["internal/procutil/process_other.go", "internal/procutil/process_unix.go"],
}, process_definitions
print("PASS: process environment and platform cancellation implementations stay in procutil")

# mgw (cmd/mgw/**) may import only these first-party packages.
mgw_allowed = {
    "gatewaylab/internal/argbind",
    "gatewaylab/internal/apiclient", "gatewaylab/internal/apitypes", "gatewaylab/internal/buildinfo",
    "gatewaylab/internal/clientconfig", "gatewaylab/internal/clientplugin", "gatewaylab/internal/uitext",
    "gatewaylab/internal/sailpalette", "gatewaylab/internal/tracetask", "gatewaylab/internal/workspace",
    # Test-only plugin contract snapshots; imports only buildinfo.
    "gatewaylab/internal/pluginapitest",
}
# Reached only through clientconfig and clientplugin, which manage local MCP clients.
mgw_transitive = {"gatewaylab/internal/argbind", "gatewaylab/internal/procutil", "gatewaylab/internal/i18n", "gatewaylab/internal/clientplugin/github", "gatewaylab/plugins"}
mgw_seen = False

# Enforce reverse edges across all buildable production packages, including commands.
output = subprocess.check_output(["go", "list", "-json", "./..."], cwd=root, text=True)
while output.strip():
    package, end = decoder.raw_decode(output.lstrip())
    output = output.lstrip()[end:]
    name = package["ImportPath"]
    imports = set(package.get("Imports", []))
    if name == "gatewaylab/core" or name.startswith("gatewaylab/core/") or name == "gatewaylab/cmd/gateway-core":
        deps = set(package.get("Deps", []))
        forbidden = {"database/sql", "github.com/gofrs/flock", "modernc.org/sqlite",
                     "github.com/mattn/go-sqlite3"}
        unexpected = {p for p in deps if p in forbidden or
                      (p.startswith("gatewaylab/") and not p.startswith("gatewaylab/core/") and
                       p not in {"gatewaylab/core", "gatewaylab/internal/httpfault", "gatewaylab/internal/input", "gatewaylab/internal/mcputil",
                                 "gatewaylab/internal/argbind", "gatewaylab/internal/remote"})}
        assert not unexpected, f"{name} links a local control-plane dependency: {sorted(unexpected)}"
    if "gatewaylab/internal/api" in imports:
        assert name.startswith("gatewaylab/cmd/"), f"only commands may import api: {name}"
    if "gatewaylab/internal/gateway" in imports:
        assert name == "gatewaylab/internal/api" or name.startswith("gatewaylab/cmd/"), f"gateway imported outside composition boundary: {name}"
    if "gatewaylab/internal/apitypes" in imports:
        assert name in {"gatewaylab/internal/api", "gatewaylab/internal/apiclient"} or name.startswith("gatewaylab/cmd/"), f"only api, apiclient, and commands may import the wire types: {name}"
    if "gatewaylab/internal/apiclient" in imports:
        assert name.startswith("gatewaylab/cmd/"), f"only commands may import apiclient: {name}"
    if "gatewaylab/internal/clientconfig" in imports:
        assert name in {"gatewaylab/internal/clientplugin", "gatewaylab/scripts"} or name.startswith("gatewaylab/cmd/"), f"clientconfig must stay local-only: {name}"
    if "gatewaylab/internal/clientplugin" in imports:
        assert name == "gatewaylab/scripts" or name.startswith("gatewaylab/cmd/"), f"clientplugin must stay local-only: {name}"
    if name == "gatewaylab/internal/maintenance/sandbox":
        assert "gatewaylab/internal/upstream" not in package.get("Deps", []), "sandbox must not depend on upstream"
    if name == "gatewaylab/cmd/gateway-desktop" or name.startswith("gatewaylab/cmd/gateway-desktop/"):
        # The desktop UI reaches the backend over the /api HTTP contract only.
        # depguard additionally limits internal/api to server.go (hosting).
        direct = imports | set(package.get("TestImports", [])) | set(package.get("XTestImports", []))
        internal = {p for p in direct if p.startswith(("gatewaylab/internal/", "gatewaylab/core"))}
        desktop_allowed = {
            "gatewaylab/internal/api", "gatewaylab/internal/apiclient", "gatewaylab/internal/apitypes",
            "gatewaylab/internal/buildinfo", "gatewaylab/internal/clientconfig", "gatewaylab/internal/clientplugin",
            "gatewaylab/internal/i18n", "gatewaylab/internal/sailpalette", "gatewaylab/internal/tracetask", "gatewaylab/internal/uitext",
        }
        assert internal <= desktop_allowed, f"gateway-desktop imports backend packages {sorted(internal - desktop_allowed)}; use internal/apitypes over HTTP"
    if name == "gatewaylab/cmd/mgw" or name.startswith("gatewaylab/cmd/mgw/"):
        # mgw-http-contract: mgw and its terminal UI are
        # out-of-process HTTP clients. Direct imports (tests included) stay on
        # the allowlist and no backend package is reachable transitively.
        direct = imports | set(package.get("TestImports", [])) | set(package.get("XTestImports", []))
        first_party = {p for p in direct if p.startswith("gatewaylab/") and not p.startswith("gatewaylab/cmd/mgw")}
        unexpected = first_party - mgw_allowed
        assert not unexpected, f"{name} imports {sorted(unexpected)}; mgw reaches the gateway only through internal/apiclient and internal/apitypes"
        reachable = {p for p in package.get("Deps", []) if p.startswith("gatewaylab/") and not p.startswith("gatewaylab/cmd/mgw")}
        unexpected = reachable - mgw_allowed - mgw_transitive
        assert not unexpected, f"{name} depends on {sorted(unexpected)} transitively; mgw must not link backend packages"
        mgw_seen = True
assert mgw_seen, "mgw-http-contract found no mgw package"
print("PASS: cmd -> api -> gateway reverse edges; apitypes stays at the HTTP edge; desktop and mgw use the HTTP contract; sandbox is independent of upstream")
subprocess.run(["go", "run", "scripts/check-api-boundaries.go"], cwd=root, check=True)
for directory in ("core/mcpserver", "internal/api"):
    subprocess.run(["go", "run", "scripts/check-mcp-boundaries.go", "-dir", directory], cwd=root, check=True)
