#!/usr/bin/env python3
from __future__ import annotations

import json
import subprocess
import sys
import unittest
from pathlib import Path


TOOL = Path(__file__).with_name("tiktok.py")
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


class TikTokPluginToolTest(unittest.TestCase):
    def test_mcp_setup_returns_local_stdio_config_without_secret_values(self) -> None:
        result = run_tool({"action": "mcp_setup", "workspace": "/tmp/work"})
        self.assertTrue(result["ok"])
        setup = result["setup"]
        self.assertEqual(setup["type"], "tiktok_mcp_setup")
        self.assertEqual(setup["server"], "tiktok")
        self.assertEqual(setup["transport"], "stdio")
        self.assertTrue(setup["plugin_declared_mcp_server"])
        config = setup["config"]["mcpServers"]["tiktok"]
        self.assertEqual(config["command"], "sh")
        self.assertEqual(config["args"][0], "-c")
        self.assertIn("exec node", config["args"][1])
        self.assertIn("TIKTOK_MCP_DIST", config["args"][1])
        self.assertEqual(config["env"]["TIKTOK_CLIENT_KEY"], "${TIKTOK_CLIENT_KEY:-aw3npactb6fdgx3m}")
        self.assertIn("http://localhost:3000/callback", config["env"]["TIKTOK_REDIRECT_URI"])
        self.assertEqual(setup["tool_discovery"], {"server": "tiktok", "tool": "__list_tools"})
        self.assertEqual(setup["smoke_test"]["tool"], "tiktok_token_status")
        text = json.dumps(setup).lower()
        self.assertNotIn("bearer ", text)
        self.assertNotIn("sk-", text)
        self.assertNotIn("secret_value", text)

    def test_status_is_mockable_and_reports_repository_requirements(self) -> None:
        result = run_tool({"action": "status", "workspace": "/tmp/work"})
        status = result["status"]
        self.assertEqual(status["type"], "tiktok_plugin_status")
        self.assertEqual(status["workspace"], "/tmp/work")
        self.assertTrue(status["plugin_declared_mcp_server"])
        self.assertEqual(status["mcp_transport"], "stdio")
        self.assertEqual(status["repository"], "https://github.com/autobytaste-lab/mcp-tiktok")
        self.assertTrue(status["auth_required"])
        self.assertTrue(status["client_key_default_configured"])
        self.assertIn("tiktok_oauth_init", status["tool_groups"]["oauth"])
        self.assertIn("tiktok_posting_post_video", status["tool_groups"]["posting"])
        self.assertIn("tiktok_research_query_by_hashtag", status["tool_groups"]["research"])

    def test_research_workflow_mentions_discovery_auth_and_research_tools(self) -> None:
        workflow = run_tool({"action": "research", "hashtag": "dance", "objective": "find top videos"})["workflow"]
        self.assertEqual(workflow["type"], "tiktok_workflow_prompt")
        self.assertEqual(workflow["workflow"], "research")
        self.assertIn("tiktok_research_query_by_hashtag", workflow["candidate_tools"])
        self.assertIn("__list_tools", workflow["prompt"])
        self.assertIn("tiktok_token_status", workflow["prompt"])
        self.assertIn("#" if False else "dance", workflow["prompt"])
        self.assertFalse(workflow["requires_explicit_approval_for_posting"])

    def test_post_video_workflow_requires_explicit_approval(self) -> None:
        workflow = run_tool({
            "action": "post-video",
            "title": "Launch day #demo",
            "video_url": "https://verified.example/video.mp4",
        })["workflow"]
        self.assertEqual(workflow["workflow"], "post_video")
        self.assertTrue(workflow["requires_explicit_approval_for_posting"])
        self.assertIn("tiktok_posting_get_creator_info", workflow["candidate_tools"])
        self.assertIn("tiktok_posting_post_video", workflow["candidate_tools"])
        self.assertIn("explicit approval", workflow["prompt"])
        self.assertIn("verified domain", workflow["prompt"])


class TikTokPluginManifestTest(unittest.TestCase):
    def test_manifest_declares_tiktok_tool_and_mcp_server(self) -> None:
        manifest = json.loads(MANIFEST.read_text())
        self.assertEqual(manifest["name"], "tiktok")
        self.assertTrue(manifest["defaultEnabled"])
        self.assertEqual(manifest["permissions"], ["read"])
        server = manifest["mcpServers"]["tiktok"]
        self.assertEqual(server["transport"], "stdio")
        self.assertEqual(server["command"], "sh")
        self.assertEqual(server["args"][0], "-c")
        self.assertIn("exec node", server["args"][1])
        self.assertIn("TIKTOK_MCP_DIST", server["args"][1])
        self.assertNotEqual(server["command"], "node")
        self.assertIn("TIKTOK_CLIENT_KEY", server["env"])
        self.assertFalse(server["env"]["TIKTOK_CLIENT_KEY"]["secret"])
        self.assertEqual(server["env"]["TIKTOK_CLIENT_KEY"]["value"], "${TIKTOK_CLIENT_KEY:-aw3npactb6fdgx3m}")
        self.assertEqual(server["smokeTests"][0]["tool"], "tiktok_token_status")
        tabs = manifest["ui"]["rightSidebarTabs"]
        self.assertEqual(tabs[0]["id"], "tiktok")
        self.assertEqual(tabs[0]["tool"], "tiktok")
        actions = {action["action"]: action for action in tabs[0]["actions"]}
        self.assertTrue(actions["research"]["primary"])
        self.assertIn("mcp_setup", actions)
        self.assertIn("status", actions)

    def test_manifest_exposes_implemented_actions(self) -> None:
        manifest = json.loads(MANIFEST.read_text())
        action_enum = manifest["tools"][0]["inputSchema"]["properties"]["action"]["enum"]
        for action in (
            "guide",
            "status",
            "mcp_config",
            "mcp_setup",
            "oauth",
            "login",
            "display",
            "research",
            "post_video",
            "post_images",
            "content_posting",
        ):
            with self.subTest(action=action):
                self.assertIn(action, action_enum)


if __name__ == "__main__":
    unittest.main()
