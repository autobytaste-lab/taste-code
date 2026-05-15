#!/usr/bin/env python3
"""TasteCode text-to-cad plugin tool.

The upstream earthtojake/text-to-cad repository is an agent-skills and local CAD
runtime bundle, not an MCP server. This plugin therefore exposes safe workflow
prompts, setup/status reports, and an inspectable workspace helper. It does not
clone repositories, install dependencies, run CAD code, or start CAD Explorer
unless the user explicitly runs the generated helper.
"""

from __future__ import annotations

import json
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import sys
from typing import Any


REPOSITORY_URL = "https://github.com/earthtojake/text-to-cad"
REPOSITORY_CLONE_URL = "https://github.com/earthtojake/text-to-cad.git"
UPSTREAM_ANALYZED_COMMIT = "f921990ec5bc9245302ef88835ff91612f032c49"
UNIVERSAL_INSTALL_COMMAND = "npx agent-skills-cli add earthtojake/text-to-cad"
DEFAULT_SERVICE_DIR = "$HOME/.tastecode/services/text-to-cad"
HELPER_RELATIVE_PATH = ".tastecode/text-to-cad-local.sh"
SUPPORTED_SKILLS = ["cad", "step-parts", "cad-explorer", "urdf", "sdf", "srdf", "sendcutsend"]
SUPPORTED_AGENTS = ["codex", "claude", "gemini", "openclaw", "cursor", "vscode", "goose", "project"]
SUPPORTED_EXPLORER_SUFFIXES = {".step", ".stp", ".stl", ".3mf", ".dxf", ".urdf", ".srdf", ".sdf"}
ROOT = Path(os.environ.get("TASTECODE_PLUGIN_ROOT") or Path(__file__).resolve().parents[1])

