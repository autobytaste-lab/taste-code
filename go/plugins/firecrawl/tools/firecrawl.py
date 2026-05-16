#!/usr/bin/env python3
"""TasteCode Firecrawl plugin tool.

Live Firecrawl web-data operations belong to the configured Firecrawl MCP server
or to a user-managed local Firecrawl service. This bundled TasteCode plugin keeps
default paths safe and mockable: it provides setup/status details, generated MCP
settings, and structured workflow prompts without calling Firecrawl or printing
secrets.
"""

from __future__ import annotations

import json
import os
from pathlib import Path
import re
import secrets
import shutil
import socket
import stat
import sys
from typing import Any
from urllib.parse import urlparse
from urllib.request import Request, urlopen


SERVER_NAME = "firecrawl-mcp"
TOKEN_ENV = "FIRECRAWL_API_KEY"
API_URL_ENV = "FIRECRAWL_API_URL"
DEFAULT_CLOUD_API_URL = "https://api.firecrawl.dev"
REMOTE_MCP_URL = "https://mcp.firecrawl.dev/v2/mcp"
LOCAL_API_URL = "http://localhost:3002"
LOCAL_MCP_PACKAGE = "firecrawl-mcp"
REPOSITORY_URL = "https://github.com/firecrawl/firecrawl"
REPOSITORY_CLONE_URL = "https://github.com/firecrawl/firecrawl.git"
DEFAULT_SERVICE_DIR = "$HOME/.tastecode/services/firecrawl"
HELPER_RELATIVE_PATH = ".tastecode/firecrawl-local.sh"
API_KEY_RELATIVE_PATH = ".tastecode/firecrawl-api-key"
SETTINGS_RELATIVE_PATH = ".tastecode/settings.json"
ROOT = Path(os.environ.get("TASTECODE_PLUGIN_ROOT") or Path(__file__).resolve().parents[1])


