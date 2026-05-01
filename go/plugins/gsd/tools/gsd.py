#!/usr/bin/env python3
"""TasteCode GSD plugin tool.

This plugin exposes bundled get-shit-done command, workflow, agent, and
reference prompt assets and adds a small state driver for TasteCode projects.
The state driver manages `.planning` and `.tastecode/gsd` files in the active
workspace so an assistant can run the GSD autonomous build loop through normal
TasteCode tool calls.
"""

from __future__ import annotations

from datetime import datetime, timezone
import json
import os
from pathlib import Path
import re
import sys
import time


ROOT = Path(os.environ.get("TASTECODE_PLUGIN_ROOT") or Path(__file__).resolve().parents[1])
ASSETS = ROOT / "assets"
KINDS = {
    "command": ASSETS / "commands",
    "workflow": ASSETS / "workflows",
    "agent": ASSETS / "agents",
    "reference": ASSETS / "references",
}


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


def fail(message: str) -> None:
    print(json.dumps({"ok": False, "error": message}, ensure_ascii=False))
    sys.exit(1)


def ok(payload: dict) -> None:
    payload = {"ok": True, **payload}
    print(json.dumps(payload, ensure_ascii=False, indent=2))


def utc_now() -> str:
    return datetime.now(timezone.utc).replace(microsecond=0).isoformat().replace("+00:00", "Z")


def clean_name(name: str) -> str:
    name = (name or "").strip()
    if name.endswith(".md"):
        name = name[:-3]
    name = name.replace("\\", "/")
    if "/" in name or name in {"", ".", ".."}:
        fail("asset name must be a simple markdown basename")
    return name


def asset_path(kind: str, name: str) -> Path:
    if kind not in KINDS:
        fail(f"unknown asset type: {kind}")
    path = KINDS[kind] / f"{clean_name(name)}.md"
    try:
        path.relative_to(KINDS[kind])
    except ValueError:
        fail("asset path escaped plugin assets")
    if not path.is_file():
        fail(f"{kind} asset not found: {name}")
    return path


def read_asset(kind: str, name: str) -> dict:
    path = asset_path(kind, name)
    return {
        "type": kind,
        "name": path.stem,
        "path": str(path.relative_to(ROOT)),
        "content": path.read_text(encoding="utf-8"),
    }


def workspace_path(input_data: dict) -> Path:
    value = (
        input_data.get("workspace")
        or input_data.get("cwd")
        or os.environ.get("TASTECODE_WORKSPACE")
        or os.environ.get("TASTECODE_CWD")
        or os.getcwd()
    )
    return Path(str(value)).expanduser().resolve()


def planning_paths(input_data: dict) -> dict:
    workspace = workspace_path(input_data)
    planning_value = str(input_data.get("planning_dir") or ".planning")
    planning_dir = Path(planning_value).expanduser()
    if not planning_dir.is_absolute():
        planning_dir = workspace / planning_dir
    return {
        "workspace": workspace,
        "planning": planning_dir.resolve(),
        "state": planning_dir.resolve() / "STATE.md",
        "roadmap": planning_dir.resolve() / "ROADMAP.md",
        "phases": planning_dir.resolve() / "phases",
        "runs": workspace / ".tastecode" / "gsd" / "automation",
    }


def safe_slug(value: str) -> str:
    slug = re.sub(r"[^a-zA-Z0-9]+", "-", value.strip().lower()).strip("-")
    return slug[:60] or "phase"


def phase_sort_key(value: str) -> tuple:
    value = str(value)
    if value.isdigit():
        return (0, int(value))
    return (1, value)


def is_complete_status(value: str) -> bool:
    lower = value.lower()
    return any(marker in lower for marker in ("complete", "completed", "done", "[x]", "passed"))


