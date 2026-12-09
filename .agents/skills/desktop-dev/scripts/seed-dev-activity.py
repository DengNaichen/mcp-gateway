#!/usr/bin/env python3
"""Seed or clear realistic 12-hour activity data in the local MCP Gateway Dev SQLite DB.

Usage:
  python3 .agents/skills/desktop-dev/scripts/seed-dev-activity.py [--reopen]
  python3 .agents/skills/desktop-dev/scripts/seed-dev-activity.py --clear [--reopen]
"""

from __future__ import annotations

import argparse
import json
import os
import platform
import random
import sqlite3
import subprocess
import sys
import time
from datetime import datetime, timedelta, timezone
from pathlib import Path

SEED_PREFIX = "dev-seed-"
AGENTS = ["claude", "codex", "cursor", "antigravity"]
FALLBACK_SERVICES = [
    ("github", ["github.list_pull_requests", "github.get_issue", "github.create_comment"]),
    ("linear", ["linear.list_issues", "linear.get_issue", "linear.update_issue"]),
    ("notion", ["notion.search_pages", "notion.get_page", "notion.append_block"]),
    ("vercel", ["vercel.list_deployments", "vercel.get_deployment_logs"]),
]
REPOS = ["mcp-gateway", "notes", "billing-service"]


def default_dev_db() -> Path:
    if sys.platform == "darwin":
        return Path.home() / "Library" / "Application Support" / "mcp-gateway-dev" / "gateway.db"
    xdg = os.environ.get("XDG_CONFIG_HOME")
    base = Path(xdg) if xdg else Path.home() / ".config"
    return base / "mcp-gateway-dev" / "gateway.db"


def guard_not_stable(db_path: Path) -> None:
    resolved = str(db_path.expanduser().resolve())
    # Refuse to touch the stable channel database.
    if "/mcp-gateway/" in resolved and "/mcp-gateway-dev/" not in resolved:
        sys.exit(f"Refusing to modify stable database: {resolved}")


def load_services(conn: sqlite3.Connection) -> list[tuple[str, list[str]]]:
    tools_by_server: dict[str, list[str]] = {}
    try:
        rows = conn.execute("SELECT id, server_id FROM tools ORDER BY rowid").fetchall()
        for tool_id, server_id in rows:
            if not server_id or not tool_id:
                continue
            tools_by_server.setdefault(server_id, []).append(tool_id)
    except sqlite3.Error:
        pass

    services: list[tuple[str, list[str]]] = [
        (sid, tids[:6]) for sid, tids in tools_by_server.items() if tids
    ]
    existing = {sid for sid, _ in services}
    for sid, tids in FALLBACK_SERVICES:
        if len(services) >= 4:
            break
        if sid not in existing:
            services.append((sid, tids))
            existing.add(sid)
    return services[:4]


def fmt_ts(dt: datetime) -> str:
    return dt.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.%f000Z")


