#!/usr/bin/env python3
from __future__ import annotations

import json
import subprocess
import sys
import unittest
from pathlib import Path


TOOL = Path(__file__).with_name("higgsfield.py")
MANIFEST = TOOL.parents[1].joinpath("plugin.json")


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


class HiggsfieldPluginToolTest(unittest.TestCase):
    def test_mcp_setup_returns_hosted_http_config_without_secret(self) -> None:
        result = run_tool({"action": "mcp_setup"})
        self.assertTrue(result["ok"])
        setup = result["setup"]
        self.assertEqual(setup["type"], "higgsfield_mcp_setup")
        self.assertEqual(setup["server"], "higgsfield")
        self.assertEqual(setup["transport"], "http")
        self.assertTrue(setup["plugin_declared_mcp_server"])
        self.assertEqual(setup["config"]["mcpServers"]["higgsfield"]["url"], "https://mcp.higgsfield.ai/mcp")
        self.assertEqual(
            setup["config"]["mcpServers"]["higgsfield"]["oauth"]["auth_server_metadata_url"],
            "https://mcp.higgsfield.ai/.well-known/oauth-authorization-server",
        )
        self.assertTrue(setup["auth_required"])
        self.assertTrue(setup["connect_before_use"])
        self.assertEqual(setup["tool_discovery"], {"server": "higgsfield", "tool": "__list_tools"})
        text = json.dumps(setup).lower()
        self.assertNotIn("bearer ", text)
        self.assertNotIn("api_key", text)

    def test_status_is_mockable_and_reports_cli_setup_recovery(self) -> None:
        result = run_tool({"action": "status", "workspace": "/tmp/work"})
        status = result["status"]
        self.assertEqual(status["type"], "higgsfield_plugin_status")
        self.assertEqual(status["workspace"], "/tmp/work")
        self.assertTrue(status["plugin_declared_mcp_server"])
        self.assertTrue(status["mcp_client_primary"])
        self.assertEqual(status["mcp_transport"], "http")
        self.assertTrue(status["auth_required"])
        self.assertTrue(status["requires_connect_before_generation"])
        self.assertEqual(status["oauth_metadata_url"], "https://mcp.higgsfield.ai/.well-known/oauth-authorization-server")
        self.assertIn("higgsfield-generate", status["skills"])
        self.assertTrue(any("higgsfield auth login" in step for step in status["recovery"]))

    def test_workflow_prompt_requires_discovery_and_approval(self) -> None:
        result = run_tool({
            "action": "product_photoshoot",
            "objective": "hero banner for a running shoe",
            "product_url": "https://example.com/shoe",
            "mode": "hero_banner",
        })
        workflow = result["workflow"]
        self.assertEqual(workflow["type"], "higgsfield_workflow_prompt")
        self.assertEqual(workflow["workflow"], "product_photoshoot")
        self.assertIn("hero banner", workflow["objective"])
        self.assertIn("__list_tools", workflow["prompt"])
        self.assertTrue(workflow["requires_connect_before_generation"])
        self.assertIn("Connect/authenticate", workflow["prompt"])
        self.assertIn("explicit user approval", workflow["prompt"])
        self.assertIn("credit-consuming", workflow["prompt"])

    def test_skills_setup_names_upstream_skills_and_safe_live_check(self) -> None:
        setup = run_tool({"action": "skills_setup"})["setup"]
        self.assertEqual(setup["type"], "higgsfield_skills_setup")
        self.assertIn("higgsfield-ai/skills.git", setup["repository"])
        self.assertIn("higgsfield-soul-id", setup["skills"])
        self.assertIn("higgsfield generate create", setup["verification"])
        self.assertTrue(any("spend Higgsfield credits" in item for item in setup["safety"]))


class HiggsfieldPluginManifestTest(unittest.TestCase):
    def test_manifest_exposes_implemented_actions(self) -> None:
        manifest = json.loads(MANIFEST.read_text())
        action_enum = manifest["tools"][0]["inputSchema"]["properties"]["action"]["enum"]
        for action in (
            "guide",
            "status",
            "mcp_config",
            "mcp_setup",
            "skills_setup",
            "generate",
            "soul_id",
            "product_photoshoot",
            "marketplace_cards",
            "virality",
        ):
            with self.subTest(action=action):
                self.assertIn(action, action_enum)

    def test_manifest_declares_higgsfield_right_sidebar_actions(self) -> None:
        manifest = json.loads(MANIFEST.read_text())
        self.assertTrue(manifest["defaultEnabled"])
        self.assertEqual(manifest["permissions"], ["read"])
        server = manifest["mcpServers"]["higgsfield"]
        self.assertEqual(server["transport"], "http")
        self.assertEqual(server["url"], "https://mcp.higgsfield.ai/mcp")
        self.assertEqual(
            server["oauth"]["auth_server_metadata_url"],
            "https://mcp.higgsfield.ai/.well-known/oauth-authorization-server",
        )
        self.assertEqual(server["smokeTests"][0]["tool"], "__list_tools")
        tabs = manifest["ui"]["rightSidebarTabs"]
        self.assertEqual(tabs[0]["id"], "higgsfield")
        self.assertEqual(tabs[0]["tool"], "higgsfield")
        actions = {action["action"]: action for action in tabs[0]["actions"]}
        self.assertTrue(actions["generate"]["primary"])
        self.assertIn("mcp_setup", actions)
        self.assertIn("status", actions)


if __name__ == "__main__":
    unittest.main()
