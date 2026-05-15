#!/usr/bin/env python3
"""Build and query the local Espressif technical document database."""
from __future__ import annotations

import csv
import json
import os
from pathlib import Path
import re
import sqlite3
import sys
from typing import Any
from urllib.parse import urlparse

DEFAULT_CSV = ".tastecode/espressif-technical-documents.csv"
DEFAULT_DB = ".tastecode/espressif-documents.sqlite"
SERVER_NAME = "espressif-docs-mcp"

SERIES_PATTERNS = [
    "ESP32-P4", "ESP32-S3", "ESP32-S2", "ESP32-C61", "ESP32-C6", "ESP32-C5",
    "ESP32-C3", "ESP32-C2", "ESP32-H2", "ESP32", "ESP8266", "ESP8684", "ESP8685", "ESP8089",
]
DOC_TYPE_RULES = [
    ("datasheet", "Datasheet & Errata"),
    ("errata", "Datasheet & Errata"),
    ("reference design", "Reference"),
    ("reference", "Reference"),
    ("user guide", "Guide"),
    ("programming guide", "Guide"),
    ("getting started", "Guide"),
    ("guide", "Guide"),
    ("application note", "Application Note"),
    ("book", "Book"),
]


def fail(message: str) -> None:
    print(json.dumps({"ok": False, "error": message}, ensure_ascii=False))
    sys.exit(1)


def ok(payload: dict[str, Any]) -> None:
    print(json.dumps({"ok": True, **payload}, ensure_ascii=False, indent=2))


def read_input() -> dict[str, Any]:
    raw = sys.stdin.read().strip()
    if not raw:
        return {}
    try:
        value = json.loads(raw)
    except json.JSONDecodeError as exc:
        fail(f"invalid JSON input: {exc}")
    if not isinstance(value, dict):
        fail("input must be a JSON object")
    return value


def workspace_root(data: dict[str, Any]) -> Path:
    return Path(data.get("workspace") or data.get("cwd") or os.environ.get("TASTECODE_WORKSPACE") or os.environ.get("TASTECODE_CWD") or os.getcwd()).expanduser().resolve()


def resolve_path(data: dict[str, Any], key: str, default_rel: str) -> Path:
    value = str(data.get(key) or "").strip()
    if value:
        path = Path(value).expanduser()
        return path if path.is_absolute() else workspace_root(data) / path
    return workspace_root(data) / default_rel


def compact(value: Any) -> str:
    return re.sub(r"\s+", " ", str(value or "")).strip()


def infer_series(title: str, body: str, url: str) -> str:
    haystack = f"{title} {body} {url}".lower()
    for series in SERIES_PATTERNS:
        normalized = series.lower().replace("-", "")
        if series.lower() in haystack or normalized in haystack.replace("-", ""):
            return series
    return "Other"


def infer_doc_type(title: str, body: str) -> str:
    haystack = f"{title} {body}".lower()
    for needle, doc_type in DOC_TYPE_RULES:
        if needle in haystack:
            return doc_type
    if "packaging information" in haystack:
        return "Reference"
    return "Other"


def infer_product(title: str, series: str) -> str:
    match = re.search(r"\b(ESP(?:32|8266|8684|8685|8089)[A-Z0-9\-]*(?:-[A-Z0-9]+)*(?:-[0-9A-Z/]+)?)\b", title)
    if match:
        return match.group(1).rstrip(",")
    return series


def source_host(url: str) -> str:
    try:
        return urlparse(url).netloc
    except Exception:
        return ""


def connect(db_path: Path) -> sqlite3.Connection:
    db_path.parent.mkdir(parents=True, exist_ok=True)
    conn = sqlite3.connect(str(db_path))
    conn.row_factory = sqlite3.Row
    return conn


