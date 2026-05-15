#!/usr/bin/env python3
from __future__ import annotations

import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path


TOOL = Path(__file__).with_name("text_to_cad.py")
MANIFEST = TOOL.parents[1] / "plugin.json"


def run_tool(payload: dict, env: dict | None = None) -> dict:
    merged_env = os.environ.copy()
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


class TextToCadPluginToolTest(unittest.TestCase):
    def test_status_reports_plugin_only_shape(self) -> None:
        result = run_tool({"action": "status"})
        self.assertTrue(result["ok"])
        status = result["status"]
        self.assertEqual(status["shape"], "plugin-only")
        self.assertFalse(status["mcp_applies"])
        self.assertFalse(status["upstream_mcp_server_found"])
        self.assertEqual(status["upstream_analyzed_commit"], "f921990ec5bc9245302ef88835ff91612f032c49")
        self.assertEqual(status["universal_install_command"], "npx agent-skills-cli add earthtojake/text-to-cad")
        self.assertIn("python3_11", status["dependencies"])

    def test_setup_local_writes_helper_without_running_clone(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            result = run_tool({
                "action": "setup_local",
                "workspace": temp,
                "agent": "project",
                "skill": "cad",
            })
            setup = result["setup_local"]
            helper = Path(setup["helper_path"])
            self.assertTrue(helper.exists())
            self.assertTrue(os.access(helper, os.X_OK))
            contents = helper.read_text()
            self.assertIn("git clone", contents)
            self.assertIn("./scripts/install.sh --agent", contents)
            self.assertIn("dry-run-skills", contents)
            self.assertIn("list-skills", contents)
            self.assertIn("TEXT_TO_CAD_INSTALL_FLAGS", contents)
            self.assertEqual(setup["agent"], "project")
            self.assertEqual(setup["skill"], "cad")
            self.assertFalse(Path(temp, "text-to-cad").exists())

    def test_verify_local_reports_acceptance_shape(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            run_tool({"action": "setup_local", "workspace": temp})
            verify = run_tool({"action": "verify_local", "workspace": temp})["verify_local"]
            self.assertTrue(verify["helper_installed"])
            self.assertIn("accepted_for_local_setup", verify)
            self.assertIn("ready_for_cad_runtime", verify)
            self.assertIn("ready_for_cad_explorer", verify)

    def test_generate_builds_source_first_prompt(self) -> None:
        workflow = run_tool({
            "action": "generate",
            "objective": "100 mm flange with six bolt holes",
            "format": "step",
        })["workflow"]
        self.assertEqual(workflow["workflow"], "generate")
        self.assertEqual(workflow["skill"], "cad")
        self.assertIn("Edit source-controlled CAD", workflow["prompt"])
        self.assertIn("Do not invent upstream MCP tools", workflow["prompt"])

    def test_explore_rejects_unsupported_file(self) -> None:
        proc = subprocess.run(
            [sys.executable, str(TOOL)],
            input=json.dumps({"action": "explore", "file": "notes.txt"}),
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )
        self.assertNotEqual(proc.returncode, 0)
        payload = json.loads(proc.stdout)
        self.assertFalse(payload["ok"])
        self.assertIn("CAD Explorer supported", payload["error"])

    def test_install_plan_uses_upstream_installer_command(self) -> None:
        plan = run_tool({"action": "install_skills", "agent": "codex", "skill": "cad"})["install_plan"]
        self.assertEqual(plan["command"], "./scripts/install.sh --agent codex --skill cad")
        self.assertEqual(plan["dry_run_command"], "./scripts/install.sh --agent codex --skill cad --dry-run")
        self.assertEqual(plan["universal_install_command"], "npx agent-skills-cli add earthtojake/text-to-cad")
        self.assertIn("--dry-run", plan["prompt"])
        self.assertIn("--list", plan["installer_options"])
        self.assertIn("Restart", plan["prompt"])


class TextToCadPluginManifestTest(unittest.TestCase):
    def test_manifest_exposes_actions_and_permissions(self) -> None:
        manifest = json.loads(MANIFEST.read_text())
        tools = {tool["name"]: tool for tool in manifest["tools"]}
        self.assertEqual(manifest["name"], "text-to-cad")
        self.assertEqual(manifest["permissions"], ["read", "write"])
        actions = tools["text_to_cad"]["inputSchema"]["properties"]["action"]["enum"]
        for action in ("guide", "status", "install_skills", "setup_local", "verify_local", "generate", "explore", "urdf"):
            self.assertIn(action, actions)
        self.assertEqual(tools["text_to_cad"]["requiredPermission"], "read-only")
        self.assertEqual(tools["text_to_cad_setup"]["requiredPermission"], "workspace-write")
        self.assertNotIn("mcpServers", manifest)

    def test_manifest_declares_compact_right_panel_tab(self) -> None:
        manifest = json.loads(MANIFEST.read_text())
        tab = manifest["ui"]["rightSidebarTabs"][0]
        self.assertEqual(tab["id"], "text-to-cad")
        self.assertEqual(tab["tool"], "text_to_cad")
        self.assertFalse(tab["defaultOpen"])
        actions = {action["action"]: action for action in tab["actions"]}
        self.assertTrue(actions["generate"]["primary"])
        self.assertIn("explore", actions)
        self.assertIn("install_skills", actions)
        self.assertEqual(actions["setup_local"]["tool"], "text_to_cad_setup")
        self.assertIn("verify_local", actions)


if __name__ == "__main__":
    unittest.main()