LOCAL_HELPER_TEMPLATE = """#!/usr/bin/env bash
set -euo pipefail

# User-managed local Firecrawl API helper for TasteCode's firecrawl-mcp server.
# The Firecrawl checkout lives outside this repository by default.

SERVICE_DIR="${FIRECRAWL_SERVICE_DIR:-__SERVICE_DIR__}"
REPO_URL="${FIRECRAWL_REPO_URL:-__REPO_URL__}"
API_URL="${FIRECRAWL_API_URL:-__API_URL__}"

usage() {
  cat <<USAGE
Usage: $0 {clone|start|status|env|verify}

Environment:
  FIRECRAWL_SERVICE_DIR  Directory for the Firecrawl checkout
  FIRECRAWL_REPO_URL     Firecrawl repository URL
  FIRECRAWL_API_URL      Local API URL used by TasteCode MCP
  FIRECRAWL_API_KEY      Optional key if your local service requires auth
USAGE
}

require_command() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "Missing required command: $1" >&2
    exit 1
  fi
}

clone_repo() {
  require_command git
  mkdir -p "$(dirname "$SERVICE_DIR")"
  if [[ -d "$SERVICE_DIR/.git" ]]; then
    echo "Firecrawl repo already exists: $SERVICE_DIR"
    return 0
  fi
  git clone "$REPO_URL" "$SERVICE_DIR"
  echo "Cloned Firecrawl to $SERVICE_DIR"
}

write_tastecode_override() {
  cat > docker-compose.tastecode-local.yml <<'YAML'
# TasteCode local override: use upstream prebuilt images and conservative
# resource limits so Firecrawl can boot on small Docker Desktop VMs.
services:
  playwright-service:
    image: ghcr.io/firecrawl/playwright-service:latest
    build: null
    cpus: 0.5
    mem_limit: 512M
    memswap_limit: 512M
    environment:
      MAX_CONCURRENT_PAGES: 1
  api:
    image: ghcr.io/firecrawl/firecrawl:latest
    build: null
    # The upstream docker-compose command runs the all-in-one harness, which
    # starts api + queue worker + extract worker + NUQ workers in one container.
    # That OOMs on the common 2 GB Docker Desktop VM. For local MCP smoke tests
    # and lightweight scrape/map calls, run the API process directly.
    command: node dist/src/index.js
    cpus: 1.0
    mem_limit: 1024M
    memswap_limit: 1024M
    environment:
      HARNESS_STARTUP_TIMEOUT_MS: 420000
      NUM_WORKERS_PER_QUEUE: 1
      NUQ_WORKER_COUNT: 0
      CRAWL_CONCURRENT_REQUESTS: 1
      MAX_CONCURRENT_JOBS: 1
      BROWSER_POOL_SIZE: 1
  nuq-postgres:
    image: ghcr.io/firecrawl/nuq-postgres:latest
    build: null
YAML
}
start_service() {
  require_command docker
  clone_repo
  cd "$SERVICE_DIR"
  compose_file=""
  if [[ -f docker-compose.yaml ]]; then
    compose_file="docker-compose.yaml"
  elif [[ -f docker-compose.yml ]]; then
    compose_file="docker-compose.yml"
  else
    echo "No docker-compose.yml found in $SERVICE_DIR; follow upstream SELF_HOST.md for the current start command." >&2
    exit 1
  fi
  write_tastecode_override
  export HARNESS_STARTUP_TIMEOUT_MS="${HARNESS_STARTUP_TIMEOUT_MS:-420000}"
  export NUM_WORKERS_PER_QUEUE="${NUM_WORKERS_PER_QUEUE:-1}"
  export NUQ_WORKER_COUNT="${NUQ_WORKER_COUNT:-1}"
  export CRAWL_CONCURRENT_REQUESTS="${CRAWL_CONCURRENT_REQUESTS:-1}"
  export MAX_CONCURRENT_JOBS="${MAX_CONCURRENT_JOBS:-1}"
  export BROWSER_POOL_SIZE="${BROWSER_POOL_SIZE:-1}"
  docker compose -f "$compose_file" -f docker-compose.tastecode-local.yml up -d
  echo "Started Firecrawl stack with TasteCode's low-resource prebuilt-image override. Verify with: $0 verify"
}

status_service() {
  echo "Service dir: $SERVICE_DIR"
  echo "Repo URL:    $REPO_URL"
  echo "API URL:     $API_URL"
  echo "git:        $(command -v git || true)"
  echo "docker:     $(command -v docker || true)"
  echo "npx:        $(command -v npx || true)"
  if [[ -d "$SERVICE_DIR/.git" ]]; then
    echo "checkout:   present"
  else
    echo "checkout:   missing"
  fi
}

verify_service() {
  status_service
  if command -v curl >/dev/null 2>&1; then
    code="$(curl -sS -m 5 -o /dev/null -w '%{http_code}' "$API_URL" || true)"
    if [[ "$code" =~ ^[0-9][0-9][0-9]$ && "$code" != "000" ]]; then
      echo "HTTP endpoint reachable at $API_URL (status $code)"
      return 0
    fi
  fi
  echo "HTTP endpoint is not reachable yet: $API_URL" >&2
  exit 1
}

case "${1:-}" in
  clone) clone_repo ;;
  start) start_service ;;
  status) status_service ;;
  verify) verify_service ;;
  env)
    cat <<ENV
export FIRECRAWL_API_URL="$API_URL"
export FIRECRAWL_API_KEY="<optional-local-firecrawl-key>"
ENV
    ;;
  -h|--help|help|"") usage ;;
  *) usage; exit 2 ;;
esac
"""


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


def workspace_path(data: dict[str, Any]) -> str:
    return str(
        data.get("workspace")
        or data.get("cwd")
        or os.environ.get("TASTECODE_WORKSPACE")
        or os.environ.get("TASTECODE_CWD")
        or os.getcwd()
    )


def workspace_root(data: dict[str, Any]) -> Path:
    return Path(workspace_path(data)).expanduser().resolve()


def objective(data: dict[str, Any]) -> str:
    return compact(data.get("objective") or data.get("prompt") or data.get("args"))


def normalize_url(value: Any, *, required: bool = False) -> str:
    text = compact(value)
    if not text:
        if required:
            fail("url is required for this Firecrawl workflow")
        return ""
    parsed = urlparse(text if "://" in text else f"https://{text}")
    if parsed.scheme not in {"http", "https"} or not parsed.netloc:
        fail("url must be an http(s) URL or host name")
    return parsed.geturl()


