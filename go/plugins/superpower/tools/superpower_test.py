#!/usr/bin/env python3
from __future__ import annotations

import json
import subprocess
import sys
import unittest
from pathlib import Path


TOOL = Path(__file__).with_name("superpower.py")


def run_tool(payload: dict) -> dict:
    proc = subprocess.run(
        [sys.executable, str(TOOL)],
        input=json.dumps(payload),
        text=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        check=False,
    )
    if proc.returncode != 0:
        raise AssertionError(f"tool failed: stdout={proc.stdout!r} stderr={proc.stderr!r}")
    return json.loads(proc.stdout)


class SuperpowerTransformerWorkflowTest(unittest.TestCase):
    def test_transformer_workflow_payload(self) -> None:
        result = run_tool({"action": "transformer", "args": "build pairing recovery"})
        self.assertTrue(result["ok"])
        workflow = result["workflow"]
        self.assertEqual(workflow["type"], "superpower_transformer")
        self.assertEqual(workflow["mode"], "transformer")
        self.assertEqual(workflow["requirement"], "build pairing recovery")
        self.assertTrue(workflow["auto_clear_spec_gate"])
        self.assertIn("brainstorming", workflow["skills"])
        self.assertIn("writing-plans", workflow["skills"])
        self.assertFalse(workflow["policy"]["use_gsd"])
        self.assertFalse(workflow["policy"]["ask_user_for_final_spec_review"])
        self.assertTrue(workflow["policy"]["ask_user_for_blockers_only"])
        self.assertTrue(workflow["policy"]["verification_required"])
        self.assertIn("Do not use GSD", workflow["prompt"])
        self.assertIn("build pairing recovery", workflow["prompt"])

    def test_transformer_aliases_match_mode_and_policy(self) -> None:
        for action in ("transform", "auto"):
            with self.subTest(action=action):
                workflow = run_tool({"action": action, "args": "fix flaky login"})["workflow"]
                self.assertEqual(workflow["type"], "superpower_transformer")
                self.assertEqual(workflow["mode"], "transformer")
                self.assertEqual(workflow["requirement"], "fix flaky login")
                self.assertFalse(workflow["policy"]["use_gsd"])
                self.assertTrue(workflow["policy"]["verification_required"])

    def test_missing_requirement_stays_safe(self) -> None:
        workflow = run_tool({"action": "transformer"})["workflow"]
        self.assertEqual(workflow["type"], "superpower_transformer")
        self.assertEqual(workflow["mode"], "transformer")
        self.assertEqual(workflow["requirement"], "")
        self.assertIn("[missing requirement]", workflow["prompt"])
        self.assertIn("Ask the user only for clarification blockers", workflow["prompt"])


class SuperpowerPluginManifestTest(unittest.TestCase):
    def test_manifest_exposes_implemented_actions(self) -> None:
        manifest = json.loads(TOOL.parents[1].joinpath("plugin.json").read_text())
        action_enum = manifest["tools"][0]["inputSchema"]["properties"]["action"]["enum"]
        for action in (
            "list",
            "load",
            "run",
            "search",
            "guide",
            "bootstrap",
            "transformer",
            "transform",
            "auto",
            "status",
        ):
            with self.subTest(action=action):
                self.assertIn(action, action_enum)

    def test_manifest_declares_superpower_right_sidebar_actions(self) -> None:
        manifest = json.loads(TOOL.parents[1].joinpath("plugin.json").read_text())
        tabs = manifest["ui"]["rightSidebarTabs"]
        self.assertEqual(tabs[0]["id"], "superpower")
        self.assertEqual(tabs[0]["tool"], "superpower")
        actions = {action["action"]: action for action in tabs[0]["actions"]}
        self.assertTrue(actions["transformer"]["primary"])
        self.assertIn("bootstrap", actions)
        self.assertIn("guide", actions)
        self.assertIn("status", actions)


class TasteCodePluginMcpBuilderSkillTest(unittest.TestCase):
    def test_builder_skill_requires_runtime_ui_and_github_acceptance(self) -> None:
        skill = TOOL.parents[1].joinpath(
            "assets", "skills", "tastecode-plugin-mcp-builder", "SKILL.md"
        ).read_text()
        required_fragments = [
            "Runtime Registration Contract",
            "PluginManager.DiscoverConfigured()",
            "PluginToolsFromManifestsForWorkspace()",
            "MCP + Plugin Completion Checklist",
            "Minimum UI acceptance for every plugin tab",
            "/api/plugins` includes the plugin summary",
            "GitHub Plugin Acceptance Example",
            "github@bundled",
            "not an unregistered `git` tool",
        ]
        for fragment in required_fragments:
            with self.subTest(fragment=fragment):
                self.assertIn(fragment, skill)


if __name__ == "__main__":
    unittest.main()
