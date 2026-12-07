#!/usr/bin/env python3
"""Regression checks for CI job and package selection without compiling Go."""

import os
from pathlib import Path
import runpy
import subprocess
import tempfile
import unittest


scope = runpy.run_path(Path(__file__).with_name("ci-scope.py"))
affected_packages = scope["affected_packages"]
classify = scope["classify"]
comparison_base = scope["comparison_base"]
changed_paths = scope["changed_paths"]
ROOT = Path.cwd()


def package(path, **imports):
    return {"Dir": str(ROOT / path), "ImportPath": "github.com/DengNaichen/mcp-gateway/" + path, **imports}


class JobSelectionTest(unittest.TestCase):
    def test_prose_skips_product_jobs(self):
        checks, _ = classify([
            "AGENTS.md", "README.md", "CONTRIBUTING.md", "SECURITY.md", "CODE_OF_CONDUCT.md",
            ".github/PULL_REQUEST_TEMPLATE.md", ".github/ISSUE_TEMPLATE/bug_report.yml",
            "docs/design/architecture.md",
        ], "pull_request")
        self.assertEqual(checks, {
            "go": "none", "landing": False, "installer": False, "tooling": False, "extended": False,
            "prototypes": False, "workflows": False, "tools": False,
        })

    def test_mixed_changes_accumulate_without_widening_go_tests(self):
        checks, paths = classify([
            "docs/README.md", "internal/api/handlers.go", "landing/src/app.css", "scripts/install.sh",
        ], "pull_request")
        self.assertEqual(checks, {
            "go": "changed", "landing": True, "installer": True, "tooling": False, "extended": False,
            "prototypes": False, "workflows": False, "tools": False,
        })
        self.assertEqual(paths, ["internal/api/handlers.go"])

    def test_data_dependencies_and_ci_changes_get_full_go_tests(self):
        for path in ("go.sum", "plugins/mcp-gateway/README.md", ".github/workflows/ci.yml"):
            with self.subTest(path=path):
                self.assertEqual(classify([path], "pull_request")[0]["go"], "full")

    def test_extended_runs_and_missing_base(self):
        for event in ("schedule", "workflow_dispatch", "pull_request", "push"):
            with self.subTest(event=event):
                self.assertEqual(classify([], event)[0], {
                    "go": "full", "landing": event != "push", "installer": True, "tooling": True,
                    "prototypes": True, "workflows": True, "tools": True,
                    "extended": event in {"schedule", "workflow_dispatch"},
                })

    def test_push_leaves_landing_build_to_deployment(self):
        self.assertFalse(classify(["landing/src/app.css"], "push")[0]["landing"])

    def test_specialized_checks_without_app_jobs(self):
        cases = {
            "prototypes/design.md": "prototypes",
            "ui/src/shell/AppShell.svelte": "prototypes",
            "ui/package-lock.json": "prototypes",
            ".github/workflows/release.yml": "workflows",
            ".agents/skills/git-workflow/scripts/new-worktree": "tooling",
            "tools/go.mod": "tools",
        }
        for path, lane in cases.items():
            with self.subTest(path=path):
                checks, _ = classify([path], "pull_request")
                self.assertTrue(checks[lane])
                self.assertEqual(checks["go"], "none")
                self.assertFalse(checks["extended"])

    def test_prototype_sources_also_check_prototypes(self):
        for path in ("docs/api/openapi.json", "internal/sailpalette/palette.go", "internal/i18n/locales/zh-CN/core.json"):
            with self.subTest(path=path):
                checks, _ = classify([path], "pull_request")
                self.assertTrue(checks["prototypes"])
                self.assertNotEqual(checks["go"], "none")

    def test_sdk_smoke_change_selects_mcpserver_tests(self):
        checks, paths = classify(["scripts/check-sdk-consumer.sh"], "pull_request")
        self.assertEqual(checks["go"], "changed")
        self.assertEqual(affected_packages(paths, [package("core/mcpserver")], ROOT), [
            "github.com/DengNaichen/mcp-gateway/core/mcpserver",
        ])

    def test_profiles_change_selects_buildinfo_and_contract_packages(self):
        checks, paths = classify(["internal/buildinfo/profiles.json"], "pull_request")
        self.assertEqual(checks["go"], "changed")
        packages = [
            package("internal/buildinfo"),
            package("internal/api"),
            package("internal/clientplugin"),
            package("cmd/mgw"),
            package("internal/unrelated"),
        ]
        self.assertEqual(affected_packages(paths, packages, ROOT), [
            "github.com/DengNaichen/mcp-gateway/cmd/mgw",
            "github.com/DengNaichen/mcp-gateway/internal/api",
            "github.com/DengNaichen/mcp-gateway/internal/buildinfo",
            "github.com/DengNaichen/mcp-gateway/internal/clientplugin",
        ])

    def test_release_collect_change_selects_tooling_lane(self):
        checks, _ = classify(["scripts/release-collect.mjs"], "pull_request")
        self.assertTrue(checks["tooling"])
        self.assertEqual(checks["go"], "none")

    def test_contracts_select_their_consumer_packages(self):
        contract = "docs/api/openapi.json"
        checks, paths = classify([contract], "pull_request")
        self.assertEqual(checks["go"], "changed")
        packages = [package("internal/api"), package("internal/apiclient"), package("internal/unrelated")]
        self.assertEqual(affected_packages(paths, packages, ROOT), [
            "github.com/DengNaichen/mcp-gateway/internal/api", "github.com/DengNaichen/mcp-gateway/internal/apiclient",
        ])


