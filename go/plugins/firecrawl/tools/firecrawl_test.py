#!/usr/bin/env python3
from __future__ import annotations

import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path


TOOL = Path(__file__).with_name("firecrawl.py")
MANIFEST = TOOL.parents[1] / "plugin.json"


def run_tool(payload: dict, env: dict | None = None) -> dict:
    merged_env = os.environ.copy()
    merged_env.pop("FIRECRAWL_API_KEY", None)
    merged_env.pop("FIRECRAWL_API_URL", None)
    if env:
        merged_env.update(env)
    proc = subprocess.run(
        [sys.executable, str(TOOL)],
        input=json.dumps(payload),
        text=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        check=False,
        env=merged_env,
    )
    if proc.returncode != 0:
        raise AssertionError(f"tool failed: stdout={proc.stdout!r} stderr={proc.stderr!r}")
    return json.loads(proc.stdout)


class FirecrawlPluginToolTest(unittest.TestCase):
    def test_status_does_not_print_token(self) -> None:
        result = run_tool({"action": "status"}, {"FIRECRAWL_API_KEY": "fc_secret"})
        self.assertTrue(result["ok"])
        encoded = json.dumps(result)
        self.assertNotIn("fc_secret", encoded)
        self.assertTrue(result["status"]["token_present"])
        self.assertTrue(result["status"]["mcp_server_configured_by_default"])
        self.assertEqual(result["status"]["token_env"], "FIRECRAWL_API_KEY")
        self.assertEqual(result["status"]["mcp_transport"], "http")
        self.assertEqual(result["status"]["mcp_url"], "https://mcp.firecrawl.dev/v2/mcp")

    def test_status_defaults_to_cloud_api_when_url_unset(self) -> None:
        result = run_tool({"action": "status"}, {"FIRECRAWL_API_KEY": "fc_secret"})
        self.assertTrue(result["ok"])
        status = result["status"]
        self.assertEqual(status["api_url"], "https://api.firecrawl.dev")
        self.assertFalse(status["using_local_api_url"])
        self.assertIsNone(status["local_api_reachable"])

    def test_status_warns_when_local_api_url_is_unreachable(self) -> None:
        result = run_tool({
            "action": "status",
        }, {
            "FIRECRAWL_API_KEY": "fc_secret",
            "FIRECRAWL_API_URL": "http://127.0.0.1:1",
        })
        status = result["status"]
        self.assertTrue(status["using_local_api_url"])
        self.assertFalse(status["local_api_reachable"])
        self.assertFalse(status["ready_for_live_mcp"])
        self.assertTrue(any("not reachable" in item for item in status["recovery"]))

    def test_mcp_config_uses_hosted_firecrawl_mcp_endpoint(self) -> None:
        config = run_tool({"action": "mcp_config"})["config"]
        server = config["mcpServers"]["firecrawl-mcp"]
        self.assertEqual(server["type"], "http")
        self.assertEqual(server["url"], "https://mcp.firecrawl.dev/v2/mcp")
        self.assertIn("FIRECRAWL_API_KEY", server["headers_helper"])
        self.assertIn("Authorization", server["headers_helper"])
        self.assertNotIn("command", server)

    def test_local_mcp_config_includes_api_url(self) -> None:
        config = run_tool({"action": "mcp_config", "local": True})["config"]
        server = config["mcpServers"]["firecrawl-mcp"]
        env = server["env"]
        self.assertEqual(server["type"], "stdio")
        self.assertEqual(server["command"], "npx")
        self.assertEqual(server["args"], ["-y", "firecrawl-mcp"])
        self.assertIn("FIRECRAWL_API_URL", env)
        self.assertIn("localhost", env["FIRECRAWL_API_URL"])

    def test_mcp_setup_returns_hosted_config_with_local_fallback(self) -> None:
        setup = run_tool({"action": "mcp_setup"}, {"FIRECRAWL_API_KEY": "fc_secret"})["setup"]
        self.assertEqual(setup["transport"], "http")
        self.assertEqual(setup["url"], "https://mcp.firecrawl.dev/v2/mcp")
        hosted = setup["config"]["mcpServers"]["firecrawl-mcp"]
        local = setup["local_fallback_config"]["mcpServers"]["firecrawl-mcp"]
        self.assertEqual(hosted["type"], "http")
        self.assertEqual(local["type"], "stdio")
        self.assertIn("FIRECRAWL_API_KEY", hosted["headers_helper"])

    def test_self_host_setup_writes_helper_and_settings_without_secret(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            workspace = Path(temp)
            result = run_tool({
                "action": "self_host_setup",
                "workspace": str(workspace),
                "create_local_key": True,
            })
            setup = result["self_host_setup"]
            helper = Path(setup["helper"]["helper_path"])
            settings = Path(setup["settings_path"])
            key_file = Path(setup["api_key_file"])
            self.assertTrue(helper.exists())
            self.assertTrue(os.access(helper, os.X_OK))
            self.assertTrue(settings.exists())
            self.assertTrue(key_file.exists())
            settings_data = json.loads(settings.read_text())
            self.assertTrue(settings_data["webUI"]["autoStartFirecrawlLocal"])
            env = settings_data["mcpServers"]["firecrawl-mcp"]["env"]
            self.assertIn("localhost", env["FIRECRAWL_API_URL"])
            encoded = json.dumps(result)
            self.assertNotIn(key_file.read_text().strip(), encoded)
            self.assertTrue(setup["verification"]["accepted_for_self_host_setup"])

    def test_self_host_verify_reports_acceptance_shape(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            workspace = Path(temp)
            run_tool({"action": "self_host_setup", "workspace": str(workspace)})
            verify = run_tool({"action": "self_host_verify", "workspace": str(workspace)})["self_host_verify"]
            self.assertTrue(verify["helper_installed"])
            self.assertTrue(verify["local_mcp_configured"])
            self.assertIn("ready_for_live_self_host_mcp", verify)

    def test_scrape_builds_mcp_first_prompt(self) -> None:
        workflow = run_tool({
            "action": "scrape",
            "url": "firecrawl.dev",
            "formats": ["markdown", "screenshot"],
            "objective": "capture product copy",
        })["workflow"]
        self.assertEqual(workflow["workflow"], "scrape")
        self.assertEqual(workflow["url"], "https://firecrawl.dev")
        self.assertIn("__list_tools", workflow["prompt"])
        self.assertIn("Respect robots.txt", workflow["prompt"])
        self.assertIn("FIRECRAWL_API_KEY", workflow["prompt"])

    def test_bad_limit_is_rejected_with_structured_error(self) -> None:
        proc = subprocess.run(
            [sys.executable, str(TOOL)],
            input=json.dumps({"action": "crawl", "url": "https://example.com", "limit": 0}),
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )
        self.assertNotEqual(proc.returncode, 0)
        payload = json.loads(proc.stdout)
        self.assertFalse(payload["ok"])
        self.assertIn("limit must be a positive integer", payload["error"])


class FirecrawlPluginManifestTest(unittest.TestCase):
    def test_manifest_exposes_actions_and_read_only_permission(self) -> None:
        manifest = json.loads(MANIFEST.read_text())
        tools = {tool["name"]: tool for tool in manifest["tools"]}
        tool = tools["firecrawl"]
        actions = tool["inputSchema"]["properties"]["action"]["enum"]
        for action in ("guide", "status", "mcp_config", "mcp_setup", "self_host_plan", "self_host_setup", "self_host_verify", "search", "scrape", "crawl", "map", "agent"):
            self.assertIn(action, actions)
        self.assertEqual(tool["requiredPermission"], "read-only")
        self.assertEqual(tools["firecrawl_setup"]["requiredPermission"], "workspace-write")
        self.assertEqual(manifest["permissions"], ["read", "write"])

    def test_manifest_declares_plugin_owned_hosted_mcp_server(self) -> None:
        manifest = json.loads(MANIFEST.read_text())
        server = manifest["mcpServers"]["firecrawl-mcp"]
        self.assertEqual(server["transport"], "http")
        self.assertEqual(server["url"], "https://mcp.firecrawl.dev/v2/mcp")
        self.assertIn("FIRECRAWL_API_KEY", server["headersHelper"])
        self.assertIn("Authorization", server["headersHelper"])
        self.assertNotIn("command", server)
        self.assertNotIn("env", server)
        self.assertEqual(server["smokeTests"][0]["tool"], "firecrawl_map")

    def test_manifest_declares_compact_right_panel_tab(self) -> None:
        manifest = json.loads(MANIFEST.read_text())
        tab = manifest["ui"]["rightSidebarTabs"][0]
        self.assertEqual(tab["id"], "firecrawl")
        self.assertEqual(tab["tool"], "firecrawl")
        self.assertFalse(tab["defaultOpen"])
        actions = {action["action"]: action for action in tab["actions"]}
        self.assertTrue(actions["scrape"]["primary"])
        self.assertIn("search", actions)
        self.assertIn("crawl", actions)
        self.assertIn("mcp_setup", actions)
        self.assertIn("self_host_plan", actions)
        self.assertEqual(actions["self_host_setup"]["tool"], "firecrawl_setup")
        self.assertIn("self_host_verify", actions)


if __name__ == "__main__":
    unittest.main()
