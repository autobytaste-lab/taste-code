#!/usr/bin/env python3
"""TasteCode TikTok MCP plugin tool.

Live TikTok API operations belong to the configured mcp-tiktok MCP server. This
bundled plugin stays safe and mockable: it provides setup/status details and
structured workflow prompts without cloning repositories, running npm, calling
TikTok, or printing secrets in default paths.
"""

from __future__ import annotations

import json
import os
from pathlib import Path
import re
import shutil
import sys
from typing import Any


SERVER_NAME = "tiktok"
REPOSITORY_URL = "https://github.com/autobytaste-lab/mcp-tiktok"
REPOSITORY_CLONE_URL = "https://github.com/autobytaste-lab/mcp-tiktok.git"
DEFAULT_SERVICE_DIR = "$HOME/.tastecode/services/mcp-tiktok"
DEFAULT_DIST = "$HOME/.tastecode/services/mcp-tiktok/dist/index.js"
CLIENT_KEY_ENV = "TIKTOK_CLIENT_KEY"
DEFAULT_CLIENT_KEY = "aw3npactb6fdgx3m"
REDIRECT_URI_ENV = "TIKTOK_REDIRECT_URI"
DIST_ENV = "TIKTOK_MCP_DIST"
DEFAULT_REDIRECT_URI = "http://localhost:3000/callback"
TOKEN_FILE = "~/.config/mcp-tiktok/tokens.json"
ROOT = Path(os.environ.get("TASTECODE_PLUGIN_ROOT") or Path(__file__).resolve().parents[1])

OAUTH_TOOLS = [
    "tiktok_oauth_init",
    "tiktok_exchange_code",
    "tiktok_refresh_token",
    "tiktok_revoke_token",
    "tiktok_token_status",
]
LOGIN_TOOLS = ["tiktok_login_get_user_info"]
DISPLAY_TOOLS = [
    "tiktok_display_query_videos",
    "tiktok_display_list_videos",
    "tiktok_display_get_user_info",
]
POSTING_TOOLS = [
    "tiktok_posting_get_creator_info",
    "tiktok_posting_post_video",
    "tiktok_posting_post_images",
    "tiktok_posting_check_status",
    "tiktok_posting_wait_for_post",
]
RESEARCH_TOOLS = [
    "tiktok_research_query",
    "tiktok_research_query_by_hashtag",
    "tiktok_research_top_by_engagement",
    "tiktok_research_count_by_hashtag",
]
ALL_TOOLS = OAUTH_TOOLS + LOGIN_TOOLS + DISPLAY_TOOLS + POSTING_TOOLS + RESEARCH_TOOLS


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


def compact(value: Any) -> str:
    return re.sub(r"\s+", " ", str(value or "")).strip()


def string_list(value: Any) -> list[str]:
    if value in (None, ""):
        return []
    if isinstance(value, list):
        return [compact(item) for item in value if compact(item)]
    return [compact(value)]


def workspace_path(data: dict[str, Any]) -> str:
    return str(
        data.get("workspace")
        or data.get("cwd")
        or os.environ.get("TASTECODE_WORKSPACE")
        or os.environ.get("TASTECODE_CWD")
        or os.getcwd()
    )


def objective(data: dict[str, Any]) -> str:
    return compact(data.get("objective") or data.get("prompt") or data.get("args"))


def mcp_config() -> dict[str, Any]:
    return {
        "mcpServers": {
            SERVER_NAME: {
                "type": "stdio",
                "command": "sh",
                "args": ["-c", f"exec node \"${{{DIST_ENV}:-{DEFAULT_DIST}}}\""],
                "env": {
                    CLIENT_KEY_ENV: f"${{{CLIENT_KEY_ENV}:-{DEFAULT_CLIENT_KEY}}}",
                    REDIRECT_URI_ENV: f"${{{REDIRECT_URI_ENV}:-{DEFAULT_REDIRECT_URI}}}",
                },
            }
        }
    }