HELPER_TEMPLATE = """#!/usr/bin/env bash
set -euo pipefail

# TasteCode helper for earthtojake/text-to-cad.
# This file is generated for the current workspace. It is intentionally
# inspectable and keeps the upstream checkout outside this repository by default.

SERVICE_DIR="${TEXT_TO_CAD_SERVICE_DIR:-__SERVICE_DIR__}"
REPO_URL="${TEXT_TO_CAD_REPO_URL:-__REPO_URL__}"
AGENT="${TEXT_TO_CAD_AGENT:-__AGENT__}"
SKILL="${TEXT_TO_CAD_SKILL:-__SKILL__}"
INSTALL_FLAGS="${TEXT_TO_CAD_INSTALL_FLAGS:-}"
PYTHON_BIN="${PYTHON_BIN:-python3.11}"
WORKSPACE_ROOT="${TEXT_TO_CAD_WORKSPACE_ROOT:-$(pwd)}"

usage() {
  cat <<USAGE
Usage: $0 {clone|install-skills|dry-run-skills|list-skills|setup-runtime|setup-explorer|explorer|status|verify|env}

Commands:
  clone            Clone or reuse the upstream text-to-cad repository.
  install-skills   Run upstream scripts/install.sh for the configured agent/skill.
  dry-run-skills   Preview upstream skill installation without writing files.
  list-skills       List skills discovered by the upstream installer.
  setup-runtime    Create .venv and install skills/cad/requirements.txt.
  setup-explorer   npm install CAD Explorer dependencies.
  explorer         Start/reuse CAD Explorer for WORKSPACE_ROOT; pass an optional file path.
  status           Print configured paths and dependency availability.
  verify           Check helper acceptance and local dependency/setup readiness.
  env              Print environment overrides you can customize.

Environment:
  TEXT_TO_CAD_SERVICE_DIR     Upstream checkout directory.
  TEXT_TO_CAD_REPO_URL        Repository URL.
  TEXT_TO_CAD_AGENT           Installer agent target: codex, claude, gemini, openclaw, cursor, vscode, goose, project.
  TEXT_TO_CAD_SKILL           Optional single skill: cad, step-parts, cad-explorer, urdf, sdf, srdf, sendcutsend, or all.
  TEXT_TO_CAD_INSTALL_FLAGS   Extra installer flags such as --link or --force; use with care.
  TEXT_TO_CAD_WORKSPACE_ROOT  CAD project root for CAD Explorer.
  PYTHON_BIN                  Python binary for CAD runtime setup; upstream docs use python3.11.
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
    echo "text-to-cad repo already exists: $SERVICE_DIR"
    return 0
  fi
  git clone "$REPO_URL" "$SERVICE_DIR"
  echo "Cloned text-to-cad to $SERVICE_DIR"
}

install_skills() {
  clone_repo
  cd "$SERVICE_DIR"
  chmod +x scripts/*.sh scripts/install-skills.py 2>/dev/null || true
  if [[ "$SKILL" == "" || "$SKILL" == "all" ]]; then
    ./scripts/install.sh --agent "$AGENT" $INSTALL_FLAGS
  else
    ./scripts/install.sh --agent "$AGENT" --skill "$SKILL" $INSTALL_FLAGS
  fi
  echo "Restart your agent if newly installed skills do not appear."
}

dry_run_skills() {
  TEXT_TO_CAD_INSTALL_FLAGS="${TEXT_TO_CAD_INSTALL_FLAGS:-} --dry-run" install_skills
}

list_skills() {
  clone_repo
  cd "$SERVICE_DIR"
  chmod +x scripts/*.sh scripts/install-skills.py 2>/dev/null || true
  ./scripts/install.sh --list
}

setup_runtime() {
  clone_repo
  cd "$SERVICE_DIR"
  require_command "$PYTHON_BIN"
  "$PYTHON_BIN" -m venv .venv
  ./.venv/bin/python -m pip install --upgrade pip
  ./.venv/bin/pip install -r skills/cad/requirements.txt
}

setup_explorer() {
  clone_repo
  cd "$SERVICE_DIR"
  require_command npm
  npm --prefix skills/cad-explorer/scripts/explorer install
}

start_explorer() {
  clone_repo
  cd "$SERVICE_DIR"
  require_command npm
  file_arg="${1:-}"
  if [[ -n "$file_arg" ]]; then
    npm --prefix skills/cad-explorer/scripts/explorer run dev:ensure -- --workspace-root "$WORKSPACE_ROOT" --root-dir . --file "$file_arg"
  else
    npm --prefix skills/cad-explorer/scripts/explorer run dev:ensure -- --workspace-root "$WORKSPACE_ROOT" --root-dir .
  fi
}

status_helper() {
  echo "Service dir:    $SERVICE_DIR"
  echo "Repo URL:       $REPO_URL"
  echo "Agent target:   $AGENT"
  echo "Skill target:   ${SKILL:-all}"
  echo "Install flags:  ${INSTALL_FLAGS:-none}"
  echo "Workspace root: $WORKSPACE_ROOT"
  echo "git:            $(command -v git || true)"
  echo "npm:            $(command -v npm || true)"
  echo "python:         $(command -v "$PYTHON_BIN" || true)"
  if [[ -d "$SERVICE_DIR/.git" ]]; then
    echo "checkout:       present"
  else
    echo "checkout:       missing"
  fi
  if [[ -x "$SERVICE_DIR/.venv/bin/python" ]]; then
    echo "cad venv:       present"
  else
    echo "cad venv:       missing"
  fi
  if [[ -d "$SERVICE_DIR/skills/cad-explorer/scripts/explorer/node_modules" ]]; then
    echo "explorer deps:  present"
  else
    echo "explorer deps:  missing"
  fi
}

verify_helper() {
  status_helper
  test -x "$0"
  echo "accepted_for_local_setup: yes"
}

case "${1:-}" in
  clone) clone_repo ;;
  install-skills) install_skills ;;
  dry-run-skills) dry_run_skills ;;
  list-skills) list_skills ;;
  setup-runtime) setup_runtime ;;
  setup-explorer) setup_explorer ;;
  explorer) shift || true; start_explorer "${1:-}" ;;
  status) status_helper ;;
  verify) verify_helper ;;
  env)
    cat <<ENV
export TEXT_TO_CAD_SERVICE_DIR="$SERVICE_DIR"
export TEXT_TO_CAD_REPO_URL="$REPO_URL"
export TEXT_TO_CAD_AGENT="$AGENT"
export TEXT_TO_CAD_SKILL="${SKILL:-all}"
export TEXT_TO_CAD_INSTALL_FLAGS="$INSTALL_FLAGS"
export TEXT_TO_CAD_WORKSPACE_ROOT="$WORKSPACE_ROOT"
export PYTHON_BIN="$PYTHON_BIN"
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


def tool_path(name: str) -> str:
    return shutil.which(name) or ""


def git_repo_root(path: Path) -> Path | None:
    try:
        proc = subprocess.run(
            ["git", "-C", str(path), "rev-parse", "--show-toplevel"],
            stdout=subprocess.PIPE,
            stderr=subprocess.DEVNULL,
            text=True,
            check=False,
            timeout=2,
        )
    except Exception:
        return None
    if proc.returncode != 0:
        return None
    text = proc.stdout.strip()
    return Path(text) if text else None


def service_dir(data: dict[str, Any]) -> str:
    return compact(data.get("service_dir") or DEFAULT_SERVICE_DIR)


def repo_url(data: dict[str, Any]) -> str:
    return compact(data.get("repo_url") or REPOSITORY_CLONE_URL)


def agent_target(data: dict[str, Any]) -> str:
    agent = compact(data.get("agent") or "codex").lower()
    if agent not in SUPPORTED_AGENTS:
        fail(f"agent must be one of: {', '.join(SUPPORTED_AGENTS)}")
    return agent


def skill_target(data: dict[str, Any]) -> str:
    skill = compact(data.get("skill") or "")
    if skill and skill not in SUPPORTED_SKILLS:
        fail(f"skill must be one of: {', '.join(SUPPORTED_SKILLS)}")
    return skill


def file_target(data: dict[str, Any]) -> str:
    return compact(data.get("file") or data.get("path"))


def status(data: dict[str, Any]) -> dict[str, Any]:
    root = workspace_root(data)
    helper = root / HELPER_RELATIVE_PATH
    svc = Path(os.path.expandvars(os.path.expanduser(service_dir(data))))
    checkout = svc / ".git"
    venv_python = svc / ".venv" / "bin" / "python"
    explorer_node_modules = svc / "skills" / "cad-explorer" / "scripts" / "explorer" / "node_modules"
    py311 = tool_path("python3.11")
    npm = tool_path("npm")
    git = tool_path("git")
    return {
        "type": "text_to_cad_status",
        "workspace": str(root),
        "repository": REPOSITORY_URL,
        "shape": "plugin-only",
        "mcp_applies": False,
        "upstream_mcp_server_found": False,
        "upstream_analyzed_commit": UPSTREAM_ANALYZED_COMMIT,
        "universal_install_command": UNIVERSAL_INSTALL_COMMAND,
        "helper_path": str(helper),
        "helper_installed": helper.exists() and os.access(helper, os.X_OK),
        "service_dir": service_dir(data),
        "checkout_present": checkout.exists(),
        "cad_runtime_present": venv_python.exists(),
        "cad_explorer_deps_present": explorer_node_modules.exists(),
        "dependencies": {
            "git": bool(git),
            "git_path": git,
            "python3_11": bool(py311),
            "python3_11_path": py311,
            "npm": bool(npm),
            "npm_path": npm,
        },
        "accepted_for_local_setup": helper.exists() and bool(git),
        "ready_for_cad_runtime": checkout.exists() and venv_python.exists(),
        "ready_for_cad_explorer": checkout.exists() and explorer_node_modules.exists() and bool(npm),
        "recovery": recovery_steps(helper.exists(), bool(git), bool(py311), bool(npm), checkout.exists(), venv_python.exists(), explorer_node_modules.exists()),
    }


def recovery_steps(helper_installed: bool, git_ok: bool, py_ok: bool, npm_ok: bool, checkout_ok: bool, venv_ok: bool, explorer_ok: bool) -> list[str]:
    steps: list[str] = []
    if not helper_installed:
        steps.append("run text_to_cad_setup with action=setup_local to write the workspace helper")
    if not git_ok:
        steps.append("install git so the helper can clone the upstream repository")
    if not checkout_ok:
        steps.append("run .tastecode/text-to-cad-local.sh clone")
    if not py_ok:
        steps.append("install Python 3.11 or set PYTHON_BIN before running setup-runtime")
    if not venv_ok:
        steps.append("run .tastecode/text-to-cad-local.sh setup-runtime to install skills/cad/requirements.txt")
    if not npm_ok:
        steps.append("install Node.js/npm before using CAD Explorer")
    if not explorer_ok:
        steps.append("run .tastecode/text-to-cad-local.sh setup-explorer to install CAD Explorer dependencies")
    if steps:
        steps.append("restart TasteCode or your agent after installing/updating external skills")
    return steps


def guide(data: dict[str, Any]) -> dict[str, Any]:
    return {
        "type": "text_to_cad_guide",
        "repository": REPOSITORY_URL,
        "shape": "plugin-only",
        "summary": "Use the text-to-cad plugin for CAD workflow prompts, skill installation guidance, and local helper setup. The upstream repository does not declare an MCP server and the Plugin MCP Builder classified it as unsupported for MCP generation.",
        "upstream_analyzed_commit": UPSTREAM_ANALYZED_COMMIT,
        "universal_install_command": UNIVERSAL_INSTALL_COMMAND,
        "upstream_skills": SUPPORTED_SKILLS,
        "safe_defaults": [
            "default plugin actions do not clone repositories, install dependencies, start servers, or call network services",
            "generated helper keeps the upstream checkout outside the active project by default",
            "CAD sources should be edited before regenerated artifacts and generated model files should be committed intentionally",
        ],
        "next_steps": [
            "Run status to inspect local prerequisites.",
            "Run setup_local to write .tastecode/text-to-cad-local.sh when you want a local helper.",
            "Run install_skills for an assistant workflow prompt, or run the helper explicitly to install upstream skills.",
            "Use generate/explore prompts to guide CAD source edits and CAD Explorer review.",
        ],
    }


def install_plan(data: dict[str, Any]) -> dict[str, Any]:
    agent = agent_target(data)
    skill = skill_target(data)
    command = f"./scripts/install.sh --agent {agent}" + (f" --skill {skill}" if skill else "")
    dry_run_command = command + " --dry-run"
    prompt = f"""Text-to-CAD skill installation workflow

