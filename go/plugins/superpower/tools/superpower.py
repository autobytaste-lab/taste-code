#!/usr/bin/env python3
"""TasteCode Superpower plugin tool.

This exposes the Superpowers skill library vendored from github.com/obra/superpowers
as a TasteCode plugin. The tool is intentionally read-mostly: it lists, searches,
loads, and composes prompts from bundled skill files.
"""

from __future__ import annotations

import json
import os
from pathlib import Path
import re
import sys

import plugin_mcp_builder as pmb


ROOT = Path(os.environ.get("TASTECODE_PLUGIN_ROOT") or Path(__file__).resolve().parents[1])
SKILLS = ROOT / "assets" / "skills"

GATED_SKILLS = {
    "brainstorming": "brainstorming_hard_gate",
}

TRANSFORMER_SKILLS = [
    "using-superpowers",
    "brainstorming",
    "writing-plans",
    "test-driven-development",
    "requesting-code-review",
    "receiving-code-review",
    "systematic-debugging",
    "verification-before-completion",
    "finishing-a-development-branch",
]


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
    if name.startswith("superpowers:"):
        name = name.split(":", 1)[1]
    if name.endswith(".md"):
        name = name[:-3]
    name = name.replace("\\", "/")
    if "/" in name or name in {"", ".", ".."}:
        fail("skill name must be a simple skill directory name")
    return name


def skill_path(name: str) -> Path:
    path = SKILLS / clean_name(name) / "SKILL.md"
    try:
        path.relative_to(SKILLS)
    except ValueError:
        fail("skill path escaped plugin assets")
    if not path.is_file():
        fail(f"skill not found: {name}")
    return path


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
        value = value.strip().strip('"').strip("'")
        meta[key.strip()] = value
    return meta, body


def enrich_skill(summary: dict) -> dict:
    name = summary.get("name", "")
    gate = GATED_SKILLS.get(name)
    return {
        **summary,
        "source_type": "bundled",
        "runtime_gated": bool(gate),
        "gate": gate or "",
    }


def read_skill(name: str) -> dict:
    path = skill_path(name)
    content = path.read_text(encoding="utf-8")
    meta, _ = parse_front_matter(content)
    return enrich_skill({
        "type": "skill",
        "name": path.parent.name,
        "path": str(path.relative_to(ROOT)),
        "description": meta.get("description", ""),
        "content": content,
    })


def iter_skills() -> list[dict]:
    if not SKILLS.is_dir():
        fail("bundled Superpowers skills directory is missing")
    result = []
    for path in sorted(SKILLS.glob("*/SKILL.md")):
        content = path.read_text(encoding="utf-8")
        meta, _ = parse_front_matter(content)
        result.append(
            enrich_skill(
                {
                    "type": "skill",
                    "name": path.parent.name,
                    "path": str(path.relative_to(ROOT)),
                    "description": meta.get("description", ""),
                }
            )
        )
    return result


def search_skills(query: str, max_results: int) -> list[dict]:
    terms = [term for term in re.split(r"\s+", query.lower().strip()) if term]
    if not terms:
        return iter_skills()[:max_results]
    matches = []
    for summary in iter_skills():
        content = skill_path(summary["name"]).read_text(encoding="utf-8")
        haystack = f"{summary['name']}\n{summary.get('description', '')}\n{content}".lower()
        if all(term in haystack for term in terms):
            preview = ""
            for line in content.splitlines():
                if any(term in line.lower() for term in terms):
                    preview = line.strip()
                    break
            matches.append({**summary, "preview": preview})
    return matches[:max_results]


def run_prompt(name: str, args: str) -> dict:
    skill = read_skill(name)
    task = args.strip()
    prompt = (
        f"Use the Superpowers skill `{skill['name']}` for this work.\n\n"
        f"Skill source: `{skill['path']}`\n\n"
        f"{skill['content'].strip()}\n"
    )
    if task:
        prompt += f"\n\nTask/context:\n{task}\n"
    return {**skill, "prompt": prompt}


def transformer_workflow(args: str) -> dict:
    requirement = re.sub(r"\s+", " ", str(args or "")).strip()
    prompt = "\n".join(
        [
            "Start Superpower Transformer mode for this requirement.",
            "",
            f"Requirement: {requirement or '[missing requirement]'}",
            "",
            "Policy:",
            "- Do not use GSD, ROADMAP.md, /gsd, /automation, or /autonomous for this workflow.",
            "- Use bundled Superpower skills in sequence: spec, plan, TDD implementation, review, debug if needed, verification, finish.",
            "- Ask the user only for clarification blockers, destructive actions, credentials, payments, deployment, or irreversible operations.",
            "- After the spec is written, committed, and self-reviewed, Transformer mode auto-clears the final spec-review gate.",
            "- Verification before completion is required.",
        ]
    )
    return {
        "type": "superpower_transformer",
        "requirement": requirement,
        "mode": "transformer",
        "auto_clear_spec_gate": True,
        "skills": TRANSFORMER_SKILLS,
        "policy": {
            "use_gsd": False,
            "ask_user_for_final_spec_review": False,
            "ask_user_for_blockers_only": True,
            "verification_required": True,
        },
        "prompt": prompt,
    }


def guide() -> str:
    names = [
        "using-superpowers",
        "brainstorming",
        "using-git-worktrees",
        "writing-plans",
        "subagent-driven-development",
        "executing-plans",
        "test-driven-development",
        "systematic-debugging",
        "requesting-code-review",
        "receiving-code-review",
        "verification-before-completion",
        "finishing-a-development-branch",
    ]
    lines = [
        "Superpower mode",
        "",
        "Use `/superpower run <skill> [task]` to load a workflow skill.",
        "Suggested full-development flow:",
    ]
    for index, name in enumerate(names, start=1):
        lines.append(f"{index}. {name}")
    return "\n".join(lines)


def main() -> None:
    data = read_input()
    action = str(data.get("action") or "guide").strip().lower()
    max_results = int(data.get("max_results") or 20)
    max_results = max(1, min(max_results, 50))

    if action == "guide":
        ok({"guide": guide(), "bootstrap_skill": read_skill("using-superpowers")})
    elif action == "bootstrap":
        ok({"guide": guide(), "skill": run_prompt("using-superpowers", str(data.get("args") or ""))})
    elif action in {"transformer", "transform", "auto"}:
        ok({"workflow": transformer_workflow(str(data.get("args") or data.get("objective") or data.get("requirement") or ""))})
    elif action == "list":
        ok({"skills": iter_skills()[:max_results]})
    elif action == "status":
        ok({"status": {"source_type": "bundled", "skills_dir": str(SKILLS), "gated_skills": GATED_SKILLS}})
    elif action == "load":
        ok({"skill": read_skill(str(data.get("name") or ""))})
    elif action == "run":
        ok({"skill": run_prompt(str(data.get("name") or "using-superpowers"), str(data.get("args") or ""))})
    elif action == "search":
        ok({"matches": search_skills(str(data.get("query") or data.get("args") or ""), max_results)})
    elif action in pmb.ACTIONS:
        result = pmb.handle(action, data)
        if result.get("ok") is False:
            print(json.dumps(result, ensure_ascii=False, indent=2))
        else:
            ok(result)
    else:
        fail(f"unknown action: {action}")


if __name__ == "__main__":
    main()