class PackageSelectionTest(unittest.TestCase):
    def test_source_change_reaches_production_and_test_consumers(self):
        packages = [
            package("internal/core"),
            package("internal/helper", Deps=["github.com/DengNaichen/mcp-gateway/internal/core"]),
            package("internal/service", Deps=["github.com/DengNaichen/mcp-gateway/internal/core", "github.com/DengNaichen/mcp-gateway/internal/helper"]),
            package("internal/consumer", XTestImports=["github.com/DengNaichen/mcp-gateway/internal/helper"]),
            package("internal/unrelated"),
        ]
        self.assertEqual(affected_packages(["internal/core/core.go"], packages, ROOT), [
            "github.com/DengNaichen/mcp-gateway/internal/consumer",
            "github.com/DengNaichen/mcp-gateway/internal/core",
            "github.com/DengNaichen/mcp-gateway/internal/helper",
            "github.com/DengNaichen/mcp-gateway/internal/service",
        ])
        self.assertEqual(affected_packages(["internal/core/core_test.go"], packages, ROOT), [
            "github.com/DengNaichen/mcp-gateway/internal/core",
        ])

    def test_hook_binary_change_reaches_tests_that_build_it(self):
        packages = [
            package("cmd/gateway-hook"),
            package("internal/api"),
            package("internal/clientplugin"),
        ]
        self.assertEqual(affected_packages(["cmd/gateway-hook/main.go"], packages, ROOT), [
            "github.com/DengNaichen/mcp-gateway/cmd/gateway-hook",
            "github.com/DengNaichen/mcp-gateway/internal/api",
            "github.com/DengNaichen/mcp-gateway/internal/clientplugin",
        ])

    def test_removed_package_falls_back_to_full_suite(self):
        self.assertEqual(affected_packages(["internal/removed/main.go"], [], ROOT), ["./..."])


class ComparisonTest(unittest.TestCase):
    def test_merge_parent_filters_base_changes_and_preserves_renamed_paths(self):
        with tempfile.TemporaryDirectory() as directory:
            repo = Path(directory)

            def git(*args):
                return subprocess.check_output([
                    "git", "-C", directory, "-c", "user.name=CI test", "-c", "user.email=ci@example.invalid",
                    "-c", "commit.gpgsign=false", *args,
                ], text=True).strip()

            git("init", "-q", "-b", "main")
            asset = repo / "plugins" / "embedded.md"
            asset.parent.mkdir()
            asset.write_text("embedded\n")
            git("add", ".")
            git("commit", "-qm", "initial")
            initial = git("rev-parse", "HEAD")
            git("checkout", "-qb", "pr")
            git("mv", "plugins/embedded.md", "README.md")
            git("commit", "-qm", "move asset")

            git("checkout", "-q", "main")
            (repo / "go.mod").write_text("base branch dependency change\n")
            git("add", "go.mod")
            git("commit", "-qm", "main moves")
            main = git("rev-parse", "HEAD")
            git("merge", "-q", "--no-ff", "pr", "-m", "merge preview")

            previous = Path.cwd()
            os.chdir(repo)
            try:
                self.assertEqual(comparison_base(initial, "pull_request"), main)
                self.assertEqual(changed_paths(main), ["README.md", "plugins/embedded.md"])
                self.assertEqual(changed_paths("0" * 40), [])
            finally:
                os.chdir(previous)


if __name__ == "__main__":
    unittest.main()