Repository: {REPOSITORY_URL}
Agent target: {agent}
Skill target: {skill or 'all bundled skills'}

Source-of-truth upstream commands:
- git clone {REPOSITORY_CLONE_URL}
- cd text-to-cad
- {dry_run_command}
- {command}
- Optional universal installer: {UNIVERSAL_INSTALL_COMMAND}
- Restart the agent if newly installed skills do not appear

Instructions:
- Do not run installation commands until the user confirms the target agent and destination.
- Prefer the generated helper `.tastecode/text-to-cad-local.sh install-skills` after `setup_local` if the user wants a reproducible local path.
- Use `--dry-run` first when changing a user-level skill directory.
- Do not delete or replace existing skills unless the user explicitly requests `--force`.
""".strip()
    return {
        "type": "text_to_cad_install_plan",
        "agent": agent,
        "skill": skill,
        "command": command,
        "dry_run_command": dry_run_command,
        "universal_install_command": UNIVERSAL_INSTALL_COMMAND,
        "installer_options": ["--skill <name>", "--dry-run", "--force", "--link", "--list"],
        "prompt": prompt,
    }


def workflow_prompt(kind: str, data: dict[str, Any]) -> dict[str, Any]:
    obj = objective(data)
    fmt = compact(data.get("format"))
    skill = skill_target(data) if data.get("skill") else skill_for_kind(kind)
    file_path = file_target(data)
    if kind in {"explore", "review"} and file_path:
        suffix = Path(file_path).suffix.lower()
        if suffix and suffix not in SUPPORTED_EXPLORER_SUFFIXES:
            fail("file must be a CAD Explorer supported file: .step, .stp, .stl, .3mf, .dxf, .urdf, .srdf, or .sdf")
    context = []
    if obj:
        context.append(f"Objective: {obj}")
    if fmt:
        context.append(f"Target format: {fmt}")
    if skill:
        context.append(f"Suggested upstream skill: {skill}")
    if file_path:
        context.append(f"Model file: {file_path}")
    context_text = "\n".join(context) if context else "No CAD objective provided yet. Ask for the missing design target, dimensions, constraints, and output format before editing files."
    prompt = f"""Text-to-CAD workflow: {kind.replace('_', ' ')}

