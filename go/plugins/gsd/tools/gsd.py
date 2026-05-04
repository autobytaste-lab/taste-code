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
import shutil
import subprocess
import sys
import time
from urllib.parse import urlparse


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
    payload = with_agent_responsibilities({"ok": True, **payload})
    print(json.dumps(payload, ensure_ascii=False, indent=2))


AGENT_RESPONSIBILITIES = {
    "gsd-project-researcher": "research",
    "gsd-phase-researcher": "research",
    "gsd-codebase-mapper": "research",
    "gsd-ui-researcher": "research",
    "gsd-intel-updater": "research",
    "gsd-advisor-researcher": "research",
    "gsd-business-analyst": "business_analysis",
    "gsd-user-profiler": "business_analysis",
    "gsd-assumptions-analyzer": "business_analysis",
    "gsd-planner": "plan",
    "gsd-roadmapper": "plan",
    "gsd-system-engineer": "architecture",
    "gsd-software-architect": "architecture",
    "gsd-framework-selector": "architecture",
    "gsd-architect": "architecture",
    "gsd-executor": "implement",
    "gsd-implementer": "implement",
    "gsd-fixer": "implement",
    "gsd-code-fixer": "implement",
    "gsd-ui-implementer": "implement",
    "gsd-qa": "qa",
    "gsd-qa-engineer": "qa",
    "gsd-verifier": "qa",
    "gsd-plan-checker": "qa",
    "gsd-integration-checker": "qa",
    "gsd-doc-verifier": "qa",
    "gsd-ui-checker": "qa",
    "gsd-reviewer": "review",
    "gsd-code-reviewer": "review",
    "gsd-security-auditor": "review",
    "gsd-ui-auditor": "review",
    "gsd-nyquist-auditor": "review",
    "gsd-eval-auditor": "review",
    "gsd-debugger": "debug",
    "gsd-debug-session-manager": "debug",
    "gsd-research-synthesizer": "summary",
    "gsd-doc-writer": "docs",
}


