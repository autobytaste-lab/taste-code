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

    def test_manifest_declares_tiktok_style_plugin_owned_mcp_contract(self) -> None:
        manifest = json.loads(TOOL.parents[1].joinpath("plugin.json").read_text())
        self.assertEqual(manifest["manifestVersion"], 2)
        self.assertEqual(manifest["name"], "superpower")
        self.assertEqual(manifest["displayName"], "Superpower")
        self.assertIn("execute", manifest["permissions"])

        server = manifest["mcpServers"]["superpower-skills-mcp"]
        self.assertEqual(server["transport"], "stdio")
        self.assertEqual(server["command"], "./bin/tastecode-superpower-skills-mcp")
        self.assertEqual(server["args"], [])
        self.assertEqual(server["stdio_framing"], "content-length")
        self.assertGreaterEqual(len(server["smokeTests"]), 1)

        self.assertEqual(server["defaultToolsets"], ["skills", "workflow", "plugin-mcp-builder"])
        toolsets = {toolset["name"]: toolset for toolset in server["toolsets"]}
        self.assertEqual(set(toolsets), {"skills", "workflow", "plugin-mcp-builder"})
        for toolset in toolsets.values():
            self.assertTrue(toolset["default"])
            self.assertTrue(toolset["description"])

    def test_manifest_exposes_plugin_mcp_builder_actions_and_inputs(self) -> None:
        manifest = json.loads(TOOL.parents[1].joinpath("plugin.json").read_text())
        schema = manifest["tools"][0]["inputSchema"]
        action_enum = schema["properties"]["action"]["enum"]
        for action in (
            "plugin_mcp_analyze_repo",
            "plugin_mcp_generate_bundle",
            "plugin_mcp_acceptance",
            "plugin_mcp_build",
            "plugin_mcp_status",
        ):
            with self.subTest(action=action):
                self.assertIn(action, action_enum)
        for property_name in (
            "repo_url",
            "output_dir",
            "run_id",
            "analysis_path",
            "plugin_path",
            "live",
            "bundle",
        ):
            with self.subTest(property_name=property_name):
                self.assertIn(property_name, schema["properties"])

    def test_superpower_tool_dispatches_plugin_mcp_status(self) -> None:
        result = run_tool({"action": "plugin_mcp_status"})
        self.assertTrue(result["ok"])
        self.assertIn("builder", result)
        self.assertIn("plugin_mcp_build", result["builder"]["actions"])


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
            "Plugin MCP Builder Workflow",
            "plugin_mcp_build",
            "bundle=true",
            "native_mcp",
            "wrapper_candidate",
            "MCP provider report",
            "source repository as the MCP tool provider by default",
            "optional TasteCode setup/status plugin UX",
            "wrapper-candidate fallbacks",
            "Layered Acceptance Report",
            "static acceptance",
            "raw protocol acceptance",
            "TasteCode runtime acceptance",
            "ready`, `blocked`, `degraded`, `failed`, or `skipped`",
        ]
        for fragment in required_fragments:
            with self.subTest(fragment=fragment):
                self.assertIn(fragment, skill)


class McpGoSkillTest(unittest.TestCase):
    def test_mcp_go_skill_loads_with_trigger_focused_frontmatter(self) -> None:
        result = run_tool({"action": "load", "name": "mcp-go"})
        self.assertTrue(result["ok"])
        skill = result["skill"]
        self.assertEqual(skill["name"], "mcp-go")
        self.assertEqual(skill["source_type"], "bundled")
        self.assertFalse(skill["runtime_gated"])
        self.assertIn("GitHub", skill["description"])
        self.assertIn("mcp-go", skill["description"])
        self.assertIn("local", skill["description"])
        self.assertNotIn("clone and inspect", skill["description"].lower())
        self.assertIn("# MCP-Go", skill["content"])

    def test_mcp_go_skill_is_searchable_by_repo_wrapper_terms(self) -> None:
        result = run_tool({
            "action": "search",
            "query": "github repo mcp-go wrapper",
            "max_results": 10,
        })
        self.assertTrue(result["ok"])
        names = [match["name"] for match in result["matches"]]
        self.assertIn("mcp-go", names)

    def test_mcp_go_skill_contains_required_repo_wrapper_guidance(self) -> None:
        skill_path = TOOL.parents[1].joinpath("assets", "skills", "mcp-go", "SKILL.md")
        skill = skill_path.read_text()
        required_fragments = [
            "GitHub repository URL",
            "github.com/mark3labs/mcp-go",
            "clone and inspect",
            "read-only",
            "no repo evidence, no MCP tool",
            "MCP wrapper contract",
            "mcp-go-server-builder",
            "tastecode-plugin-mcp-builder",
            "brainstorming",
            "Do not expose generic arbitrary shell",
            "Never write logs, banners, prompts, or progress text to stdout",
            "stop and report the blocker",
        ]
        for fragment in required_fragments:
            with self.subTest(fragment=fragment):
                self.assertIn(fragment, skill)


if __name__ == "__main__":
    unittest.main()