def string_list(value: Any) -> list[str]:
    if value is None or value == "":
        return []
    if isinstance(value, list):
        return [compact(item) for item in value if compact(item)]
    return [compact(value)]


def normalized_urls(data: dict[str, Any]) -> list[str]:
    values = string_list(data.get("urls"))
    if data.get("url"):
        values.insert(0, compact(data.get("url")))
    urls: list[str] = []
    for value in values:
        urls.append(normalize_url(value))
    return urls


def formats(data: dict[str, Any]) -> list[str]:
    values = string_list(data.get("formats"))
    return values or ["markdown"]


def limit_value(data: dict[str, Any]) -> int | None:
    raw = data.get("limit")
    if raw in (None, ""):
        return None
    try:
        limit = int(raw)
    except (TypeError, ValueError):
        fail("limit must be a positive integer")
    if limit < 1:
        fail("limit must be a positive integer")
    return limit


def local_api_reachable(api_url: str) -> bool:
    parsed = urlparse(api_url)
    if parsed.scheme not in {"http", "https"}:
        return False
    host = parsed.hostname or "127.0.0.1"
    port = parsed.port or (443 if parsed.scheme == "https" else 80)
    try:
        with socket.create_connection((host, port), timeout=0.35):
            return True
    except OSError:
        return False


def local_api_url(data: dict[str, Any] | None = None) -> str:
    data = data or {}
    return compact(data.get("api_url") or os.environ.get(API_URL_ENV) or LOCAL_API_URL)


def remote_headers_helper() -> str:
    return (
        f'key="${{{TOKEN_ENV}:-}}"; '
        f'if [ -z "$key" ]; then echo "{TOKEN_ENV} is required" >&2; exit 1; fi; '
        'printf \'{"Authorization":"Bearer %s"}\' "$key"'
    )


def mcp_config(local: bool = False) -> dict[str, Any]:
    if not local:
        return {
            "mcpServers": {
                SERVER_NAME: {
                    "type": "http",
                    "url": REMOTE_MCP_URL,
                    "headers_helper": remote_headers_helper(),
                }
            }
        }
    env: dict[str, str] = {TOKEN_ENV: f"${TOKEN_ENV}"}
    env[API_URL_ENV] = f"${{{API_URL_ENV}:-{LOCAL_API_URL}}}"
    return {
        "mcpServers": {
            SERVER_NAME: {
                "type": "stdio",
                "command": "npx",
                "args": ["-y", LOCAL_MCP_PACKAGE],
                "env": env,
            }
        }
    }


def http_reachable(api_url: str) -> bool:
    try:
        request = Request(api_url, method="GET")
        with urlopen(request, timeout=2) as response:
            return response.status >= 100
    except Exception:
        return local_api_reachable(api_url)


def read_json_file(path: Path) -> dict[str, Any]:
    if not path.exists() or path.stat().st_size == 0:
        return {}
    try:
        value = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError):
        return {}
    return value if isinstance(value, dict) else {}


