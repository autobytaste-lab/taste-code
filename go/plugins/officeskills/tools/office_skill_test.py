#!/usr/bin/env python3
from __future__ import annotations

import json
import subprocess
import sys
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
TOOL = ROOT / "tools" / "office_skill.py"
MANIFEST = ROOT / "plugin.json"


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


class OfficeSkillToolTest(unittest.TestCase):
    def test_mcp_setup_reports_plugin_owned_stdio_server(self) -> None:
        result = run_tool({"action": "mcp_setup"})
        self.assertTrue(result["ok"])
        setup = result["setup"]
        self.assertEqual(setup["type"], "office_skills_mcp_setup")
        self.assertEqual(setup["server"], "office-skills-mcp")
        self.assertEqual(setup["transport"], "stdio")
        self.assertTrue(setup["plugin_declared_mcp_server"])
        server = setup["config"]["mcpServers"]["office-skills-mcp"]
        self.assertEqual(server["type"], "stdio")
        self.assertTrue(server["command"].endswith("go/plugins/officeskills/tools/office_skill_mcp_server.py"))
        self.assertEqual(setup["tool_discovery"], {"server": "office-skills-mcp", "tool": "__list_tools"})
        self.assertIn("office_skill_list", setup["status"]["mcp_tools"])
        self.assertTrue(setup["status"]["ready_for_mcp_client"])

    def test_status_is_mcp_client_primary_and_keeps_vendored_skill_metadata(self) -> None:
        status = run_tool({"action": "status"})["status"]
        self.assertEqual(status["source_type"], "vendored")
        self.assertTrue(status["mcp_client_primary"])
        self.assertTrue(status["mcp_server_declared_by_plugin"])
        self.assertEqual(status["mcp_transport"], "stdio")
        self.assertIn("documents", status["skills"])
        self.assertIn("office_skill_run", status["mcp_tools"])


class OfficeSkillManifestTest(unittest.TestCase):
    def test_manifest_exposes_mcp_setup_action_and_declared_server(self) -> None:
        manifest = json.loads(MANIFEST.read_text())
        action_enum = manifest["tools"][0]["inputSchema"]["properties"]["action"]["enum"]
        for action in ("mcp_config", "mcp_setup", "list", "search", "load", "run"):
            self.assertIn(action, action_enum)
        actions = {action["action"]: action for action in manifest["ui"]["rightSidebarTabs"][0]["actions"]}
        self.assertIn("mcp_setup", actions)
        server = manifest["mcpServers"]["office-skills-mcp"]
        self.assertEqual(server["transport"], "stdio")
        self.assertEqual(server["command"], "./tools/office_skill_mcp_server.py")
        smoke_tools = {smoke["tool"] for smoke in server["smokeTests"]}
        self.assertIn("office_skill_run", smoke_tools)


if __name__ == "__main__":
    unittest.main()