def parse_roadmap(content: str) -> list[dict]:
    phases: dict[str, dict] = {}
    lines = content.splitlines()
    table_header = None
    for idx, line in enumerate(lines, start=1):
        stripped = line.strip()
        if stripped.startswith("|") and stripped.endswith("|"):
            cells = [cell.strip() for cell in stripped.strip("|").split("|")]
            lower = [cell.lower() for cell in cells]
            if any("phase" in cell for cell in lower) and any("status" in cell for cell in lower):
                table_header = lower
                continue
            if table_header and not all(set(cell) <= {"-", ":"} for cell in cells):
                phase_idx = next((i for i, cell in enumerate(table_header) if "phase" in cell or cell in {"id", "#"}), 0)
                status_idx = next((i for i, cell in enumerate(table_header) if "status" in cell), None)
                name_idx = next((i for i, cell in enumerate(table_header) if any(key in cell for key in ("name", "title", "goal", "area"))), None)
                if phase_idx < len(cells):
                    match = re.search(r"(\d+)", cells[phase_idx])
                    if match:
                        number = match.group(1)
                        name = cells[name_idx] if name_idx is not None and name_idx < len(cells) else f"Phase {number}"
                        status = cells[status_idx] if status_idx is not None and status_idx < len(cells) else ""
                        phases[number] = {
                            "number": number,
                            "name": name,
                            "status": status,
                            "complete": is_complete_status(status),
                            "source": "table",
                            "line": idx,
                        }
            continue
        table_header = None
        match = re.match(r"^#{2,4}\s*(?:Phase\s*)?(\d+)[\s:.-]+(.+?)\s*$", stripped, flags=re.IGNORECASE)
        if match:
            number = match.group(1)
            name = re.sub(r"\s+#+$", "", match.group(2)).strip()
            phases.setdefault(
                number,
                {
                    "number": number,
                    "name": name,
                    "status": "Complete" if is_complete_status(name) else "Pending",
                    "complete": is_complete_status(name),
                    "source": "heading",
                    "line": idx,
                },
            )
    return sorted(phases.values(), key=lambda phase: phase_sort_key(phase["number"]))


def roadmap_summary(input_data: dict) -> dict:
    paths = planning_paths(input_data)
    if not paths["roadmap"].is_file():
        fail(f"ROADMAP.md not found at {paths['roadmap']}")
    content = paths["roadmap"].read_text(encoding="utf-8")
    phases = parse_roadmap(content)
    incomplete = [phase for phase in phases if not phase["complete"]]
    return {
        "workspace": str(paths["workspace"]),
        "planning_dir": str(paths["planning"]),
        "roadmap": str(paths["roadmap"]),
        "phase_count": len(phases),
        "incomplete_count": len(incomplete),
        "phases": phases,
        "next_phase": incomplete[0] if incomplete else None,
    }


def project_name(paths: dict) -> str:
    name = paths["workspace"].name.strip()
    return name or "new project"


def project_signals(paths: dict) -> list[str]:
    interesting = {
        "go.mod",
        "package.json",
        "Cargo.toml",
        "pyproject.toml",
        "requirements.txt",
        "README.md",
        "Makefile",
        "Dockerfile",
        "composer.json",
        "Gemfile",
        "pom.xml",
        "build.gradle",
    }
    signals: list[str] = []
    try:
        entries = sorted(paths["workspace"].iterdir(), key=lambda path: path.name)
    except OSError:
        return signals
    for entry in entries:
        name = entry.name
        if name.startswith(".") and name != ".gitignore":
            continue
        if name in interesting or name.endswith((".sln", ".csproj")):
            signals.append(name)
    return signals[:12]