def create_schema(conn: sqlite3.Connection) -> None:
    conn.executescript(
        """
        PRAGMA journal_mode=WAL;
        CREATE TABLE IF NOT EXISTS metadata (
          key TEXT PRIMARY KEY,
          value TEXT NOT NULL
        );
        CREATE TABLE IF NOT EXISTS documents (
          id INTEGER PRIMARY KEY,
          title TEXT NOT NULL,
          body TEXT NOT NULL,
          version TEXT NOT NULL,
          release_date TEXT NOT NULL,
          url TEXT NOT NULL,
          product_series TEXT NOT NULL,
          part_number TEXT NOT NULL,
          document_type TEXT NOT NULL,
          source_host TEXT NOT NULL,
          search_text TEXT NOT NULL,
          UNIQUE(title, version, release_date, url)
        );
        CREATE VIRTUAL TABLE IF NOT EXISTS documents_fts USING fts5(
          title, body, version, release_date, url, product_series, part_number, document_type,
          content='documents', content_rowid='id'
        );
        CREATE TRIGGER IF NOT EXISTS documents_ai AFTER INSERT ON documents BEGIN
          INSERT INTO documents_fts(rowid, title, body, version, release_date, url, product_series, part_number, document_type)
          VALUES (new.id, new.title, new.body, new.version, new.release_date, new.url, new.product_series, new.part_number, new.document_type);
        END;
        CREATE TRIGGER IF NOT EXISTS documents_ad AFTER DELETE ON documents BEGIN
          INSERT INTO documents_fts(documents_fts, rowid, title, body, version, release_date, url, product_series, part_number, document_type)
          VALUES('delete', old.id, old.title, old.body, old.version, old.release_date, old.url, old.product_series, old.part_number, old.document_type);
        END;
        CREATE TRIGGER IF NOT EXISTS documents_au AFTER UPDATE ON documents BEGIN
          INSERT INTO documents_fts(documents_fts, rowid, title, body, version, release_date, url, product_series, part_number, document_type)
          VALUES('delete', old.id, old.title, old.body, old.version, old.release_date, old.url, old.product_series, old.part_number, old.document_type);
          INSERT INTO documents_fts(rowid, title, body, version, release_date, url, product_series, part_number, document_type)
          VALUES (new.id, new.title, new.body, new.version, new.release_date, new.url, new.product_series, new.part_number, new.document_type);
        END;
        CREATE INDEX IF NOT EXISTS idx_documents_series ON documents(product_series);
        CREATE INDEX IF NOT EXISTS idx_documents_type ON documents(document_type);
        CREATE INDEX IF NOT EXISTS idx_documents_date ON documents(release_date);
        """
    )


def synthesize(data: dict[str, Any]) -> dict[str, Any]:
    csv_path = resolve_path(data, "csv_path", DEFAULT_CSV)
    db_path = resolve_path(data, "db_path", DEFAULT_DB)
    if not csv_path.exists():
        fail(f"CSV input not found: {csv_path}")
    conn = connect(db_path)
    create_schema(conn)
    conn.execute("DELETE FROM documents")
    inserted = 0
    with csv_path.open(newline="", encoding="utf-8") as f:
        reader = csv.DictReader(f)
        for row in reader:
            title = compact(row.get("title"))
            body = compact(row.get("body"))
            version = compact(row.get("version")) or "latest"
            date = compact(row.get("date"))
            url = compact(row.get("url"))
            if not title or not url:
                continue
            series = infer_series(title, body, url)
            doc_type = infer_doc_type(title, body)
            part = infer_product(title, series)
            search_text = " ".join([title, body, version, date, url, series, part, doc_type])
            conn.execute(
                """INSERT OR REPLACE INTO documents
                (title, body, version, release_date, url, product_series, part_number, document_type, source_host, search_text)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)""",
                (title, body, version, date, url, series, part, doc_type, source_host(url), search_text),
            )
            inserted += 1
    conn.execute("INSERT OR REPLACE INTO metadata(key, value) VALUES('source_csv', ?)", (str(csv_path),))
    conn.execute("INSERT OR REPLACE INTO metadata(key, value) VALUES('document_count', ?)", (str(inserted),))
    conn.commit()
    stats_payload = stats_for_conn(conn)
    conn.close()
    return {"type": "espressif_synthesize", "csv_path": str(csv_path), "db_path": str(db_path), "inserted": inserted, "stats": stats_payload}


def row_to_doc(row: sqlite3.Row) -> dict[str, Any]:
    return {k: row[k] for k in row.keys()}


def search_db(db_path: Path, query: str, limit: int) -> list[dict[str, Any]]:
    if not db_path.exists():
        fail(f"database not found: {db_path}; run action=synthesize first")
    conn = connect(db_path)
    create_schema(conn)
    q = compact(query)
    if not q:
        fail("query is required for search")
    try:
        rows = conn.execute(
            """SELECT d.*, bm25(documents_fts) AS rank
               FROM documents_fts f JOIN documents d ON d.id = f.rowid
               WHERE documents_fts MATCH ?
               ORDER BY rank LIMIT ?""",
            (q, limit),
        ).fetchall()
    except sqlite3.OperationalError:
        like = f"%{q}%"
        rows = conn.execute(
            """SELECT *, 0.0 AS rank FROM documents
               WHERE search_text LIKE ? ORDER BY release_date DESC LIMIT ?""",
            (like, limit),
        ).fetchall()
    if not rows:
        like = f"%{q}%"
        rows = conn.execute(
            """SELECT *, 0.0 AS rank FROM documents
               WHERE search_text LIKE ? ORDER BY release_date DESC LIMIT ?""",
            (like, limit),
        ).fetchall()
    docs = [row_to_doc(row) for row in rows]
    conn.close()
    return docs


def get_doc(db_path: Path, doc_id: int) -> dict[str, Any] | None:
    if not db_path.exists():
        fail(f"database not found: {db_path}; run action=synthesize first")
    conn = connect(db_path)
    row = conn.execute("SELECT * FROM documents WHERE id = ?", (doc_id,)).fetchone()
    conn.close()
    return row_to_doc(row) if row else None