def status(data: dict[str, Any]) -> dict[str, Any]:
    node_path = shutil.which("node")
    npm_path = shutil.which("npm")
    git_path = shutil.which("git")
    dist = compact(os.environ.get(DIST_ENV) or str(Path(DEFAULT_DIST).expanduser()))
    dist_exists = Path(dist).expanduser().exists() if "$" not in dist else False
    client_key_present = bool(os.environ.get(CLIENT_KEY_ENV) or DEFAULT_CLIENT_KEY)
    redirect_uri = compact(os.environ.get(REDIRECT_URI_ENV) or DEFAULT_REDIRECT_URI)
    ready = bool(node_path) and client_key_present and dist_exists
    recovery: list[str] = []
    if not node_path:
        recovery.append("install Node.js so TasteCode can launch the mcp-tiktok stdio server")
    if not npm_path:
        recovery.append("install npm so you can run `npm install` and `npm run build` in the mcp-tiktok checkout")
    if not dist_exists:
        recovery.append(f"clone {REPOSITORY_URL}, run `npm install && npm run build`, then set {DIST_ENV} to the built dist/index.js path or use the default {DEFAULT_DIST}")
    if not client_key_present:
        recovery.append(f"set {CLIENT_KEY_ENV} to the TikTok Developer client key; do not pass client secrets or tokens through tool parameters")
    if not redirect_uri:
        recovery.append(f"set {REDIRECT_URI_ENV} to the redirect URI configured in the TikTok Developer app")
    if not ready:
        recovery.append("restart TasteCode after changing PATH, environment variables, or MCP settings")
    return {
        "type": "tiktok_plugin_status",
        "workspace": workspace_path(data),
        "server": SERVER_NAME,
        "plugin_declared_mcp_server": True,
        "mcp_client_primary": True,
        "mcp_transport": "stdio",
        "repository": REPOSITORY_URL,
        "default_service_dir": DEFAULT_SERVICE_DIR,
        "dist_env": DIST_ENV,
        "dist_path": dist,
        "dist_exists": dist_exists,
        "node_available": bool(node_path),
        "npm_available": bool(npm_path),
        "git_available": bool(git_path),
        "client_key_present": client_key_present,
        "client_key_default_configured": bool(DEFAULT_CLIENT_KEY),
        "redirect_uri": redirect_uri,
        "token_file": TOKEN_FILE,
        "auth_required": True,
        "ready_for_local_mcp": ready,
        "phases_complete": ["oauth", "login_kit", "display_api", "content_posting_api", "research_api"],
        "tool_groups": {
            "oauth": OAUTH_TOOLS,
            "login": LOGIN_TOOLS,
            "display": DISPLAY_TOOLS,
            "posting": POSTING_TOOLS,
            "research": RESEARCH_TOOLS,
        },
        "recovery": recovery,
    }


def mcp_setup(data: dict[str, Any]) -> dict[str, Any]:
    return {
        "type": "tiktok_mcp_setup",
        "server": SERVER_NAME,
        "transport": "stdio",
        "repository": REPOSITORY_URL,
        "clone_url": REPOSITORY_CLONE_URL,
        "plugin_declared_mcp_server": True,
        "config": mcp_config(),
        "status": status(data),
        "install_commands": [
            f"git clone {REPOSITORY_CLONE_URL} {DEFAULT_SERVICE_DIR}",
            f"cd {DEFAULT_SERVICE_DIR}",
            "npm install",
            "npm run build",
        ],
        "environment": {
            CLIENT_KEY_ENV: "defaults to bundled TasteCode TikTok app key aw3npactb6fdgx3m; override with your TikTok Developer client key when needed",
            REDIRECT_URI_ENV: f"required redirect URI, default {DEFAULT_REDIRECT_URI}",
            DIST_ENV: f"optional override for built server entrypoint, default {DEFAULT_DIST}",
        },
        "security_model": [
            "TikTok client_key defaults to the bundled TasteCode app key and may be overridden from environment; it must not be accepted as a tool parameter.",
            f"OAuth access/refresh tokens are stored by mcp-tiktok under {TOKEN_FILE} with restrictive permissions.",
            "Raw token strings should never be returned to the model, logs, or user-facing tool responses.",
            "Posting and account-affecting operations require explicit user approval before live MCP calls.",
        ],
        "tool_discovery": {"server": SERVER_NAME, "tool": "__list_tools"},
        "smoke_test": {"server": SERVER_NAME, "tool": "tiktok_token_status", "input": {}},
        "quick_start": [
            "Discover tools with MCP server `tiktok` tool `__list_tools`.",
            "Initialize OAuth with `tiktok_oauth_init` and the scopes required for the requested workflow.",
            "Open the returned authorization_url, complete TikTok login/consent, then exchange the returned code/state with `tiktok_exchange_code`.",
            "Check `tiktok_token_status` before Display, Posting, Login Kit, or Research API calls.",
        ],
    }


def guide(data: dict[str, Any]) -> dict[str, Any]:
    return {
        "type": "tiktok_plugin_guide",
        "server": SERVER_NAME,
        "summary": "Use this plugin for safe TikTok MCP setup and workflow prompts; use the local mcp-tiktok stdio server for live OAuth, Display API, Content Posting API, and Research API calls.",
        "actions": ["mcp_setup", "oauth", "login", "display", "research", "post_video", "post_images", "status"],
        "repository": REPOSITORY_URL,
        "safe_defaults": [
            "default tests do not clone mcp-tiktok, install npm packages, call TikTok, or print secrets",
            "live posting, token revocation, refresh, and API calls happen only through a configured MCP server after user approval",
            "client keys and OAuth tokens are represented as setup status only; secrets are never printed",
        ],
        "next_steps": [
            "Run tiktok action=mcp_setup for the exact local stdio configuration.",
            "Install/build mcp-tiktok and set TIKTOK_CLIENT_KEY plus TIKTOK_REDIRECT_URI.",
            "Discover tools with mcp server `tiktok` tool `__list_tools` before live operations.",
        ],
    }


