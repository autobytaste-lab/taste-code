#!/usr/bin/env python3
"""Plugin MCP Builder workflow for TasteCode Superpower."""
from __future__ import annotations

import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import time
from typing import Any
from urllib.parse import urlparse

ACTIONS = [
    "plugin_mcp_analyze_repo",
    "plugin_mcp_generate_bundle",
    "plugin_mcp_acceptance",
    "plugin_mcp_build",
    "plugin_mcp_status",
]


def workspace() -> Path:
    return Path(os.environ.get("TASTECODE_WORKSPACE") or os.environ.get("TASTECODE_CWD") or os.getcwd()).resolve()


def builder_root() -> Path:
    return workspace() / ".tastecode" / "plugin-mcp-builder"


def ensure_dirs() -> None:
    root = builder_root()
    for child in ("runs", "repos", "generated"):
        (root / child).mkdir(parents=True, exist_ok=True)


def fail_result(message: str, **extra: Any) -> dict[str, Any]:
    return {"ok": False, "error": message, **extra}


def supported_repo_url(repo_url: str) -> bool:
    parsed = urlparse(repo_url)
    if parsed.scheme == "file":
        return bool(parsed.path)
    if parsed.scheme != "https":
        return False
    host = parsed.netloc.lower()
    return host in {"github.com", "www.github.com"} and parsed.path.count("/") >= 2


def safe_id(value: str) -> str:
    slug = re.sub(r"[^a-zA-Z0-9_.-]+", "-", value.strip().lower()).strip("-.")
    digest = hashlib.sha256(value.encode("utf-8")).hexdigest()[:12]
    if not slug:
        slug = "repo"
    return f"{slug[:48]}-{digest}"


def run_id_for(repo_url: str) -> str:
    return f"run-{int(time.time() * 1000)}-{hashlib.sha256(repo_url.encode('utf-8')).hexdigest()[:8]}"


def run_git(args: list[str], cwd: Path | None = None) -> str:
    proc = subprocess.run(["git", *args], cwd=cwd, text=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False)
    if proc.returncode != 0:
        raise RuntimeError(proc.stderr.strip() or proc.stdout.strip() or "git command failed")
    return proc.stdout.strip()


def clone_or_update(repo_url: str) -> tuple[Path, str]:
    ensure_dirs()
    dest = builder_root() / "repos" / safe_id(repo_url)
    if dest.exists() and (dest / ".git").is_dir():
        run_git(["fetch", "--all", "--prune"], cwd=dest)
    elif dest.exists():
        shutil.rmtree(dest)
        run_git(["clone", "--", repo_url, str(dest)])
    else:
        run_git(["clone", "--", repo_url, str(dest)])
    commit_sha = run_git(["rev-parse", "HEAD"], cwd=dest)
    return dest, commit_sha


