#!/usr/bin/env python3
"""TasteCode GitHub plugin tool.

This plugin intentionally keeps GitHub network operations in the configured
`github` MCP server. The bundled tool provides setup/status guidance and
workflow prompts that tell the assistant when to use MCP tools, while remaining
safe and mockable in default tests.
"""

from __future__ import annotations

import json
import os
from pathlib import Path
import re
import shutil
import sys


SERVER_NAME = "github"
TOKEN_ENV = "GITHUB_PERSONAL_ACCESS_TOKEN"
TOOLSETS_ENV = "GITHUB_TOOLSETS"
ROOT = Path(os.environ.get("TASTECODE_PLUGIN_ROOT") or Path(__file__).resolve().parents[1])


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


def workspace_path(data: dict) -> str:
    return str(
        data.get("workspace")
        or data.get("cwd")
        or os.environ.get("TASTECODE_WORKSPACE")
        or os.environ.get("TASTECODE_CWD")
        or os.getcwd()
    )


def clean_repo(value: str) -> str:
    value = str(value or "").strip()
    if not value:
        return ""
    match = re.search(r"github\.com[:/](?P<owner>[A-Za-z0-9_.-]+)/(?P<repo>[A-Za-z0-9_.-]+)", value)
    if match:
        value = f"{match.group('owner')}/{match.group('repo')}"
    value = value.removesuffix(".git").strip("/")
    if not re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", value):
        fail("repository must be owner/name or a GitHub repository URL")
    return value


def repository(data: dict) -> str:
    raw = data.get("repository") or data.get("repo")
    if raw:
        return clean_repo(str(raw))
    owner = str(data.get("owner") or "").strip()
    name = str(data.get("name") or "").strip()
    if owner or name:
        return clean_repo(f"{owner}/{name}")
    return ""


def objective(data: dict) -> str:
    return re.sub(r"\s+", " ", str(data.get("objective") or data.get("args") or "")).strip()


def mcp_config() -> dict:
    return {
        "mcpServers": {
            SERVER_NAME: {
                "type": "stdio",
                "command": "docker",
                "args": [
                    "run",
                    "-i",
                    "--rm",
                    "-e",
                    TOKEN_ENV,
                    "-e",
                    TOOLSETS_ENV,
                    "ghcr.io/github/github-mcp-server",
                    "stdio",
                ],
            }
        }
    }


def status(data: dict) -> dict:
    token_present = bool(os.environ.get(TOKEN_ENV))
    token_hint = f"set {TOKEN_ENV} with a GitHub token that has the narrow scopes needed for the workflow"
    docker_path = shutil.which("docker")
    return {
        "type": "github_plugin_status",
        "workspace": workspace_path(data),
        "server": SERVER_NAME,
        "mcp_server_configured_by_default": True,
        "docker_available": bool(docker_path),
        "docker_path": docker_path or "",
        "token_present": token_present,
        "token_env": TOKEN_ENV,
        "toolsets_env": TOOLSETS_ENV,
        "toolsets": os.environ.get(TOOLSETS_ENV, ""),
        "ready_for_live_mcp": bool(docker_path) and token_present,
        "recovery": [] if bool(docker_path) and token_present else [
            *([] if docker_path else ["install or start Docker so the default github MCP stdio server can run"]),
            *([] if token_present else [token_hint]),
            "restart TasteCode after changing environment variables or MCP settings",
        ],
    }


def guide(data: dict) -> dict:
    return {
        "type": "github_plugin_guide",
        "server": SERVER_NAME,
        "summary": "Use the GitHub plugin for workflow prompts and the github MCP server for live GitHub tools/resources.",
        "actions": ["mcp_setup", "issue_plan", "pr_review", "release_notes", "status"],
        "safe_defaults": [
            "default tests do not call GitHub",
            "tokens are detected only as present/absent and are never printed",
            "live actions should be executed through MCP after tool discovery",
        ],
        "next_steps": [
            "Run status or mcp_setup to confirm local requirements.",
            "Call mcp with server=github and tool=__list_tools before live operations.",
            "Use the generated prompt for issue, PR, or release workflows.",
        ],
    }