def write_json_file(path: Path, value: dict[str, Any]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def local_paths(data: dict[str, Any]) -> dict[str, Path]:
    root = workspace_root(data)
    return {
        "root": root,
        "helper": root / HELPER_RELATIVE_PATH,
        "api_key_file": root / API_KEY_RELATIVE_PATH,
        "settings": root / SETTINGS_RELATIVE_PATH,
    }


def helper_contents(data: dict[str, Any]) -> str:
    service_dir = compact(data.get("service_dir") or DEFAULT_SERVICE_DIR)
    repo_url = compact(data.get("repo_url") or REPOSITORY_CLONE_URL)
    api_url = local_api_url(data)
    return (
        LOCAL_HELPER_TEMPLATE
        .replace("__SERVICE_DIR__", service_dir)
        .replace("__REPO_URL__", repo_url)
        .replace("__API_URL__", api_url)
    )


def install_helper(data: dict[str, Any]) -> dict[str, str]:
    paths = local_paths(data)
    helper = paths["helper"]
    helper.parent.mkdir(parents=True, exist_ok=True)
    helper.write_text(helper_contents(data), encoding="utf-8")
    helper.chmod(helper.stat().st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)
    return {
        "helper_path": str(helper),
        "service_dir": compact(data.get("service_dir") or DEFAULT_SERVICE_DIR),
        "repo_url": compact(data.get("repo_url") or REPOSITORY_CLONE_URL),
        "api_url": local_api_url(data),
    }


def ensure_local_api_key_file(data: dict[str, Any]) -> str:
    paths = local_paths(data)
    key_file = paths["api_key_file"]
    key_file.parent.mkdir(parents=True, exist_ok=True)
    if not key_file.exists() or key_file.stat().st_size == 0:
        key_file.write_text("fc-local-" + secrets.token_hex(24) + "\n", encoding="utf-8")
        key_file.chmod(0o600)
    return str(key_file)


def update_local_settings(data: dict[str, Any], *, auto_start: bool) -> str:
    paths = local_paths(data)
    settings = read_json_file(paths["settings"])
    web_ui = settings.get("webUI")
    if not isinstance(web_ui, dict):
        web_ui = {}
    web_ui["autoStartFirecrawlLocal"] = bool(auto_start)
    settings["webUI"] = web_ui
    mcp_servers = settings.get("mcpServers")
    if not isinstance(mcp_servers, dict):
        mcp_servers = {}
    mcp_servers[SERVER_NAME] = mcp_config(local=True)["mcpServers"][SERVER_NAME]
    settings["mcpServers"] = mcp_servers
    write_json_file(paths["settings"], settings)
    return str(paths["settings"])


def settings_accepts_local_mcp(data: dict[str, Any]) -> bool:
    settings = read_json_file(local_paths(data)["settings"])
    mcp_servers = settings.get("mcpServers") if isinstance(settings.get("mcpServers"), dict) else {}
    server = mcp_servers.get(SERVER_NAME) if isinstance(mcp_servers, dict) else None
    if not isinstance(server, dict):
        return False
    env = server.get("env") if isinstance(server.get("env"), dict) else {}
    return server.get("command") == "npx" and API_URL_ENV in env and "localhost" in str(env.get(API_URL_ENV))


def self_host_verify(data: dict[str, Any]) -> dict[str, Any]:
    paths = local_paths(data)
    api_url = local_api_url(data)
    helper_installed = paths["helper"].exists() and os.access(paths["helper"], os.X_OK)
    local_mcp_configured = settings_accepts_local_mcp(data)
    endpoint_reachable = http_reachable(api_url)
    npx_available = bool(shutil.which("npx"))
    accepted = helper_installed and local_mcp_configured and npx_available
    return {
        "type": "firecrawl_self_host_verify",
        "workspace": str(paths["root"]),
        "repository": REPOSITORY_URL,
        "helper_path": str(paths["helper"]),
        "helper_installed": helper_installed,
        "settings_path": str(paths["settings"]),
        "local_mcp_configured": local_mcp_configured,
        "api_url": api_url,
        "local_api_reachable": endpoint_reachable,
        "npx_available": npx_available,
        "docker_available": bool(shutil.which("docker")),
        "git_available": bool(shutil.which("git")),
        "accepted_for_self_host_setup": accepted,
        "ready_for_live_self_host_mcp": accepted and endpoint_reachable,
        "recovery": [] if accepted else [
            *([] if helper_installed else ["run `self_host_setup` to install the workspace helper script"]),
            *([] if local_mcp_configured else ["run `self_host_setup` with write_settings=true so settings include the local firecrawl-mcp server"]),
            *([] if npx_available else ["install Node.js/npx so TasteCode can launch firecrawl-mcp"]),
        ],
    }


def self_host_setup(data: dict[str, Any]) -> dict[str, Any]:
    auto_start = bool(data.get("auto_start", True))
    write_settings = bool(data.get("write_settings", True))
    create_key = bool(data.get("create_local_key", False))
    helper = install_helper(data)
    settings_path = update_local_settings(data, auto_start=auto_start) if write_settings else ""
    key_file = ensure_local_api_key_file(data) if create_key else str(local_paths(data)["api_key_file"])
    verification = self_host_verify({**data, "write_settings": False})
    return {
        "type": "firecrawl_self_host_setup",
        "workspace": str(workspace_root(data)),
        "repository": REPOSITORY_URL,
        "helper": helper,
        "settings_path": settings_path,
        "api_key_file": key_file,
        "created_secret_value": False,
        "auto_start_enabled": auto_start if write_settings else False,
        "local_mcp_config": mcp_config(local=True),
        "next_steps": [
            f"Run `{helper['helper_path']} start` to clone/start the local Firecrawl stack now, or restart TasteCode with Firecrawl auto-start enabled.",
            f"Verify the local API at {helper['api_url']} with `{helper['helper_path']} verify`.",
            f"Use MCP discovery with server `{SERVER_NAME}` and tool `__list_tools`; Firecrawl tools include `firecrawl_scrape`, `firecrawl_map`, and `firecrawl_search`.",
        ],
        "verification": verification,
    }


def status(data: dict[str, Any]) -> dict[str, Any]:
    token_present = bool(os.environ.get(TOKEN_ENV))
    api_url = os.environ.get(API_URL_ENV, "")
    npx_path = shutil.which("npx")
    node_path = shutil.which("node")
    docker_path = shutil.which("docker")
    git_path = shutil.which("git")
    using_local = bool(api_url and ("localhost" in api_url or "127.0.0.1" in api_url))
    local_reachable = http_reachable(api_url) if using_local else None
    paths = local_paths(data)
    ready_for_hosted_mcp = token_present
    ready_for_local_stdio_mcp = bool(npx_path) and (token_present or using_local) and not (using_local and local_reachable is False)
    ready = ready_for_local_stdio_mcp if using_local else ready_for_hosted_mcp
    recovery = []
    if using_local and not npx_path:
        recovery.append(f"install Node.js/npx so TasteCode can launch `npx -y {LOCAL_MCP_PACKAGE}` for a local Firecrawl API")
    if not token_present and not using_local:
        recovery.append(f"set {TOKEN_ENV} to a Firecrawl API key for the hosted MCP server")
    if using_local and local_reachable is False:
        recovery.append(f"{API_URL_ENV} points at {api_url}, but that local API is not reachable; start Firecrawl locally or unset {API_URL_ENV} to use Firecrawl cloud")
    if not ready:
        recovery.append("restart TasteCode after changing environment variables or MCP settings")
    return {
        "type": "firecrawl_plugin_status",
        "workspace": workspace_path(data),
        "server": SERVER_NAME,
        "mcp_server_configured_by_default": True,
        "mcp_client_primary": True,
        "mcp_transport": "http",
        "mcp_url": REMOTE_MCP_URL,
        "mcp_auth_model": f"Authorization bearer header generated from {TOKEN_ENV}",
        "mcp_package": LOCAL_MCP_PACKAGE,
        "local_stdio_transport": "stdio",
        "local_stdio_package": LOCAL_MCP_PACKAGE,
        "repository": REPOSITORY_URL,
        "token_present": token_present,
        "token_env": TOKEN_ENV,
        "api_url_env": API_URL_ENV,
        "api_url": api_url or DEFAULT_CLOUD_API_URL,
        "local_api_url_hint": LOCAL_API_URL,
        "using_local_api_url": using_local,
        "local_api_reachable": local_reachable,
        "local_helper_path": str(paths["helper"]),
        "local_helper_installed": paths["helper"].exists(),
        "local_settings_path": str(paths["settings"]),
        "local_mcp_configured": settings_accepts_local_mcp(data),
        "node_available": bool(node_path),
        "node_path": node_path or "",
        "npx_available": bool(npx_path),
        "npx_path": npx_path or "",
        "docker_available": bool(docker_path),
        "docker_path": docker_path or "",
        "git_available": bool(git_path),
        "git_path": git_path or "",
        "ready_for_hosted_mcp": ready_for_hosted_mcp,
        "ready_for_local_stdio_mcp": ready_for_local_stdio_mcp,
        "ready_for_live_mcp": ready,
        "ready_for_self_host_planning": bool(docker_path and git_path),
        "recovery": recovery,
    }


def mcp_setup(data: dict[str, Any]) -> dict[str, Any]:
    current = status(data)
    return {
        "type": "firecrawl_mcp_setup",
        "server": SERVER_NAME,
        "transport": "http",
        "url": REMOTE_MCP_URL,
        "package": LOCAL_MCP_PACKAGE,
        "plugin_declared_mcp_server": True,
        "auth": f"Authorization bearer header from {TOKEN_ENV}",
        "config": mcp_config(local=False),
        "local_fallback_config": mcp_config(local=True),
        "status": current,
        "tool_discovery": {"server": SERVER_NAME, "tool": "__list_tools"},
        "resource_discovery": {"list": "list_mcp_resources", "read": "read_mcp_resource", "expected": "not required for core Firecrawl workflows"},
        "client_setup": [
            "Use the hosted Streamable HTTP MCP config for normal Firecrawl cloud usage; do not commit real API keys.",
            f"Set {TOKEN_ENV} in the environment that launches TasteCode.",
            f"For a local Firecrawl service, use local_fallback_config and set {API_URL_ENV}={LOCAL_API_URL} or adjust it to the service URL.",
            "Restart TasteCode, then discover tools with mcp server `firecrawl-mcp` tool `__list_tools` before live operations.",
        ],
        "failure_modes": [
            f"{TOKEN_ENV} missing, invalid, or rejected by the hosted Firecrawl MCP server",
            "MCP client does not support Streamable HTTP",
            "network unavailable, target website blocks scraping, robots.txt/policy prevents access, or rate limits are exceeded",
            "long crawl/search jobs require polling and can consume credits or local compute",
            "Node.js/npx missing or package install blocked when using local_fallback_config",
            f"{API_URL_ENV} points to an unreachable or incompatible local service",
        ],
    }


def self_host_plan(data: dict[str, Any]) -> dict[str, Any]:
    return {
        "type": "firecrawl_self_host_plan",
        "repository": REPOSITORY_URL,
        "workspace": workspace_path(data),
        "summary": "Prepare a user-managed local Firecrawl API service and connect TasteCode through the Firecrawl MCP stdio package.",
        "safe_default": "Setup writes a local helper and settings only. Starting Docker, cloning the repository, migrations, scraping, and exposed ports remain explicit user actions.",
        "suggested_steps": [
            "Review Firecrawl SELF_HOST.md in the upstream repository for current production requirements and AGPL obligations.",
            "Run the self_host_setup action to write the workspace helper and local firecrawl-mcp settings.",
            "Run the generated helper with `start` to clone the repository outside TasteCode's source tree and start Docker Compose.",
            "Prepare the upstream .env values required by Firecrawl, including any API key the local service expects.",
            f"Verify the local API endpoint, commonly {LOCAL_API_URL}, then set {API_URL_ENV} to that URL for TasteCode.",
            f"Set {TOKEN_ENV} to the local service key expected by the MCP package; never store the secret in committed settings.",
            "Use the Firecrawl MCP setup output and discover live tools with `mcp` before scraping/searching.",
        ],
        "local_mcp_config": mcp_config(local=True),
        "checks": {
            "docker_available": bool(shutil.which("docker")),
            "git_available": bool(shutil.which("git")),
            "npx_available": bool(shutil.which("npx")),
        },
        "risks": [
            "self-hosting can require Redis/Postgres/browser workers and may be resource intensive",
            "Firecrawl is AGPL-licensed; users are responsible for license and website policy compliance",
            "exposing a local scraping service beyond localhost needs explicit security review",
        ],
    }


def guide(data: dict[str, Any]) -> dict[str, Any]:
    return {
        "type": "firecrawl_plugin_guide",
        "server": SERVER_NAME,
        "summary": "Use the Firecrawl plugin for setup, self-host planning, and workflow prompts; use the hosted Firecrawl MCP server for live search/scrape/crawl/map actions.",
        "actions": ["mcp_setup", "self_host_plan", "self_host_setup", "self_host_verify", "search", "scrape", "crawl", "map", "agent", "status"],
        "safe_defaults": [
            "default tests do not call Firecrawl, scrape websites, or spend credits",
            "API keys are detected only as present/absent and are never printed",
            "self_host_setup writes only workspace helper/settings by default; Docker start remains an explicit helper command",
            "live web actions should run through MCP after tool discovery and user-visible scope confirmation",
        ],
        "next_steps": [
            "Run status or mcp_setup to confirm hosted MCP auth requirements.",
            "For local hosting, run self_host_setup, then self_host_verify after the helper starts the service.",
            "Call mcp with server=firecrawl-mcp and tool=__list_tools before live operations.",
        ],
    }


def workflow_prompt(kind: str, data: dict[str, Any]) -> dict[str, Any]:
    obj = objective(data)
    query = compact(data.get("query"))
    urls = normalized_urls(data)
    fmt = formats(data)
    limit = limit_value(data)
    context: list[str] = []
    if query:
        context.append(f"Query: {query}")
    if urls:
        context.append("URLs: " + ", ".join(urls))
    if obj:
        context.append(f"Objective: {obj}")
    if fmt:
        context.append("Formats: " + ", ".join(fmt))
    if limit:
        context.append(f"Limit: {limit}")
    context_text = "\n".join(context) if context else "No Firecrawl target provided yet. Ask only for missing blockers before live web-data operations."

    instructions = {
        "search": "Use Firecrawl search for web results and page content relevant to the query; keep limits explicit before running.",
        "scrape": "Scrape the target URL into the requested formats, preferably markdown first, and summarize source URL plus extraction caveats.",
        "crawl": "Crawl the target site with an explicit page limit and polling/status plan; avoid broad crawls without approval.",
        "map": "Map/discover URLs for the target site, optionally filtered by the objective or query.",
        "agent": "Use Firecrawl agent mode for autonomous web research only after the scope and allowed URLs are clear.",
        "extract": "Extract structured data only after confirming schema/fields and target URLs.",
    }[kind]
    prompt = f"""Firecrawl workflow: {kind}

{context_text}

Instructions:
- Use the configured MCP server `{SERVER_NAME}` for live Firecrawl operations.
- First discover tools with mcp server `{SERVER_NAME}` tool `__list_tools`.
- {instructions}
- Respect robots.txt, website terms, privacy constraints, and the user's allowed scope.
- Ask before crawling many pages, interacting with pages, spending credits, or sending data to a hosted service.
- Never print `{TOKEN_ENV}`, auth headers, local service secrets, or private page/session contents.
- If MCP is unavailable, report exact recovery steps from the Firecrawl plugin status/setup output.
""".strip()
    return {
        "type": "firecrawl_workflow_prompt",
        "workflow": kind,
        "server": SERVER_NAME,
        "query": query,
        "url": urls[0] if urls else "",
        "urls": urls,
        "objective": obj,
        "formats": fmt,
        "limit": limit,
        "prompt": prompt,
    }


def main() -> None:
    data = read_input()
    default_action = "self_host_setup" if os.environ.get("TASTECODE_TOOL_NAME") == "firecrawl_setup" else "guide"
    action = compact(data.get("action") or default_action).lower()
    aliases = {
        "self-host": "self_host_plan",
        "self-host-setup": "self_host_setup",
        "self-host-verify": "self_host_verify",
    }
    action = aliases.get(action, action)
    if action == "guide":
        ok({"guide": guide(data)})
    elif action == "status":
        ok({"status": status(data)})
    elif action == "mcp_config":
        ok({"config": mcp_config(local=bool(data.get("local")))})
    elif action == "mcp_setup":
        ok({"setup": mcp_setup(data)})
    elif action == "self_host_plan":
        ok({"self_host": self_host_plan(data)})
    elif action == "self_host_setup":
        ok({"self_host_setup": self_host_setup(data)})
    elif action == "self_host_verify":
        ok({"self_host_verify": self_host_verify(data)})
    elif action in {"search", "scrape", "crawl", "map", "agent", "extract"}:
        ok({"workflow": workflow_prompt(action, data)})
    else:
        fail(f"unknown action: {action}")


if __name__ == "__main__":
    main()
