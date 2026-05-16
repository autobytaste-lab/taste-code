#!/usr/bin/env python3
"""Independent TasteCode Office Skills plugin tool.

Loads vendored office/productivity skills from this plugin's assets/skills tree.
It intentionally uses only vendored plugin assets at runtime.
"""

from __future__ import annotations

from dataclasses import dataclass
import json
import os
from pathlib import Path
import re
import sys

ROOT = Path(os.environ.get("TASTECODE_PLUGIN_ROOT") or Path(__file__).resolve().parents[1])
SKILLS = ROOT / "assets" / "skills"
SERVER_NAME = "office-skills-mcp"
SERVER_COMMAND = "./tools/office_skill_mcp_server.py"
MCP_TOOL_NAMES = [
    "office_skill_guide",
    "office_skill_status",
    "office_skill_list",
    "office_skill_search",
    "office_skill_load",
    "office_skill_run",
]


@dataclass(frozen=True)
class SkillEntry:
    name: str
    path: Path
    root: Path


def fail(message: str) -> None:
    print(json.dumps({"ok": False, "error": message}, ensure_ascii=False))
    sys.exit(1)


def ok(payload: dict) -> None:
    print(json.dumps({"ok": True, **payload}, ensure_ascii=False, indent=2))


def read_input() -> dict:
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


def clean_name(name: str) -> str:
    name = (name or "").strip()
    if name.endswith(".md"):
        name = name[:-3]
    name = name.replace("\\", "/")
    if "/" in name or name in {"", ".", ".."}:
        fail("skill name must be a simple skill directory name")
    return name


def parse_front_matter(content: str) -> tuple[dict, str]:
    if not content.startswith("---\n"):
        return {}, content
    end = content.find("\n---\n", 4)
    if end == -1:
        return {}, content
    raw = content[4:end].strip()
    body = content[end + 5 :]
    meta: dict[str, str] = {}
    for line in raw.splitlines():
        key, sep, value = line.partition(":")
        if not sep:
            continue
        meta[key.strip()] = value.strip().strip('"').strip("'")
    return meta, body


def discover() -> list[SkillEntry]:
    if not SKILLS.is_dir():
        return []
    entries: list[SkillEntry] = []
    for path in sorted(SKILLS.glob("*/SKILL.md")):
        entries.append(SkillEntry(name=clean_name(path.parent.name), path=path, root=SKILLS))
    return entries


def entry_summary(entry: SkillEntry, include_content: bool = False) -> dict:
    content = entry.path.read_text(encoding="utf-8")
    meta, _ = parse_front_matter(content)
    summary = {
        "type": "skill",
        "name": entry.name,
        "path": str(entry.path.relative_to(ROOT)),
        "description": meta.get("description", ""),
        "source_type": "vendored",
        "source_root": str(SKILLS.relative_to(ROOT)),
    }
    if include_content:
        summary["content"] = content
    return summary


def find_entry(name: str) -> SkillEntry:
    clean = clean_name(name)
    for entry in discover():
        if entry.name == clean:
            return entry
    fail(f"office skill not found: {name}")


def list_skills(max_results: int) -> list[dict]:
    return [entry_summary(entry) for entry in discover()[:max_results]]


def search_skills(query: str, max_results: int) -> list[dict]:
    terms = [term for term in re.split(r"\s+", str(query or "").lower().strip()) if term]
    if not terms:
        return list_skills(max_results)
    matches: list[dict] = []
    for entry in discover():
        content = entry.path.read_text(encoding="utf-8")
        summary = entry_summary(entry)
        haystack = f"{summary['name']}\n{summary.get('description', '')}\n{content}".lower()
        if all(term in haystack for term in terms):
            preview = ""
            for line in content.splitlines():
                if any(term in line.lower() for term in terms):
                    preview = line.strip()
                    break
            matches.append({**summary, "preview": preview})
    return matches[:max_results]


def load_skill(name: str) -> dict:
    return entry_summary(find_entry(name), include_content=True)


def run_skill(name: str, args: str) -> dict:
    skill = load_skill(name)
    prompt = (
        f"Use the vendored Office skill `{skill['name']}` for this work.\n\n"
        f"Skill source: `{skill['path']}`\n\n"
        f"{skill['content'].strip()}\n"
    )
    task = str(args or "").strip()
    if task:
        prompt += f"\n\nTask/context:\n{task}\n"
    return {**skill, "prompt": prompt}


