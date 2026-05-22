#!/usr/bin/env python3
from __future__ import annotations

import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

TOOL = Path(__file__).with_name("espressif_docs.py")
MANIFEST = TOOL.parents[1] / "plugin.json"
GO_DIR = TOOL.parents[3]

SAMPLE_CSV = """title,body,version,date,url
ESP32-C3 Datasheet,This document provides the specifications of ESP32-C3 chip series.,v2.4,2026.05.08,https://www.espressif.com/sites/default/files/documentation/esp32-c3_datasheet_en.pdf
ESP-IDF User Guide for ESP32-C3 SDK latest,Programming guide for ESP32-C3 development.,latest,2026.05.15,https://docs.espressif.com/projects/esp-idf/en/latest/esp32c3/index.html
"""


def run_tool(payload: dict, env: dict | None = None) -> dict:
    merged = os.environ.copy()
    if env:
        merged.update(env)
    proc = subprocess.run(
        [sys.executable, str(TOOL)],
        input=json.dumps(payload),
        text=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        check=False,
        env=merged,
    )
    if proc.returncode != 0:
        raise AssertionError(f"tool failed: stdout={proc.stdout!r} stderr={proc.stderr!r}")
    return json.loads(proc.stdout)


def build_go_server(output: Path) -> Path:
    server = output / "tastecode-espressif-docs-mcp"
    proc = subprocess.run(
        ["go", "build", "-o", str(server), "./cmd/tastecode-espressif-docs-mcp"],
        cwd=GO_DIR,
        text=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        check=False,
    )
    if proc.returncode != 0:
        raise AssertionError(f"go build failed: stdout={proc.stdout!r} stderr={proc.stderr!r}")
    return server


def mcp_request(proc: subprocess.Popen, request: dict) -> dict:
    proc.stdin.write((json.dumps(request, separators=(",", ":")) + "\n").encode())
    proc.stdin.flush()
    line = proc.stdout.readline().decode()
    if not line:
        stderr = proc.stderr.read().decode() if proc.stderr else ""
        raise AssertionError(f"empty MCP response; stderr={stderr!r}")
    return json.loads(line)


class EspressifDocsToolTest(unittest.TestCase):
    def test_synthesize_search_and_stats(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            workspace = Path(temp)
            csv_path = workspace / ".tastecode" / "espressif-technical-documents.csv"
            csv_path.parent.mkdir()
            csv_path.write_text(SAMPLE_CSV)
            result = run_tool({"action": "synthesize", "workspace": str(workspace)})
            self.assertEqual(result["synthesis"]["inserted"], 2)
            self.assertTrue((workspace / ".tastecode" / "espressif-documents.sqlite").exists())
            search = run_tool({"action": "search", "workspace": str(workspace), "query": "ESP32-C3 Datasheet"})
            self.assertEqual(search["results"][0]["title"], "ESP32-C3 Datasheet")
            self.assertEqual(search["results"][0]["product_series"], "ESP32-C3")
            stats = run_tool({"action": "stats", "workspace": str(workspace)})["stats"]
            self.assertEqual(stats["document_count"], 2)
            self.assertIn("Guide", stats["by_document_type"])

    def test_status_reports_recovery_before_synthesis(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            status = run_tool({"action": "status", "workspace": temp})["status"]
            self.assertFalse(status["db_present"])
            self.assertFalse(status["ready_for_mcp"])
            self.assertTrue(status["recovery"])

    def test_mcp_server_lists_and_calls_search_tool(self) -> None:
        with tempfile.TemporaryDirectory() as temp:
            workspace = Path(temp)
            csv_path = workspace / ".tastecode" / "espressif-technical-documents.csv"
            csv_path.parent.mkdir()
            csv_path.write_text(SAMPLE_CSV)
            run_tool({"action": "synthesize", "workspace": str(workspace)})
            env = os.environ.copy()
            env["ESPRESSIF_DB_PATH"] = str(workspace / ".tastecode" / "espressif-documents.sqlite")
            server = build_go_server(workspace)
            proc = subprocess.Popen([str(server)], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=env)
            try:
                init = mcp_request(proc, {"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {}})
                self.assertIn("serverInfo", init["result"])
                tools = mcp_request(proc, {"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": {}})
                names = [tool["name"] for tool in tools["result"]["tools"]]
                self.assertIn("espressif_search_docs", names)
                call = mcp_request(proc, {"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": {"name": "espressif_search_docs", "arguments": {"query": "datasheet", "limit": 1}}})
                payload = json.loads(call["result"]["content"][0]["text"])
                self.assertTrue(payload["ok"])
                self.assertEqual(payload["results"][0]["title"], "ESP32-C3 Datasheet")
            finally:
                proc.kill()
                proc.wait(timeout=5)


class EspressifDocsManifestTest(unittest.TestCase):
    def test_manifest_declares_tool_ui_and_mcp(self) -> None:
        manifest = json.loads(MANIFEST.read_text())
        self.assertEqual(manifest["name"], "espressif")
        self.assertEqual(manifest["tools"][0]["name"], "espressif_docs")
        actions = manifest["tools"][0]["inputSchema"]["properties"]["action"]["enum"]
        for action in ("synthesize", "search", "stats", "mcp_setup"):
            self.assertIn(action, actions)
        self.assertEqual(manifest["tools"][0]["requiredPermission"], "workspace-write")
        self.assertIn("espressif-docs-mcp", manifest["mcpServers"])
        server = manifest["mcpServers"]["espressif-docs-mcp"]
        self.assertEqual(server["command"], "./bin/tastecode-espressif-docs-mcp")
        self.assertEqual(server["args"], [])
        self.assertEqual(manifest["ui"]["rightSidebarTabs"][0]["tool"], "espressif_docs")


if __name__ == "__main__":
    unittest.main()