def bootstrap_project(input_data: dict) -> dict:
    paths = planning_paths(input_data)
    paths["planning"].mkdir(parents=True, exist_ok=True)
    paths["phases"].mkdir(parents=True, exist_ok=True)
    name = project_name(paths)
    objective = str(input_data.get("objective") or "").strip()
    if not objective:
        objective = f"Build {name} into a production-ready project"
    now = utc_now()
    signals = project_signals(paths) or ["No framework files detected yet"]
    files = {
        "PROJECT.md": f"""# {name} Project Context

Generated: {now}
Workspace: {paths["workspace"]}

## Objective

{objective}

## Detected Starting Point

- """ + "\n- ".join(signals) + """

## Operating Rules

- Use automation-first execution: the assistant performs file, shell, test, and verification work directly.
- Ask the user only for product decisions, credentials, external access, or irreversible choices.
- Keep all planning state in this .planning directory.
""",
        "REQUIREMENTS.md": f"""# {name} Requirements

Generated: {now}

## Goal

{objective}

## Version 1 Requirements

| ID | Requirement | Priority | Status |
| --- | --- | --- | --- |
| CORE-01 | Establish a working project baseline with documented architecture and runnable local commands. | P0 | Todo |
| CORE-02 | Implement the core user-facing or developer-facing workflow described by the project objective. | P0 | Todo |
| CORE-03 | Add configuration, persistence, integration, and error handling needed for production use. | P1 | Todo |
| CORE-04 | Add focused tests, verification commands, and release documentation. | P1 | Todo |
""",
        "ROADMAP.md": f"""# Project Roadmap

Generated: {now}

Project: {name}

Objective: {objective}

| Phase | Name | Status | Success Criteria |
| --- | --- | --- | --- |
| 1 | Project baseline and architecture | Todo | Local commands are known; architecture and constraints are documented; first runnable skeleton exists. |
| 2 | Core workflow implementation | Todo | Main workflow works end to end; key user/developer path is implemented; failures are surfaced clearly. |
| 3 | Production integration hardening | Todo | Configuration, persistence, integrations, and recovery paths behave predictably. |
| 4 | Verification and release readiness | Todo | Tests pass; docs explain usage; remaining risks and follow-ups are recorded. |

## Phase 1: Project baseline and architecture

- Map the current workspace and decide the implementation stack.
- Create or update the runnable project skeleton.
- Document local build/test/run commands.

## Phase 2: Core workflow implementation

- Build the primary workflow required by the project objective.
- Keep behavior observable through CLI, UI, API, or tests as appropriate.
- Capture changed files and implementation decisions.

## Phase 3: Production integration hardening

- Add configuration, persistence, external integration, and recovery behavior.
- Harden validation, errors, logging, and operational boundaries.
- Remove placeholder behavior from the main path.

## Phase 4: Verification and release readiness

- Add or update tests covering the completed workflow.
- Run verification commands and document results.
- Update README or usage docs and summarize residual risks.
""",
        "STATE.md": f"""# {name} State

Status: Ready
Current Phase: none
Current Phase Name: none
Last Activity: {now} -- New-project planning bootstrapped.

## Notes

- Use /automation to start or continue autonomous execution.
- Use /automation status to inspect the current run.
""",
    }
    created = []
    preserved = []
    for filename, content in files.items():
        path = paths["planning"] / filename
        if path.exists():
            preserved.append(str(path))
            continue
        path.write_text(content, encoding="utf-8")
        created.append(str(path))
    return {
        "action": "new_project",
        "workspace": str(paths["workspace"]),
        "planning_dir": str(paths["planning"]),
        "objective": objective,
        "created": created,
        "preserved": preserved,
        "next": [
            "Call gsd action=autonomous_start to begin phase execution.",
            "Use gsd action=run name=autonomous to load detailed upstream GSD workflow instructions.",
        ],
    }


def list_assets() -> None:
    result = {}
    for kind, root in KINDS.items():
        names = []
        if root.is_dir():
            names = sorted(path.stem for path in root.glob("*.md"))
        result[kind + "s"] = names
        result[kind + "_count"] = len(names)
    ok({"action": "list", **result})


def load_asset(input_data: dict) -> None:
    kind = str(input_data.get("type") or "workflow").strip().lower()
    name = str(input_data.get("name") or "").strip()
    ok({"action": "load", "asset": read_asset(kind, name)})


