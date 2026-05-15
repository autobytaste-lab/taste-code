#!/usr/bin/env python3
from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
TOOLS = ROOT / "tools"
SUPERPOWER = TOOLS / "superpower.py"

sys.path.insert(0, str(TOOLS))


def run_superpower(payload: dict, workspace: Path) -> dict:
    env = os.environ.copy()
    env["TASTECODE_WORKSPACE"] = str(workspace)
    env["TASTECODE_CWD"] = str(workspace)
    env["TASTECODE_PLUGIN_ROOT"] = str(ROOT)
    proc = subprocess.run(
        [sys.executable, str(SUPERPOWER)],
        input=json.dumps(payload),
        text=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        check=False,
        env=env,
    )
    if proc.returncode != 0:
        raise AssertionError(f"tool failed: stdout={proc.stdout!r} stderr={proc.stderr!r}")
    return json.loads(proc.stdout)


def make_git_repo(root: Path, files: dict[str, str]) -> Path:
    repo = root / "source-repo"
    repo.mkdir()
    for relative, content in files.items():
        path = repo / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")
    subprocess.run(["git", "init"], cwd=repo, check=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    subprocess.run(["git", "config", "user.email", "fixture@example.com"], cwd=repo, check=True)
    subprocess.run(["git", "config", "user.name", "Fixture"], cwd=repo, check=True)
    subprocess.run(["git", "add", "."], cwd=repo, check=True)
    subprocess.run(["git", "commit", "-m", "fixture"], cwd=repo, check=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    return repo


class PluginMcpBuilderStatusTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="plugin-mcp-builder-test-"))

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp)

    def test_status_returns_empty_runs_directory_shape(self) -> None:
        result = run_superpower({"action": "plugin_mcp_status"}, self.tmp)
        self.assertTrue(result["ok"])
        status = result["builder"]
        self.assertEqual(status["state"], "ready")
        self.assertEqual(status["runs"], [])
        self.assertTrue(status["root"].endswith(".tastecode/plugin-mcp-builder"))
        self.assertIn("actions", status)
        self.assertIn("plugin_mcp_build", status["actions"])


class PluginMcpBuilderRepoCacheTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="plugin-mcp-builder-test-"))

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp)

    def test_analyze_rejects_unsafe_repo_url(self) -> None:
        result = run_superpower({"action": "plugin_mcp_analyze_repo", "repo_url": "../../etc/passwd"}, self.tmp)
        self.assertFalse(result["ok"])
        self.assertIn("unsupported repository URL", result["error"])

    def test_analyze_clones_file_repo_into_builder_cache(self) -> None:
        repo = make_git_repo(self.tmp, {"README.md": "# fixture\n"})
        result = run_superpower({"action": "plugin_mcp_analyze_repo", "repo_url": repo.as_uri()}, self.tmp)
        self.assertTrue(result["ok"])
        analysis = result["analysis"]
        clone_path = Path(analysis["clone_path"])
        self.assertTrue(clone_path.is_dir())
        self.assertIn(".tastecode/plugin-mcp-builder/repos", analysis["clone_path"])
        self.assertEqual(analysis["repo_url"], repo.as_uri())
        self.assertRegex(analysis["commit_sha"], r"^[0-9a-f]{40}$")
        self.assertTrue(Path(result["analysis_path"]).is_file())


class PluginMcpBuilderAnalyzerTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="plugin-mcp-builder-test-"))

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp)

    def test_detects_native_mcp_node_repo(self) -> None:
        repo = make_git_repo(self.tmp, {
            "package.json": json.dumps({
                "scripts": {"start": "node server.js"},
                "dependencies": {"@modelcontextprotocol/sdk": "^1.0.0"},
            }),
            "server.js": "import { Server } from '@modelcontextprotocol/sdk/server/index.js';\n// tools/list\n",
            "README.md": "Run with npm start. Tool: list_projects.\n",
        })
        result = run_superpower({"action": "plugin_mcp_analyze_repo", "repo_url": repo.as_uri()}, self.tmp)
        self.assertTrue(result["ok"])
        analysis = result["analysis"]
        self.assertEqual(analysis["strategy"], "native_mcp")
        self.assertEqual(analysis["confidence"], "high")
        self.assertEqual(analysis["detected_runtime"], "node")
        self.assertIn("node", analysis["recommended_command"])
        self.assertTrue(any(item["kind"] == "mcp_signal" for item in analysis["evidence"]))

    def test_detects_cli_wrapper_candidate(self) -> None:
        repo = make_git_repo(self.tmp, {
            "pyproject.toml": "[project]\nname='demo-cli'\n[project.scripts]\ndemo='demo:main'\n",
            "README.md": "Use the CLI with `demo list`. Requires DEMO_API_TOKEN.\n",
        })
        result = run_superpower({"action": "plugin_mcp_analyze_repo", "repo_url": repo.as_uri()}, self.tmp)
        self.assertTrue(result["ok"])
        analysis = result["analysis"]
        self.assertEqual(analysis["strategy"], "wrapper_candidate")
        self.assertEqual(analysis["confidence"], "high")
        self.assertEqual(analysis["detected_runtime"], "python")
        self.assertIn({"name": "DEMO_API_TOKEN", "prompt": "DEMO_API_TOKEN"}, analysis["required_secrets"])

    def test_unsupported_repo_keeps_low_confidence(self) -> None:
        repo = make_git_repo(self.tmp, {"README.md": "# notes only\n"})
        result = run_superpower({"action": "plugin_mcp_analyze_repo", "repo_url": repo.as_uri()}, self.tmp)
        self.assertTrue(result["ok"])
        analysis = result["analysis"]
        self.assertEqual(analysis["strategy"], "unsupported")
        self.assertEqual(analysis["confidence"], "low")
        self.assertEqual(analysis["recommended_command"], [])


class PluginMcpBuilderGenerationTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="plugin-mcp-builder-test-"))

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp)

    def test_generate_bundle_from_native_mcp_analysis(self) -> None:
        repo = make_git_repo(self.tmp, {
            "package.json": json.dumps({"scripts": {"start": "node server.js"}, "dependencies": {"@modelcontextprotocol/sdk": "^1.0.0"}}),
            "server.js": "// @modelcontextprotocol tools/list\n",
        })
        analyzed = run_superpower({"action": "plugin_mcp_analyze_repo", "repo_url": repo.as_uri()}, self.tmp)
        result = run_superpower({"action": "plugin_mcp_generate_bundle", "analysis_path": analyzed["analysis_path"]}, self.tmp)
        self.assertTrue(result["ok"])
        plugin_path = Path(result["plugin_path"])
        manifest = json.loads((plugin_path / "plugin.json").read_text())
        self.assertEqual(manifest["name"], "source-repo")
        self.assertIn("setup/status wrapper", manifest["description"])
        self.assertIn("MCP-provided tools come from declared mcpServers", manifest["description"])
        self.assertTrue(manifest["defaultEnabled"])
        self.assertEqual(len(manifest["tools"]), 1)
        self.assertIn("Local setup/status helper", manifest["tools"][0]["description"])
        self.assertIn("actual MCP tools declared in mcpServers", manifest["tools"][0]["description"])
        self.assertIn("source-repo-mcp", manifest["mcpServers"])
        server = manifest["mcpServers"]["source-repo-mcp"]
        self.assertEqual(server["transport"], "stdio")
        self.assertEqual(server["command"], "npm")
        self.assertEqual(server["args"], ["start"])
        self.assertEqual(server["smokeTests"][0]["tool"], "__list_tools")
        driver_path = plugin_path / "tools" / "source_repo.py"
        self.assertTrue(driver_path.is_file())
        driver_proc = subprocess.run(
            [sys.executable, str(driver_path)],
            input=json.dumps({"action": "status"}),
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=True,
        )
        driver_status = json.loads(driver_proc.stdout)
        self.assertIn("local tool only reports setup/status", driver_status["message"])
        self.assertIn("MCP-provided tools are exposed by the declared mcpServers", driver_status["message"])

    def test_generate_rejects_low_confidence_analysis(self) -> None:
        repo = make_git_repo(self.tmp, {"README.md": "# notes only\n"})
        analyzed = run_superpower({"action": "plugin_mcp_analyze_repo", "repo_url": repo.as_uri()}, self.tmp)
        result = run_superpower({"action": "plugin_mcp_generate_bundle", "analysis_path": analyzed["analysis_path"]}, self.tmp)
        self.assertFalse(result["ok"])
        self.assertIn("low confidence", result["error"])


class PluginMcpBuilderStaticAcceptanceTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="plugin-mcp-builder-test-"))

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp)

    def test_static_acceptance_ready_for_generated_native_plugin(self) -> None:
        repo = make_git_repo(self.tmp, {
            "package.json": json.dumps({"scripts": {"start": "node server.js"}, "dependencies": {"@modelcontextprotocol/sdk": "^1.0.0"}}),
            "server.js": "// @modelcontextprotocol tools/list\n",
        })
        analyzed = run_superpower({"action": "plugin_mcp_analyze_repo", "repo_url": repo.as_uri()}, self.tmp)
        generated = run_superpower({"action": "plugin_mcp_generate_bundle", "analysis_path": analyzed["analysis_path"]}, self.tmp)
        result = run_superpower({"action": "plugin_mcp_acceptance", "plugin_path": generated["plugin_path"]}, self.tmp)
        self.assertTrue(result["ok"])
        report = result["acceptance"]
        self.assertEqual(report["layers"]["static"]["state"], "ready")
        self.assertEqual(report["layers"]["raw_protocol"]["state"], "skipped")
        self.assertEqual(report["layers"]["tastecode_runtime"]["state"], "skipped")
        self.assertTrue(Path(result["acceptance_path"]).is_file())

    def test_static_acceptance_fails_when_secret_value_is_embedded(self) -> None:
        plugin = self.tmp / "bad-plugin"
        (plugin / "tools").mkdir(parents=True)
        (plugin / "tools" / "bad.py").write_text("print('{}')\n", encoding="utf-8")
        manifest = {
            "name": "bad-plugin",
            "version": "0.1.0",
            "permissions": ["read"],
            "tools": [{"name": "bad", "description": "bad", "inputSchema": {"type": "object"}, "command": "./tools/bad.py"}],
            "mcpServers": {
                "bad-mcp": {
                    "transport": "stdio",
                    "command": "node",
                    "args": ["server.js"],
                    "env": {"API_TOKEN": {"secret": True, "required": True, "scope": "user", "value": "sk-live-123456789"}},
                    "smokeTests": [{"name": "list", "tool": "__list_tools", "input": {}, "expect": {"success": True}}],
                }
            },
        }
        (plugin / "plugin.json").write_text(json.dumps(manifest), encoding="utf-8")
        result = run_superpower({"action": "plugin_mcp_acceptance", "plugin_path": str(plugin)}, self.tmp)
        self.assertTrue(result["ok"])
        static = result["acceptance"]["layers"]["static"]
        self.assertEqual(static["state"], "failed")
        self.assertIn("embedded secret value", json.dumps(static))
        self.assertNotIn("sk-live-123456789", json.dumps(result))


class PluginMcpBuilderRawProtocolAcceptanceTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="plugin-mcp-builder-test-"))

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp)

    def test_live_raw_protocol_acceptance_ready_for_fake_server(self) -> None:
        plugin = self.tmp / "fake-plugin"
        tools = plugin / "tools"
        tools.mkdir(parents=True)
        server = tools / "fake_mcp.py"
        server.write_text('''#!/usr/bin/env python3
from __future__ import annotations
import json
import sys

TOOLS = [{"name": "ping", "description": "Ping", "inputSchema": {"type": "object"}}]

def read_msg():
    header = sys.stdin.buffer.readline()
    if not header:
        return None
    if not header.startswith(b"Content-Length:"):
        return json.loads(header.decode())
    length = int(header.decode().split(":", 1)[1].strip())
    sys.stdin.buffer.readline()
    return json.loads(sys.stdin.buffer.read(length).decode())

def write_msg(payload):
    body = json.dumps(payload).encode()
    sys.stdout.buffer.write(f"Content-Length: {len(body)}\\r\\n\\r\\n".encode() + body)
    sys.stdout.buffer.flush()

while True:
    req = read_msg()
    if req is None:
        break
    if "id" not in req:
        continue
    method = req.get("method")
    if method == "initialize":
        result = {"protocolVersion": "2025-03-26", "capabilities": {"tools": {}}, "serverInfo": {"name": "fake", "version": "1"}}
    elif method == "tools/list":
        result = {"tools": TOOLS}
    elif method == "tools/call":
        result = {"content": [{"type": "text", "text": "pong"}]}
    else:
        result = {}
    write_msg({"jsonrpc": "2.0", "id": req.get("id"), "result": result})
''', encoding="utf-8")
        server.chmod(0o755)
        manifest = {
            "name": "fake-plugin",
            "version": "0.1.0",
            "permissions": ["read"],
            "tools": [],
            "mcpServers": {
                "fake": {
                    "transport": "stdio",
                    "command": "./tools/fake_mcp.py",
                    "args": [],
                    "smokeTests": [{"name": "ping", "tool": "ping", "input": {}, "expect": {"success": True, "nonEmpty": True}}],
                }
            },
        }
        (plugin / "plugin.json").write_text(json.dumps(manifest), encoding="utf-8")
        result = run_superpower({"action": "plugin_mcp_acceptance", "plugin_path": str(plugin), "live": True}, self.tmp)
        self.assertTrue(result["ok"])
        raw = result["acceptance"]["layers"]["raw_protocol"]
        self.assertEqual(raw["state"], "ready")
        self.assertIn("initialize succeeded", raw["checks"])
        self.assertIn("smoke call succeeded: ping", raw["checks"])


class PluginMcpBuilderBuildWorkflowTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="plugin-mcp-builder-test-"))

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp)

    def test_build_native_mcp_defaults_to_provider_report_without_plugin_bundle(self) -> None:
        repo = make_git_repo(self.tmp, {
            "package.json": json.dumps({"scripts": {"start": "node server.js"}, "dependencies": {"@modelcontextprotocol/sdk": "^1.0.0"}}),
            "server.js": "// @modelcontextprotocol tools/list\n",
        })
        result = run_superpower({"action": "plugin_mcp_build", "repo_url": repo.as_uri()}, self.tmp)
        self.assertTrue(result["ok"])
        builder = result["builder"]
        self.assertEqual(builder["strategy"], "native_mcp")
        self.assertEqual(builder["artifact_role"], "mcp_provider_report")
        self.assertEqual(builder["state"], "degraded")
        self.assertTrue(Path(builder["analysis_path"]).is_file())
        self.assertTrue(Path(builder["provider_report_path"]).is_file())
        self.assertTrue(Path(builder["provider_guide_path"]).is_file())
        self.assertNotIn("plugin_path", builder)
        provider_report = json.loads(Path(builder["provider_report_path"]).read_text())
        self.assertEqual(provider_report["provider"]["strategy"], "native_mcp")
        self.assertEqual(provider_report["provider"]["server_name"], "source-repo-mcp")
        self.assertEqual(provider_report["mcp_server"]["transport"], "stdio")
        self.assertEqual(provider_report["mcp_server"]["command"], "npm")
        self.assertEqual(provider_report["mcp_server"]["args"], ["start"])
        self.assertEqual(provider_report["layers"]["raw_protocol"]["state"], "skipped")
        self.assertIn("tools/list", " ".join(provider_report["provider"]["discovery"]))
        status = run_superpower({"action": "plugin_mcp_status"}, self.tmp)
        self.assertEqual(status["builder"]["runs"][0]["run_id"], builder["run_id"])
        self.assertIn("provider_report_path", status["builder"]["runs"][0])
        self.assertNotIn("plugin_path", status["builder"]["runs"][0])

    def test_build_native_mcp_with_bundle_true_generates_optional_setup_plugin(self) -> None:
        repo = make_git_repo(self.tmp, {
            "package.json": json.dumps({"scripts": {"start": "node server.js"}, "dependencies": {"@modelcontextprotocol/sdk": "^1.0.0"}}),
            "server.js": "// @modelcontextprotocol tools/list\n",
        })
        result = run_superpower({"action": "plugin_mcp_build", "repo_url": repo.as_uri(), "bundle": True}, self.tmp)
        self.assertTrue(result["ok"])
        builder = result["builder"]
        self.assertEqual(builder["strategy"], "native_mcp")
        self.assertEqual(builder["artifact_role"], "tastecode_setup_wrapper")
        self.assertEqual(builder["state"], "degraded")
        self.assertTrue(Path(builder["plugin_path"]).is_dir())
        self.assertTrue(Path(builder["acceptance_path"]).is_file())
        self.assertNotIn("provider_report_path", builder)

    def test_build_wrapper_candidate_still_generates_fallback_bundle(self) -> None:
        repo = make_git_repo(self.tmp, {
            "pyproject.toml": "[project]\nname='demo-cli'\n[project.scripts]\ndemo='demo:main'\n",
            "README.md": "Use the CLI with `demo list`. Requires DEMO_API_TOKEN.\n",
        })
        result = run_superpower({"action": "plugin_mcp_build", "repo_url": repo.as_uri()}, self.tmp)
        self.assertTrue(result["ok"])
        builder = result["builder"]
        self.assertEqual(builder["strategy"], "wrapper_candidate")
        self.assertEqual(builder["artifact_role"], "tastecode_wrapper_candidate")
        self.assertEqual(builder["state"], "degraded")
        self.assertTrue(Path(builder["plugin_path"]).is_dir())
        self.assertTrue(Path(builder["acceptance_path"]).is_file())
        self.assertNotIn("provider_report_path", builder)


if __name__ == "__main__":
    unittest.main()