def stats_for_conn(conn: sqlite3.Connection) -> dict[str, Any]:
    total = conn.execute("SELECT COUNT(*) AS n FROM documents").fetchone()["n"]
    by_series = {row["product_series"]: row["n"] for row in conn.execute("SELECT product_series, COUNT(*) AS n FROM documents GROUP BY product_series ORDER BY n DESC")}
    by_type = {row["document_type"]: row["n"] for row in conn.execute("SELECT document_type, COUNT(*) AS n FROM documents GROUP BY document_type ORDER BY n DESC")}
    latest = [row_to_doc(row) for row in conn.execute("SELECT id, title, version, release_date, url, product_series, document_type FROM documents ORDER BY release_date DESC, id ASC LIMIT 10")]
    return {"document_count": total, "by_product_series": by_series, "by_document_type": by_type, "latest": latest}


def stats(data: dict[str, Any]) -> dict[str, Any]:
    db_path = resolve_path(data, "db_path", DEFAULT_DB)
    if not db_path.exists():
        fail(f"database not found: {db_path}; run action=synthesize first")
    conn = connect(db_path)
    payload = stats_for_conn(conn)
    payload["db_path"] = str(db_path)
    conn.close()
    return payload


def limit_value(data: dict[str, Any]) -> int:
    raw = data.get("limit", 10)
    try:
        value = int(raw)
    except Exception:
        fail("limit must be an integer")
    return max(1, min(100, value))


def mcp_config(data: dict[str, Any]) -> dict[str, Any]:
    root = workspace_root(data)
    db_path = resolve_path(data, "db_path", DEFAULT_DB)
    server_script = root / "go/plugins/espressif/tools/espressif_mcp_server.py"
    return {
        "mcpServers": {
            SERVER_NAME: {
                "type": "stdio",
                "command": "python3",
                "args": [str(server_script)],
                "env": {"ESPRESSIF_DB_PATH": str(db_path)},
            }
        }
    }


def status(data: dict[str, Any]) -> dict[str, Any]:
    csv_path = resolve_path(data, "csv_path", DEFAULT_CSV)
    db_path = resolve_path(data, "db_path", DEFAULT_DB)
    db_ready = db_path.exists()
    payload = {
        "type": "espressif_docs_status",
        "workspace": str(workspace_root(data)),
        "csv_path": str(csv_path),
        "csv_present": csv_path.exists(),
        "db_path": str(db_path),
        "db_present": db_ready,
        "server": SERVER_NAME,
        "ready_for_mcp": db_ready,
        "recovery": [] if db_ready else ["run espressif_docs with action=synthesize to build the SQLite database"],
    }
    if db_ready:
        payload["stats"] = stats(data)
    return payload


def guide(data: dict[str, Any]) -> dict[str, Any]:
    return {
        "type": "espressif_docs_guide",
        "summary": "Build a local SQLite database from collected Espressif technical document CSV data and expose it through an MCP stdio server.",
        "actions": ["status", "synthesize", "search", "get", "stats", "mcp_setup"],
        "default_csv": str(resolve_path(data, "csv_path", DEFAULT_CSV)),
        "default_db": str(resolve_path(data, "db_path", DEFAULT_DB)),
        "mcp_tools": ["espressif_search_docs", "espressif_get_doc", "espressif_stats"],
        "next_steps": ["Run synthesize after Firecrawl updates the CSV.", "Use mcp_setup to copy stdio server config if needed.", "Discover MCP tools from espressif-docs-mcp before calling them."],
    }


def main() -> None:
    data = read_input()
    action = compact(data.get("action") or "status")
    db_path = resolve_path(data, "db_path", DEFAULT_DB)
    if action == "synthesize":
        ok({"synthesis": synthesize(data)})
    elif action == "search":
        ok({"results": search_db(db_path, compact(data.get("query")), limit_value(data)), "db_path": str(db_path)})
    elif action == "get":
        doc_id = int(data.get("id") or 0)
        if doc_id < 1:
            fail("id is required for get")
        ok({"document": get_doc(db_path, doc_id), "db_path": str(db_path)})
    elif action == "stats":
        ok({"stats": stats(data)})
    elif action == "status":
        ok({"status": status(data)})
    elif action == "mcp_config":
        ok({"config": mcp_config(data)})
    elif action == "mcp_setup":
        current = status(data)
        ok({"mcp_setup": {"type": "espressif_docs_mcp_setup", "server": SERVER_NAME, "config": mcp_config(data), "status": current, "tool_discovery": {"server": SERVER_NAME, "tool": "__list_tools"}}})
    elif action == "guide":
        ok({"guide": guide(data)})
    else:
        fail(f"unsupported action: {action}")


if __name__ == "__main__":
    main()