def run_workflow(input_data: dict) -> None:
    name = str(input_data.get("name") or "autonomous").strip()
    args = str(input_data.get("args") or "").strip()
    command = read_asset("command", name)
    workflow_path = KINDS["workflow"] / f"{clean_name(name)}.md"
    workflow = read_asset("workflow", name) if workflow_path.is_file() else None
    references = []
    for ref in ("agent-contracts", "context-budget", "gates", "ui-brand"):
        ref_path = KINDS["reference"] / f"{ref}.md"
        if ref_path.is_file():
            references.append(read_asset("reference", ref))
    ok(
        {
            "action": "run",
            "name": clean_name(name),
            "args": args,
            "instructions": (
                "Execute this GSD command inside TasteCode. Treat the loaded command "
                "and workflow markdown as authoritative instructions. Use TasteCode "
                "built-in tools for file, shell, agent, task, and user-question steps."
            ),
            "command": command,
            "workflow": workflow,
            "references": references,
        }
    )


def search_assets(input_data: dict) -> None:
    query = str(input_data.get("query") or "").strip().lower()
    if len(query) < 2:
        fail("search query must be at least 2 characters")
    max_results = int(input_data.get("max_results") or 10)
    max_results = max(1, min(max_results, 50))
    matches = []
    for kind, root in KINDS.items():
        if not root.is_dir():
            continue
        for path in sorted(root.glob("*.md")):
            text = path.read_text(encoding="utf-8", errors="replace")
            lower = text.lower()
            idx = lower.find(query)
            if idx < 0 and query not in path.stem.lower():
                continue
            start = max(0, idx - 120) if idx >= 0 else 0
            end = min(len(text), idx + 240) if idx >= 0 else min(len(text), 240)
            matches.append(
                {
                    "type": kind,
                    "name": path.stem,
                    "path": str(path.relative_to(ROOT)),
                    "snippet": text[start:end].strip(),
                }
            )
            if len(matches) >= max_results:
                ok({"action": "search", "query": query, "matches": matches, "count": len(matches)})
                return
    ok({"action": "search", "query": query, "matches": matches, "count": len(matches)})


def ensure_state_file(paths: dict) -> bool:
    paths["planning"].mkdir(parents=True, exist_ok=True)
    if paths["state"].is_file():
        return False
    paths["state"].write_text(
        "\n".join(
            [
                "# GSD State",
                "",
                "Status: Ready",
                "Current Phase: none",
                "Current Phase Name: none",
                f"Last Activity: {utc_now()} -- State initialized by TasteCode GSD plugin.",
                "",
            ]
        ),
        encoding="utf-8",
    )
    return True


def upsert_field(content: str, key: str, value: str) -> str:
    pattern = re.compile(rf"^{re.escape(key)}:\s*.*$", flags=re.MULTILINE)
    line = f"{key}: {value}"
    if pattern.search(content):
        return pattern.sub(line, content)
    if not content.endswith("\n"):
        content += "\n"
    return content + line + "\n"


def phase_dir(paths: dict, phase: dict, create: bool = False) -> Path:
    number = str(phase.get("number") or "")
    name = str(phase.get("name") or f"Phase {number}")
    for candidate in sorted(paths["phases"].iterdir()) if paths["phases"].is_dir() else []:
        if candidate.is_dir() and re.match(rf"^0*{re.escape(number)}(?:-|$)", candidate.name):
            return candidate
    dirname = f"{int(number):02d}-{safe_slug(name)}" if number.isdigit() else safe_slug(name)
    result = paths["phases"] / dirname
    if create:
        result.mkdir(parents=True, exist_ok=True)
    return result


