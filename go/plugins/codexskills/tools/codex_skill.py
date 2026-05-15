#!/usr/bin/env python3
"""Independent TasteCode plugin tool for Codex plugin-cache skills.

Discovers SKILL.md files under /Users/dev/.codex/plugins/cache and exposes them
without routing through or depending on the Superpower plugin.
"""

from __future__ import annotations

from dataclasses import dataclass
import json
import os
from pathlib import Path
import re
import sys

DEFAULT_CACHE_ROOT = Path("/Users/dev/.codex/plugins/cache")


@dataclass(frozen=True)
class SkillEntry:
    name: str
    path: Path
    cache_root: Path
    plugin_package: str
    publisher: str
    version: str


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
        fail("skill name must be a simple skill name")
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


def cache_root_from_input(data: dict) -> Path:
    raw = data.get("cache_root") or os.environ.get("TASTECODE_CODEX_SKILL_CACHE") or str(DEFAULT_CACHE_ROOT)
    root = Path(str(raw)).expanduser()
    try:
        return root.resolve()
    except OSError:
        return root


def collision_safe_name(path: Path, root: Path, used: set[str]) -> str:
    base = clean_name(path.parent.name)
    if base not in used:
        return base
    try:
        parts = path.relative_to(root).parts
    except ValueError:
        parts = ()
    # Expected: publisher/plugin/version/skills/skill/SKILL.md
    if len(parts) >= 6 and parts[-3] == "skills":
        candidate = clean_name(f"{parts[1]}-{base}")
    elif len(parts) >= 2:
        candidate = clean_name(f"{parts[0]}-{base}")
    else:
        candidate = clean_name(f"codex-{base}")
    if candidate not in used:
        return candidate
    index = 2
    while f"{candidate}-{index}" in used:
        index += 1
    return f"{candidate}-{index}"


def discover(root: Path) -> list[SkillEntry]:
    if not root.is_dir():
        return []
    entries: list[SkillEntry] = []
    used: set[str] = set()
    for path in sorted(root.glob("**/SKILL.md")):
        if not path.is_file():
            continue
        name = collision_safe_name(path, root, used)
        used.add(name)
        publisher = ""
        plugin_package = ""
        version = ""
        try:
            parts = path.relative_to(root).parts
            if len(parts) >= 6 and parts[-3] == "skills":
                publisher, plugin_package, version = parts[0], parts[1], parts[2]
        except ValueError:
            pass
        entries.append(
            SkillEntry(
                name=name,
                path=path,
                cache_root=root,
                plugin_package=plugin_package,
                publisher=publisher,
                version=version,
            )
        )
    return entries


def entry_summary(entry: SkillEntry, include_content: bool = False) -> dict:
    content = entry.path.read_text(encoding="utf-8")
    meta, _ = parse_front_matter(content)
    summary = {
        "type": "skill",
        "name": entry.name,
        "path": str(entry.path),
        "description": meta.get("description", ""),
        "source_type": "codex-cache",
        "source_root": str(entry.cache_root),
        "publisher": entry.publisher,
        "plugin_package": entry.plugin_package,
        "version": entry.version,
    }
    if include_content:
        summary["content"] = content
    return summary


def find_entry(name: str, root: Path) -> SkillEntry:
    clean = clean_name(name)
    for entry in discover(root):
        if entry.name == clean:
            return entry
    fail(f"skill not found in Codex cache: {name}")


def list_skills(root: Path, max_results: int) -> list[dict]:
    return [entry_summary(entry) for entry in discover(root)[:max_results]]


def search_skills(root: Path, query: str, max_results: int) -> list[dict]:
    terms = [term for term in re.split(r"\s+", str(query or "").lower().strip()) if term]
    if not terms:
        return list_skills(root, max_results)
    matches: list[dict] = []
    for entry in discover(root):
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


def load_skill(root: Path, name: str) -> dict:
    return entry_summary(find_entry(name, root), include_content=True)


def run_skill(root: Path, name: str, args: str) -> dict:
    skill = load_skill(root, name)
    prompt = (
        f"Use the independent Codex cache skill `{skill['name']}` for this work.\n\n"
        f"Skill source: `{skill['path']}`\n"
        f"Plugin package: `{skill.get('publisher', '')}/{skill.get('plugin_package', '')}` version `{skill.get('version', '')}`\n\n"
        f"{skill['content'].strip()}\n"
    )
    task = str(args or "").strip()
    if task:
        prompt += f"\n\nTask/context:\n{task}\n"
    return {**skill, "prompt": prompt}


def guide(root: Path) -> str:
    names = [entry.name for entry in discover(root)]
    lines = [
        "Codex cache skills",
        "",
        f"Cache root: {root}",
        "This is an independent TasteCode plugin, not part of Superpower.",
        "",
        "Use `codex_skill` with actions: list, search, load, run, status.",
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
    root = cache_root_from_input(data)

    if action == "guide":
        ok({"guide": guide(root), "skills": list_skills(root, max_results)})
    elif action == "status":
        skills = discover(root)
        ok({
            "status": {
                "source_type": "codex-cache",
                "cache_root": str(root),
                "cache_root_exists": root.is_dir(),
                "skill_count": len(skills),
                "skills": [entry.name for entry in skills],
                "independent_of_superpower": True,
            }
        })
    elif action == "list":
        ok({"skills": list_skills(root, max_results)})
    elif action == "search":
        query = str(data.get("query") or data.get("objective") or data.get("args") or "")
        ok({"matches": search_skills(root, query, max_results)})
    elif action == "load":
        ok({"skill": load_skill(root, str(data.get("name") or ""))})
    elif action == "run":
        ok({"skill": run_skill(root, str(data.get("name") or ""), str(data.get("args") or data.get("objective") or ""))})
    else:
        fail(f"unknown action: {action}")


if __name__ == "__main__":
    main()
