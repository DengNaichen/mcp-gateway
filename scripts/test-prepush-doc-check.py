#!/usr/bin/env python3
"""Unit tests for scripts/prepush-doc-check.py."""

from __future__ import annotations

import importlib.util
import pathlib
import sys
import unittest

SCRIPT_PATH = pathlib.Path(__file__).with_name("prepush-doc-check.py")
SPEC = importlib.util.spec_from_file_location("prepush_doc_check", SCRIPT_PATH)
assert SPEC and SPEC.loader
MOD = importlib.util.module_from_spec(SPEC)
sys.modules[SPEC.name] = MOD
SPEC.loader.exec_module(MOD)


class PrepushDocCheckTest(unittest.TestCase):
    def test_unrelated_files_pass(self) -> None:
        findings = MOD.find_docs_to_review(
            ["internal/jsonutil/jsonutil.go", "landing/src/routes/+page.svelte"]
        )
        self.assertEqual(findings, [])

    def test_sensitive_change_without_doc_triggers(self) -> None:
        findings = MOD.find_docs_to_review(["cmd/mgw/caller.go"])
        self.assertEqual(
            findings,
            [(["cmd/mgw/caller.go"], ["docs/guides/clients-and-cli.md"])],
        )

    def test_sensitive_change_with_doc_update_passes(self) -> None:
        findings = MOD.find_docs_to_review(
            ["cmd/mgw/caller.go", "docs/guides/clients-and-cli.md"]
        )
        self.assertEqual(findings, [])

    def test_doc_only_change_in_plugin_dir_does_not_self_trigger(self) -> None:
        findings = MOD.find_docs_to_review(["plugins/antigravity/README.md"])
        self.assertEqual(findings, [])

    def test_validate_noop_accepts_matching_head_and_reason(self) -> None:
        ok, detail = MOD.validate_noop(
            "0111a56: internal refactor, CLI flags unchanged",
            "0111a56abcdef1234567890",
        )
        self.assertTrue(ok)
        self.assertEqual(detail, "internal refactor, CLI flags unchanged")

    def test_validate_noop_rejects_stale_sha(self) -> None:
        ok, err = MOD.validate_noop(
            "deadbee: internal refactor only",
            "0111a56abcdef1234567890",
        )
        self.assertFalse(ok)
        self.assertIn("does not match", err)

    def test_validate_noop_rejects_placeholder_reason(self) -> None:
        ok, err = MOD.validate_noop("0111a56: noop", "0111a56abcdef1234567890")
        self.assertFalse(ok)
        self.assertIn("briefly explain", err)

    def test_all_mapped_docs_exist_in_repo(self) -> None:
        repo_root = SCRIPT_PATH.parent.parent
        for rule in MOD.DOC_RULES:
            for doc in rule.docs:
                self.assertTrue(
                    (repo_root / doc).is_file(),
                    f"Mapped doc does not exist: {doc}",
                )

    def test_all_mapped_prefixes_exist_in_repo(self) -> None:
        repo_root = SCRIPT_PATH.parent.parent
        for rule in MOD.DOC_RULES:
            for prefix in rule.prefixes:
                target = repo_root / prefix.rstrip("/")
                self.assertTrue(
                    target.exists(),
                    f"Mapped source path does not exist: {prefix}",
                )


if __name__ == "__main__":
    unittest.main()