def phase_state(input_data: dict) -> dict:
    paths = planning_paths(input_data)
    summary = roadmap_summary(input_data)
    requested = str(input_data.get("phase") or input_data.get("number") or "").strip()
    phase = None
    if requested:
        phase = next((item for item in summary["phases"] if item["number"] == requested), None)
    if phase is None:
        phase = summary["next_phase"] or (summary["phases"][0] if summary["phases"] else None)
    if phase is None:
        fail("roadmap has no phases")
    directory = phase_dir(paths, phase, create=False)
    files = {
        "CONTEXT.md": directory / "CONTEXT.md",
        "PLAN.md": directory / "PLAN.md",
        "SUMMARY.md": directory / "SUMMARY.md",
        "VERIFICATION.md": directory / "VERIFICATION.md",
    }
    return {
        "phase": phase,
        "phase_dir": str(directory),
        "phase_dir_exists": directory.is_dir(),
        "artifacts": {name: path.is_file() for name, path in files.items()},
        "artifact_paths": {name: str(path) for name, path in files.items()},
        "ready_to_execute": directory.is_dir() and files["PLAN.md"].is_file(),
        "ready_to_complete": files["SUMMARY.md"].is_file() and files["VERIFICATION.md"].is_file(),
    }


def phase_instructions(phase: dict, directory: str) -> dict:
    number = phase["number"]
    name = phase["name"]
    return {
        "phase": phase,
        "phase_dir": directory,
        "assistant_instructions": [
            f"Execute Phase {number}: {name}.",
            "Load GSD workflow assets with action=run name=autonomous when detailed workflow instructions are needed.",
            "Keep phase artifacts in the phase directory: CONTEXT.md, PLAN.md, SUMMARY.md, VERIFICATION.md.",
            "Use TasteCode built-in shell/file/search/agent tools to implement, verify, and summarize the phase.",
            "When verification passes, call gsd action=complete_phase for this phase, then action=autonomous_next.",
        ],
        "recommended_assets": [
            {"type": "workflow", "name": "autonomous"},
            {"type": "workflow", "name": "plan-phase"},
            {"type": "workflow", "name": "execute-phase"},
            {"type": "agent", "name": "gsd-executor"},
        ],
    }


def begin_phase(input_data: dict) -> dict:
    paths = planning_paths(input_data)
    summary = roadmap_summary(input_data)
    number = str(input_data.get("phase") or input_data.get("number") or "").strip()
    phase = next((item for item in summary["phases"] if item["number"] == number), None) if number else summary["next_phase"]
    if phase is None:
        fail("no matching incomplete phase found")
    created_state = ensure_state_file(paths)
    directory = phase_dir(paths, phase, create=True)
    content = paths["state"].read_text(encoding="utf-8")
    content = upsert_field(content, "Status", f"Executing Phase {phase['number']}")
    content = upsert_field(content, "Current Phase", phase["number"])
    content = upsert_field(content, "Current Phase Name", phase["name"])
    content = upsert_field(content, "Current Phase Directory", str(directory))
    content = upsert_field(content, "Last Activity", f"{utc_now()} -- Phase {phase['number']} started.")
    paths["state"].write_text(content, encoding="utf-8")
    return {
        "action": "begin_phase",
        "workspace": str(paths["workspace"]),
        "state_created": created_state,
        "state": str(paths["state"]),
        **phase_instructions(phase, str(directory)),
    }


def mark_roadmap_complete(content: str, phase_number: str) -> tuple[str, bool]:
    lines = content.splitlines()
    header = None
    changed = False
    for idx, line in enumerate(lines):
        stripped = line.strip()
        if stripped.startswith("|") and stripped.endswith("|"):
            cells = [cell.strip() for cell in stripped.strip("|").split("|")]
            lower = [cell.lower() for cell in cells]
            if any("phase" in cell for cell in lower) and any("status" in cell for cell in lower):
                header = lower
                continue
            if header and not all(set(cell) <= {"-", ":"} for cell in cells):
                phase_idx = next((i for i, cell in enumerate(header) if "phase" in cell or cell in {"id", "#"}), 0)
                status_idx = next((i for i, cell in enumerate(header) if "status" in cell), None)
                if status_idx is not None and phase_idx < len(cells) and status_idx < len(cells):
                    match = re.search(r"(\d+)", cells[phase_idx])
                    if match and match.group(1) == phase_number:
                        cells[status_idx] = "Complete"
                        lines[idx] = "| " + " | ".join(cells) + " |"
                        changed = True
            continue
        header = None
        match = re.match(r"^(#{1,4}\s*(?:Phase\s*)?" + re.escape(phase_number) + r"[\s:.-]+)(.+)$", line, flags=re.IGNORECASE)
        if match and "complete" not in line.lower():
            lines[idx] = line.rstrip() + " - Complete"
            changed = True
    if changed:
        return "\n".join(lines) + ("\n" if content.endswith("\n") else ""), True
    block = f"\n\n## GSD Completion Log\n\n- Phase {phase_number}: Complete at {utc_now()}\n"
    return content.rstrip() + block, True


