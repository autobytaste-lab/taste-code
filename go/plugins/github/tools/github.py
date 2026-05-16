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
TOKEN_ALIAS_ENV = "GITHUB_PAT_TOKEN"
TOOLSETS_ENV = "GITHUB_TOOLSETS"
REMOTE_MCP_URL = "https://api.githubcopilot.com/mcp/"
LOCAL_MCP_IMAGE = "ghcr.io/github/github-mcp-server"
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


def github_token_present() -> bool:
    return bool(os.environ.get(TOKEN_ENV) or os.environ.get(TOKEN_ALIAS_ENV))


def remote_headers_helper() -> str:
    return (
        f'token="${{{TOKEN_ENV}:-${{{TOKEN_ALIAS_ENV}:-}}}}"; '
        f'if [ -z "$token" ]; then echo "{TOKEN_ENV} or {TOKEN_ALIAS_ENV} is required" >&2; exit 1; fi; '
        f'toolsets="${{{TOOLSETS_ENV}:-}}"; '
        'if [ -n "$toolsets" ]; then '
        'printf \'{"Authorization":"Bearer %s","X-MCP-Toolsets":"%s"}\' "$token" "$toolsets"; '
        'else '
        'printf \'{"Authorization":"Bearer %s"}\' "$token"; '
        'fi'
    )


def mcp_metadata() -> dict:
    try:
        manifest = json.loads((ROOT / "plugin.json").read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError):
        return {
            "toolsets": [],
            "default_toolsets": [],
            "toolsets_source": "",
            "toolsets_header": "X-MCP-Toolsets",
            "tools_header": "X-MCP-Tools",
            "read_only_header": "X-MCP-Readonly",
            "lockdown_header": "X-MCP-Lockdown",
            "insiders_header": "X-MCP-Insiders",
        }
    server = (manifest.get("mcpServers") or {}).get(SERVER_NAME) or {}
    return {
        "toolsets": server.get("toolsets") or [],
        "default_toolsets": server.get("defaultToolsets") or [],
        "toolsets_source": server.get("toolsetsSource") or "",
        "toolsets_header": server.get("toolsetsHeader") or "X-MCP-Toolsets",
        "tools_header": server.get("toolsHeader") or "X-MCP-Tools",
        "read_only_header": server.get("readOnlyHeader") or "X-MCP-Readonly",
        "lockdown_header": server.get("lockdownHeader") or "X-MCP-Lockdown",
        "insiders_header": server.get("insidersHeader") or "X-MCP-Insiders",
    }


def mcp_config() -> dict:
    return {
        "mcpServers": {
            SERVER_NAME: {
                "type": "http",
                "url": REMOTE_MCP_URL,
                "oauth": {"xaa": True},
            }
        }
    }


def local_mcp_config() -> dict:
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
                    LOCAL_MCP_IMAGE,
                    "stdio",
                ],
            }
        }
    }


def status(data: dict) -> dict:
    token_present = github_token_present()
    metadata = mcp_metadata()
    token_hint = (
        f"set {TOKEN_ENV} or {TOKEN_ALIAS_ENV} with a GitHub token that has the narrow scopes needed for the workflow"
    )
    docker_path = shutil.which("docker")
    return {
        "type": "github_plugin_status",
        "workspace": workspace_path(data),
        "server": SERVER_NAME,
        "mcp_server_configured_by_default": True,
        "mcp_transport": "http",
        "mcp_url": REMOTE_MCP_URL,
        "auth_model": "OAuth through the TasteCode MCP client; PAT remains available only through manual host configuration",
        "docker_available": bool(docker_path),
        "docker_path": docker_path or "",
        "token_present": token_present,
        "token_env": TOKEN_ENV,
        "token_alias_env": TOKEN_ALIAS_ENV,
        "toolsets_env": TOOLSETS_ENV,
        "toolsets": os.environ.get(TOOLSETS_ENV, ""),
        "available_toolsets": metadata["toolsets"],
        "default_toolsets": metadata["default_toolsets"],
        "toolsets_source": metadata["toolsets_source"],
        "toolsets_header": metadata["toolsets_header"],
        "ready_for_live_mcp": True,
        "local_docker_fallback_available": bool(docker_path),
        "recovery": [
            "open Plugins, select GitHub, then Connect the GitHub MCP client server",
            "configure GITHUB_MCP_OAUTH_CLIENT_ID when TasteCode is not bundled with a GitHub OAuth app client id",
            "restart TasteCode after changing MCP OAuth settings",
            *([] if token_present else [token_hint + " for the local Docker fallback"]),
        ],
    }


def guide(data: dict) -> dict:
    metadata = mcp_metadata()
    return {
        "type": "github_plugin_guide",
        "server": SERVER_NAME,
        "summary": "Use the GitHub plugin for workflow prompts and GitHub's hosted MCP server for live GitHub tools/resources.",
        "actions": ["mcp_setup", "issue_plan", "pr_review", "release_notes", "status"],
        "available_toolsets": metadata["toolsets"],
        "default_toolsets": metadata["default_toolsets"],
        "safe_defaults": [
            "default tests do not call GitHub",
            "local fallback tokens are detected only as present/absent and are never printed",
            "live actions should be executed through MCP after tool discovery",
        ],
        "next_steps": [
            "Connect the GitHub MCP server from the Plugins manager before live operations.",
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
    metadata = mcp_metadata()
    return {
        "type": "github_mcp_setup",
        "server": SERVER_NAME,
        "transport": "http",
        "url": REMOTE_MCP_URL,
        "auth": "OAuth from the TasteCode plugin manager",
        "config": mcp_config(),
        "local_fallback_config": local_mcp_config(),
        "metadata": metadata,
        "status": current,
        "tool_discovery": {"server": SERVER_NAME, "tool": "__list_tools"},
        "resource_discovery": {"list": "list_mcp_resources", "read": "read_mcp_resource"},
        "failure_modes": [
            "GitHub OAuth client id is missing for this MCP host",
            "remote GitHub MCP server returns 401 for an expired or revoked OAuth token",
            "network unavailable or GitHub API unreachable",
            "host MCP client does not support Streamable HTTP",
            "unsupported or disabled MCP transport in settings",
            "Docker missing or container pull failure when using the local fallback config",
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
        ok({"config": mcp_config(), "metadata": mcp_metadata()})
    elif action == "mcp_setup":
        ok({"setup": mcp_setup(data)})
    elif action in {"issue_plan", "pr_review", "release_notes"}:
        ok({"workflow": workflow_prompt(action, data)})
    else:
        fail(f"unknown action: {action}")


if __name__ == "__main__":
    main()
