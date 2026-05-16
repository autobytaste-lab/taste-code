#!/usr/bin/env python3
"""TasteCode Higgsfield plugin tool.

Live Higgsfield media actions belong to the hosted Higgsfield MCP server or the
Higgsfield CLI/skills. This bundled plugin stays safe and mockable: it provides
setup/status details and structured workflow prompts without printing secrets or
calling the remote service in default paths.
"""

from __future__ import annotations

import json
import os
from pathlib import Path
import re
import shutil
import sys
from typing import Any


SERVER_NAME = "higgsfield"
MCP_URL = "https://mcp.higgsfield.ai/mcp"
CONNECTOR_URL = "https://mcp.higgsfield.ai"
OAUTH_METADATA_URL = f"{CONNECTOR_URL}/.well-known/oauth-authorization-server"
SKILLS_REPO = "https://github.com/higgsfield-ai/skills.git"
ROOT = Path(os.environ.get("TASTECODE_PLUGIN_ROOT") or Path(__file__).resolve().parents[1])

SKILLS = [
    "higgsfield-generate",
    "higgsfield-soul-id",
    "higgsfield-product-photoshoot",
    "higgsfield-marketplace-cards",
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


def workspace_path(data: dict[str, Any]) -> str:
    return str(
        data.get("workspace")
        or data.get("cwd")
        or os.environ.get("TASTECODE_WORKSPACE")
        or os.environ.get("TASTECODE_CWD")
        or os.getcwd()
    )


def compact(value: Any) -> str:
    return re.sub(r"\s+", " ", str(value or "")).strip()


def objective(data: dict[str, Any]) -> str:
    return compact(data.get("objective") or data.get("prompt") or data.get("args"))


def mcp_config() -> dict[str, Any]:
    return {
        "mcpServers": {
            SERVER_NAME: {
                "type": "http",
                "url": MCP_URL,
                "oauth": {
                    "auth_server_metadata_url": OAUTH_METADATA_URL,
                },
            }
        }
    }


def status(data: dict[str, Any]) -> dict[str, Any]:
    cli_path = shutil.which("higgsfield")
    node_path = shutil.which("node")
    npx_path = shutil.which("npx")
    gh_path = shutil.which("gh")
    return {
        "type": "higgsfield_plugin_status",
        "workspace": workspace_path(data),
        "server": SERVER_NAME,
        "mcp_server_configured_by_default": True,
        "plugin_declared_mcp_server": True,
        "mcp_client_primary": True,
        "mcp_transport": "http",
        "mcp_url": MCP_URL,
        "connector_url": CONNECTOR_URL,
        "auth_model": "Higgsfield account OAuth/sign-in through an MCP-compatible client; no API key is required by the public setup page.",
        "auth_required": True,
        "oauth_metadata_url": OAUTH_METADATA_URL,
        "cli_available": bool(cli_path),
        "cli_path": cli_path or "",
        "node_available": bool(node_path),
        "npx_available": bool(npx_path),
        "github_cli_available": bool(gh_path),
        "skills_repo": SKILLS_REPO,
        "skills": SKILLS,
        "ready_for_cli_skill_workflows": bool(cli_path),
        "ready_for_hosted_mcp_setup": True,
        "requires_connect_before_generation": True,
        "recovery": [
            *([] if cli_path else ["install the Higgsfield CLI, then run `higgsfield auth login` and `higgsfield account status`"]),
            *([] if npx_path else ["install Node.js/npx before using `npx skills add higgsfield-ai/skills`"]),
            "for hosted MCP, add the Higgsfield HTTP server and sign in with a Higgsfield account when the client prompts",
            "if the MCP endpoint returns 401 before sign-in, connect/authenticate rather than adding an API key",
            "restart TasteCode after changing MCP settings or shell PATH",
        ],
    }


def skills_setup(data: dict[str, Any]) -> dict[str, Any]:
    return {
        "type": "higgsfield_skills_setup",
        "repository": SKILLS_REPO,
        "skills": SKILLS,
        "workspace": workspace_path(data),
        "cli_install": [
            "curl -fsSL https://raw.githubusercontent.com/higgsfield-ai/cli/main/install.sh | sh",
            "higgsfield auth login",
            "higgsfield account status",
        ],
        "skill_install_options": [
            {"method": "npx skills", "command": "npx skills add higgsfield-ai/skills"},
            {"method": "GitHub CLI", "command": "gh skill install higgsfield-ai/skills"},
            {"method": "setup script", "commands": ["git clone --depth 1 https://github.com/higgsfield-ai/skills.git", "cd skills", "./setup"]},
        ],
        "verification": "After the user confirms authentication, a live optional check is `higgsfield generate create z_image --prompt \"test\" --wait`.",
        "safety": [
            "default tests do not install the CLI, clone the repo, or spend Higgsfield credits",
            "ask before running generation, training, uploads, or credit-consuming operations",
            "do not print account tokens, browser session contents, or private auth headers",
        ],
    }


def mcp_setup(data: dict[str, Any]) -> dict[str, Any]:
    current = status(data)
    return {
        "type": "higgsfield_mcp_setup",
        "server": SERVER_NAME,
        "transport": "http",
        "url": MCP_URL,
        "connector_url": CONNECTOR_URL,
        "plugin_declared_mcp_server": True,
        "auth": "Higgsfield account sign-in/OAuth in the MCP client; the public setup page says no API key is required.",
        "auth_required": True,
        "connect_before_use": True,
        "oauth_metadata_url": OAUTH_METADATA_URL,
        "config": mcp_config(),
        "status": current,
        "tool_discovery": {"server": SERVER_NAME, "tool": "__list_tools"},
        "resource_discovery": {"list": "list_mcp_resources", "read": "read_mcp_resource"},
        "client_setup": [
            "Add an HTTP MCP server named `higgsfield` with URL `https://mcp.higgsfield.ai/mcp` in TasteCode settings; include the oauth.auth_server_metadata_url shown in config so TasteCode marks it as user-auth required.",
            "Connect/authenticate before using generation workflows; if using a connector UI that expects the base connector URL, use `https://mcp.higgsfield.ai` and sign in with the Higgsfield account prompt.",
            "Discover tools with mcp server `higgsfield` tool `__list_tools` before live media actions.",
        ],
        "failure_modes": [
            "401 Unauthorized before account sign-in",
            "hosted MCP endpoint unreachable or blocked by network policy",
            "MCP client does not support hosted HTTP/OAuth connector flow",
            "Higgsfield account has insufficient credits or plan limits",
            "generation, training, or upload operation requires explicit user approval",
        ],
    }


def guide(data: dict[str, Any]) -> dict[str, Any]:
    return {
        "type": "higgsfield_plugin_guide",
        "server": SERVER_NAME,
        "summary": "Use the Higgsfield plugin for workflow prompts/setup and connect the hosted Higgsfield MCP server or CLI skills before live image/video generation.",
        "actions": ["mcp_setup", "skills_setup", "generate", "soul_id", "product_photoshoot", "marketplace_cards", "virality", "status"],
        "skills": SKILLS,
        "safe_defaults": [
            "default tests do not call Higgsfield or spend credits",
            "live media actions must happen through a connected/authenticated MCP server or Higgsfield CLI after user approval",
            "Higgsfield account auth is represented as setup status only; secrets are never printed",
        ],
        "next_steps": [
            "Run status or mcp_setup to confirm setup details.",
            "Run mcp_auth status/begin for server=higgsfield when OAuth is required, then call mcp with server=higgsfield and tool=__list_tools before hosted MCP operations.",
            "Use skills_setup when the user wants local upstream skills/CLI installation guidance.",
        ],
    }


def workflow_prompt(kind: str, data: dict[str, Any]) -> dict[str, Any]:
    obj = objective(data)
    product_url = compact(data.get("product_url"))
    reference_id = compact(data.get("reference_id"))
    mode = compact(data.get("mode"))
    asset_path = compact(data.get("asset_path"))
    context: list[str] = []
    if obj:
        context.append(f"Objective: {obj}")
    if product_url:
        context.append(f"Product/listing URL: {product_url}")
    if reference_id:
        context.append(f"Soul reference_id: {reference_id}")
    if mode:
        context.append(f"Requested mode: {mode}")
    if asset_path:
        context.append(f"Reference asset path: {asset_path}")
    context_text = "\n".join(context) if context else "No creative brief provided yet. Ask only for missing blockers before live Higgsfield operations."

    instructions = {
        "generate": "Prepare an image/video generation or Marketing Studio brief. Prefer hosted MCP discovery first; if using CLI skills, map to `higgsfield-generate` and ask before running any credit-consuming command.",
        "soul_id": "Prepare a Soul Character training plan. Confirm the user has rights/consent for all face images and ask before uploading photos or starting training.",
        "product_photoshoot": "Prepare a brand/product photoshoot brief. Map desired format to product_shot, lifestyle_scene, hero_banner, social_carousel, ad_creative_pack, or another supported mode.",
        "marketplace_cards": "Prepare marketplace product-card generation for compliant main images, secondary product images, and A+ style modules. Confirm marketplace constraints before generation.",
        "virality": "Prepare a Virality Predictor analysis for a finished video. Confirm the asset/source and ask before uploading or submitting analysis.",
    }[kind]
    prompt = f"""Higgsfield workflow: {kind.replace('_', ' ')}

{context_text}

Instructions:
- Use the configured MCP server `{SERVER_NAME}` for live Higgsfield state when available.
- Connect/authenticate the MCP server first when `mcp_auth` reports auth_required.
- First discover tools with mcp server `{SERVER_NAME}` tool `__list_tools`.
- {instructions}
- Do not run generation, model training, uploads, or credit-consuming operations without explicit user approval.
- Never print tokens, authorization headers, OAuth codes, private media URLs that the user has not chosen to share, or local session contents.
- If hosted MCP is unavailable, use the Higgsfield plugin `status`, `mcp_setup`, or `skills_setup` output for recovery steps.
""".strip()
    return {
        "type": "higgsfield_workflow_prompt",
        "workflow": kind,
        "objective": obj,
        "product_url": product_url,
        "reference_id": reference_id,
        "mode": mode,
        "asset_path": asset_path,
        "server": SERVER_NAME,
        "requires_connect_before_generation": True,
        "skills": SKILLS,
        "prompt": prompt,
    }


def main() -> None:
    data = read_input()
    action = compact(data.get("action") or "guide").lower()
    aliases = {
        "mcp-config": "mcp_config",
        "mcp-setup": "mcp_setup",
        "skills-setup": "skills_setup",
        "soul-id": "soul_id",
        "product-photoshoot": "product_photoshoot",
        "marketplace-cards": "marketplace_cards",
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
    elif action == "skills_setup":
        ok({"setup": skills_setup(data)})
    elif action in {"generate", "soul_id", "product_photoshoot", "marketplace_cards", "virality"}:
        ok({"workflow": workflow_prompt(action, data)})
    else:
        fail(f"unknown action: {action}")


if __name__ == "__main__":
    main()