def complete_phase(input_data: dict) -> dict:
    paths = planning_paths(input_data)
    summary = roadmap_summary(input_data)
    number = str(input_data.get("phase") or input_data.get("number") or "").strip()
    if not number:
        state = read_state(paths)
        number = state.get("Current Phase", "").strip()
    if not number or number == "none":
        fail("phase number is required")
    phase = next((item for item in summary["phases"] if item["number"] == number), {"number": number, "name": f"Phase {number}"})
    roadmap = paths["roadmap"].read_text(encoding="utf-8")
    updated, changed = mark_roadmap_complete(roadmap, number)
    if changed:
        paths["roadmap"].write_text(updated, encoding="utf-8")
    ensure_state_file(paths)
    state_content = paths["state"].read_text(encoding="utf-8")
    state_content = upsert_field(state_content, "Status", f"Completed Phase {number}")
    state_content = upsert_field(state_content, "Last Completed Phase", number)
    state_content = upsert_field(state_content, "Last Activity", f"{utc_now()} -- Phase {number} completed.")
    paths["state"].write_text(state_content, encoding="utf-8")
    run = load_run(paths, input_data.get("run_id"))
    if run is not None:
        completed = run.setdefault("completed_phases", [])
        if not any(str(item.get("number")) == number for item in completed if isinstance(item, dict)):
            completed.append(phase)
        run["updated_at"] = utc_now()
        write_run(paths, run)
    return {
        "action": "complete_phase",
        "phase": phase,
        "roadmap_updated": changed,
        "roadmap": str(paths["roadmap"]),
        "state": str(paths["state"]),
    }


def read_state(paths: dict) -> dict:
    if not paths["state"].is_file():
        return {}
    fields = {}
    for line in paths["state"].read_text(encoding="utf-8", errors="replace").splitlines():
        if ":" in line and not line.lstrip().startswith("#"):
            key, value = line.split(":", 1)
            fields[key.strip()] = value.strip()
    return fields