def mcp_config() -> dict:
    return {
        "mcpServers": {
            SERVER_NAME: {
                "type": "stdio",
                "command": str(ROOT / "tools" / "office_skill_mcp_server.py"),
                "args": [],
            }
        }
    }


def status_payload() -> dict:
    skills = discover()
    server_path = ROOT / "tools" / "office_skill_mcp_server.py"
    ready = SKILLS.is_dir() and server_path.is_file()
    return {
        "source_type": "vendored",
        "skills_dir": str(SKILLS),
        "skills_dir_exists": SKILLS.is_dir(),
        "skill_count": len(skills),
        "skills": [entry.name for entry in skills],
        "independent_of_superpower": True,
        "runtime_cache_discovery": False,
        "mcp_client_primary": True,
        "mcp_server_declared_by_plugin": True,
        "mcp_server": SERVER_NAME,
        "mcp_transport": "stdio",
        "mcp_command": SERVER_COMMAND,
        "mcp_command_exists": server_path.is_file(),
        "mcp_tools": MCP_TOOL_NAMES,
        "ready_for_mcp_client": ready,
        "recovery": [] if ready else [
            *([] if SKILLS.is_dir() else [f"restore bundled Office skills under {SKILLS}"]),
            *([] if server_path.is_file() else [f"restore MCP server script at {server_path}"]),
            "restart TasteCode after changing plugin files or MCP settings",
        ],
    }


def mcp_setup() -> dict:
    return {
        "type": "office_skills_mcp_setup",
        "server": SERVER_NAME,
        "transport": "stdio",
        "plugin_declared_mcp_server": True,
        "config": mcp_config(),
        "status": status_payload(),
        "tool_discovery": {"server": SERVER_NAME, "tool": "__list_tools"},
        "tool_examples": [
            {"tool": "office_skill_list", "arguments": {"max_results": 10}},
            {"tool": "office_skill_search", "arguments": {"query": "docx", "max_results": 5}},
            {"tool": "office_skill_load", "arguments": {"name": "documents"}},
            {"tool": "office_skill_run", "arguments": {"name": "spreadsheets", "args": "analyze this workbook"}},
        ],
        "notes": [
            "When installed as a plugin, TasteCode starts this declared MCP server and exposes its tools through the MCP client.",
            "The direct office_skill tool remains available for setup/status and compatibility.",
        ],
    }


def guide() -> str:
    names = [entry.name for entry in discover()]
    lines = [
        "Office Skills",
        "",
        f"Bundled skills directory: {SKILLS.relative_to(ROOT)}",
        "This is an independent TasteCode plugin, not part of Superpower.",
        "Skills are vendored into the TasteCode codebase and no external skill discovery is used at runtime.",
        "The plugin declares an MCP stdio server so TasteCode can use Office skills through its MCP client.",
        "",
        "Use `office_skill` with actions: mcp_setup, mcp_config, list, search, load, run, status.",
        f"Discover live MCP tools with server `{SERVER_NAME}` and tool `__list_tools`.",
    ]
    if names:
        lines.extend(["", "Available skills:"])
        lines.extend(f"- {name}" for name in names)
    return "\n".join(lines)


def main() -> None:
    data = read_input()
    action = str(data.get("action") or "guide").strip().lower()
    max_results = int(data.get("max_results") or 20)
    max_results = max(1, min(max_results, 50))

    if action == "guide":
        ok({"guide": guide(), "skills": list_skills(max_results)})
    elif action == "status":
        ok({"status": status_payload()})
    elif action == "mcp_config":
        ok({"config": mcp_config()})
    elif action == "mcp_setup":
        ok({"setup": mcp_setup()})
    elif action == "list":
        ok({"skills": list_skills(max_results)})
    elif action == "search":
        query = str(data.get("query") or data.get("objective") or data.get("args") or "")
        ok({"matches": search_skills(query, max_results)})
    elif action == "load":
        ok({"skill": load_skill(str(data.get("name") or ""))})
    elif action == "run":
        ok({"skill": run_skill(str(data.get("name") or ""), str(data.get("args") or data.get("objective") or ""))})
    else:
        fail(f"unknown action: {action}")


if __name__ == "__main__":
    main()
