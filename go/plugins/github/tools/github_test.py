#!/usr/bin/env python3
from __future__ import annotations

import json
import os
import subprocess
import sys
import unittest
from pathlib import Path


TOOL = Path(__file__).with_name("github.py")
MANIFEST = TOOL.parents[1] / "plugin.json"


def run_tool(payload: dict, env: dict | None = None) -> dict:
    merged_env = os.environ.copy()
    merged_env.pop("GITHUB_PERSONAL_ACCESS_TOKEN", None)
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


class GitHubPluginToolTest(unittest.TestCase):
    def test_status_does_not_print_token(self) -> None:
        result = run_tool({"action": "status"}, {"GITHUB_PERSONAL_ACCESS_TOKEN": "ghp_secret"})
        self.assertTrue(result["ok"])
        encoded = json.dumps(result)
        self.assertNotIn("ghp_secret", encoded)
        self.assertTrue(result["status"]["token_present"])
        self.assertEqual(result["status"]["token_env"], "GITHUB_PERSONAL_ACCESS_TOKEN")
        self.assertEqual(result["status"]["token_alias_env"], "GITHUB_PAT_TOKEN")
        self.assertEqual(result["status"]["mcp_transport"], "http")
        self.assertIn("repos", [item["name"] for item in result["status"]["available_toolsets"]])
        self.assertEqual(
            result["status"]["default_toolsets"],
            ["context", "repos", "issues", "pull_requests", "users"],
        )

    def test_mcp_config_matches_hosted_server_shape(self) -> None:
        result = run_tool({"action": "mcp_config"})
        config = result["config"]
        github = config["mcpServers"]["github"]
        self.assertEqual(github["type"], "http")
        self.assertEqual(github["url"], "https://api.githubcopilot.com/mcp/")
        self.assertEqual(github["oauth"], {"xaa": True})
        self.assertNotIn("headers_helper", github)
        self.assertEqual(result["metadata"]["toolsets_header"], "X-MCP-Toolsets")
        self.assertEqual(result["metadata"]["lockdown_header"], "X-MCP-Lockdown")
        self.assertIn(
            "github_support_docs_search",
            [item["name"] for item in result["metadata"]["toolsets"]],
        )

    def test_mcp_config_supports_insiders_path_mode(self) -> None:
        result = run_tool({"action": "mcp_config", "insiders": True})
        github = result["config"]["mcpServers"]["github"]
        self.assertEqual(github["url"], "https://api.githubcopilot.com/mcp/insiders")
        self.assertNotIn("headers", github)
        self.assertTrue(result["options"]["insiders"])
        self.assertEqual(result["metadata"]["insiders_header"], "X-MCP-Insiders")
        self.assertEqual(result["metadata"]["insiders_url"], "https://api.githubcopilot.com/mcp/insiders")

    def test_mcp_config_supports_toolset_readonly_insiders_path_mode(self) -> None:
        result = run_tool({
            "action": "mcp_config",
            "toolset": "issues",
            "read_only": True,
            "insiders": True,
        })
        github = result["config"]["mcpServers"]["github"]
        self.assertEqual(github["url"], "https://api.githubcopilot.com/mcp/x/issues/readonly/insiders")
        self.assertNotIn("headers", github)

    def test_mcp_config_supports_insiders_header_mode(self) -> None:
        result = run_tool({
            "action": "mcp_config",
            "insiders_header": True,
            "readonly_header": True,
            "toolsets": "repos,issues",
            "lockdown": True,
        })
        github = result["config"]["mcpServers"]["github"]
        self.assertEqual(github["url"], "https://api.githubcopilot.com/mcp/")
        self.assertEqual(github["headers"]["X-MCP-Insiders"], "true")
        self.assertEqual(github["headers"]["X-MCP-Readonly"], "true")
        self.assertEqual(github["headers"]["X-MCP-Toolsets"], "repos,issues")
        self.assertEqual(github["headers"]["X-MCP-Lockdown"], "true")

    def test_issue_plan_builds_mcp_first_prompt(self) -> None:
        workflow = run_tool({
            "action": "issue_plan",
            "repository": "https://github.com/example/project.git",
            "issue": "42",
            "objective": "fix the login bug",
        })["workflow"]
        self.assertEqual(workflow["workflow"], "issue_plan")
        self.assertEqual(workflow["repository"], "example/project")
        self.assertIn("__list_tools", workflow["prompt"])
        self.assertIn("Ask before posting comments", workflow["prompt"])

    def test_bad_repository_is_rejected_with_structured_error(self) -> None:
        proc = subprocess.run(
            [sys.executable, str(TOOL)],
            input=json.dumps({"action": "issue_plan", "repository": "not a repo"}),
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )
        self.assertNotEqual(proc.returncode, 0)
        payload = json.loads(proc.stdout)
        self.assertFalse(payload["ok"])
        self.assertIn("repository must be owner/name", payload["error"])


class GitHubPluginManifestTest(unittest.TestCase):
    def test_manifest_exposes_actions_and_read_only_permission(self) -> None:
        manifest = json.loads(MANIFEST.read_text())
        tool = manifest["tools"][0]
        actions = tool["inputSchema"]["properties"]["action"]["enum"]
        for action in ("guide", "status", "mcp_config", "mcp_setup", "issue_plan", "pr_review", "release_notes"):
            self.assertIn(action, actions)
        self.assertEqual(tool["requiredPermission"], "read-only")
        self.assertEqual(manifest["permissions"], ["read"])
        server = manifest["mcpServers"]["github"]
        self.assertEqual(server["transport"], "http")
        self.assertEqual(server["url"], "https://api.githubcopilot.com/mcp/")
        self.assertEqual(server["oauth"], {"xaa": True})
        self.assertEqual(server["smokeTests"][0]["tool"], "get_me")
        self.assertEqual(server["toolsetsHeader"], "X-MCP-Toolsets")
        self.assertEqual(server["insidersHeader"], "X-MCP-Insiders")
        self.assertEqual(server["insidersUrl"], "https://api.githubcopilot.com/mcp/insiders")
        self.assertIn("/x/{toolset}/readonly/insiders", server["pathPatterns"])
        self.assertEqual(server["defaultToolsets"], ["context", "repos", "issues", "pull_requests", "users"])
        properties = tool["inputSchema"]["properties"]
        for prop in ("insiders", "insiders_header", "read_only", "readonly_header", "toolset", "toolsets"):
            self.assertIn(prop, properties)
        names = [item["name"] for item in server["toolsets"]]
        for toolset in ("all", "context", "repos", "issues", "pull_requests", "copilot_spaces", "github_support_docs_search"):
            self.assertIn(toolset, names)

    def test_manifest_declares_compact_right_panel_tab(self) -> None:
        manifest = json.loads(MANIFEST.read_text())
        tab = manifest["ui"]["rightSidebarTabs"][0]
        self.assertEqual(tab["id"], "github")
        self.assertEqual(tab["tool"], "github")
        self.assertFalse(tab["defaultOpen"])
        actions = {action["action"]: action for action in tab["actions"]}
        self.assertTrue(actions["issue_plan"]["primary"])
        self.assertIn("pr_review", actions)
        self.assertIn("release_notes", actions)
        self.assertIn("mcp_setup", actions)


if __name__ == "__main__":
    unittest.main()