def with_agent_responsibilities(value):
    if isinstance(value, dict):
        result = {str(k): with_agent_responsibilities(v) for k, v in value.items()}
        if result.get("type") == "agent" and not result.get("responsibility"):
            name = str(result.get("name") or "").strip()
            responsibility = AGENT_RESPONSIBILITIES.get(name)
            if responsibility:
                result["responsibility"] = responsibility
        return result
    if isinstance(value, list):
        return [with_agent_responsibilities(item) for item in value]
    return value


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
    raw_workspace = workspace_path(input_data)
    workspace_from_planning_dir = raw_workspace.name == ".planning"
    workspace = raw_workspace.parent if workspace_from_planning_dir else raw_workspace
    planning_value = str(input_data.get("planning_dir") or ".planning")
    planning_dir = Path(planning_value).expanduser()
    if not planning_dir.is_absolute():
        planning_dir = workspace / planning_dir
    planning_dir = planning_dir.resolve()
    if workspace_from_planning_dir and (planning_value == ".planning" or planning_dir == raw_workspace / ".planning"):
        planning_dir = raw_workspace
    if planning_dir.name == ".planning" and planning_dir.parent.name == ".planning":
        planning_dir = planning_dir.parent
    return {
        "workspace": workspace,
        "planning": planning_dir,
        "state": planning_dir / "STATE.md",
        "roadmap": planning_dir / "ROADMAP.md",
        "phases": planning_dir / "phases",
        "improvements": planning_dir / "improvements",
        "gsd": workspace / ".tastecode" / "gsd",
        "discovery": workspace / ".tastecode" / "gsd" / "discovery.json",
        "runs": workspace / ".tastecode" / "gsd" / "automation",
        "improvement_runs": workspace / ".tastecode" / "gsd" / "improvements",
        "copy_runs": workspace / ".tastecode" / "gsd" / "copy",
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
    lower = re.sub(r"\s+", " ", value.lower()).strip()
    if not lower:
        return False
    if re.search(r"\[[x✓]\]", lower):
        return True
    if re.search(r"\b(incomplete|not complete|not done|blocked|pending|todo|to do|in progress|executing|running|failed|fail|needs work)\b", lower):
        return False
    return bool(re.search(r"\b(complete|completed|done|passed|verified)\b", lower))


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


def optional_roadmap_summary(input_data: dict) -> dict | None:
    paths = planning_paths(input_data)
    if not paths["roadmap"].is_file():
        return None
    content = paths["roadmap"].read_text(encoding="utf-8", errors="replace")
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


IGNORE_DIRS = {
    ".git",
    ".hg",
    ".svn",
    ".planning",
    ".tastecode",
    ".codex",
    ".claude",
    ".agents",
    "node_modules",
    "vendor",
    "dist",
    "build",
    "coverage",
    ".next",
    ".nuxt",
    ".turbo",
    ".cache",
    "__pycache__",
    "target",
    "bin",
    "obj",
}

LANGUAGE_EXTENSIONS = {
    ".go": "Go",
    ".ts": "TypeScript",
    ".tsx": "TypeScript React",
    ".js": "JavaScript",
    ".jsx": "JavaScript React",
    ".py": "Python",
    ".rs": "Rust",
    ".java": "Java",
    ".kt": "Kotlin",
    ".cs": "C#",
    ".php": "PHP",
    ".rb": "Ruby",
    ".swift": "Swift",
    ".html": "HTML",
    ".css": "CSS",
    ".scss": "SCSS",
    ".sql": "SQL",
    ".md": "Markdown",
}

ENTRYPOINT_NAMES = {
    "main.go",
    "main.ts",
    "main.tsx",
    "main.js",
    "index.ts",
    "index.tsx",
    "index.js",
    "app.ts",
    "app.tsx",
    "app.js",
    "server.ts",
    "server.js",
    "manage.py",
    "main.py",
    "app.py",
    "Dockerfile",
}

PACKAGE_FILES = {
    "package.json",
    "go.mod",
    "Cargo.toml",
    "pyproject.toml",
    "requirements.txt",
    "Pipfile",
    "poetry.lock",
    "pom.xml",
    "build.gradle",
    "settings.gradle",
    "composer.json",
    "Gemfile",
}

CONFIG_FILE_HINTS = (
    "tsconfig",
    "vite.config",
    "next.config",
    "nuxt.config",
    "webpack.config",
    "rollup.config",
    "eslint",
    "prettier",
    "biome",
    "tailwind",
    "docker-compose",
    "Makefile",
    ".env.example",
)


def repo_relative(path: Path, root: Path) -> str:
    try:
        return str(path.relative_to(root))
    except ValueError:
        return str(path)


def short_list(items: list[str], limit: int = 24) -> list[str]:
    result = []
    for item in items:
        text = str(item).strip()
        if text and text not in result:
            result.append(text)
        if len(result) >= limit:
            break
    return result


def safe_read_text(path: Path, max_chars: int = 20000) -> str:
    try:
        return path.read_text(encoding="utf-8", errors="replace")[:max_chars]
    except OSError:
        return ""


def run_git(workspace: Path, args: list[str]) -> str:
    try:
        proc = subprocess.run(
            ["git", *args],
            cwd=str(workspace),
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.DEVNULL,
            timeout=3,
            check=False,
        )
    except (OSError, subprocess.SubprocessError):
        return ""
    return proc.stdout.strip() if proc.returncode == 0 else ""


def read_package_json(path: Path) -> dict:
    try:
        value = json.loads(path.read_text(encoding="utf-8", errors="replace"))
    except (OSError, json.JSONDecodeError):
        return {}
    return value if isinstance(value, dict) else {}


def scan_codebase(paths: dict, max_files: int = 2500) -> dict:
    workspace = paths["workspace"]
    files: list[str] = []
    directories: set[str] = set()
    language_counts: dict[str, int] = {}
    package_files: list[str] = []
    config_files: list[str] = []
    docs: list[str] = []
    tests: list[str] = []
    entrypoints: list[str] = []
    route_like: list[str] = []
    concern_hits: list[str] = []
    package_scripts: dict[str, str] = {}
    dependencies: dict[str, list[str]] = {}

    for root, dirs, names in os.walk(workspace):
        root_path = Path(root)
        dirs[:] = sorted(d for d in dirs if d not in IGNORE_DIRS and not d.startswith(".venv"))
        rel_dir = repo_relative(root_path, workspace)
        if rel_dir != ".":
            directories.add(rel_dir)
        for name in sorted(names):
            if len(files) >= max_files:
                break
            if name.endswith((".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".lock", ".map")):
                continue
            path = root_path / name
            rel = repo_relative(path, workspace)
            files.append(rel)
            suffix = path.suffix.lower()
            if suffix in LANGUAGE_EXTENSIONS:
                lang = LANGUAGE_EXTENSIONS[suffix]
                language_counts[lang] = language_counts.get(lang, 0) + 1
            if name in PACKAGE_FILES or name.endswith((".csproj", ".sln")):
                package_files.append(rel)
            if name == "package.json" and path.parent == workspace:
                package = read_package_json(path)
                scripts = package.get("scripts")
                if isinstance(scripts, dict):
                    package_scripts = {str(k): str(v) for k, v in scripts.items() if isinstance(k, str)}
                for key in ("dependencies", "devDependencies"):
                    values = package.get(key)
                    if isinstance(values, dict):
                        dependencies[key] = sorted(str(k) for k in values.keys())[:40]
            if name.startswith("README") or suffix in {".md", ".mdx", ".rst"}:
                docs.append(rel)
            if any(hint in name for hint in CONFIG_FILE_HINTS) or name.startswith(".env"):
                config_files.append(rel)
            if name in ENTRYPOINT_NAMES or rel.startswith(("cmd/", "app/", "pages/", "src/main", "src/app", "src/server")):
                entrypoints.append(rel)
            lowered = rel.lower()
            if any(token in lowered for token in ("/route.", "/routes/", "/api/", "controller", "handler", "page.", "screen.")):
                route_like.append(rel)
            if re.search(r"(\.test|\.spec|_test)\.", name) or name.endswith("_test.go") or "/test/" in lowered or "/tests/" in lowered:
                tests.append(rel)
            if suffix in {".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".rs"}:
                text = safe_read_text(path, 12000)
                for idx, line in enumerate(text.splitlines(), start=1):
                    if re.search(r"\b(TODO|FIXME|HACK|XXX)\b", line):
                        concern_hits.append(f"{rel}:{idx}: {line.strip()[:160]}")
                        break
        if len(files) >= max_files:
            break

    readme = ""
    for candidate in ("README.md", "README.mdx", "README.rst", "README"):
        path = workspace / candidate
        if path.is_file():
            readme = safe_read_text(path, 12000)
            break

    languages = sorted(language_counts.items(), key=lambda item: (-item[1], item[0]))
    return {
        "workspace": str(workspace),
        "scanned_at": utc_now(),
        "file_count": len(files),
        "max_files": max_files,
        "truncated": len(files) >= max_files,
        "directories": short_list(sorted(directories), 60),
        "files": short_list(files, 200),
        "languages": [{"name": name, "files": count} for name, count in languages],
        "package_files": short_list(package_files, 30),
        "config_files": short_list(config_files, 40),
        "docs": short_list(docs, 30),
        "tests": short_list(tests, 50),
        "entrypoints": short_list(entrypoints, 40),
        "route_like": short_list(route_like, 60),
        "concern_hits": short_list(concern_hits, 30),
        "package_scripts": package_scripts,
        "dependencies": dependencies,
        "readme_excerpt": readme[:2500].strip(),
        "git": {
            "remote": run_git(workspace, ["remote", "get-url", "origin"]),
            "branch": run_git(workspace, ["rev-parse", "--abbrev-ref", "HEAD"]),
            "head": run_git(workspace, ["rev-parse", "--short", "HEAD"]),
        },
    }


def detect_frameworks(scan: dict) -> list[str]:
    files = set(scan.get("files") or [])
    packages = set(scan.get("package_files") or [])
    deps = set()
    for values in (scan.get("dependencies") or {}).values():
        if isinstance(values, list):
            deps.update(str(item) for item in values)
    frameworks = []
    if "go.mod" in packages:
        frameworks.append("Go module")
    if "package.json" in packages:
        frameworks.append("Node.js package")
    if "next" in deps or "next.config.js" in files or "next.config.ts" in files:
        frameworks.append("Next.js")
    if "react" in deps:
        frameworks.append("React")
    if "vite" in deps or "vite.config.ts" in files or "vite.config.js" in files:
        frameworks.append("Vite")
    if "express" in deps:
        frameworks.append("Express")
    if "fastify" in deps:
        frameworks.append("Fastify")
    if "tailwindcss" in deps or any("tailwind" in item for item in scan.get("config_files", [])):
        frameworks.append("Tailwind CSS")
    if "Cargo.toml" in packages:
        frameworks.append("Rust/Cargo")
    if "pyproject.toml" in packages or "requirements.txt" in packages:
        frameworks.append("Python")
    if "pom.xml" in packages or "build.gradle" in packages:
        frameworks.append("JVM project")
    if "Dockerfile" in files or any("docker-compose" in item for item in files):
        frameworks.append("Dockerized runtime")
    return short_list(frameworks, 20)


def infer_run_commands(scan: dict) -> list[str]:
    scripts = scan.get("package_scripts") if isinstance(scan.get("package_scripts"), dict) else {}
    commands = []
    for name in ("dev", "start", "build", "test", "lint", "typecheck"):
        if name in scripts:
            commands.append(f"npm run {name}")
    packages = set(scan.get("package_files") or [])
    if "go.mod" in packages:
        commands.extend(["go test ./...", "go run ./..."])
    if "Cargo.toml" in packages:
        commands.extend(["cargo test", "cargo run"])
    if "pyproject.toml" in packages or "requirements.txt" in packages:
        commands.extend(["python -m pytest", "python -m pip install -r requirements.txt"])
    if "Makefile" in set(scan.get("files") or []):
        commands.append("make")
    return short_list(commands, 16)


def infer_use_cases(paths: dict, scan: dict, frameworks: list[str]) -> list[dict]:
    name = project_name(paths)
    readme = scan.get("readme_excerpt") or ""
    use_cases: list[dict] = []
    if readme:
        first_lines = [line.strip(" #-\t") for line in readme.splitlines() if line.strip(" #-\t")]
        for line in first_lines[:5]:
            if len(line) >= 18 and not line.lower().startswith(("install", "usage", "license")):
                use_cases.append(
                    {
                        "name": f"Understand current product promise",
                        "evidence": line[:180],
                        "source": "README",
                    }
                )
                break
    for rel in scan.get("route_like") or []:
        base = Path(rel).stem.replace("_", " ").replace("-", " ")
        use_cases.append({"name": f"Exercise {base} flow", "evidence": rel, "source": "route/file"})
        if len(use_cases) >= 5:
            break
    if not use_cases:
        if any("CLI" in item or "Go module" in item or "Rust" in item for item in frameworks):
            use_cases.append({"name": f"Run {name} from the command line", "evidence": "entrypoint/package scan", "source": "detected stack"})
        else:
            use_cases.append({"name": f"Run and verify the primary {name} workflow", "evidence": "repository scan", "source": "default"})
    use_cases.append({"name": "Install, run, and verify the project locally", "evidence": ", ".join(infer_run_commands(scan)[:4]) or "local commands not detected", "source": "tooling"})
    return use_cases[:8]


def md_list(values: list[str], fallback: str = "Not detected.") -> str:
    values = [str(value).strip() for value in values if str(value).strip()]
    if not values:
        return f"- {fallback}"
    return "\n".join(f"- `{value}`" if "/" in value or "." in value else f"- {value}" for value in values)


def codebase_map_docs(paths: dict, scan: dict) -> dict[str, str]:
    now = scan["scanned_at"]
    name = project_name(paths)
    frameworks = detect_frameworks(scan)
    commands = infer_run_commands(scan)
    use_cases = infer_use_cases(paths, scan, frameworks)
    language_lines = "\n".join(f"- {item['name']}: {item['files']} files" for item in scan["languages"]) or "- Not detected."
    scripts = scan.get("package_scripts") if isinstance(scan.get("package_scripts"), dict) else {}
    script_lines = "\n".join(f"- `{key}`: `{value}`" for key, value in sorted(scripts.items())) or "- Not detected."
    dependency_lines = []
    for group, values in sorted((scan.get("dependencies") or {}).items()):
        dependency_lines.append(f"- {group}: " + ", ".join(f"`{item}`" for item in values[:24]))
    use_case_lines = "\n".join(f"| {idx} | {item['name']} | {item['source']} | {str(item['evidence']).replace('|', '/')} |" for idx, item in enumerate(use_cases, start=1))
    git = scan.get("git") if isinstance(scan.get("git"), dict) else {}
    return {
        "codebase/STACK.md": f"""# Codebase Stack

Generated: {now}
Workspace: {paths["workspace"]}

## Languages

{language_lines}

## Framework And Runtime Signals

{md_list(frameworks)}

## Package And Build Manifests

{md_list(scan.get("package_files") or [])}

## Package Scripts

{script_lines}

## Local Commands To Verify

{md_list(commands)}

## Dependencies

{chr(10).join(dependency_lines) if dependency_lines else "- Not detected."}
""",
        "codebase/STRUCTURE.md": f"""# Codebase Structure

Generated: {now}

## Top Directories

{md_list(scan.get("directories") or [])}

## Entry Points

{md_list(scan.get("entrypoints") or [])}

## Route, Page, Handler, Or API-Like Files

{md_list(scan.get("route_like") or [])}

## Documentation Files

{md_list(scan.get("docs") or [])}

## Structure Guidance

- Add new code beside the closest existing entry point or feature directory.
- Keep generated GSD planning artifacts under `.planning/`.
- Keep TasteCode runtime metadata under `.tastecode/`.
""",
        "codebase/ARCHITECTURE.md": f"""# Codebase Architecture

Generated: {now}

## Current Architecture Signals

- Frameworks: {", ".join(frameworks) if frameworks else "not detected"}
- Entry points: {", ".join(f"`{item}`" for item in (scan.get("entrypoints") or [])[:8]) or "not detected"}
- Route/API-like files: {len(scan.get("route_like") or [])}
- Test files: {len(scan.get("tests") or [])}

## Likely Boundaries

- Interface boundary: files under route/page/entrypoint paths.
- Domain boundary: infer from feature directories during phase planning.
- Integration boundary: confirm from package manifests and imports before changes.
- Verification boundary: use detected tests and scripts before marking GSD phases complete.

## Architecture Follow-Up For GSD

- Use `gsd-codebase-mapper` for deeper architecture mapping before large refactors.
- Use `gsd-system-engineer` to verify runtime, deployment, reliability, and security constraints.
- Use `gsd-software-architect` to convert this map into phase-specific design decisions.
""",
        "codebase/INTEGRATIONS.md": f"""# Codebase Integrations

Generated: {now}

## External Dependency Signals

{chr(10).join(dependency_lines) if dependency_lines else "- Not detected."}

## Config And Environment Files

{md_list(scan.get("config_files") or [])}

## Integration Risks

- Do not read `.env` files directly during discovery; record existence only.
- Confirm credentials, API endpoints, auth providers, databases, and webhooks before autonomous changes.
- Treat integration behavior as unverified until local tests or smoke checks exercise it.
""",
        "codebase/TESTING.md": f"""# Codebase Testing

Generated: {now}

## Test Files

{md_list(scan.get("tests") or [])}

## Test And Quality Commands

{md_list([cmd for cmd in commands if any(token in cmd for token in ("test", "lint", "typecheck"))], "No test command detected. Add one during Phase 1.")}

## Verification Guidance

- Run the most specific test command before broad test suites.
- If no tests exist, Phase 1 should document a smoke test and Phase 4 should add automated checks.
- Record exact commands and outputs in GSD phase `VERIFICATION.md`.
""",
        "codebase/CONVENTIONS.md": f"""# Codebase Conventions

Generated: {now}

## Formatting And Tooling Config

{md_list(scan.get("config_files") or [])}

## Existing Source Languages

{language_lines}

## Implementation Guidance

- Match existing language, directory, import, and naming patterns before adding abstractions.
- Prefer existing package scripts and test commands over new tooling.
- Keep unrelated rewrites out of GSD phase implementation.
""",
        "codebase/CONCERNS.md": f"""# Codebase Concerns

Generated: {now}

## TODO/FIXME/HACK Signals

{md_list(scan.get("concern_hits") or [], "No TODO/FIXME/HACK comments detected in scanned files.")}

## Discovery Limits

- Scanned files: {scan["file_count"]}{' (truncated)' if scan.get("truncated") else ''}
- This is a deterministic first-pass map. Run live mapper agents for deeper code semantics when planning large work.

## Risks To Validate Before Build

- Missing or unclear local run/test commands.
- Hidden dependency on credentials or external services.
- Architecture boundaries inferred from file names rather than confirmed by implementation reads.
""",
        "USE_CASES.md": f"""# {name} Use Cases From Codebase

Generated: {now}

## Candidate Use Cases

| # | Use Case | Source | Evidence |
| --- | --- | --- | --- |
{use_case_lines}

## README Signal

{(scan.get("readme_excerpt") or "No README content detected.")[:1200]}

## Git Metadata

- Remote: {git.get("remote") or "not detected"}
- Branch: {git.get("branch") or "not detected"}
- HEAD: {git.get("head") or "not detected"}

## GSD Planning Use

- Use these use cases to seed `REQUIREMENTS.md`.
- Convert important use cases into roadmap phases or phase acceptance criteria.
- Ask the user only when the codebase does not reveal product intent.
""",
    }


def initial_planning_docs_from_codebase(paths: dict, scan: dict) -> dict[str, str]:
    now = scan["scanned_at"]
    name = project_name(paths)
    frameworks = detect_frameworks(scan)
    commands = infer_run_commands(scan)
    use_cases = infer_use_cases(paths, scan, frameworks)
    objective = f"Understand, stabilize, and extend the cloned {name} codebase"
    use_case_bullets = "\n".join(f"- {item['name']} ({item['source']}: {item['evidence']})" for item in use_cases)
    return {
        "PROJECT.md": f"""# {name} Project Context

Generated: {now}
Workspace: {paths["workspace"]}

## Objective

{objective}

## Codebase Origin

This planning set was initialized from an existing cloned repository by GSD codebase exploration.

## Detected Stack

{md_list(frameworks)}

## Candidate Use Cases

{use_case_bullets}

## Local Commands

{md_list(commands)}

## Codebase Map

- `.planning/codebase/STACK.md`
- `.planning/codebase/STRUCTURE.md`
- `.planning/codebase/ARCHITECTURE.md`
- `.planning/codebase/INTEGRATIONS.md`
- `.planning/codebase/TESTING.md`
- `.planning/codebase/CONVENTIONS.md`
- `.planning/codebase/CONCERNS.md`
- `.planning/USE_CASES.md`
""",
        "REQUIREMENTS.md": f"""# {name} Requirements

Generated: {now}

## Goal

Make the cloned codebase understandable, runnable, and ready for safe feature development.

## Inferred Requirements

| ID | Requirement | Priority | Status |
| --- | --- | --- | --- |
| REQ-01 | Document detected stack, project structure, use cases, and verification commands. | P0 | Todo |
| REQ-02 | Confirm the primary use case with the user before changing product behavior. | P0 | Todo |
| REQ-03 | Establish reliable local run/test commands for future phases. | P0 | Todo |
| REQ-04 | Preserve existing behavior while introducing new work. | P0 | Todo |
| REQ-05 | Convert confirmed use cases into implementation acceptance criteria. | P1 | Todo |
""",
        "ROADMAP.md": f"""# Project Roadmap

Generated: {now}

Project: {name}

Planning source: GSD codebase exploration for a cloned repository.

| Phase | Name | Status | Success Criteria |
| --- | --- | --- | --- |
| 1 | Codebase orientation and runnable baseline | Todo | Codebase map is reviewed; local run/test commands are verified; product intent is confirmed. |
| 2 | Use-case and architecture planning | Todo | Primary use cases, system boundaries, and implementation risks are converted into phase plans. |
| 3 | First safe improvement | Todo | A small, high-confidence improvement is implemented without regressing existing behavior. |
| 4 | QA, review, and documentation | Todo | Tests or smoke checks pass; docs explain setup, usage, and residual risks. |
""",
        "STATE.md": f"""# {name} State

Status: Ready
Current Phase: none
Current Phase Name: none
Last Activity: {now} -- GSD initialized planning from codebase exploration.

## Notes

- This workspace was treated as a cloned existing repository.
- Review `.planning/codebase/` and `.planning/USE_CASES.md` before autonomous implementation.
- Use `/gsd start` to begin roadmap execution after confirming the primary use case.
""",
    }


def write_planning_files(paths: dict, files: dict[str, str], update_existing: bool = False) -> tuple[list[str], list[str], list[str], list[str]]:
    created: list[str] = []
    updated: list[str] = []
    preserved: list[str] = []
    backups: list[str] = []
    backup_dir = paths["planning"] / "backups" / utc_now().replace(":", "").replace("-", "")
    for filename, content in files.items():
        path = paths["planning"] / filename
        path.parent.mkdir(parents=True, exist_ok=True)
        if path.exists():
            previous = path.read_text(encoding="utf-8", errors="replace")
            if update_existing and previous != content:
                backup_path = backup_dir / filename
                backup_path.parent.mkdir(parents=True, exist_ok=True)
                shutil.copy2(path, backup_path)
                path.write_text(content, encoding="utf-8")
                updated.append(str(path))
                backups.append(str(backup_path))
            else:
                preserved.append(str(path))
            continue
        path.write_text(content, encoding="utf-8")
        created.append(str(path))
    return created, updated, preserved, backups


def explore_codebase_action(input_data: dict) -> dict:
    paths = planning_paths(input_data)
    paths["planning"].mkdir(parents=True, exist_ok=True)
    codebase_dir = paths["planning"] / "codebase"
    codebase_dir.mkdir(parents=True, exist_ok=True)
    paths["gsd"].mkdir(parents=True, exist_ok=True)
    scan = scan_codebase(paths)
    frameworks = detect_frameworks(scan)
    use_cases = infer_use_cases(paths, scan, frameworks)
    codebase_docs = codebase_map_docs(paths, scan)
    init_planning = not (input_data.get("init_planning") is False or str(input_data.get("init_planning")).lower() == "false")
    update_existing = truthy(input_data.get("update_existing") or input_data.get("overwrite_existing") or input_data.get("refresh"))
    files = dict(codebase_docs)
    if init_planning:
        for filename, content in initial_planning_docs_from_codebase(paths, scan).items():
            files.setdefault(filename, content)
    created, updated, preserved, backups = write_planning_files(paths, files, update_existing=update_existing)
    metadata_path = paths["gsd"] / "codebase-map.json"
    metadata = {
        "action": "explore_codebase",
        "workspace": str(paths["workspace"]),
        "planning_dir": str(paths["planning"]),
        "codebase_dir": str(codebase_dir),
        "metadata": str(metadata_path),
        "scan": scan,
        "frameworks": frameworks,
        "run_commands": infer_run_commands(scan),
        "use_cases": use_cases,
        "created": created,
        "updated": updated,
        "preserved": preserved,
        "backups": backups,
    }
    metadata_path.write_text(json.dumps(json_safe(metadata), ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    return {
        "action": "explore_codebase",
        "workspace": str(paths["workspace"]),
        "planning_dir": str(paths["planning"]),
        "codebase_dir": str(codebase_dir),
        "metadata": str(metadata_path),
        "file_count": scan["file_count"],
        "languages": scan["languages"],
        "frameworks": frameworks,
        "run_commands": metadata["run_commands"],
        "use_cases": use_cases,
        "created": created,
        "updated": updated,
        "preserved": preserved,
        "backups": backups,
        "recommended_assets": [
            {"type": "workflow", "name": "map-codebase"},
            {"type": "agent", "name": "gsd-codebase-mapper"},
            {"type": "agent", "name": "gsd-project-researcher"},
            {"type": "agent", "name": "gsd-system-engineer"},
            {"type": "agent", "name": "gsd-software-architect"},
            {"type": "agent", "name": "gsd-qa-engineer"},
        ],
        "assistant_instructions": [
            "Review the generated .planning/codebase documents before changing code.",
            "Confirm the primary use case if README and route evidence are ambiguous.",
            "Run detected local commands or establish them during Phase 1.",
            "Use /gsd start to execute the initialized roadmap after the codebase map is accepted.",
        ],
        "guide_commands": ["/gsd explore", "/gsd map", "/gsd start", "/gsd roadmap"],
    }


DISCOVERY_QUESTIONS = [
    {
        "id": "project_vision",
        "question": "What are we building, and what problem should it solve?",
        "captures": "project purpose and product direction",
    },
    {
        "id": "target_users",
        "question": "Who will use it first, and what does a successful first version let them do?",
        "captures": "audience, primary jobs, and v1 success",
    },
    {
        "id": "business_context",
        "question": "What business outcome, positioning, or metric should shape the first plan?",
        "captures": "business goal, value proposition, positioning, and success metric",
    },
    {
        "id": "tech_stack",
        "question": "Which tech stack or platform constraints should guide implementation?",
        "captures": "framework, language, runtime, database, hosting, and stack preferences",
    },
    {
        "id": "system_architecture",
        "question": "What system architecture, boundaries, or quality attributes matter for v1?",
        "captures": "architecture style, service boundaries, data flow, reliability, security, and scalability",
    },
    {
        "id": "design_system",
        "question": "What design system, UI framework, or visual product direction should shape the experience?",
        "captures": "design system, component library, UI style, accessibility, and interaction constraints",
    },
    {
        "id": "core_workflows",
        "question": "What are the 2-4 core workflows or screens/commands/APIs that must work end to end?",
        "captures": "roadmap-driving workflows",
    },
    {
        "id": "must_have_requirements",
        "question": "What requirements are non-negotiable for the first usable version?",
        "captures": "P0 requirements and acceptance boundaries",
    },
    {
        "id": "constraints",
        "question": "What constraints should shape the plan: stack, integrations, data storage, auth, deployment, budget, or deadlines?",
        "captures": "technical and business constraints",
    },
    {
        "id": "success_criteria",
        "question": "How should we verify the project is ready: tests, demo flow, performance, docs, or release checklist?",
        "captures": "definition of done",
    },
]

OBJECTIVE_KEYWORDS = {
    "cli": "command-line UX, flags, config files, terminal output, install flow, and local verification commands",
    "api": "API resources, request/response contracts, auth, rate limits, and integration tests",
    "web": "pages, user journeys, responsive UI, auth, persistence, and deployment target",
    "app": "screens, navigation, persistence, offline behavior, auth, and release target",
    "dashboard": "metrics, filters, data freshness, roles, and export/reporting needs",
    "ai": "model/provider choices, prompt flow, evals, safety boundaries, and fallback behavior",
    "agent": "agent roles, tool permissions, task lifecycle, coordination, and verification gates",
}


def truthy(value) -> bool:
    if isinstance(value, bool):
        return value
    if value is None:
        return False
    return str(value).strip().lower() in {"1", "true", "yes", "y", "on", "auto", "confirmed"}


def list_from_value(value) -> list[str]:
    if value is None:
        return []
    if isinstance(value, list):
        result = []
        for item in value:
            text = str(item).strip()
            if text:
                result.append(text)
        return result
    text = str(value).strip()
    if not text:
        return []
    lines = [line.strip(" -\t") for line in text.splitlines() if line.strip(" -\t")]
    if len(lines) > 1:
        return lines
    parts = [part.strip() for part in re.split(r";|\n", text) if part.strip()]
    return parts or [text]


def json_safe(value):
    if isinstance(value, Path):
        return str(value)
    if isinstance(value, dict):
        return {str(k): json_safe(v) for k, v in value.items()}
    if isinstance(value, list):
        return [json_safe(item) for item in value]
    return value


def discovery_path(input_data: dict) -> Path:
    return planning_paths(input_data)["discovery"]


def read_discovery(input_data: dict) -> dict | None:
    path = discovery_path(input_data)
    if not path.is_file():
        return None
    try:
        value = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError):
        return None
    return value if isinstance(value, dict) else None


def write_discovery(input_data: dict, state: dict) -> None:
    path = discovery_path(input_data)
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(json_safe(state), ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def existing_planning_docs(paths: dict) -> list[str]:
    result = []
    for filename in ("PROJECT.md", "REQUIREMENTS.md", "ROADMAP.md", "STATE.md"):
        path = paths["planning"] / filename
        if path.is_file() and path.read_text(encoding="utf-8").strip():
            result.append(str(path))
    return result


def next_planning_dir(paths: dict) -> Path:
    workspace = paths["workspace"]
    stamp = datetime.now(timezone.utc).strftime("%Y%m%d-%H%M%S")
    base = workspace / f".planning-{stamp}"
    candidate = base
    suffix = 2
    while candidate.exists():
        candidate = workspace / f"{base.name}-{suffix}"
        suffix += 1
    return candidate


def objective_focus(objective: str) -> str:
    lower = objective.lower()
    matches = [description for key, description in OBJECTIVE_KEYWORDS.items() if key in lower]
    if matches:
        return "; ".join(matches[:2])
    return "core user value, first-version scope, constraints, and verification"


def tailored_questions(objective: str) -> list[dict]:
    focus = objective_focus(objective)
    subject = objective.strip() or "this project"
    questions = []
    for item in DISCOVERY_QUESTIONS:
        next_item = dict(item)
        next_item["recommendations"] = recommendation_answers(subject, focus, next_item["id"])
        questions.append(next_item)
    questions.append(
        {
            "id": "open_questions",
            "question": "What is still uncertain or risky enough that TasteCode should confirm it before implementation?",
            "captures": "unknowns and planning risks",
            "recommendations": recommendation_answers(subject, focus, "open_questions"),
        }
    )
    return questions


def summarized_answers(state: dict) -> str:
    answers = state.get("answers") if isinstance(state.get("answers"), dict) else {}
    if not answers:
        return "No prior answers yet."
    parts = []
    for key, value in answers.items():
        text = re.sub(r"\s+", " ", str(value or "")).strip()
        if text:
            parts.append(f"{key}: {text}")
    return "; ".join(parts[:8]) or "No prior answers yet."


def discovery_question_prompt(state: dict, question: dict | None, clarification: str = "") -> str:
    objective = str(state.get("objective") or "").strip()
    subject = objective or "this project"
    focus = objective_focus(subject)
    question_id = str(question.get("id") or "project_context") if isinstance(question, dict) else "project_context"
    captures = str(question.get("captures") or "planning context") if isinstance(question, dict) else "planning context"
    prior = summarized_answers(state)
    clarification_hint = f" The last answer was unclear: {clarification}" if clarification else ""
    return (
        "Assistant task: generate the next GSD discovery question now. "
        f"Objective: {subject}. Discovery field: {question_id}. Capture: {captures}. "
        f"Focus signals: {focus}. Prior answers: {prior}.{clarification_hint} "
        "Ask one concise, context-aware question that will make the roadmap and requirements more reliable. "
        "Do not ask a generic fixed questionnaire item. "
        "Offer the recommended answers shown below as selectable choices, and invite a custom answer."
    )


def discovery_question_text(state: dict, question: dict | None, clarification: str = "") -> str:
    objective = str(state.get("objective") or "").strip()
    subject = objective or "this project"
    focus = objective_focus(subject)
    question_id = str(question.get("id") or "") if isinstance(question, dict) else ""
    if clarification:
        return f"Can you make the {question_id or 'current'} answer more specific for {subject}? {clarification}"
    if question_id == "project_vision":
        return f"For {subject}, what first usable version should we build, and which problem should it solve first?"
    if question_id == "target_users":
        return f"Who should use {subject} first, and what successful result should they get from v1?"
    if question_id == "business_context":
        return f"What business outcome, positioning, or metric should shape the first plan for {subject}?"
    if question_id == "tech_stack":
        return f"Which tech stack, framework, runtime, database, or hosting constraints should guide {subject}?"
    if question_id == "system_architecture":
        return f"What architecture boundaries, data flow, security, reliability, or scalability needs matter for {subject} v1?"
    if question_id == "design_system":
        return f"What design system, UI framework, accessibility, or visual product direction should shape {subject}?"
    if question_id == "core_workflows":
        return f"Which 2-4 workflows must work end to end for {subject}? Consider {focus}."
    if question_id == "must_have_requirements":
        return f"What P0 requirements for {subject} are non-negotiable before implementation can be called usable?"
    if question_id == "constraints":
        return f"What stack, data, auth, integration, deployment, budget, or timeline constraints should shape {subject}?"
    if question_id == "success_criteria":
        return f"How should TasteCode prove {subject} is ready: tests, demo path, performance checks, docs, or release criteria?"
    if question_id == "open_questions":
        return f"What is still uncertain or risky enough about {subject} that TasteCode should confirm before building?"
    return f"What context should TasteCode capture next to plan {subject} reliably?"


def recommendation_answers(subject: str, focus: str, question_id: str) -> list[str]:
    lower = subject.lower()
    if question_id == "project_vision":
        return [
            f"Deliver a focused v1 for {subject} with the main workflow working end to end.",
            f"Modernize the existing project toward {subject} while preserving current behavior.",
            "Custom answer",
        ]
    if question_id == "target_users":
        return ["Solo developers", "Small engineering teams", "Internal operations users"]
    if question_id == "business_context":
        return ["Validate demand with a polished v1 and clear retention signal", "Reduce manual work for a specific team or customer segment", "Custom answer"]
    if question_id == "tech_stack":
        return ["Use the existing repo stack and avoid unnecessary new dependencies", "Choose a modern TypeScript web stack with documented run/test commands", "Custom answer"]
    if question_id == "system_architecture":
        return ["Single deployable app with clear UI, domain, persistence, and integration boundaries", "API-first architecture with explicit auth, data, and observability boundaries", "Custom answer"]
    if question_id == "design_system":
        return ["Use an existing component system and keep the UI accessible and responsive", "Define lightweight tokens for color, type, spacing, states, and reusable components", "Custom answer"]
    if question_id == "core_workflows":
        if "cli" in lower:
            return ["init/configure; create item; list/search; export/report", "install; run command; inspect output; handle errors", "Custom answer"]
        if "api" in lower:
            return ["create resource; retrieve resource; update resource; handle errors", "authenticate; call API; paginate/filter; observe logs", "Custom answer"]
        if "web" in lower or "app" in lower:
            return ["onboard user; create record; search/filter; view details", "sign in; dashboard overview; edit data; export/share", "Custom answer"]
        return ["create; inspect; update; verify", "import; process; export; recover from error", "Custom answer"]
    if question_id == "must_have_requirements":
        return ["Persistent data, clear errors, documented run/test commands", "Fast happy path, safe validation, useful default config", "Custom answer"]
    if question_id == "constraints":
        return [focus, "Use the current repo stack and avoid unnecessary new dependencies", "Custom answer"]
    if question_id == "success_criteria":
        return ["Unit tests pass; smoke test works; README documents usage", "Main workflow demo passes; errors are covered; install/run docs exist", "Custom answer"]
    if question_id == "open_questions":
        return ["None right now", "Deployment target is unclear", "Auth/data storage choice is unclear"]
    return ["Custom answer"]


def answer_is_unclear(question_id: str, answer: str) -> tuple[bool, str]:
    text = re.sub(r"\s+", " ", answer or "").strip()
    lower = text.lower()
    if question_id == "open_questions" and lower in {"none", "no", "nothing", "n/a", "not now"}:
        return False, ""
    if len(text) < 8:
        return True, "The answer is too short to guide planning."
    if lower in {"yes", "no", "maybe", "not sure", "idk", "anything", "whatever", "you decide", "make it good"}:
        return True, "The answer is too vague for a reliable roadmap."
    if question_id in {"core_workflows", "must_have_requirements", "success_criteria"}:
        parts = list_from_value(text)
        if len(parts) == 1 and len(parts[0].split()) < 3:
            return True, "This needs at least one concrete workflow, requirement, or acceptance check."
    return False, ""


def discovery_progress(state: dict) -> dict:
    questions = state.get("questions") if isinstance(state.get("questions"), list) else []
    answers = state.get("answers") if isinstance(state.get("answers"), dict) else {}
    required = [q for q in questions if isinstance(q, dict) and not q.get("optional")]
    answered = len([q for q in required if str(q.get("id") or "") in answers])
    total = len(required)
    percent = int(round((answered / total) * 100)) if total else 100
    return {"answered": answered, "required": total, "percent": percent}


def current_discovery_question(state: dict) -> dict | None:
    questions = state.get("questions") if isinstance(state.get("questions"), list) else []
    answers = state.get("answers") if isinstance(state.get("answers"), dict) else {}
    start = max(0, int(state.get("current_index") or 0))
    for idx in range(start, len(questions)):
        question = questions[idx]
        if not isinstance(question, dict):
            continue
        question_id = str(question.get("id") or "")
        if question_id and question_id not in answers:
            state["current_index"] = idx
            return question
    return None


def discovery_guide() -> list[str]:
    return ["/gsd discovery status"]


def discovery_response(state: dict, extra: dict | None = None) -> dict:
    if state.get("status") == "planning_choice":
        return planning_choice_response(state, extra)
    current = current_discovery_question(state)
    clarification = ""
    if extra and isinstance(extra.get("clarification"), str):
        clarification = extra["clarification"]
    payload = {
        "action": "new_project",
        "mode": "interactive",
        "requires_interaction": True,
        "status": state.get("status", "collecting"),
        "workspace": state.get("workspace", ""),
        "planning_dir": state.get("planning_dir", ""),
        "objective_seed": state.get("objective", ""),
        "progress": discovery_progress(state),
        "current_question": current,
        "assistant_question": discovery_question_text(state, current, clarification) if isinstance(current, dict) else "",
        "assistant_question_prompt": discovery_question_prompt(state, current, clarification) if isinstance(current, dict) else "",
        "recommended_answers": current.get("recommendations") if isinstance(current, dict) else [],
        "questions": state.get("questions", []),
        "answers": state.get("answers", {}),
        "guide_commands": discovery_guide(),
        "assistant_instructions": [
            "Ask only the current question now.",
            "If the user's answer is unclear, ask a focused follow-up before advancing.",
            "When all required questions are answered, the plugin creates .planning files automatically.",
        ],
    }
    if extra:
        payload.update(extra)
    return payload


def planning_choice_response(state: dict, extra: dict | None = None) -> dict:
    existing = state.get("existing_planning_docs") if isinstance(state.get("existing_planning_docs"), list) else []
    payload = {
        "action": "new_project",
        "mode": "interactive",
        "requires_interaction": True,
        "status": "planning_choice",
        "workspace": state.get("workspace", ""),
        "planning_dir": state.get("planning_dir", ""),
        "objective_seed": state.get("objective", ""),
        "progress": {"answered": 0, "required": 1, "percent": 0},
        "current_question": {
            "id": "planning_strategy",
            "captures": "how to handle existing planning documents",
        },
        "assistant_question": "Existing planning documents were found. Should GSD update them or create a new planning directory for this objective?",
        "recommended_answers": [
            "Update existing .planning documents",
            "Create a new planning directory",
        ],
        "existing_planning_docs": existing,
        "answers": {},
        "guide_commands": ["/gsd discovery status"],
        "next": ["Choose how GSD should handle the existing planning documents."],
    }
    if extra:
        payload.update(extra)
    return payload


def project_brief(input_data: dict) -> dict:
    answers = input_data.get("answers")
    if not isinstance(answers, dict):
        answers = {}
    aliases = {
        "project_vision": ["project_vision", "vision", "idea", "summary"],
        "target_users": ["target_users", "users", "audience"],
        "business_context": ["business_context", "business", "business_goal", "positioning", "metric"],
        "tech_stack": ["tech_stack", "stack", "framework", "platform"],
        "system_architecture": ["system_architecture", "architecture", "system_design", "quality_attributes"],
        "design_system": ["design_system", "ui_system", "component_system", "visual_direction"],
        "core_workflows": ["core_workflows", "workflows", "flows"],
        "must_have_requirements": ["must_have_requirements", "requirements", "must_haves"],
        "constraints": ["constraints", "technical_constraints"],
        "integrations": ["integrations", "external_integrations"],
        "success_criteria": ["success_criteria", "definition_of_done", "done"],
        "non_goals": ["non_goals", "out_of_scope"],
        "open_questions": ["open_questions", "unknowns"],
    }
    brief = {}
    for canonical, keys in aliases.items():
        value = None
        for key in keys:
            if key in answers:
                value = answers.get(key)
                break
            if key in input_data:
                value = input_data.get(key)
                break
        if value is not None:
            brief[canonical] = value
    objective = str(input_data.get("objective") or answers.get("objective") or "").strip()
    if objective:
        brief["objective"] = objective
    return brief


def has_project_discovery(input_data: dict) -> bool:
    if truthy(input_data.get("auto")) or truthy(input_data.get("confirmed")) or truthy(input_data.get("skip_questions")):
        return True
    brief = project_brief(input_data)
    return any(key in brief for key in ("project_vision", "target_users", "core_workflows", "must_have_requirements", "success_criteria"))


def interactive_new_project(input_data: dict) -> dict:
    paths = planning_paths(input_data)
    objective = str(input_data.get("objective") or "").strip()
    existing_docs = existing_planning_docs(paths)
    state = {
        "status": "planning_choice" if existing_docs else "collecting",
        "created_at": utc_now(),
        "updated_at": utc_now(),
        "workspace": str(paths["workspace"]),
        "planning_dir": str(paths["planning"]),
        "objective": objective,
        "questions": tailored_questions(objective),
        "answers": {},
        "current_index": 0,
        "clarification_count": 0,
    }
    if existing_docs:
        state["existing_planning_docs"] = existing_docs
    write_discovery(input_data, state)
    return discovery_response(
        state,
        {
            "started": True,
            "next": ["Answer the current question in the TUI prompt."],
        },
    )


def discovery_status(input_data: dict) -> dict:
    state = read_discovery(input_data)
    if state is None:
        return interactive_new_project(input_data)
    return discovery_response(state)


def finalize_discovery(input_data: dict, state: dict | None = None) -> dict:
    if state is None:
        state = read_discovery(input_data)
    if state is None:
        return bootstrap_project({**input_data, "auto": True})
    merged = {
        **input_data,
        "objective": state.get("objective") or input_data.get("objective"),
        "workspace": state.get("workspace") or input_data.get("workspace"),
        "planning_dir": state.get("planning_dir") or input_data.get("planning_dir"),
        "answers": state.get("answers", {}),
        "confirmed": True,
        "update_existing": truthy(state.get("update_existing")),
    }
    result = bootstrap_project(merged)
    state["status"] = "complete"
    state["completed_at"] = utc_now()
    state["updated_at"] = utc_now()
    write_discovery(input_data, state)
    result["mode"] = "interactive_complete"
    result["discovery_progress"] = discovery_progress(state)
    result["guide_commands"] = ["/gsd roadmap"]
    return result


def answer_discovery(input_data: dict) -> dict:
    state = read_discovery(input_data)
    if state is None:
        return interactive_new_project(input_data)
    answer = str(input_data.get("answer") or input_data.get("response") or input_data.get("args") or "").strip()
    if not answer:
        return discovery_response(state, {"needs_clarification": True, "clarification": "Answer text is required."})
    if state.get("status") == "planning_choice":
        return answer_planning_choice(input_data, state, answer)
    question = current_discovery_question(state)
    if question is None:
        return finalize_discovery(input_data, state)
    question_id = str(question.get("id") or "")
    recommendations = question.get("recommendations") if isinstance(question.get("recommendations"), list) else []
    if answer.isdigit():
        idx = int(answer) - 1
        if idx >= 0 and idx < len(recommendations):
            answer = str(recommendations[idx]).strip()
            if answer.lower() == "custom answer":
                return discovery_response(
                    state,
                    {
                        "needs_clarification": True,
                        "clarification": "Choice requires a custom answer.",
                        "next": ["Type a custom answer in the TUI prompt."],
                    },
                )
    unclear, reason = answer_is_unclear(question_id, answer)
    if unclear:
        state["clarification_count"] = int(state.get("clarification_count") or 0) + 1
        state["updated_at"] = utc_now()
        write_discovery(input_data, state)
        return discovery_response(
            state,
            {
                "needs_clarification": True,
                "clarification": reason,
                "next": [f"Please answer again in the TUI prompt with more specific {question_id} details."],
            },
        )
    answers = state.setdefault("answers", {})
    answers[question_id] = answer
    state["current_index"] = int(state.get("current_index") or 0) + 1
    state["updated_at"] = utc_now()
    if current_discovery_question(state) is None:
        write_discovery(input_data, state)
        return finalize_discovery(input_data, state)
    write_discovery(input_data, state)
    return discovery_response(state, {"recorded": question_id, "next": ["Answer the current question in the TUI prompt."]})


def answer_planning_choice(input_data: dict, state: dict, answer: str) -> dict:
    normalized = re.sub(r"\s+", " ", answer or "").strip().lower()
    if normalized == "1":
        normalized = "update existing .planning documents"
    elif normalized == "2":
        normalized = "create a new planning directory"
    if "update" in normalized or "overwrite" in normalized or "existing" in normalized:
        state["update_existing"] = True
        state["status"] = "collecting"
        state["updated_at"] = utc_now()
        write_discovery(input_data, state)
        return discovery_response(state, {"recorded": "planning_strategy", "next": ["Answer the current question in the TUI prompt."]})
    if "create" in normalized or "new" in normalized or "separate" in normalized:
        paths = planning_paths(state)
        state["planning_dir"] = str(next_planning_dir(paths))
        state["update_existing"] = False
        state["status"] = "collecting"
        state["updated_at"] = utc_now()
        write_discovery(input_data, state)
        return discovery_response(state, {"recorded": "planning_strategy", "next": ["Answer the current question in the TUI prompt."]})
    return planning_choice_response(
        state,
        {
            "needs_clarification": True,
            "clarification": "Choose whether to update the existing .planning documents or create a new planning directory.",
        },
    )


def reset_discovery(input_data: dict) -> dict:
    path = discovery_path(input_data)
    removed = False
    if path.exists():
        path.unlink()
        removed = True
    return {
        "action": "new_project",
        "mode": "interactive",
        "status": "reset",
        "requires_interaction": True,
        "workspace": str(planning_paths(input_data)["workspace"]),
        "planning_dir": str(planning_paths(input_data)["planning"]),
        "reset": removed,
        "guide_commands": ['/gsd new "<objective>"'],
    }


def brief_text(brief: dict, key: str, fallback: str = "Not specified yet.") -> str:
    value = brief.get(key)
    if isinstance(value, list):
        values = list_from_value(value)
        return "\n".join(f"- {item}" for item in values) if values else fallback
    text = str(value or "").strip()
    return text or fallback


def brief_bullets(brief: dict, key: str, fallback: str = "Not specified yet.") -> str:
    values = list_from_value(brief.get(key))
    if not values:
        return f"- {fallback}"
    return "\n".join(f"- {item}" for item in values)


def research_brief_doc(name: str, objective: str, brief: dict, signals: list[str], now: str) -> str:
    return f"""# {name} Research Brief

Generated: {now}

## Research Agent

Recommended agent: `gsd-project-researcher`

## Objective

{objective}

## Research Scope

- Validate the product/domain assumptions behind the objective.
- Identify stack, architecture, integration, and delivery risks before Phase 1.
- Check implementation patterns for the core workflows before detailed planning.
- Feed confirmed findings into `REQUIREMENTS.md`, `ROADMAP.md`, and phase plans.

## Project Signals

{chr(10).join(f"- {signal}" for signal in signals)}

## Questions For Researcher

- Which implementation patterns best fit the target users and workflows?
- Which libraries, platform APIs, or services are likely to be required?
- What should not be hand-rolled for this project?
- What are common failure modes for this product category?
- Which assumptions need verification before autonomous execution?

## Discovery Inputs

**Vision:** {brief_text(brief, "project_vision", objective)}

**Target users:** {brief_text(brief, "target_users")}

**Business context:** {brief_text(brief, "business_context")}

**Core workflows:**

{brief_bullets(brief, "core_workflows")}

**Constraints:**

{brief_bullets(brief, "constraints")}

## Expected Research Output

- Stack recommendation with tradeoffs.
- Feature and workflow decomposition.
- Architecture notes for data, UI/API boundaries, integrations, and validation.
- Pitfalls, unknowns, and explicit assumptions.
"""


def business_analysis_doc(name: str, objective: str, brief: dict, now: str) -> str:
    return f"""# {name} Business Analysis

Generated: {now}

## Business Analysis Agent

Recommended agent: `gsd-business-analyst`

## Objective

{objective}

## Value Proposition

{brief_text(brief, "business_context", brief_text(brief, "project_vision", objective))}

## Primary Users

{brief_bullets(brief, "target_users")}

## Jobs To Be Done

{brief_bullets(brief, "core_workflows")}

## Success Metrics

{brief_bullets(brief, "success_criteria")}

## Requirements Implications

- Prioritize workflows that prove user value quickly.
- Keep the first release scoped to measurable outcomes.
- Preserve room for research findings to refine roadmap sequencing.
- Treat unclear business assumptions as risks in phase planning.

## Risks And Assumptions

{brief_bullets(brief, "open_questions", "No unresolved business risks captured.")}

## Analyst Checklist

- Confirm target user segment and first-use scenario.
- Validate why this solution is better than the current workaround.
- Define one observable adoption, retention, efficiency, or quality metric.
- Map each v1 requirement to a business or user outcome.
"""


def system_engineering_doc(name: str, objective: str, brief: dict, signals: list[str], now: str) -> str:
    return f"""# {name} System Engineering

Generated: {now}

## System Engineering Agent

Recommended agent: `gsd-system-engineer`

## Objective

{objective}

## Tech Stack Direction

{brief_text(brief, "tech_stack")}

## System Architecture Direction

{brief_text(brief, "system_architecture")}

## Detected Workspace Signals

{chr(10).join(f"- {signal}" for signal in signals)}

## Quality Attributes

- Reliability: define failure modes for primary workflows and make errors recoverable.
- Security: identify trust boundaries, credentials, auth, and data exposure risks.
- Observability: keep local run/test/debug commands documented and repeatable.
- Maintainability: separate UI, domain logic, persistence, and integration boundaries.
- Performance: define acceptable latency or responsiveness for the core workflow.

## Engineering Decisions To Validate

- Runtime, framework, database, and hosting fit.
- Data ownership and migration strategy.
- Configuration and environment management.
- Error handling and recovery behavior.
- Test strategy for workflow, integration, and release readiness.
"""


def architecture_doc(name: str, objective: str, brief: dict, now: str) -> str:
    return f"""# {name} Software Architecture

Generated: {now}

## Software Architecture Agent

Recommended agent: `gsd-software-architect`

## Objective

{objective}

## Architecture Inputs

**Architecture direction:** {brief_text(brief, "system_architecture")}

**Tech stack:** {brief_text(brief, "tech_stack")}

**Core workflows:**

{brief_bullets(brief, "core_workflows")}

**Constraints:**

{brief_bullets(brief, "constraints")}

## Proposed Logical Boundaries

- Presentation or interface layer for user interaction.
- Domain layer for business rules and workflow orchestration.
- Persistence layer for durable state.
- Integration layer for external APIs, providers, files, or devices.
- Verification layer for tests, smoke checks, and release gates.

## Architecture Questions

- Which boundaries must be explicit in v1 to avoid costly rewrites?
- Which dependencies are reversible versus hard to replace?
- What data model is needed for the primary workflows?
- What failures should be handled locally before introducing infrastructure?
- What should remain out of scope until research validates demand?
"""


def design_system_doc(name: str, objective: str, brief: dict, now: str) -> str:
    return f"""# {name} Design System

Generated: {now}

## Design-System Agents

Recommended agents: `gsd-ui-researcher`, `gsd-framework-selector`

## Objective

{objective}

## Design Direction

{brief_text(brief, "design_system")}

## User And Workflow Context

**Target users:** {brief_text(brief, "target_users")}

**Core workflows:**

{brief_bullets(brief, "core_workflows")}

## UI System Contract

- Define tokens for color, type, spacing, radius, elevation, and interaction states.
- Choose or confirm a component library before building repeated UI.
- Keep accessibility, keyboard paths, contrast, and responsive behavior in scope.
- Prefer reusable primitives for forms, navigation, lists, dashboards, and feedback states.
- Document empty, loading, error, and success states for every core workflow.

## Design Questions

- Which components are required for the first usable flow?
- Which visual tone fits the target users and business context?
- What responsive breakpoints matter for v1?
- What interaction states need explicit design before implementation?
"""


def requirements_from_brief(brief: dict) -> list[tuple[str, str, str]]:
    requirements = list_from_value(brief.get("must_have_requirements"))
    workflows = list_from_value(brief.get("core_workflows"))
    success = list_from_value(brief.get("success_criteria"))
    rows: list[tuple[str, str, str]] = []
    for item in requirements[:8]:
        rows.append(("P0", item, "Todo"))
    for item in workflows[:6]:
        rows.append(("P0", f"Support workflow: {item}", "Todo"))
    for item in success[:4]:
        rows.append(("P1", f"Verify readiness: {item}", "Todo"))
    if rows:
        return rows
    return [
        ("P0", "Establish a working project baseline with documented architecture and runnable local commands.", "Todo"),
        ("P0", "Implement the core user-facing or developer-facing workflow described by the project objective.", "Todo"),
        ("P1", "Add configuration, persistence, integration, and error handling needed for production use.", "Todo"),
        ("P1", "Add focused tests, verification commands, and release documentation.", "Todo"),
    ]


def bootstrap_project(input_data: dict) -> dict:
    paths = planning_paths(input_data)
    paths["planning"].mkdir(parents=True, exist_ok=True)
    paths["phases"].mkdir(parents=True, exist_ok=True)
    research_dir = paths["planning"] / "research"
    research_dir.mkdir(parents=True, exist_ok=True)
    name = project_name(paths)
    brief = project_brief(input_data)
    objective = str(input_data.get("objective") or "").strip()
    if not objective:
        objective = str(brief.get("objective") or brief.get("project_vision") or "").strip()
    if not objective:
        objective = f"Build {name} into a production-ready project"
    now = utc_now()
    signals = project_signals(paths) or ["No framework files detected yet"]
    req_rows = requirements_from_brief(brief)
    requirement_table = "\n".join(
        f"| REQ-{idx:02d} | {requirement.replace('|', '/')} | {priority} | {status} |"
        for idx, (priority, requirement, status) in enumerate(req_rows, start=1)
    )
    files = {
        "PROJECT.md": f"""# {name} Project Context

Generated: {now}
Workspace: {paths["workspace"]}

## Objective

{objective}

## Product Vision

{brief_text(brief, "project_vision", objective)}

## Target Users

{brief_text(brief, "target_users")}

## Business Context

{brief_text(brief, "business_context")}

## Tech Stack

{brief_text(brief, "tech_stack")}

## System Architecture

{brief_text(brief, "system_architecture")}

## Design System

{brief_text(brief, "design_system")}

## Core Workflows

{brief_text(brief, "core_workflows")}

## Constraints

{brief_text(brief, "constraints")}

## Integrations

{brief_text(brief, "integrations")}

## Non-Goals

{brief_text(brief, "non_goals")}

## Detected Starting Point

- """ + "\n- ".join(signals) + """

## Discovery Agents

- `gsd-project-researcher`: validate stack, architecture, feature, and pitfall assumptions before detailed execution.
- `gsd-business-analyst`: validate user segment, value proposition, success metrics, and business risks.
- `gsd-system-engineer`: validate runtime, deployment, reliability, security, and operability choices.
- `gsd-software-architect`: define system boundaries, data flow, module structure, and dependency decisions.
- `gsd-framework-selector`: compare and choose the tech stack and design-system approach.

## Operating Rules

- Use automation-first execution: the assistant performs file, shell, test, and verification work directly.
- Ask the user only for product decisions, credentials, external access, or irreversible choices.
- Keep all planning state in this .planning directory.
""",
        "REQUIREMENTS.md": f"""# {name} Requirements

Generated: {now}

## Goal

{objective}

## Discovery Summary

**Target users:** {brief_text(brief, "target_users")}

**Business context:** {brief_text(brief, "business_context")}

**Tech stack:** {brief_text(brief, "tech_stack")}

**Architecture:** {brief_text(brief, "system_architecture")}

**Design system:** {brief_text(brief, "design_system")}

**Core workflows:**

{brief_text(brief, "core_workflows")}

**Success criteria:**

{brief_text(brief, "success_criteria")}

## Version 1 Requirements

| ID | Requirement | Priority | Status |
| --- | --- | --- | --- |
{requirement_table}
""",
        "ROADMAP.md": f"""# Project Roadmap

Generated: {now}

Project: {name}

Objective: {objective}

Planning source: interactive GSD project discovery.

Research source: `.planning/research/PROJECT_RESEARCH.md`

Business source: `.planning/BUSINESS_ANALYSIS.md`

System engineering source: `.planning/SYSTEM_ENGINEERING.md`

Architecture source: `.planning/ARCHITECTURE.md`

Design system source: `.planning/DESIGN_SYSTEM.md`

| Phase | Name | Status | Success Criteria |
| --- | --- | --- | --- |
| 1 | Project baseline, stack, and architecture | Todo | Local commands are known; stack, architecture, users, requirements, and constraints are documented. |
| 2 | Core workflow implementation | Todo | Primary workflows from REQUIREMENTS.md work end to end and fail clearly. |
| 3 | Production integration hardening | Todo | Configuration, persistence, integrations, and recovery paths behave predictably. |
| 4 | Verification and release readiness | Todo | Success criteria are verified; docs explain usage; remaining risks are recorded. |

## Phase 1: Project baseline, stack, and architecture

- Map the current workspace and decide the implementation stack.
- Confirm system engineering constraints and software architecture boundaries.
- Confirm the design-system or UI component approach before building repeated UI.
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

- Project discovery was captured before planning files were generated.
- Use /automation to start or continue autonomous execution.
- Use /automation status to inspect the current run.
""",
        "BUSINESS_ANALYSIS.md": business_analysis_doc(name, objective, brief, now),
        "SYSTEM_ENGINEERING.md": system_engineering_doc(name, objective, brief, signals, now),
        "ARCHITECTURE.md": architecture_doc(name, objective, brief, now),
        "DESIGN_SYSTEM.md": design_system_doc(name, objective, brief, now),
        "research/PROJECT_RESEARCH.md": research_brief_doc(name, objective, brief, signals, now),
    }
    created = []
    updated = []
    preserved = []
    backups = []
    update_existing = truthy(input_data.get("update_existing") or input_data.get("overwrite_existing"))
    backup_dir = paths["planning"] / "backups" / now.replace(":", "").replace("-", "")
    for filename, content in files.items():
        path = paths["planning"] / filename
        if path.exists():
            previous = path.read_text(encoding="utf-8")
            if update_existing and previous != content:
                backup_dir.mkdir(parents=True, exist_ok=True)
                backup_path = backup_dir / filename
                backup_path.parent.mkdir(parents=True, exist_ok=True)
                shutil.copy2(path, backup_path)
                path.write_text(content, encoding="utf-8")
                updated.append(str(path))
                backups.append(str(backup_path))
                continue
            else:
                preserved.append(str(path))
                continue
        path.write_text(content, encoding="utf-8")
        created.append(str(path))
    return {
        "action": "new_project",
        "workspace": str(paths["workspace"]),
        "planning_dir": str(paths["planning"]),
        "objective": objective,
        "discovery_captured": bool(brief),
        "created": created,
        "updated": updated,
        "preserved": preserved,
        "backups": backups,
        "recommended_assets": [
            {"type": "agent", "name": "gsd-project-researcher"},
            {"type": "agent", "name": "gsd-business-analyst"},
            {"type": "agent", "name": "gsd-system-engineer"},
            {"type": "agent", "name": "gsd-software-architect"},
            {"type": "agent", "name": "gsd-framework-selector"},
            {"type": "agent", "name": "gsd-research-synthesizer"},
        ],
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
    for ref in ("agent-contracts", "context-budget", "gates", "ui-brand", "multi-developer-github"):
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
            "After feature development, run QA and code review before final verification: use gsd-qa-engineer for test coverage and user-flow checks, gsd-code-reviewer for implementation quality, then gsd-verifier for goal-backward phase verification.",
            "When verification passes, call gsd action=complete_phase for this phase, then action=autonomous_next.",
        ],
        "recommended_assets": [
            {"type": "workflow", "name": "autonomous"},
            {"type": "workflow", "name": "plan-phase"},
            {"type": "workflow", "name": "execute-phase"},
            {"type": "agent", "name": "gsd-executor"},
            {"type": "agent", "name": "gsd-qa-engineer"},
            {"type": "agent", "name": "gsd-code-reviewer"},
            {"type": "agent", "name": "gsd-verifier"},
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
    current_state = phase_state({**input_data, "phase": number})
    force = bool(input_data.get("force") or input_data.get("force_complete"))
    if not force and not current_state["ready_to_complete"]:
        missing = [name for name, exists in current_state["artifacts"].items() if name in {"SUMMARY.md", "VERIFICATION.md"} and not exists]
        fail(
            "phase is not ready to complete; missing "
            + ", ".join(missing)
            + ". Create SUMMARY.md and VERIFICATION.md after implementation/verification, or pass force=true."
        )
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
    run_id = str(input_data.get("run_id") or f"gsd-{int(time.time() * 1000)}")
    if not summary["phases"]:
        run = {
            "run_id": run_id,
            "status": "blocked",
            "workspace": str(paths["workspace"]),
            "planning_dir": str(paths["planning"]),
            "created_at": utc_now(),
            "updated_at": utc_now(),
            "current_phase": {},
            "completed_phases": [],
            "remaining_phases": [],
        }
        write_run(paths, run)
        return {
            "action": "autonomous_start",
            "bootstrapped": bootstrapped,
            "run": run,
            "roadmap": summary,
            "next_step": {
                "assistant_instructions": [
                    f"ROADMAP.md exists at {summary['roadmap']} but has no parseable phases.",
                    "Inspect ROADMAP.md and add a phase table with Phase, Name, and Status columns, or run /gsd new to create a new plan.",
                ],
                "recommended_assets": [
                    {"type": "workflow", "name": "new-project"},
                    {"type": "agent", "name": "gsd-roadmapper"},
                ],
            },
        }
    next_phase = summary["next_phase"]
    if next_phase is None:
        run = {
            "run_id": run_id,
            "status": "complete",
            "workspace": str(paths["workspace"]),
            "planning_dir": str(paths["planning"]),
            "created_at": utc_now(),
            "updated_at": utc_now(),
            "current_phase": {},
            "completed_phases": summary["phases"],
            "remaining_phases": [],
        }
        write_run(paths, run)
        return {
            "action": "autonomous_start",
            "bootstrapped": bootstrapped,
            "run": run,
            "roadmap": summary,
            "next_step": {
                "assistant_instructions": [
                    "All roadmap phases are already marked complete.",
                    "Run /gsd debug <issue> to investigate bugs without reopening roadmap phases.",
                    "Run /gsd status to inspect the latest state or /gsd new to create a new plan.",
                ]
            },
        }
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
        state = read_state(paths)
        state_phase_number = str(state.get("Current Phase") or "").strip()
        state_phase = next((phase for phase in summary["phases"] if phase["number"] == state_phase_number), None)
        if state_phase and not state_phase["complete"]:
            run_id = str(input_data.get("run_id") or f"gsd-{int(time.time() * 1000)}")
            run = {
                "run_id": run_id,
                "status": "running",
                "workspace": str(paths["workspace"]),
                "planning_dir": str(paths["planning"]),
                "created_at": utc_now(),
                "updated_at": utc_now(),
                "current_phase": state_phase,
                "completed_phases": [],
                "remaining_phases": [phase for phase in summary["phases"] if not phase["complete"]],
                "resumed_from_state": True,
            }
            write_run(paths, run)
            current_state = phase_state({**input_data, "phase": state_phase_number})
            return {
                "action": "autonomous_next",
                "run": run,
                "status": "continue_current_phase",
                "current_phase_state": current_state,
                "next_step": phase_instructions(state_phase, current_state["phase_dir"]),
            }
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
                "Use /gsd debug <issue> for post-completion bug investigation without changing roadmap completion state.",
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


def improvement_objective(input_data: dict, paths: dict) -> str:
    value = (
        input_data.get("objective")
        or input_data.get("idea")
        or input_data.get("goal")
        or input_data.get("args")
        or input_data.get("description")
        or ""
    )
    text = re.sub(r"\s+", " ", str(value or "")).strip()
    if text:
        return text
    return f"Autonomously discover, choose, and build the highest-impact improvement for {project_name(paths)}."


def write_improvement_session(paths: dict, session_dir: Path, run: dict, roadmap: dict | None) -> Path:
    session_dir.mkdir(parents=True, exist_ok=True)
    session_path = session_dir / "IMPROVEMENT.md"
    if not session_path.is_file():
        roadmap_line = "none"
        if roadmap:
            roadmap_line = f"{roadmap['phase_count']} phases, {roadmap['incomplete_count']} incomplete"
        session_path.write_text(
            "\n".join(
                [
                    "# GSD Improvement Session",
                    "",
                    f"Run: {run['run_id']}",
                    f"Status: {run['status']}",
                    f"Created: {run['created_at']}",
                    f"Workspace: {run['workspace']}",
                    f"Planning: {run['planning_dir']}",
                    f"Objective seed: {run['objective']}",
                    f"Roadmap: {roadmap_line}",
                    "",
                    "## Live Loop Contract",
                    "",
                    "- Discover current project behavior, planning state, code health, user value gaps, and technical leverage points.",
                    "- Generate candidate improvements with evidence, value, risk, and effort notes.",
                    "- Select one objective that can be built and verified in this session, or add a roadmap phase if the scope is too large.",
                    "- Implement in small steps with QA and code review evidence.",
                    "",
                ]
            ),
            encoding="utf-8",
        )
    return session_path


def improve_action(input_data: dict) -> dict:
    paths = planning_paths(input_data)
    paths["planning"].mkdir(parents=True, exist_ok=True)
    paths["improvements"].mkdir(parents=True, exist_ok=True)
    paths["improvement_runs"].mkdir(parents=True, exist_ok=True)
    objective = improvement_objective(input_data, paths)
    run_id = str(input_data.get("run_id") or f"improve-{int(time.time() * 1000)}")
    slug = safe_slug(objective)
    session_dir = paths["improvements"] / f"{run_id}-{slug}"
    roadmap = optional_roadmap_summary(input_data)
    created_state = ensure_state_file(paths)
    state_content = paths["state"].read_text(encoding="utf-8")
    state_content = upsert_field(state_content, "Status", "Improving project")
    state_content = upsert_field(state_content, "Current Improvement", run_id)
    state_content = upsert_field(state_content, "Current Improvement Objective", objective)
    state_content = upsert_field(state_content, "Current Improvement Directory", str(session_dir))
    state_content = upsert_field(state_content, "Last Activity", f"{utc_now()} -- Improvement session started.")
    paths["state"].write_text(state_content, encoding="utf-8")
    run = {
        "run_id": run_id,
        "status": "ready",
        "workspace": str(paths["workspace"]),
        "planning_dir": str(paths["planning"]),
        "improvement_dir": str(session_dir),
        "objective": objective,
        "created_at": utc_now(),
        "updated_at": utc_now(),
        "mode": str(input_data.get("mode") or "autonomous").strip() or "autonomous",
        "signals": project_signals(paths),
        "roadmap": roadmap,
    }
    session_path = write_improvement_session(paths, session_dir, run, roadmap)
    (paths["improvement_runs"] / f"{run_id}.json").write_text(
        json.dumps(json_safe(run), ensure_ascii=False, indent=2) + "\n",
        encoding="utf-8",
    )
    return {
        "action": "improve",
        "status": "ready",
        "mode": "autonomous_improve",
        "workspace": str(paths["workspace"]),
        "planning_dir": str(paths["planning"]),
        "state": str(paths["state"]),
        "state_created": created_state,
        "improvement_dir": str(session_dir),
        "session": str(session_path),
        "run": run,
        "objective": objective,
        "signals": project_signals(paths),
        "roadmap": roadmap,
        "assistant_instructions": [
            "Start live autonomous improvement now; do not only summarize this GSD output.",
            "Analyze the current project, planning docs, roadmap, codebase signals, recent changes, and knowledge graph context when available.",
            "Use researcher, business analysis, system engineering, and software architecture perspectives to propose 3-5 new improvement ideas.",
            "Choose the highest-confidence objective using value, risk, effort, evidence, and fit with the current project.",
            "Create or update improvement artifacts in the improvement directory: IDEAS.md, OBJECTIVE.md, PLAN.md, EXECUTION.md, QA.md, REVIEW.md, and SUMMARY.md as needed.",
            "Autonomously build the selected improvement in small verified steps. If the chosen idea is too large, add or update a ROADMAP.md phase instead of doing unbounded work.",
            "Run QA and code review before finalizing. Record commands, files checked, bugs found, fixes, residual risk, and satisfied/blocked/unverified status.",
        ],
        "recommended_assets": [
            {"type": "workflow", "name": "improve"},
            {"type": "workflow", "name": "autonomous"},
            {"type": "agent", "name": "gsd-project-researcher"},
            {"type": "agent", "name": "gsd-business-analyst"},
            {"type": "agent", "name": "gsd-system-engineer"},
            {"type": "agent", "name": "gsd-software-architect"},
            {"type": "agent", "name": "gsd-roadmapper"},
            {"type": "agent", "name": "gsd-executor"},
            {"type": "agent", "name": "gsd-qa-engineer"},
            {"type": "agent", "name": "gsd-code-reviewer"},
            {"type": "agent", "name": "gsd-verifier"},
        ],
        "guide_commands": ["/gsd improve [objective]"],
    }


def copy_source_url(input_data: dict) -> str:
    candidates = [
        input_data.get("url"),
        input_data.get("source_url"),
        input_data.get("website_url"),
        input_data.get("target_url"),
        input_data.get("name"),
    ]
    args = str(input_data.get("args") or "").strip()
    if args:
        candidates.extend(re.findall(r"https?://[^\s]+|[A-Za-z0-9.-]+\.[A-Za-z]{2,}[^\s]*", args))
    for candidate in candidates:
        value = str(candidate or "").strip().strip("<>")
        if not value:
            continue
        if not re.match(r"^https?://", value, flags=re.IGNORECASE):
            value = "https://" + value
        parsed = urlparse(value)
        if parsed.scheme in {"http", "https"} and parsed.netloc:
            return value
    return ""


def copy_objective(input_data: dict, source_url: str) -> str:
    for key in ("objective", "feature", "target", "description"):
        value = str(input_data.get(key) or "").strip()
        if value:
            return value
    args = str(input_data.get("args") or "").strip()
    if args and source_url:
        stripped = args.replace(source_url, "").replace(source_url.removeprefix("https://"), "").replace(source_url.removeprefix("http://"), "").strip()
        if stripped:
            return stripped
    if source_url:
        host = urlparse(source_url).netloc or source_url
        return f"Implement an original version of the UX, style, and relevant features inspired by {host}."
    return "Implement an original version of a referenced website's UX, style, and relevant features."


def copy_fidelity(input_data: dict) -> str:
    value = str(input_data.get("fidelity") or input_data.get("similarity") or "").strip()
    if value:
        return value
    mode = str(input_data.get("mode") or "").strip().lower()
    if mode in {"analyze", "analysis"}:
        return "analysis only unless the user asks to implement"
    if mode in {"style", "visual", "theme"}:
        return "as similar as possible for visual style and responsive layout"
    if mode in {"feature", "behavior", "interaction"}:
        return "as similar as possible for feature behavior and interaction states"
    return "as similar as possible within legal, brand, and project constraints"


def copy_similarity_targets() -> list[str]:
    return [
        "Capture reference desktop and mobile views before implementation when browser tooling is available.",
        "Match layout geometry, section order, spacing scale, visual hierarchy, typography, colors, borders, radii, shadows, and density.",
        "Match interaction behavior: hover, focus, active, loading, empty, error, animation, and responsive states that are visible on the source page.",
        "Preserve information architecture and feature flow while replacing restricted logos, brand marks, private assets, and protected copy with original equivalents.",
        "Verify with local screenshots or responsive checks and record any remaining fidelity gaps in COPY.md.",
    ]


def write_copy_session(paths: dict, session_dir: Path, run: dict) -> Path:
    session_dir.mkdir(parents=True, exist_ok=True)
    session_path = session_dir / "COPY.md"
    session_path.write_text(
        "\n".join(
            [
                "# GSD Website Copy Session",
                "",
                f"Run: {run['run_id']}",
                f"Status: {run['status']}",
                f"Source URL: {run['source_url'] or 'pending'}",
                f"Objective: {run['objective']}",
                f"Mode: {run['mode']}",
                f"Fidelity Target: {run['fidelity']}",
                f"Workspace: {paths['workspace']}",
                f"Planning: {paths['planning']}",
                f"Created: {run['created_at']}",
                "",
                "## Intent",
                "",
                "- Use the source website as a public reference for UX intent, interaction patterns, information architecture, visual rhythm, and feature behavior.",
                "- Build the closest feasible original implementation for this repository using the current stack and product context.",
                "- Do not copy proprietary source code, private assets, trademarks, logos, or protected copy unless the user explicitly owns or has rights to them.",
                "- Replace restricted brand assets with original equivalents while preserving layout, rhythm, and interaction intent.",
                "",
                "## Similarity Contract",
                "",
                f"- Fidelity target: {run['fidelity']}",
                "- Reference capture:",
                "- Desktop screenshot:",
                "- Mobile screenshot:",
                "- DOM/CSS/source notes:",
                "- Asset inventory and replacements:",
                "- Known legal/brand constraints:",
                "",
                "## Source Analysis",
                "",
                "- Visual style:",
                "- Layout and responsive structure:",
                "- Typography, spacing, color, radius, elevation:",
                "- Core interactions and states:",
                "- Feature behavior:",
                "- Accessibility observations:",
                "- Fidelity-critical details to preserve:",
                "",
                "## Implementation Plan",
                "",
                "- Target files:",
                "- Components/routes/screens:",
                "- Data and state:",
                "- Verification:",
                "",
                "## QA And Review",
                "",
                "- Commands run:",
                "- Visual checks and screenshot comparison:",
                "- Responsive checks:",
                "- Accessibility checks:",
                "- Residual fidelity gaps:",
                "",
                "## Similarity Targets",
                "",
                *[f"- {target}" for target in run.get("similarity_targets", [])],
                "",
            ]
        ),
        encoding="utf-8",
    )
    return session_path


def copy_website_action(input_data: dict) -> dict:
    paths = planning_paths(input_data)
    paths["planning"].mkdir(parents=True, exist_ok=True)
    copy_root = paths["planning"] / "copy"
    copy_root.mkdir(parents=True, exist_ok=True)
    paths["copy_runs"].mkdir(parents=True, exist_ok=True)
    source_url = copy_source_url(input_data)
    objective = copy_objective(input_data, source_url)
    fidelity = copy_fidelity(input_data)
    similarity_targets = copy_similarity_targets()
    run_id = str(input_data.get("run_id") or f"copy-{int(time.time() * 1000)}")
    slug_seed = source_url or objective
    slug = safe_slug(slug_seed)
    session_dir = copy_root / f"{run_id}-{slug}"
    status = "ready" if source_url else "needs_url"
    created_state = ensure_state_file(paths)
    state_content = paths["state"].read_text(encoding="utf-8")
    state_content = upsert_field(state_content, "Status", "Copying website reference" if source_url else "Waiting for website URL")
    state_content = upsert_field(state_content, "Current Copy Run", run_id)
    state_content = upsert_field(state_content, "Current Copy Source", source_url or "pending")
    state_content = upsert_field(state_content, "Current Copy Objective", objective)
    state_content = upsert_field(state_content, "Current Copy Directory", str(session_dir))
    state_content = upsert_field(state_content, "Last Activity", f"{utc_now()} -- Website copy session started.")
    paths["state"].write_text(state_content, encoding="utf-8")
    run = {
        "run_id": run_id,
        "status": status,
        "workspace": str(paths["workspace"]),
        "planning_dir": str(paths["planning"]),
        "copy_dir": str(session_dir),
        "source_url": source_url,
        "objective": objective,
        "created_at": utc_now(),
        "updated_at": utc_now(),
        "mode": str(input_data.get("mode") or "implement").strip() or "implement",
        "fidelity": fidelity,
        "similarity_targets": similarity_targets,
        "signals": project_signals(paths),
    }
    session_path = write_copy_session(paths, session_dir, run)
    (paths["copy_runs"] / f"{run_id}.json").write_text(
        json.dumps(json_safe(run), ensure_ascii=False, indent=2) + "\n",
        encoding="utf-8",
    )
    if source_url:
        next_steps = [
            "Start live website reference analysis now; do not only summarize this GSD output.",
            "Fidelity target: implement the relevant page or feature as similar as possible to the provided URL within legal, brand, and project constraints.",
            "Fetch or inspect the public URL, then capture desktop/mobile screenshots when browser tooling is available and extract UX, visual style, DOM/CSS signals, interaction states, feature behavior, responsive layout, accessibility cues, and implementation constraints.",
            "Inspect the current codebase before changing files so the implementation fits the existing stack, routes, components, styling system, and tests.",
            "Implement a close original version of the relevant website experience in this project, matching layout geometry, visual hierarchy, spacing, typography, color, component shape, responsive breakpoints, and interaction states where feasible.",
            "Do not copy proprietary source code, private assets, trademarks, logos, or protected copy unless the user explicitly owns or has rights to them; recreate or replace restricted assets while preserving structure and visual intent.",
            "Update the copy session with source analysis, reference captures, style tokens, layout/component map, feature map, implementation notes, QA evidence, review findings, and residual fidelity gaps.",
            "Run targeted checks and visual verification where possible. If browser or network access is unavailable, record the limitation and ask for one concrete missing artifact only after attempting local analysis.",
        ]
    else:
        next_steps = [
            "Ask the user for the website URL to analyze before implementation.",
            "After the URL is available, analyze UX, style, interactions, and features, then implement an original version in the current project.",
        ]
    return {
        "action": "copy_website",
        "status": status,
        "mode": run["mode"],
        "workspace": str(paths["workspace"]),
        "planning_dir": str(paths["planning"]),
        "state": str(paths["state"]),
        "state_created": created_state,
        "source_url": source_url,
        "objective": objective,
        "fidelity": fidelity,
        "copy_dir": str(session_dir),
        "session": str(session_path),
        "run": run,
        "signals": project_signals(paths),
        "similarity_targets": similarity_targets,
        "assistant_instructions": next_steps,
        "recommended_assets": [
            {"type": "command", "name": "copy"},
            {"type": "agent", "name": "gsd-ui-researcher"},
            {"type": "agent", "name": "gsd-business-analyst"},
            {"type": "agent", "name": "gsd-system-engineer"},
            {"type": "agent", "name": "gsd-software-architect"},
            {"type": "agent", "name": "gsd-executor"},
            {"type": "agent", "name": "gsd-ui-checker"},
            {"type": "agent", "name": "gsd-qa-engineer"},
            {"type": "agent", "name": "gsd-code-reviewer"},
        ],
        "guide_commands": [f"/gsd copy {source_url or '<url>'} [feature|style|page]"],
    }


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


def debug_action(input_data: dict) -> dict:
    paths = planning_paths(input_data)
    debug_dir = paths["planning"] / "debug"
    debug_dir.mkdir(parents=True, exist_ok=True)
    args = str(input_data.get("args") or input_data.get("issue") or input_data.get("description") or "").strip()
    subcommand = str(input_data.get("subcommand") or "").strip().lower()
    slug = str(input_data.get("slug") or "").strip()
    if not subcommand:
        first = args.split(maxsplit=1)[0].lower() if args else ""
        if first in {"list", "status", "continue"}:
            subcommand = first
            remainder = args.split(maxsplit=1)[1].strip() if len(args.split(maxsplit=1)) > 1 else ""
            if remainder:
                slug = remainder
        else:
            subcommand = "start"
    roadmap = None
    roadmap_complete = False
    if paths["roadmap"].is_file():
        try:
            roadmap = roadmap_summary(input_data)
            roadmap_complete = bool(roadmap["phases"]) and roadmap["incomplete_count"] == 0
        except SystemExit:
            roadmap = None
    instructions = [
        "Use the bundled gsd:debug workflow and gsd-debugger agents for a persistent debug session.",
        "Debugging is allowed even when all roadmap phases are complete; do not reopen or mark roadmap phases incomplete just to investigate a bug.",
        "Create or update session files under .planning/debug/ and keep evidence, hypotheses, eliminated causes, fix, and verification there.",
        "Prefer diagnose-only mode when the user asks to find root cause before applying a fix.",
    ]
    if subcommand == "list":
        instructions.append("List active .planning/debug/*.md sessions and stop without spawning a debugger.")
    elif subcommand == "status":
        instructions.append(f"Show debug session status for {slug or '<slug>'} and stop without changing files.")
    elif subcommand == "continue":
        instructions.append(f"Resume .planning/debug/{slug or '<slug>'}.md through gsd-debug-session-manager.")
    else:
        instructions.append("Start a new debug session from the issue description, gather missing symptoms, then delegate to gsd-debug-session-manager.")
    return {
        "action": "debug",
        "workspace": str(paths["workspace"]),
        "planning_dir": str(paths["planning"]),
        "debug_dir": str(debug_dir),
        "mode": subcommand,
        "issue": args,
        "slug": slug,
        "roadmap_complete": roadmap_complete,
        "roadmap": roadmap,
        "assistant_instructions": instructions,
        "recommended_assets": [
            {"type": "command", "name": "debug"},
            {"type": "agent", "name": "gsd-debug-session-manager"},
            {"type": "agent", "name": "gsd-debugger"},
        ],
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
    elif action == "new_project_answer":
        ok(answer_discovery(input_data))
    elif action in {"new_project_status", "discovery_status"}:
        ok(discovery_status(input_data))
    elif action in {"new_project_reset", "discovery_reset"}:
        ok(reset_discovery(input_data))
    elif action in {"new_project_finalize", "discovery_finalize", "finalize"}:
        ok(finalize_discovery(input_data))
    elif action in {"new_project", "bootstrap", "bootstrap_project"}:
        if has_project_discovery(input_data):
            ok(bootstrap_project(input_data))
        else:
            ok(interactive_new_project(input_data))
    elif action in {"explore", "scan", "map", "explore_codebase", "map_codebase", "codebase_explore", "codebase", "codebase_init", "init_codebase"}:
        ok(explore_codebase_action(input_data))
    elif action == "state":
        ok(state_action(input_data))
    elif action in {"improve", "autonomous_improve", "improve_project"}:
        ok(improve_action(input_data))
    elif action in {"copy", "copy_website", "copy_site", "website_copy", "site_copy", "clone_website", "reference_website"}:
        ok(copy_website_action(input_data))
    elif action in {"debug", "debugger"}:
        ok(debug_action(input_data))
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
