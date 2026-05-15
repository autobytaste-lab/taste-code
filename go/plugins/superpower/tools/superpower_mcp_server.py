#!/usr/bin/env python3
"""MCP stdio server for bundled Superpowers skills."""
from __future__ import annotations

import json
from pathlib import Path
import sys
from typing import Any, Callable

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "tools"))

import superpower as sp  # noqa: E402


def schema(properties: dict[str, Any] | None = None, required: list[str] | None = None) -> dict[str, Any]:
    result: dict[str, Any] = {"type": "object", "additionalProperties": False, "properties": properties or {}}
    if required:
        result["required"] = required
    return result


TOOLS: list[dict[str, Any]] = [
    {
        "name": "superpower_guide",
        "description": "Return the Superpowers workflow guide and bootstrap skill summary.",
        "inputSchema": schema(),
    },
    {
        "name": "superpower_status",
        "description": "Inspect bundled Superpowers skill availability.",
        "inputSchema": schema(),
    },
    {
        "name": "superpower_list",
        "description": "List bundled Superpowers skills.",
        "inputSchema": schema({"max_results": {"type": "integer", "minimum": 1, "maximum": 50}}),
    },
    {
        "name": "superpower_search",
        "description": "Search bundled Superpowers skill names, descriptions, and content.",
        "inputSchema": schema(
            {
                "query": {"type": "string", "description": "Search query."},
                "max_results": {"type": "integer", "minimum": 1, "maximum": 50},
            },
            ["query"],
        ),
    },
    {
        "name": "superpower_load",
        "description": "Load one bundled Superpowers skill by name.",
        "inputSchema": schema({"name": {"type": "string", "description": "Skill name."}}, ["name"]),
    },
    {
        "name": "superpower_run",
        "description": "Compose a prompt using one bundled Superpowers skill.",
        "inputSchema": schema(
            {
                "name": {"type": "string", "description": "Skill name."},
                "args": {"type": "string", "description": "Optional task or context."},
            },
            ["name"],
        ),
    },
    {
        "name": "superpower_bootstrap",
        "description": "Compose a bootstrap prompt for using Superpowers.",
        "inputSchema": schema({"args": {"type": "string", "description": "Optional task or context."}}),
    },
    {
        "name": "superpower_transformer",
        "description": "Start the Superpower Transformer workflow for a requirement.",
        "inputSchema": schema({"requirement": {"type": "string", "description": "Implementation requirement."}}),
    },
]


def max_results(args: dict[str, Any]) -> int:
    return max(1, min(50, int(args.get("max_results") or 20)))


def payload_for_tool(name: str, args: dict[str, Any]) -> dict[str, Any]:
    handlers: dict[str, Callable[[dict[str, Any]], dict[str, Any]]] = {
        "superpower_guide": lambda a: {"ok": True, "guide": sp.guide(), "bootstrap_skill": sp.read_skill("using-superpowers")},
        "superpower_status": lambda a: {"ok": True, "status": {"source_type": "bundled", "skills_dir": str(sp.SKILLS), "gated_skills": sp.GATED_SKILLS}},
        "superpower_list": lambda a: {"ok": True, "skills": sp.iter_skills()[: max_results(a)]},
        "superpower_search": lambda a: {"ok": True, "matches": sp.search_skills(str(a.get("query") or ""), max_results(a))},
        "superpower_load": lambda a: {"ok": True, "skill": sp.read_skill(str(a.get("name") or ""))},
        "superpower_run": lambda a: {"ok": True, "skill": sp.run_prompt(str(a.get("name") or "using-superpowers"), str(a.get("args") or ""))},
        "superpower_bootstrap": lambda a: {"ok": True, "guide": sp.guide(), "skill": sp.run_prompt("using-superpowers", str(a.get("args") or ""))},
        "superpower_transformer": lambda a: {"ok": True, "workflow": sp.transformer_workflow(str(a.get("requirement") or a.get("args") or a.get("objective") or ""))},
    }
    if name not in handlers:
        raise ValueError(f"unknown tool: {name}")
    return handlers[name](args)


def content(payload: Any) -> dict[str, Any]:
    return {"content": [{"type": "text", "text": json.dumps(payload, ensure_ascii=False, indent=2)}]}


def handle(method: str, params: dict[str, Any]) -> Any:
    if method == "initialize":
        return {
            "protocolVersion": "2025-03-26",
            "capabilities": {"tools": {}},
            "serverInfo": {"name": "superpower-skills-mcp", "version": "0.1.0"},
        }
    if method == "tools/list":
        return {"tools": TOOLS}
    if method == "tools/call":
        name = str(params.get("name") or "")
        args = params.get("arguments") if isinstance(params.get("arguments"), dict) else {}
        return content(payload_for_tool(name, args))
    if method == "notifications/initialized":
        return None
    raise ValueError(f"unsupported method: {method}")


def read_message() -> dict[str, Any] | None:
    line = sys.stdin.buffer.readline()
    if not line:
        return None
    if line.startswith(b"Content-Length:"):
        length = int(line.decode().split(":", 1)[1].strip())
        sys.stdin.buffer.readline()
        body = sys.stdin.buffer.read(length)
        return json.loads(body.decode())
    return json.loads(line.decode())


def write_message(message: dict[str, Any]) -> None:
    body = json.dumps(message, ensure_ascii=False, separators=(",", ":")).encode()
    sys.stdout.buffer.write(f"Content-Length: {len(body)}\r\n\r\n".encode() + body)
    sys.stdout.buffer.flush()


def main() -> None:
    while True:
        request = read_message()
        if request is None:
            return
        if "id" not in request:
            continue
        response: dict[str, Any] = {"jsonrpc": "2.0", "id": request.get("id")}
        try:
            result = handle(str(request.get("method") or ""), request.get("params") if isinstance(request.get("params"), dict) else {})
            response["result"] = result if result is not None else {}
        except Exception as exc:
            response["error"] = {"code": -32000, "message": str(exc)}
        write_message(response)


if __name__ == "__main__":
    main()