def write_json(path: Path, payload: dict[str, Any]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


TEXT_EXTENSIONS = {".md", ".txt", ".json", ".toml", ".py", ".js", ".ts", ".yaml", ".yml", ".env", ".example"}
SECRET_RE = re.compile(r"\b[A-Z][A-Z0-9_]*(?:TOKEN|KEY|SECRET|API_KEY)\b")


def read_limited(path: Path, limit: int = 12000) -> str:
    try:
        return path.read_text(encoding="utf-8", errors="replace")[:limit]
    except OSError:
        return ""


def iter_source_files(root: Path) -> list[Path]:
    result: list[Path] = []
    for path in root.rglob("*"):
        if ".git" in path.parts or path.is_dir():
            continue
        if path.name in {"package.json", "pyproject.toml", "go.mod", "Cargo.toml", "Dockerfile", "docker-compose.yml"} or path.suffix in TEXT_EXTENSIONS:
            result.append(path)
    return result[:300]


def evidence(path: Path, root: Path, kind: str, snippet: str) -> dict[str, str]:
    return {"kind": kind, "path": str(path.relative_to(root)), "snippet": snippet.strip()[:240]}


def detect_runtime(root: Path) -> str:
    if (root / "package.json").is_file():
        return "node"
    if (root / "pyproject.toml").is_file() or any(root.glob("*.py")):
        return "python"
    if (root / "go.mod").is_file():
        return "go"
    if (root / "Cargo.toml").is_file():
        return "rust"
    return "unknown"


def recommended_command_for(root: Path, runtime: str, native: bool) -> list[str]:
    if runtime == "node":
        if native and (root / "server.js").is_file():
            return ["node", "server.js"]
        package = root / "package.json"
        content = read_limited(package)
        if '"start"' in content:
            return ["npm", "start"]
        return ["node", "server.js"] if (root / "server.js").is_file() else ["npm", "run", "start"]
    if runtime == "python":
        if native:
            for candidate in ("server.py", "main.py", "mcp_server.py"):
                if (root / candidate).is_file():
                    return ["python3", candidate]
        return ["python3", "-m", "pip", "install", "-e", "."]
    if runtime == "go":
        return ["go", "run", "."]
    return []


def analyze_source_tree(root: Path) -> dict[str, Any]:
    runtime = detect_runtime(root)
    items: list[dict[str, str]] = []
    mcp_score = 0
    wrapper_score = 0
    secrets: dict[str, dict[str, str]] = {}
    for path in iter_source_files(root):
        text = read_limited(path)
        lower = text.lower()
        lines = text.splitlines()
        snippet = lines[0] if lines else path.name
        if any(token in lower for token in ("@modelcontextprotocol", "fastmcp", "tools/list", "mcp.server", "json-rpc")):
            mcp_score += 2
            items.append(evidence(path, root, "mcp_signal", snippet))
        if any(token in lower for token in ("cli", "command line", "api", "endpoint", "http", "client")):
            wrapper_score += 1
            items.append(evidence(path, root, "wrapper_signal", snippet))
        for match in SECRET_RE.findall(text):
            secrets[match] = {"name": match, "prompt": match}
    if mcp_score >= 2:
        strategy = "native_mcp"
        confidence = "high"
        command = recommended_command_for(root, runtime, native=True)
    elif wrapper_score >= 1 and runtime != "unknown":
        strategy = "wrapper_candidate"
        confidence = "high"
        command = recommended_command_for(root, runtime, native=False)
    else:
        strategy = "unsupported"
        confidence = "low"
        command = []
    smoke_tests = [{"name": "list-tools", "tool": "__list_tools", "input": {}}] if strategy == "native_mcp" else []
    return {
        "strategy": strategy,
        "confidence": confidence,
        "detected_runtime": runtime,
        "evidence": items[:20],
        "recommended_command": command,
        "required_secrets": sorted(secrets.values(), key=lambda item: item["name"]),
        "recommended_smoke_tests": smoke_tests,
    }


def analyze_repo(data: dict[str, Any]) -> dict[str, Any]:
    repo_url = str(data.get("repo_url") or "").strip()
    if not supported_repo_url(repo_url):
        return fail_result("unsupported repository URL; use https://github.com/owner/repo or a file:// fixture repo")
    try:
        clone_path, commit_sha = clone_or_update(repo_url)
    except Exception as exc:
        return fail_result(f"clone failed: {exc}")
    run_id = str(data.get("run_id") or run_id_for(repo_url))
    run_dir = builder_root() / "runs" / run_id
    source_analysis = analyze_source_tree(clone_path)
    analysis = {
        "run_id": run_id,
        "repo_url": repo_url,
        "commit_sha": commit_sha,
        "clone_path": str(clone_path),
        "analysis_timestamp": int(time.time()),
        **source_analysis,
    }
    analysis_path = run_dir / "analysis.json"
    write_json(analysis_path, analysis)
    return {"analysis": analysis, "analysis_path": str(analysis_path), "run_id": run_id}


def recent_runs() -> list[dict[str, Any]]:
    runs_dir = builder_root() / "runs"
    if not runs_dir.is_dir():
        return []
    result: list[dict[str, Any]] = []
    for path in sorted(runs_dir.iterdir(), key=lambda p: p.name, reverse=True):
        summary = path / "summary.json"
        if summary.is_file():
            try:
                result.append(json.loads(summary.read_text(encoding="utf-8")))
            except json.JSONDecodeError:
                result.append({"run_id": path.name, "state": "failed", "error": "invalid summary.json"})
    return result[:20]


def status(_: dict[str, Any]) -> dict[str, Any]:
    ensure_dirs()
    return {
        "state": "ready",
        "root": str(builder_root()),
        "runs": recent_runs(),
        "actions": ACTIONS,
    }


def plugin_name_from_analysis(analysis: dict[str, Any]) -> str:
    clone_name = Path(str(analysis.get("clone_path") or "plugin")).name
    parsed = urlparse(str(analysis.get("repo_url") or ""))
    if parsed.path:
        clone_name = Path(parsed.path).name.replace(".git", "") or clone_name
    name = re.sub(r"[^a-z0-9-]+", "-", clone_name.lower().replace("_", "-")).strip("-")
    return name or "plugin-mcp"


def py_module_name(plugin_name: str) -> str:
    return plugin_name.replace("-", "_")


def command_to_manifest(command: list[str]) -> tuple[str, list[str]]:
    if not command:
        return "", []
    return command[0], command[1:]


def server_command_for_analysis(analysis: dict[str, Any]) -> tuple[str, list[str]]:
    clone_path = Path(str(analysis.get("clone_path") or ""))
    if analysis.get("strategy") == "native_mcp" and (clone_path / "package.json").is_file():
        package_text = read_limited(clone_path / "package.json")
        if '"start"' in package_text:
            return "npm", ["start"]
    return command_to_manifest(list(analysis.get("recommended_command") or []))


def mcp_server_name_for_analysis(analysis: dict[str, Any]) -> str:
    return f"{plugin_name_from_analysis(analysis)}-mcp"


def mcp_server_config_for_analysis(analysis: dict[str, Any]) -> dict[str, Any]:
    command, args = server_command_for_analysis(analysis)
    server: dict[str, Any] = {
        "transport": "stdio",
        "command": command,
        "args": args,
        "smokeTests": list(analysis.get("recommended_smoke_tests") or [
            {"name": "list-tools", "tool": "__list_tools", "input": {}, "expect": {"success": True, "nonEmpty": True}}
        ]),
    }
    for secret in analysis.get("required_secrets") or []:
        server.setdefault("env", {})[secret["name"]] = {
            "secret": True,
            "required": True,
            "scope": "user",
            "prompt": secret["prompt"],
        }
    return server


def state_from_layers(layers: dict[str, dict[str, Any]]) -> str:
    states = [item["state"] for item in layers.values()]
    if "failed" in states:
        return "failed"
    if "blocked" in states:
        return "blocked"
    if "degraded" in states or "skipped" in states:
        return "degraded"
    return "ready"


def setup_driver_content(plugin_name: str) -> str:
    return f'''#!/usr/bin/env python3
from __future__ import annotations

import json
import sys

PLUGIN_NAME = {plugin_name!r}


def main() -> None:
    raw = sys.stdin.read().strip()
    data = json.loads(raw) if raw else {{}}
    action = str(data.get("action") or "status")
    if action in {{"status", "mcp_setup", "verify"}}:
        print(json.dumps({{
            "ok": True,
            "plugin": PLUGIN_NAME,
            "action": action,
            "message": "Generated Plugin MCP bundle. This local tool only reports setup/status; MCP-provided tools are exposed by the declared mcpServers and verified through their smoke tests.",
        }}, indent=2))
        return
    print(json.dumps({{"ok": False, "error": f"unknown action: {{action}}"}}, indent=2))
    sys.exit(1)


if __name__ == "__main__":
    main()
'''


def generate_bundle_from_analysis(analysis: dict[str, Any], output_dir: str = "") -> dict[str, Any]:
    if analysis.get("confidence") == "low":
        return fail_result("low confidence analysis cannot generate a plugin bundle")
    if analysis.get("strategy") not in {"native_mcp", "wrapper_candidate"}:
        return fail_result(f"unsupported strategy for generation: {analysis.get('strategy')}")
    plugin_name = plugin_name_from_analysis(analysis)
    base = Path(output_dir).expanduser().resolve() if output_dir else builder_root() / "generated"
    plugin_dir = base / plugin_name
    tools_dir = plugin_dir / "tools"
    tools_dir.mkdir(parents=True, exist_ok=True)
    command, args = server_command_for_analysis(analysis)
    driver = f"./tools/{py_module_name(plugin_name)}.py"
    manifest: dict[str, Any] = {
        "name": plugin_name,
        "version": "0.1.0",
        "description": f"Generated Plugin MCP setup/status wrapper for {analysis.get('repo_url')}; MCP-provided tools come from declared mcpServers.",
        "defaultEnabled": True,
        "permissions": ["read", "write"],
        "tools": [
            {
                "name": plugin_name,
                "description": "Local setup/status helper; the external MCP server provides the actual MCP tools declared in mcpServers.",
                "inputSchema": {
                    "type": "object",
                    "additionalProperties": False,
                    "properties": {"action": {"type": "string", "enum": ["status", "mcp_setup", "verify"]}},
                },
                "command": driver,
                "requiredPermission": "workspace-write",
            }
        ],
        "mcpServers": {},
    }
    if analysis.get("strategy") == "native_mcp":
        manifest["mcpServers"][mcp_server_name_for_analysis(analysis)] = mcp_server_config_for_analysis(analysis)
    else:
        manifest["description"] += " (wrapper candidate draft)"
    for secret in analysis.get("required_secrets") or []:
        if manifest["mcpServers"]:
            first_server = next(iter(manifest["mcpServers"].values()))
            first_server.setdefault("env", {})[secret["name"]] = {
                "secret": True,
                "required": True,
                "scope": "user",
                "prompt": secret["prompt"],
            }
    write_json(plugin_dir / "plugin.json", manifest)
    driver_path = tools_dir / f"{py_module_name(plugin_name)}.py"
    driver_path.write_text(setup_driver_content(plugin_name), encoding="utf-8")
    driver_path.chmod(0o755)
    write_json(plugin_dir / "builder-analysis.json", analysis)
    return {"plugin_path": str(plugin_dir), "plugin_name": plugin_name, "state": "generated"}


def load_json_file(path_value: str) -> dict[str, Any]:
    path = Path(path_value).expanduser().resolve()
    return json.loads(path.read_text(encoding="utf-8"))


def generate_bundle(data: dict[str, Any]) -> dict[str, Any]:
    analysis_path = str(data.get("analysis_path") or "").strip()
    if not analysis_path:
        return fail_result("analysis_path is required")
    try:
        analysis = load_json_file(analysis_path)
    except Exception as exc:
        return fail_result(f"could not read analysis_path: {exc}")
    return generate_bundle_from_analysis(analysis, str(data.get("output_dir") or ""))


SECRET_VALUE_RE = re.compile(r"(?:sk|ghp|pat|tok|key|secret)[-_][A-Za-z0-9_-]{8,}|[A-Za-z0-9_=-]{24,}")


def redact(value: Any) -> Any:
    if isinstance(value, dict):
        return {
            key: ("[REDACTED]" if key.lower() in {"value", "token", "secret", "authorization"} else redact(item))
            for key, item in value.items()
        }
    if isinstance(value, list):
        return [redact(item) for item in value]
    if isinstance(value, str):
        return SECRET_VALUE_RE.sub("[REDACTED]", value)
    return value


def layer(
    state: str,
    checks: list[str] | None = None,
    errors: list[str] | None = None,
    recovery: list[str] | None = None,
) -> dict[str, Any]:
    return {"state": state, "checks": checks or [], "errors": errors or [], "recovery": recovery or []}


def static_acceptance(plugin_path: Path) -> dict[str, Any]:
    checks: list[str] = []
    errors: list[str] = []
    manifest_path = plugin_path / "plugin.json"
    if not manifest_path.is_file():
        return layer("failed", errors=["plugin.json is missing"], recovery=["Generate or provide a TasteCode plugin bundle path."])
    try:
        manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
        checks.append("plugin.json parses")
    except json.JSONDecodeError as exc:
        return layer("failed", errors=[f"plugin.json parse failed: {exc}"], recovery=["Fix plugin.json syntax."])
    for tool in manifest.get("tools") or []:
        command = str(tool.get("command") or "")
        if command.startswith("./") and not (plugin_path / command[2:]).is_file():
            errors.append(f"tool command does not exist: {command}")
        else:
            checks.append(f"tool command exists: {command}")
    for server_name, server in (manifest.get("mcpServers") or {}).items():
        smoke = server.get("smokeTests") or []
        if not smoke:
            errors.append(f"mcp server {server_name} has no smokeTests")
        else:
            checks.append(f"mcp server {server_name} declares smokeTests")
        for scope_name in ("env", "headers"):
            for key, spec in (server.get(scope_name) or {}).items():
                if isinstance(spec, dict) and spec.get("secret") and str(spec.get("value") or ""):
                    errors.append(f"embedded secret value for {scope_name}.{key}")
    state = "ready" if not errors else "failed"
    recovery = [] if not errors else [
        "Remove embedded secret values and keep only secret names/prompts.",
        "Ensure relative commands and smokeTests are present.",
    ]
    return layer(state, checks=checks, errors=errors, recovery=recovery)


def provider_static_acceptance(report: dict[str, Any]) -> dict[str, Any]:
    checks: list[str] = []
    errors: list[str] = []
    server = report.get("mcp_server") or {}
    if report.get("provider", {}).get("strategy") != "native_mcp":
        errors.append("provider report is only valid for native_mcp strategy")
    else:
        checks.append("provider strategy is native_mcp")
    if not str(server.get("transport") or ""):
        errors.append("mcp server transport is missing")
    else:
        checks.append("mcp server transport is declared")
    if not str(server.get("command") or ""):
        errors.append("mcp server command is missing")
    else:
        checks.append("mcp server command is declared")
    if not server.get("smokeTests"):
        errors.append("mcp server smokeTests are missing")
    else:
        checks.append("mcp server smokeTests are declared")
    for scope_name in ("env", "headers"):
        for key, spec in (server.get(scope_name) or {}).items():
            if isinstance(spec, dict) and spec.get("secret") and str(spec.get("value") or ""):
                errors.append(f"embedded secret value for {scope_name}.{key}")
    return layer(
        "ready" if not errors else "blocked",
        checks=checks,
        errors=errors,
        recovery=[] if not errors else ["Fix the provider report command, transport, smoke tests, or secret specs."],
    )


def provider_report_from_analysis(analysis: dict[str, Any], live: bool) -> dict[str, Any]:
    server_name = mcp_server_name_for_analysis(analysis)
    server = mcp_server_config_for_analysis(analysis)
    report: dict[str, Any] = {
        "run_id": analysis.get("run_id"),
        "repo_url": analysis.get("repo_url"),
        "commit_sha": analysis.get("commit_sha"),
        "provider": {
            "name": plugin_name_from_analysis(analysis),
            "server_name": server_name,
            "strategy": analysis.get("strategy"),
            "confidence": analysis.get("confidence"),
            "discovery": [item.get("snippet", "") for item in analysis.get("evidence") or []],
        },
        "mcp_server": server,
        "layers": {},
    }
    report["layers"] = {
        "static": provider_static_acceptance(report),
        "raw_protocol": layer("skipped", recovery=["Pass live=true after required dependencies and secrets are available."]) if not live else layer("skipped", recovery=["Live provider protocol checks are not run from cloned provider reports yet."]),
        "tastecode_runtime": layer("skipped", recovery=["Register this MCP server as a provider in TasteCode and run runtime acceptance from a live app session."]),
    }
    report["state"] = state_from_layers(report["layers"])
    return redact(report)


def provider_guide_content(report: dict[str, Any]) -> str:
    server = report.get("mcp_server") or {}
    provider = report.get("provider") or {}
    config = json.dumps({provider.get("server_name", "provider-mcp"): server}, indent=2)
    return "\n".join([
        f"# MCP Provider Report: {provider.get('name', 'provider')}",
        "",
        "This repository already appears to expose a native MCP server. Treat the server as the tool provider.",
        "Generate a TasteCode plugin bundle only when you need optional setup/status UX or a wrapper fallback.",
        "",
        "## Suggested MCP server configuration",
        "",
        "```json",
        config,
        "```",
        "",
        "## Acceptance",
        "",
        f"State: `{report.get('state')}`",
        "Run with `live=true` after dependencies and required secrets are available to verify raw protocol behavior.",
    ]) + "\n"


def write_provider_artifacts(analysis: dict[str, Any], live: bool) -> dict[str, str]:
    run_id = str(analysis.get("run_id"))
    run_dir = builder_root() / "runs" / run_id
    report = provider_report_from_analysis(analysis, live)
    report_path = run_dir / "provider-report.json"
    guide_path = run_dir / "provider-guide.md"
    write_json(report_path, report)
    guide_path.write_text(provider_guide_content(report), encoding="utf-8")
    return {"provider_report_path": str(report_path), "provider_guide_path": str(guide_path)}


def read_mcp_response(proc: subprocess.Popen[bytes], timeout_seconds: float = 5.0) -> dict[str, Any]:
    assert proc.stdout is not None
    header = proc.stdout.readline().decode("utf-8", errors="replace")
    if not header.startswith("Content-Length:"):
        raise RuntimeError(f"missing Content-Length response header: {header.strip()}")
    length = int(header.split(":", 1)[1].strip())
    proc.stdout.readline()
    return json.loads(proc.stdout.read(length).decode("utf-8", errors="replace"))


def write_mcp_request(proc: subprocess.Popen[bytes], payload: dict[str, Any]) -> None:
    assert proc.stdin is not None
    body = json.dumps(payload).encode("utf-8")
    proc.stdin.write(f"Content-Length: {len(body)}\r\n\r\n".encode("utf-8") + body)
    proc.stdin.flush()


def call_mcp(proc: subprocess.Popen[bytes], request_id: int, method: str, params: dict[str, Any] | None = None) -> dict[str, Any]:
    write_mcp_request(proc, {"jsonrpc": "2.0", "id": request_id, "method": method, "params": params or {}})
    response = read_mcp_response(proc)
    if "error" in response:
        raise RuntimeError(str(response["error"]))
    return response.get("result") or {}


def raw_protocol_acceptance(plugin_path: Path, manifest: dict[str, Any], live: bool) -> dict[str, Any]:
    if not live:
        return layer("skipped", recovery=["Pass live=true after required dependencies and secrets are available."])
    checks: list[str] = []
    errors: list[str] = []
    for server_name, server in (manifest.get("mcpServers") or {}).items():
        if server.get("transport", "stdio") != "stdio":
            return layer("skipped", recovery=[f"raw protocol test only supports stdio in this implementation; {server_name} is not stdio"])
        if server.get("env"):
            return layer("blocked", recovery=[f"Provide required secrets for {server_name} before live raw protocol acceptance."])
        command = str(server.get("command") or "")
        args = [str(item) for item in server.get("args") or []]
        executable = str((plugin_path / command[2:]).resolve()) if command.startswith("./") else command
        proc = subprocess.Popen(
            [executable, *args],
            cwd=plugin_path,
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
        )
        try:
            call_mcp(proc, 1, "initialize")
            checks.append("initialize succeeded")
            write_mcp_request(proc, {"jsonrpc": "2.0", "method": "notifications/initialized", "params": {}})
            tools_result = call_mcp(proc, 2, "tools/list")
            tool_names = {tool.get("name") for tool in tools_result.get("tools") or []}
            if tool_names:
                checks.append("tools/list returned tools")
            else:
                errors.append("tools/list returned no tools")
            request_id = 3
            for smoke in server.get("smokeTests") or []:
                tool_name = smoke.get("tool")
                if tool_name == "__list_tools":
                    checks.append("smoke listed tools")
                    continue
                if tool_name not in tool_names:
                    errors.append(f"smoke tool missing: {tool_name}")
                    continue
                call_mcp(proc, request_id, "tools/call", {"name": tool_name, "arguments": smoke.get("input") or {}})
                request_id += 1
                checks.append(f"smoke call succeeded: {tool_name}")
        except Exception as exc:
            errors.append(str(exc))
        finally:
            proc.kill()
            try:
                proc.wait(timeout=2)
            except subprocess.TimeoutExpired:
                proc.terminate()
    return layer(
        "ready" if not errors else "failed",
        checks=checks,
        errors=errors,
        recovery=[] if not errors else ["Fix the MCP server command, framing, startup, or smoke test declaration."],
    )


def acceptance(data: dict[str, Any]) -> dict[str, Any]:
    plugin_path_value = str(data.get("plugin_path") or "").strip()
    if not plugin_path_value:
        return fail_result("plugin_path is required")
    plugin_path = Path(plugin_path_value).expanduser().resolve()
    run_id = str(data.get("run_id") or f"accept-{int(time.time() * 1000)}")
    manifest_path = plugin_path / "plugin.json"
    manifest: dict[str, Any] = {}
    if manifest_path.is_file():
        try:
            manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
        except json.JSONDecodeError:
            manifest = {}
    report: dict[str, Any] = {
        "run_id": run_id,
        "plugin_path": str(plugin_path),
        "layers": {
            "static": static_acceptance(plugin_path),
            "raw_protocol": raw_protocol_acceptance(plugin_path, manifest, bool(data.get("live"))),
            "tastecode_runtime": layer("skipped", recovery=["Run TasteCode runtime acceptance from a live app session in a later workflow."]),
        },
    }
    report["state"] = state_from_layers(report["layers"])
    redacted_report = redact(report)
    acceptance_path = builder_root() / "runs" / run_id / "acceptance.json"
    write_json(acceptance_path, redacted_report)
    return {"acceptance": redacted_report, "acceptance_path": str(acceptance_path), "run_id": run_id}


def failed_summary(run_id: str, analysis: dict[str, Any], analysis_path: str, error: str) -> dict[str, Any]:
    summary = {
        "run_id": run_id,
        "state": "failed",
        "strategy": analysis.get("strategy"),
        "artifact_role": "none",
        "analysis_path": analysis_path,
        "error": error,
        "next_steps": ["Review analysis evidence and provide a repo with native MCP or clear API/CLI wrapper signals."],
    }
    write_json(builder_root() / "runs" / run_id / "summary.json", summary)
    return summary


def plugin_bundle_summary(run_id: str, analysis: dict[str, Any], analysis_path: str, data: dict[str, Any]) -> dict[str, Any]:
    generated = generate_bundle_from_analysis(analysis, str(data.get("output_dir") or ""))
    if generated.get("ok") is False:
        return failed_summary(run_id, analysis, analysis_path, str(generated.get("error") or "generation failed"))
    accepted = acceptance({"plugin_path": generated["plugin_path"], "run_id": run_id, "live": bool(data.get("live"))})
    state = accepted["acceptance"]["state"]
    next_steps: list[str] = []
    if accepted["acceptance"]["layers"]["raw_protocol"]["state"] == "skipped":
        next_steps.append("Run with live=true after dependencies and secrets are available to verify raw MCP protocol behavior.")
    if accepted["acceptance"]["layers"]["tastecode_runtime"]["state"] == "skipped":
        next_steps.append("Run TasteCode runtime acceptance from a live app session before declaring end-to-end readiness.")
    artifact_role = "tastecode_setup_wrapper" if analysis.get("strategy") == "native_mcp" else "tastecode_wrapper_candidate"
    summary = {
        "run_id": run_id,
        "state": state,
        "strategy": analysis.get("strategy"),
        "artifact_role": artifact_role,
        "plugin_path": generated["plugin_path"],
        "analysis_path": analysis_path,
        "acceptance_path": accepted["acceptance_path"],
        "next_steps": next_steps,
    }
    write_json(builder_root() / "runs" / run_id / "summary.json", summary)
    return summary


def provider_report_summary(run_id: str, analysis: dict[str, Any], analysis_path: str, data: dict[str, Any]) -> dict[str, Any]:
    artifacts = write_provider_artifacts(analysis, bool(data.get("live")))
    report = load_json_file(artifacts["provider_report_path"])
    next_steps = [
        "Register the MCP server as a provider in TasteCode using the provider guide.",
        "Run with live=true after dependencies and secrets are available to verify raw MCP protocol behavior.",
        "Use bundle=true only if you also need optional TasteCode setup/status plugin UX.",
    ]
    summary = {
        "run_id": run_id,
        "state": report.get("state"),
        "strategy": analysis.get("strategy"),
        "artifact_role": "mcp_provider_report",
        "analysis_path": analysis_path,
        **artifacts,
        "next_steps": next_steps,
    }
    write_json(builder_root() / "runs" / run_id / "summary.json", summary)
    return summary


def build(data: dict[str, Any]) -> dict[str, Any]:
    analyzed = analyze_repo(data)
    if analyzed.get("ok") is False:
        return analyzed
    analysis = analyzed["analysis"]
    run_id = analyzed["run_id"]
    analysis_path = analyzed["analysis_path"]
    if analysis.get("strategy") == "native_mcp" and not bool(data.get("bundle")):
        summary = provider_report_summary(run_id, analysis, analysis_path, data)
    else:
        summary = plugin_bundle_summary(run_id, analysis, analysis_path, data)
    return {"builder": summary}


def handle(action: str, data: dict[str, Any]) -> dict[str, Any]:
    if action == "plugin_mcp_status":
        return {"builder": status(data)}
    if action == "plugin_mcp_analyze_repo":
        result = analyze_repo(data)
        if result.get("ok") is False:
            return result
        return result
    if action == "plugin_mcp_generate_bundle":
        return generate_bundle(data)
    if action == "plugin_mcp_acceptance":
        return acceptance(data)
    if action == "plugin_mcp_build":
        return build(data)
    raise ValueError(f"unknown Plugin MCP Builder action: {action}")