def workflow_prompt(kind: str, data: dict) -> dict:
    repo = repository(data)
    obj = objective(data)
    issue = str(data.get("issue") or "").strip()
    pr = str(data.get("pr") or "").strip()
    tag = str(data.get("tag") or "").strip()
    base = str(data.get("base") or "").strip()
    head = str(data.get("head") or "").strip()
    context = []
    if repo:
        context.append(f"Repository: {repo}")
    if issue:
        context.append(f"Issue: {issue}")
    if pr:
        context.append(f"Pull request: {pr}")
    if tag:
        context.append(f"Tag/version: {tag}")
    if base or head:
        context.append(f"Compare: {base or '[base]'}...{head or '[head]'}")
    if obj:
        context.append(f"Objective: {obj}")
    context_text = "\n".join(context) if context else "No repository context provided yet. Ask only for missing blockers before live GitHub operations."

    instructions = {
        "issue_plan": "Fetch or inspect the referenced issue, summarize acceptance criteria, map impacted files, draft an implementation plan, and avoid posting comments unless explicitly requested.",
        "pr_review": "Inspect the pull request diff and checks, summarize risks, prepare review findings with severity, and do not submit a GitHub review unless explicitly requested.",
        "release_notes": "Compare the requested range, group notable changes, draft concise release notes, and do not create a GitHub release unless explicitly requested.",
    }[kind]
    prompt = f"""GitHub workflow: {kind.replace('_', ' ')}

{context_text}

Instructions:
- Use the configured MCP server `{SERVER_NAME}` for live GitHub state.
- First discover tools with mcp server `{SERVER_NAME}` tool `__list_tools`.
- {instructions}
- Never print tokens, authorization headers, OAuth codes, or private session contents.
- Ask before posting comments, modifying issues, merging, closing, labeling, releasing, or changing repository settings.
- If MCP is unavailable, report exact recovery steps from the GitHub plugin status.
""".strip()
    return {
        "type": "github_workflow_prompt",
        "workflow": kind,
        "repository": repo,
        "issue": issue,
        "pr": pr,
        "tag": tag,
        "base": base,
        "head": head,
        "objective": obj,
        "server": SERVER_NAME,
        "prompt": prompt,
    }


def mcp_setup(data: dict) -> dict:
    current = status(data)
    return {
        "type": "github_mcp_setup",
        "server": SERVER_NAME,
        "transport": "stdio",
        "auth": f"environment token via {TOKEN_ENV}",
        "config": mcp_config(),
        "status": current,
        "tool_discovery": {"server": SERVER_NAME, "tool": "__list_tools"},
        "resource_discovery": {"list": "list_mcp_resources", "read": "read_mcp_resource"},
        "failure_modes": [
            "Docker missing or not running",
            f"{TOKEN_ENV} missing or lacks required repository scopes",
            "github MCP container pull failure",
            "network unavailable or GitHub API unreachable",
            "unsupported or disabled MCP transport in settings",
        ],
    }


def main() -> None:
    data = read_input()
    action = str(data.get("action") or "guide").strip().lower()
    aliases = {"mcp_config": "mcp_config", "mcp_setup": "mcp_setup"}
    action = aliases.get(action, action)
    if action == "guide":
        ok({"guide": guide(data)})
    elif action == "status":
        ok({"status": status(data)})
    elif action == "mcp_config":
        ok({"config": mcp_config()})
    elif action == "mcp_setup":
        ok({"setup": mcp_setup(data)})
    elif action in {"issue_plan", "pr_review", "release_notes"}:
        ok({"workflow": workflow_prompt(action, data)})
    else:
        fail(f"unknown action: {action}")


if __name__ == "__main__":
    main()