def write_run(paths: dict, run: dict) -> None:
    paths["runs"].mkdir(parents=True, exist_ok=True)
    path = paths["runs"] / f"{run['run_id']}.json"
    path.write_text(json.dumps(run, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def load_run(paths: dict, run_id: str | None) -> dict | None:
    if run_id:
        path = paths["runs"] / f"{run_id}.json"
        if not path.is_file():
            return None
        return json.loads(path.read_text(encoding="utf-8"))
    if not paths["runs"].is_dir():
        return None
    files = sorted(paths["runs"].glob("*.json"), key=lambda path: path.stat().st_mtime, reverse=True)
    if not files:
        return None
    return json.loads(files[0].read_text(encoding="utf-8"))


def autonomous_start(input_data: dict) -> dict:
    paths = planning_paths(input_data)
    bootstrapped = None
    if not paths["roadmap"].is_file():
        bootstrapped = bootstrap_project(input_data)
    summary = roadmap_summary(input_data)
    next_phase = summary["next_phase"]
    if next_phase is None:
        fail("roadmap has no incomplete phases")
    run_id = str(input_data.get("run_id") or f"gsd-{int(time.time() * 1000)}")
    run = {
        "run_id": run_id,
        "status": "running",
        "workspace": str(paths["workspace"]),
        "planning_dir": str(paths["planning"]),
        "created_at": utc_now(),
        "updated_at": utc_now(),
        "current_phase": next_phase,
        "completed_phases": [],
        "remaining_phases": [phase for phase in summary["phases"] if not phase["complete"]],
    }
    begin = begin_phase({**input_data, "phase": next_phase["number"]})
    write_run(paths, run)
    return {
        "action": "autonomous_start",
        "bootstrapped": bootstrapped,
        "run": run,
        "roadmap": summary,
        "next_step": begin,
    }


def autonomous_status(input_data: dict) -> dict:
    paths = planning_paths(input_data)
    summary = roadmap_summary(input_data)
    run = load_run(paths, input_data.get("run_id"))
    state = read_state(paths)
    current_phase = str((run or {}).get("current_phase", {}).get("number") or state.get("Current Phase") or "")
    current = phase_state({**input_data, "phase": current_phase}) if current_phase and current_phase != "none" else None
    return {
        "action": "autonomous_status",
        "run": run,
        "state": state,
        "roadmap": summary,
        "current_phase_state": current,
    }


def autonomous_next(input_data: dict) -> dict:
    paths = planning_paths(input_data)
    summary = roadmap_summary(input_data)
    run = load_run(paths, input_data.get("run_id"))
    if run is None:
        return autonomous_start(input_data)
    current_number = str(run.get("current_phase", {}).get("number") or "")
    current = next((phase for phase in summary["phases"] if phase["number"] == current_number), None)
    if current and not current["complete"]:
        current_state = phase_state({**input_data, "phase": current_number})
        return {
            "action": "autonomous_next",
            "run": run,
            "status": "continue_current_phase",
            "current_phase_state": current_state,
            "next_step": phase_instructions(current, current_state["phase_dir"]),
        }
    next_phase = summary["next_phase"]
    if next_phase is None:
        run["status"] = "complete"
        run["updated_at"] = utc_now()
        write_run(paths, run)
        return {
            "action": "autonomous_next",
            "run": run,
            "status": "complete",
            "assistant_instructions": [
                "All roadmap phases are marked complete.",
                "Run final verification, update project documentation, and summarize completed work.",
            ],
        }
    begin = begin_phase({**input_data, "phase": next_phase["number"]})
    run["status"] = "running"
    run["current_phase"] = next_phase
    run["remaining_phases"] = [phase for phase in summary["phases"] if not phase["complete"]]
    run["updated_at"] = utc_now()
    write_run(paths, run)
    return {"action": "autonomous_next", "run": run, "status": "started_next_phase", "next_step": begin}


def state_action(input_data: dict) -> dict:
    paths = planning_paths(input_data)
    created = ensure_state_file(paths)
    return {
        "action": "state",
        "workspace": str(paths["workspace"]),
        "state": str(paths["state"]),
        "created": created,
        "fields": read_state(paths),
        "content": paths["state"].read_text(encoding="utf-8"),
    }


def main() -> None:
    input_data = read_input()
    action = str(input_data.get("action") or "list").strip().lower()
    if action == "list":
        list_assets()
    elif action == "load":
        load_asset(input_data)
    elif action == "run":
        run_workflow(input_data)
    elif action == "search":
        search_assets(input_data)
    elif action in {"roadmap", "roadmap_analyze"}:
        ok({"action": "roadmap_analyze", **roadmap_summary(input_data)})
    elif action in {"new_project", "bootstrap", "bootstrap_project"}:
        ok(bootstrap_project(input_data))
    elif action == "state":
        ok(state_action(input_data))
    elif action in {"phase", "phase_status"}:
        ok({"action": "phase_status", **phase_state(input_data)})
    elif action in {"begin_phase", "phase_begin"}:
        ok(begin_phase(input_data))
    elif action in {"complete_phase", "phase_complete"}:
        ok(complete_phase(input_data))
    elif action in {"autonomous_start", "start"}:
        ok(autonomous_start(input_data))
    elif action in {"autonomous_status", "status"}:
        ok(autonomous_status(input_data))
    elif action in {"autonomous_next", "next"}:
        ok(autonomous_next(input_data))
    else:
        fail(f"unknown action: {action}")


if __name__ == "__main__":
    main()
