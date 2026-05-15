#!/usr/bin/env python3
"""Minimal MCP stdio server for the local Espressif documents database."""
from __future__ import annotations

import json
import os
from pathlib import Path
import sqlite3
import sys
from typing import Any

DB_PATH = Path(os.environ.get("ESPRESSIF_DB_PATH") or ".tastecode/espressif-documents.sqlite").expanduser()

TOOLS = [
    {
        "name": "espressif_search_docs",
        "description": "Search the local Espressif/ESP32 technical document database.",
        "inputSchema": {
            "type": "object",
            "additionalProperties": False,
            "properties": {
                "query": {"type": "string", "description": "Search query."},
                "limit": {"type": "integer", "minimum": 1, "maximum": 100, "description": "Maximum number of results."},
            },
            "required": ["query"],
        },
    },
    {
        "name": "espressif_get_doc",
        "description": "Fetch one Espressif document row by local database id.",
        "inputSchema": {
            "type": "object",
            "additionalProperties": False,
            "properties": {"id": {"type": "integer", "minimum": 1}},
            "required": ["id"],
        },
    },
    {
        "name": "espressif_stats",
        "description": "Return counts and category summaries for the local Espressif document database.",
        "inputSchema": {"type": "object", "additionalProperties": False, "properties": {}},
    },
]


def connect() -> sqlite3.Connection:
    conn = sqlite3.connect(str(DB_PATH))
    conn.row_factory = sqlite3.Row
    return conn


def row_to_doc(row: sqlite3.Row) -> dict[str, Any]:
    return {key: row[key] for key in row.keys()}


def content(payload: Any) -> dict[str, Any]:
    return {"content": [{"type": "text", "text": json.dumps(payload, ensure_ascii=False, indent=2)}]}


def search_docs(args: dict[str, Any]) -> dict[str, Any]:
    if not DB_PATH.exists():
        return content({"ok": False, "error": f"database not found: {DB_PATH}; run espressif_docs action=synthesize first"})
    query = str(args.get("query") or "").strip()
    if not query:
        return content({"ok": False, "error": "query is required"})
    limit = max(1, min(100, int(args.get("limit") or 10)))
    conn = connect()
    try:
        try:
            rows = conn.execute(
                """SELECT d.*, bm25(documents_fts) AS rank
                   FROM documents_fts f JOIN documents d ON d.id = f.rowid
                   WHERE documents_fts MATCH ?
                   ORDER BY rank LIMIT ?""",
                (query, limit),
            ).fetchall()
        except sqlite3.OperationalError:
            like = f"%{query}%"
            rows = conn.execute(
                "SELECT *, 0.0 AS rank FROM documents WHERE search_text LIKE ? ORDER BY release_date DESC LIMIT ?",
                (like, limit),
            ).fetchall()
        if not rows:
            like = f"%{query}%"
            rows = conn.execute(
                "SELECT *, 0.0 AS rank FROM documents WHERE search_text LIKE ? ORDER BY release_date DESC LIMIT ?",
                (like, limit),
            ).fetchall()
        return content({"ok": True, "query": query, "db_path": str(DB_PATH), "results": [row_to_doc(row) for row in rows]})
    finally:
        conn.close()


def get_doc(args: dict[str, Any]) -> dict[str, Any]:
    if not DB_PATH.exists():
        return content({"ok": False, "error": f"database not found: {DB_PATH}; run espressif_docs action=synthesize first"})
    doc_id = int(args.get("id") or 0)
    conn = connect()
    try:
        row = conn.execute("SELECT * FROM documents WHERE id = ?", (doc_id,)).fetchone()
        return content({"ok": True, "db_path": str(DB_PATH), "document": row_to_doc(row) if row else None})
    finally:
        conn.close()


def stats() -> dict[str, Any]:
    if not DB_PATH.exists():
        return content({"ok": False, "error": f"database not found: {DB_PATH}; run espressif_docs action=synthesize first"})
    conn = connect()
    try:
        total = conn.execute("SELECT COUNT(*) AS n FROM documents").fetchone()["n"]
        series = {row["product_series"]: row["n"] for row in conn.execute("SELECT product_series, COUNT(*) AS n FROM documents GROUP BY product_series ORDER BY n DESC")}
        doc_types = {row["document_type"]: row["n"] for row in conn.execute("SELECT document_type, COUNT(*) AS n FROM documents GROUP BY document_type ORDER BY n DESC")}
        return content({"ok": True, "db_path": str(DB_PATH), "document_count": total, "by_product_series": series, "by_document_type": doc_types})
    finally:
        conn.close()


def handle(method: str, params: dict[str, Any]) -> Any:
    if method == "initialize":
        return {
            "protocolVersion": "2025-03-26",
            "capabilities": {"tools": {}, "resources": {}},
            "serverInfo": {"name": "espressif-docs-mcp", "version": "0.1.0"},
        }
    if method == "tools/list":
        return {"tools": TOOLS}
    if method == "resources/list":
        return {"resources": [{"uri": "espressif://documents/stats", "name": "Espressif document database stats", "mimeType": "application/json"}]}
    if method == "resources/read":
        uri = params.get("uri")
        if uri == "espressif://documents/stats":
            payload = json.loads(stats()["content"][0]["text"])
            return {"contents": [{"uri": uri, "mimeType": "application/json", "text": json.dumps(payload, ensure_ascii=False, indent=2)}]}
        raise ValueError(f"unknown resource: {uri}")
    if method == "tools/call":
        name = params.get("name")
        args = params.get("arguments") if isinstance(params.get("arguments"), dict) else {}
        if name == "espressif_search_docs":
            return search_docs(args)
        if name == "espressif_get_doc":
            return get_doc(args)
        if name == "espressif_stats":
            return stats()
        raise ValueError(f"unknown tool: {name}")
    if method == "notifications/initialized":
        return None
    raise ValueError(f"unsupported method: {method}")


def read_message() -> dict[str, Any] | None:
    line = sys.stdin.buffer.readline()
    if not line:
        return None
    if line.startswith(b"Content-Length:"):
        length = int(line.decode().split(":", 1)[1].strip())
        # consume blank header separator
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
            if request.get("method") == "notifications/initialized":
                continue
            continue
        response: dict[str, Any] = {"jsonrpc": "2.0", "id": request.get("id")}
        try:
            result = handle(request.get("method", ""), request.get("params") if isinstance(request.get("params"), dict) else {})
            response["result"] = result if result is not None else {}
        except Exception as exc:
            response["error"] = {"code": -32000, "message": str(exc)}
        write_message(response)


if __name__ == "__main__":
    main()
