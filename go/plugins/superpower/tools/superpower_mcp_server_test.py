#!/usr/bin/env python3
from __future__ import annotations

import json
import subprocess
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SERVER = ROOT / "bin" / "tastecode-superpower-skills-mcp"
MANIFEST = ROOT / "plugin.json"


def mcp_request(proc: subprocess.Popen, payload: dict) -> dict:
    body = json.dumps(payload).encode()
    proc.stdin.write(f"Content-Length: {len(body)}\r\n\r\n".encode() + body)
    proc.stdin.flush()
    header = proc.stdout.readline().decode()
    if not header.startswith("Content-Length:"):
        stderr = proc.stderr.read().decode(errors="replace") if proc.stderr else ""
        raise AssertionError(f"missing content length header: {header!r} stderr={stderr}")
    length = int(header.split(":", 1)[1].strip())
    proc.stdout.readline()
    return json.loads(proc.stdout.read(length).decode())


class SuperpowerMcpServerTest(unittest.TestCase):
    def test_lists_and_calls_every_manifest_smoke_tool(self) -> None:
        manifest = json.loads(MANIFEST.read_text())
        server_spec = manifest["mcpServers"]["superpower-skills-mcp"]
        self.assertEqual(server_spec["stdio_framing"], "content-length")
        proc = subprocess.Popen([str(SERVER)], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        try:
            init = mcp_request(proc, {"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {}})
            self.assertEqual(init["result"]["serverInfo"]["name"], "superpower-skills-mcp")
            tools = mcp_request(proc, {"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": {}})
            names = {tool["name"] for tool in tools["result"]["tools"]}
            smoke_tools = {test["tool"] for test in server_spec["smokeTests"]}
            self.assertEqual(smoke_tools, names)
            for index, smoke in enumerate(server_spec["smokeTests"], start=3):
                call = mcp_request(proc, {"jsonrpc": "2.0", "id": index, "method": "tools/call", "params": {"name": smoke["tool"], "arguments": smoke.get("input", {})}})
                self.assertNotIn("error", call, smoke["tool"])
                payload = json.loads(call["result"]["content"][0]["text"])
                self.assertTrue(payload["ok"], smoke["tool"])
        finally:
            proc.kill()
            proc.wait(timeout=5)
            assert proc.stdin is not None
            assert proc.stdout is not None
            assert proc.stderr is not None
            proc.stdin.close()
            proc.stdout.close()
            proc.stderr.close()


if __name__ == "__main__":
    unittest.main()