{context_text}

Instructions:
- Use the upstream text-to-cad skills as workflow guidance when available: cad, step-parts, cad-explorer, urdf, sdf, srdf, and sendcutsend.
- Edit source-controlled CAD or robot-description source files first; regenerate explicit STEP/STL/3MF/DXF/GLB/URDF/SDF/SRDF targets after source changes.
- Keep generated artifacts intentional. Warn before broad generation, large LFS-heavy assets, or overwriting existing model outputs.
- For CAD Explorer review, use `.tastecode/text-to-cad-local.sh explorer` only after the user has run setup_local and installed explorer dependencies.
- For local CAD generation, verify Python 3.11 and `skills/cad/requirements.txt` runtime setup first.
- Do not invent upstream MCP tools; this integration is plugin-only unless the upstream project adds an MCP server.
""".strip()
    return {
        "type": "text_to_cad_workflow_prompt",
        "workflow": kind,
        "skill": skill,
        "objective": obj,
        "format": fmt,
        "file": file_path,
        "prompt": prompt,
    }


def skill_for_kind(kind: str) -> str:
    mapping = {
        "generate": "cad",
        "cad": "cad",
        "explore": "cad-explorer",
        "review": "cad-explorer",
        "urdf": "urdf",
        "sdf": "sdf",
        "srdf": "srdf",
        "step_parts": "step-parts",
        "sendcutsend": "sendcutsend",
    }
    return mapping.get(kind, "cad")


def helper_contents(data: dict[str, Any]) -> str:
    return (
        HELPER_TEMPLATE
        .replace("__SERVICE_DIR__", service_dir(data))
        .replace("__REPO_URL__", repo_url(data))
        .replace("__AGENT__", agent_target(data))
        .replace("__SKILL__", skill_target(data) or "all")
    )


def setup_local(data: dict[str, Any]) -> dict[str, Any]:
    root = workspace_root(data)
    helper = root / HELPER_RELATIVE_PATH
    helper.parent.mkdir(parents=True, exist_ok=True)
    helper.write_text(helper_contents(data), encoding="utf-8")
    current_mode = helper.stat().st_mode
    helper.chmod(current_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)
    verification = verify_local(data)
    return {
        "type": "text_to_cad_setup_local",
        "workspace": str(root),
        "helper_path": str(helper),
        "service_dir": service_dir(data),
        "repository": repo_url(data),
        "agent": agent_target(data),
        "skill": skill_target(data) or "all",
        "commands": {
            "clone": f"{helper} clone",
            "install_skills": f"{helper} install-skills",
            "dry_run_skills": f"{helper} dry-run-skills",
            "list_skills": f"{helper} list-skills",
            "setup_runtime": f"{helper} setup-runtime",
            "setup_explorer": f"{helper} setup-explorer",
            "explorer": f"{helper} explorer [path/to/model.step]",
            "verify": f"{helper} verify",
        },
        "verification": verification,
    }


def verify_local(data: dict[str, Any]) -> dict[str, Any]:
    current = status(data)
    root = workspace_root(data)
    repo_root = git_repo_root(root)
    service_expanded = Path(os.path.expandvars(os.path.expanduser(service_dir(data)))).resolve()
    service_inside_workspace = False
    try:
        service_inside_workspace = service_expanded.is_relative_to(root)
    except AttributeError:
        service_inside_workspace = str(service_expanded).startswith(str(root) + os.sep)
    return {
        "type": "text_to_cad_verify_local",
        "workspace": str(root),
        "workspace_git_root": str(repo_root) if repo_root else "",
        "helper_installed": current["helper_installed"],
        "helper_path": current["helper_path"],
        "service_dir": current["service_dir"],
        "service_dir_inside_workspace": service_inside_workspace,
        "dependencies": current["dependencies"],
        "checkout_present": current["checkout_present"],
        "cad_runtime_present": current["cad_runtime_present"],
        "cad_explorer_deps_present": current["cad_explorer_deps_present"],
        "accepted_for_local_setup": current["helper_installed"] and current["dependencies"]["git"],
        "ready_for_cad_runtime": current["ready_for_cad_runtime"],
        "ready_for_cad_explorer": current["ready_for_cad_explorer"],
        "recovery": current["recovery"],
    }


def main() -> None:
    data = read_input()
    action = compact(data.get("action") or "guide").lower().replace("-", "_")
    aliases = {
        "install": "install_plan",
        "skills": "install_skills",
        "step_parts": "step_parts",
    }
    action = aliases.get(action, action)
    if action == "guide":
        ok({"guide": guide(data)})
    elif action == "status":
        ok({"status": status(data)})
    elif action in {"install_plan", "install_skills"}:
        ok({"install_plan": install_plan(data)})
    elif action == "setup_local":
        ok({"setup_local": setup_local(data)})
    elif action == "verify_local":
        ok({"verify_local": verify_local(data)})
    elif action in {"generate", "explore", "review", "cad", "urdf", "sdf", "srdf", "step_parts", "sendcutsend"}:
        ok({"workflow": workflow_prompt(action, data)})
    else:
        fail(f"unknown action: {action}")


if __name__ == "__main__":
    main()
