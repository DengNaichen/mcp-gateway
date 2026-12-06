#!/usr/bin/env python3
"""Verify the Svelte prototype app in prototypes/.

Checks, in order:
1. generated files (src/lib/tokens.css, ../cmd/gateway-desktop/frontend/src/lib/api.d.ts) match their sources;
2. every exploration in src/explore/<id>/ has a README.md;
3. svelte-check passes with zero errors and warnings;
4. the static build succeeds;
5. Markdown links are valid (scripts/check-doc-links.py).
"""
import argparse
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[4]
APP = ROOT / "prototypes"
GENERATED = ["../cmd/gateway-desktop/frontend/src/lib/tokens.css", "../cmd/gateway-desktop/frontend/src/lib/api.d.ts"]


def run(step, cmd, cwd=APP):
    print(f"==> {step}", flush=True)
    result = subprocess.run(cmd, cwd=cwd)
    if result.returncode != 0:
        sys.exit(f"FAIL: {step}")


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--skip-build", action="store_true", help="skip the vite build")
    args = parser.parse_args()

    if not (APP / "node_modules").is_dir():
        run("install dependencies", ["npm", "ci", "--no-audit", "--no-fund"])

    desktop = ROOT / "cmd/gateway-desktop/frontend"
    if not (desktop / "node_modules").is_dir():
        run("install desktop dependencies", ["npm", "ci", "--no-audit", "--no-fund"], cwd=desktop)
    run("regenerate tokens and API types", ["npm", "run", "-s", "gen"])
    run(
        "generated files are committed and fresh",
        ["git", "diff", "--exit-code", "--stat", "--", *GENERATED],
    )

    missing = [d.name for d in sorted((APP / "src/explore").iterdir()) if d.is_dir() and not (d / "README.md").is_file()]
    if missing:
        sys.exit(f"FAIL: explorations without README.md: {', '.join(missing)}")

    run("svelte-check", ["npm", "run", "-s", "check"])
    run("check desktop pages", ["npm", "run", "-s", "check"], cwd=desktop)
    if not args.skip_build:
        run("desktop assets", ["npm", "run", "-s", "build"], cwd=desktop)
        run("vite build", ["npm", "run", "-s", "build"])
    run("markdown links", [sys.executable, "scripts/check-doc-links.py"], cwd=ROOT)
    print("OK: prototypes verified")


if __name__ == "__main__":
    main()
