#!/usr/bin/env python3
"""Verify generated assets, the private UI SDK and its two in-repository hosts."""
import argparse
import shutil
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[4]
APP = ROOT / "prototypes"
GENERATED = ["../ui/src/styles/tokens.css", "../cmd/gateway-desktop/frontend/src/lib/api.d.ts"]


def run(step, cmd, cwd=APP):
    print(f"==> {step}", flush=True)
    if sys.platform == "win32" and cmd[0] == "npm":
        cmd = [shutil.which("npm.cmd") or "npm.cmd", *cmd[1:]]
    result = subprocess.run(cmd, cwd=cwd)
    if result.returncode != 0:
        sys.exit(f"FAIL: {step}")


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--skip-build", action="store_true", help="skip the vite build")
    args = parser.parse_args()

    ui = ROOT / "ui"
    desktop = ROOT / "cmd/gateway-desktop/frontend"
    for package in [ui, desktop, APP]:
        if not (package / "node_modules").is_dir():
            run(f"install {package.name} dependencies", ["npm", "ci", "--no-audit", "--no-fund"], cwd=package)
    run("regenerate tokens and API types", ["npm", "run", "-s", "gen"])
    run(
        "generated files are committed and fresh",
        ["git", "diff", "--exit-code", "--stat", "--", *GENERATED],
    )

    missing = [d.name for d in sorted((APP / "src/explore").iterdir()) if d.is_dir() and not (d / "README.md").is_file()]
    if missing:
        sys.exit(f"FAIL: explorations without README.md: {', '.join(missing)}")

    run("UI source boundary and types", ["npm", "run", "-s", "check"], cwd=ui)
    run("UI unit tests", ["npm", "test"], cwd=ui)
    run("desktop regression tests", ["npm", "test"], cwd=desktop)
    run("svelte-check", ["npm", "run", "-s", "check"])
    run("check desktop pages", ["npm", "run", "-s", "check"], cwd=desktop)
    if not args.skip_build:
        run("build, pack and install UI offline", ["npm", "run", "-s", "verify:pack"], cwd=ui)
        run("desktop assets", ["npm", "run", "-s", "build"], cwd=desktop)
        run("vite build", ["npm", "run", "-s", "build"])
    run("markdown links", [sys.executable, "scripts/check-doc-links.py"], cwd=ROOT)
    print("OK: prototypes verified")


if __name__ == "__main__":
    main()