def seed_activity(conn: sqlite3.Connection, count: int) -> int:
    conn.execute("DELETE FROM activity WHERE id LIKE ?", (f"{SEED_PREFIX}%",))
    services = load_services(conn)
    rng = random.Random(42)

    now = datetime.now(timezone.utc)
    # 48 x 15-minute slots covering the last 12 hours, with realistic waves & idle gaps.
    slot_weights = [
        2, 3, 2, 1, 0, 0, 2, 4, 5, 3, 2, 0,
        1, 3, 4, 6, 5, 3, 2, 1, 0, 0, 2, 3,
        4, 3, 2, 1, 0, 2, 4, 5, 6, 4, 3, 1,
        2, 4, 5, 7, 8, 6, 4, 3, 5, 7, 6, 4,
    ]
    total_w = sum(slot_weights)
    scale = count / total_w

    inserted = 0
    for slot_idx, w in enumerate(slot_weights):
        if w == 0:
            continue
        n_events = max(1, round(w * scale))
        # Slot 47 is the most recent 15-minute window ending at now.
        minutes_ago_start = (48 - slot_idx) * 15
        minutes_ago_end = max(0.5, minutes_ago_start - 14.5)

        # Session-clustered dominant host & service per 1.5h (6-slot) window.
        dom_agent = AGENTS[(slot_idx // 6) % len(AGENTS)]
        dom_service = services[(slot_idx // 6) % len(services)]

        for k in range(n_events):
            offset_min = rng.uniform(minutes_ago_end, minutes_ago_start)
            ev_time = now - timedelta(minutes=offset_min)

            agent = dom_agent if rng.random() < 0.68 else rng.choice(AGENTS)
            srv_id, srv_tools = dom_service if rng.random() < 0.65 else rng.choice(services)
            tool_id = rng.choice(srv_tools)
            repo = rng.choice(REPOS)

            is_err = rng.random() < 0.06
            status = "error" if is_err else "ok"
            duration_ms = rng.randint(45, 920)
            detail: dict[str, object] = {
                "scope": {
                    "agent": agent,
                    "repoName": repo,
                    "status": "matched",
                },
                "tool_id": tool_id,
                "server_id": srv_id,
            }
            if is_err:
                detail["error"] = "upstream timeout while executing tool"

            ev_id = f"{SEED_PREFIX}{slot_idx:02d}-{k:03d}"
            conn.execute(
                """
                INSERT INTO activity (
                  id, time, kind, status, title, duration_ms, detail,
                  repo_id, service_id, protocol, action, decision, rule_id, approval_id, skill_id, has_trace
                ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                """,
                (
                    ev_id,
                    fmt_ts(ev_time),
                    "invoke",
                    status,
                    tool_id,
                    duration_ms,
                    json.dumps(detail, ensure_ascii=False),
                    "",
                    srv_id,
                    "mcp",
                    tool_id,
                    "allow",
                    "",
                    "",
                    "",
                    0,
                ),
            )
            inserted += 1

    conn.commit()
    return inserted


def clear_activity(conn: sqlite3.Connection) -> int:
    cur = conn.execute("DELETE FROM activity WHERE id LIKE ?", (f"{SEED_PREFIX}%",))
    conn.commit()
    return cur.rowcount


def reopen_dev_app() -> None:
    if sys.platform != "darwin":
        return
    subprocess.run(
        ["osascript", "-e", 'tell application "MCP Gateway Dev" to quit'],
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
        check=False,
    )
    time.sleep(0.8)

    repo_root = Path(__file__).resolve().parents[4]
    arch = "arm64" if platform.machine() == "arm64" else "amd64"
    candidates = [
        repo_root / "build" / "dev" / f"darwin-{arch}" / "MCP Gateway Dev.app",
        Path("/Applications/MCP Gateway Dev.app"),
    ]
    for app in candidates:
        if app.exists():
            subprocess.run(["open", str(app)], check=False)
            print(f"Reopened {app}")
            return
    print("MCP Gateway Dev.app not found; run `make package` first.", file=sys.stderr)


def main() -> None:
    parser = argparse.ArgumentParser(description="Seed or clear 12h mock activity in MCP Gateway Dev DB.")
    parser.add_argument("--db", type=Path, default=default_dev_db(), help="Path to Dev gateway.db")
    parser.add_argument("--count", type=int, default=220, help="Approximate number of 12h events to seed")
    parser.add_argument("--clear", action="store_true", help="Remove all dev-seed-* rows")
    parser.add_argument("--reopen", action="store_true", help="Quit and reopen MCP Gateway Dev.app")
    args = parser.parse_args()

    guard_not_stable(args.db)
    if not args.db.exists():
        sys.exit(f"Dev database not found: {args.db}\nLaunch MCP Gateway Dev once to initialize it.")

    # Quit Dev app before writing if --reopen is requested, so SQLite WAL & in-memory history stay clean.
    if args.reopen and sys.platform == "darwin":
        subprocess.run(
            ["osascript", "-e", 'tell application "MCP Gateway Dev" to quit'],
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            check=False,
        )
        time.sleep(0.8)

    conn = sqlite3.connect(str(args.db), timeout=10)
    try:
        if args.clear:
            removed = clear_activity(conn)
            print(f"Cleared {removed} seeded activity rows from {args.db}")
        else:
            inserted = seed_activity(conn, args.count)
            print(f"Seeded {inserted} activity rows across the last 12h into {args.db}")
    finally:
        conn.close()

    if args.reopen:
        reopen_dev_app()


if __name__ == "__main__":
    main()