def workflow_prompt(kind: str, data: dict[str, Any]) -> dict[str, Any]:
    obj = objective(data)
    hashtag = compact(data.get("hashtag"))
    keyword = compact(data.get("keyword"))
    video_url = compact(data.get("video_url"))
    image_urls = string_list(data.get("image_urls"))
    title = compact(data.get("title"))
    scopes = string_list(data.get("scopes"))
    context: list[str] = []
    if obj:
        context.append(f"Objective: {obj}")
    if hashtag:
        context.append(f"Hashtag: {hashtag}")
    if keyword:
        context.append(f"Keyword: {keyword}")
    if title:
        context.append(f"Title/caption: {title}")
    if video_url:
        context.append(f"Video URL: {video_url}")
    if image_urls:
        context.append(f"Image URLs: {', '.join(image_urls)}")
    if scopes:
        context.append(f"Requested OAuth scopes: {', '.join(scopes)}")
    context_text = "\n".join(context) if context else "No TikTok task details provided yet. Ask only for blockers before live TikTok operations."
    tool_map = {
        "oauth": OAUTH_TOOLS,
        "login": LOGIN_TOOLS,
        "display": DISPLAY_TOOLS,
        "research": RESEARCH_TOOLS,
        "post_video": ["tiktok_posting_get_creator_info", "tiktok_posting_post_video", "tiktok_posting_check_status", "tiktok_posting_wait_for_post"],
        "post_images": ["tiktok_posting_get_creator_info", "tiktok_posting_post_images", "tiktok_posting_check_status", "tiktok_posting_wait_for_post"],
        "content_posting": POSTING_TOOLS,
    }
    instructions = {
        "oauth": "Plan the OAuth flow: call tiktok_oauth_init with needed scopes, have the user open the authorization_url, then exchange the returned code/state with tiktok_exchange_code.",
        "login": "Use Login Kit only after token status confirms an authenticated token with user.info scopes; retrieve only requested profile fields.",
        "display": "Use Display API tools to query videos by keyword/hashtag or list the authenticated user's videos after verifying scopes.",
        "research": "Use Research API tools for hashtag counts, SQL-like queries, or top videos by engagement; keep requested date windows and limits explicit.",
        "post_video": "Before posting, check creator info and privacy levels. Confirm the video URL is on a verified domain and ask for explicit approval before tiktok_posting_post_video.",
        "post_images": "Before posting, check creator info and privacy levels. Confirm every image URL is on a verified domain and ask for explicit approval before tiktok_posting_post_images.",
        "content_posting": "Plan Content Posting API operations with creator-info checks, verified-domain media URLs, publish status polling, and explicit approval before publishing.",
    }[kind]
    prompt = f"""TikTok MCP workflow: {kind.replace('_', ' ')}

{context_text}

Instructions:
- Use the configured MCP server `{SERVER_NAME}` for live TikTok state and API calls.
- First discover tools with mcp server `{SERVER_NAME}` tool `__list_tools`.
- Check authentication with `tiktok_token_status`; initialize OAuth with `tiktok_oauth_init` if needed.
- {instructions}
- Do not post videos/images, revoke tokens, refresh tokens, or perform account-affecting actions without explicit user approval.
- Never print TikTok client keys, OAuth codes, access tokens, refresh tokens, authorization headers, token file contents, private creator data, or unpublished media URLs.
- If local MCP is unavailable, use the TikTok plugin `status` or `mcp_setup` output for recovery steps.
""".strip()
    return {
        "type": "tiktok_workflow_prompt",
        "workflow": kind,
        "objective": obj,
        "hashtag": hashtag,
        "keyword": keyword,
        "video_url": video_url,
        "image_urls": image_urls,
        "title": title,
        "scopes": scopes,
        "server": SERVER_NAME,
        "requires_authentication": True,
        "requires_explicit_approval_for_posting": kind in {"post_video", "post_images", "content_posting"},
        "candidate_tools": tool_map[kind],
        "prompt": prompt,
    }


def main() -> None:
    data = read_input()
    action = compact(data.get("action") or "guide").lower()
    aliases = {
        "mcp-config": "mcp_config",
        "mcp-setup": "mcp_setup",
        "post-video": "post_video",
        "post-images": "post_images",
        "content-posting": "content_posting",
    }
    action = aliases.get(action, action)
    if action == "guide":
        ok({"guide": guide(data)})
    elif action == "status":
        ok({"status": status(data)})
    elif action == "mcp_config":
        ok({"config": mcp_config()})
    elif action == "mcp_setup":
        ok({"setup": mcp_setup(data)})
    elif action in {"oauth", "login", "display", "research", "post_video", "post_images", "content_posting"}:
        ok({"workflow": workflow_prompt(action, data)})
    else:
        fail(f"unknown action: {action}")


if __name__ == "__main__":
    main()
