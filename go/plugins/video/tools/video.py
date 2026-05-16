#!/usr/bin/env python3
"""TasteCode video workflow plugin tool.

This plugin exposes short-form video workflow prompt assets and creates
persistent `.planning/video` production sessions. The workflow is inspired by
OpenShorts product patterns without vendoring OpenShorts implementation code.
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
import tempfile
from urllib.parse import urlparse
from urllib.request import Request, urlopen


ROOT = Path(os.environ.get("TASTECODE_PLUGIN_ROOT") or Path(__file__).resolve().parents[1])
ASSETS = ROOT / "assets"
KINDS = {
    "command": ASSETS / "commands",
    "workflow": ASSETS / "workflows",
    "agent": ASSETS / "agents",
    "reference": ASSETS / "references",
}


def read_input() -> dict:
    if len(sys.argv) > 1 and sys.argv[1] in {"-h", "--help", "help"}:
        ok({
            "action": "help",
            "usage": "video.py '{\"action\":\"pixelle\",\"topic\":\"...\"}'",
            "actions": [
                "list", "load", "search", "run", "new", "plan", "status",
                "reframe", "demo", "pixelle", "pixelle_plan", "pixelle_setup",
                "pixelle_check", "pixelle_run",
            ],
        })
        sys.exit(0)
    raw = ""
    if len(sys.argv) > 1 and compact(sys.argv[1]).startswith("{"):
        raw = sys.argv[1]
    else:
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
    print(json.dumps({"ok": True, **payload}, ensure_ascii=False, indent=2))


def utc_now() -> str:
    return datetime.now(timezone.utc).replace(microsecond=0).isoformat().replace("+00:00", "Z")


def compact(value) -> str:
    return re.sub(r"\s+", " ", str(value or "")).strip()


def first_text(*values) -> str:
    for value in values:
        text = compact(value)
        if text:
            return text
    return ""


def safe_slug(value: str) -> str:
    slug = re.sub(r"[^a-zA-Z0-9]+", "-", compact(value).lower()).strip("-")
    return slug[:64] or "video"


def clean_name(name: str) -> str:
    name = compact(name)
    if name.endswith(".md"):
        name = name[:-3]
    name = name.replace("\\", "/")
    if "/" in name or name in {"", ".", ".."}:
        fail("asset name must be a simple markdown basename")
    return name


def asset_path(kind: str, name: str) -> Path:
    if kind not in KINDS:
        fail(f"unknown asset type: {kind}")
    base = KINDS[kind]
    path = base / f"{clean_name(name)}.md"
    try:
        path.relative_to(base)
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


def list_assets(input_data: dict) -> None:
    assets = {}
    for kind, directory in KINDS.items():
        entries = []
        if directory.is_dir():
            for path in sorted(directory.glob("*.md")):
                entries.append({"type": kind, "name": path.stem, "path": str(path.relative_to(ROOT))})
        assets[kind] = entries
    ok({
        "action": "list",
        "command_count": len(assets["command"]),
        "workflow_count": len(assets["workflow"]),
        "agent_count": len(assets["agent"]),
        "reference_count": len(assets["reference"]),
        "assets": assets,
        "guide_commands": ["/video new \"<objective>\"", "/video ugc product_url=<url>", "/video clip <source>"],
    })


def load_asset(input_data: dict) -> None:
    kind = compact(input_data.get("type") or "workflow")
    name = compact(input_data.get("name") or input_data.get("args"))
    if not name:
        fail("name is required for load")
    ok({"action": "load", "asset": read_asset(kind, name)})


def search_assets(input_data: dict) -> None:
    query = compact(input_data.get("query") or input_data.get("args"))
    if not query:
        fail("query is required for search")
    query_lower = query.lower()
    max_results = int(input_data.get("max_results") or 20)
    matches = []
    for kind, directory in KINDS.items():
        if not directory.is_dir():
            continue
        for path in sorted(directory.glob("*.md")):
            text = path.read_text(encoding="utf-8")
            haystack = f"{path.stem}\n{text}".lower()
            if query_lower not in haystack:
                continue
            snippet = ""
            for line in text.splitlines():
                if query_lower in line.lower():
                    snippet = compact(line)
                    break
            matches.append({"type": kind, "name": path.stem, "path": str(path.relative_to(ROOT)), "snippet": snippet})
            if len(matches) >= max_results:
                break
        if len(matches) >= max_results:
            break
    ok({"action": "search", "query": query, "count": len(matches), "matches": matches})


def run_asset(input_data: dict) -> None:
    name = clean_name(compact(input_data.get("name") or input_data.get("args") or "ai-shorts"))
    command = read_asset("command", "video")
    workflow = read_asset("workflow", name)
    references = [read_asset("reference", "openshorts-reference")]
    instructions = "\n".join([
        f"Run the bundled /video workflow `{name}`.",
        "Inspect the active repository before selecting stack or dependencies.",
        "Use the workflow asset as the operating checklist, then implement or generate the requested video artifact.",
    ])
    ok({
        "action": "run",
        "name": name,
        "command": command,
        "workflow": workflow,
        "references": references,
        "instructions": instructions,
    })


def workspace_path(input_data: dict) -> Path:
    value = (
        input_data.get("workspace")
        or input_data.get("cwd")
        or os.environ.get("TASTECODE_WORKSPACE")
        or os.environ.get("TASTECODE_CWD")
        or os.getcwd()
    )
    return Path(str(value)).expanduser().resolve()


def video_paths(input_data: dict) -> dict:
    workspace = workspace_path(input_data)
    planning_value = str(input_data.get("planning_dir") or ".planning")
    planning = Path(planning_value).expanduser()
    if not planning.is_absolute():
        planning = workspace / planning
    planning = planning.resolve()
    tastecode = workspace / ".tastecode" / "video"
    return {
        "workspace": workspace,
        "planning": planning,
        "video": planning / "video",
        "tastecode": tastecode,
        "state": tastecode / "session.json",
    }


def mode_from_action(action: str, input_data: dict) -> str:
    explicit = compact(input_data.get("mode"))
    if explicit:
        return explicit
    action = compact(action).lower()
    if action in {"ugc", "ai_short", "ai_shorts"}:
        return "ugc"
    if action in {"clip", "clip_generator"}:
        return "clip"
    if action in {"youtube", "youtube_studio"}:
        return "youtube"
    if action in {"reframe", "smart_reframe"}:
        return "reframe"
    if action in {"render_plan", "storyboard"}:
        return "render"
    return "short"


def objective_from_input(input_data: dict) -> str:
    return first_text(
        input_data.get("objective"),
        input_data.get("prompt"),
        input_data.get("topic"),
        input_data.get("args"),
        input_data.get("product_url"),
        input_data.get("video_url"),
        input_data.get("url"),
        input_data.get("source_url"),
        input_data.get("input_path"),
    )


def source_from_input(input_data: dict) -> dict:
    source_url = first_text(input_data.get("source_url"), input_data.get("video_url"), input_data.get("product_url"), input_data.get("url"))
    input_path = compact(input_data.get("input_path"))
    parsed = urlparse(source_url) if source_url else None
    is_url = bool(parsed and parsed.scheme and parsed.netloc)
    if source_url and not is_url and not input_path:
        suffix = Path(source_url).suffix.lower()
        if "/" in source_url or suffix in {".mp4", ".mov", ".m4v", ".webm", ".avi", ".mkv"}:
            input_path = source_url
            source_url = ""
            parsed = None
            is_url = False
    source = {
        "source_url": source_url,
        "input_path": input_path,
        "is_url": is_url,
    }
    if parsed and parsed.netloc:
        source["host"] = parsed.netloc
    return source


def pipeline_for_mode(mode: str) -> list[str]:
    if mode == "clip":
        return [
            "Ingest source video",
            "Transcribe with word timestamps",
            "Detect scenes and select viral moments",
            "Cut clips with absolute-second timestamps",
            "Reframe to 9:16",
            "Add captions, hooks, and effects",
            "Render and verify platform outputs",
        ]
    if mode == "ugc":
        return [
            "Analyze product URL or manual brief",
            "Generate hook, problem, promise, proof, CTA",
            "Write timed script beats",
            "Plan actor, voice, and b-roll",
            "Create captions and hook overlay",
            "Render short and verify claims",
            "Prepare publishing metadata",
        ]
    if mode == "youtube":
        return [
            "Analyze topic and audience",
            "Generate titles with distinct angles",
            "Draft description and chapters",
            "Plan thumbnail concept",
            "Prepare social metadata",
            "Verify claims and platform fit",
        ]
    if mode == "reframe":
        return [
            "Probe source dimensions, frame rate, duration, and audio",
            "Track faces or people with smoothed crop movement",
            "Crop to the target vertical aspect ratio",
            "Resize to platform output dimensions",
            "Mux original audio back into the reframed video",
            "Record QA evidence and warnings",
        ]
    return [
        "Clarify audience, platform, and target duration",
        "Generate script from workspace context and objective",
        "Create storyboard and asset list",
        "Define render input and captions",
        "Implement or produce the artifact",
        "Run QA on timing, readability, audio, and claims",
    ]


def guide_commands(mode: str) -> list[str]:
    if mode == "clip":
        return ["/video storyboard", "/video render-plan", "/video status"]
    if mode == "ugc":
        return ["/video storyboard", "/video workflow ai-shorts", "/video render-plan"]
    if mode == "youtube":
        return ["/video workflow youtube-studio", "/video status"]
    if mode == "render":
        return ["/video render-plan", "/video status"]
    if mode == "reframe":
        return ["/video reframe input_path=<video>", "/video status"]
    return ["/video storyboard", "/video render-plan", "/video status"]


def recommended_assets(mode: str) -> list[dict]:
    assets = [
        {"type": "agent", "name": "video-producer", "responsibility": "creative_plan"},
        {"type": "agent", "name": "video-editor", "responsibility": "edit_render"},
        {"type": "agent", "name": "video-qa-reviewer", "responsibility": "qa_review"},
        {"type": "reference", "name": "openshorts-reference", "responsibility": "product_pattern_reference"},
    ]
    if mode == "clip":
        assets.append({"type": "workflow", "name": "clip-generator", "responsibility": "clip_pipeline"})
    elif mode == "ugc":
        assets.append({"type": "workflow", "name": "ai-shorts", "responsibility": "ugc_pipeline"})
    elif mode == "youtube":
        assets.append({"type": "workflow", "name": "youtube-studio", "responsibility": "youtube_metadata"})
    elif mode == "reframe":
        assets.append({"type": "workflow", "name": "smart-reframe", "responsibility": "vertical_reframe"})
    else:
        assets.append({"type": "workflow", "name": "render-pipeline", "responsibility": "render_contract"})
    return assets


def write_doc(path: Path, content: str, created: list[str], updated: list[str]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    normalized = content.rstrip() + "\n"
    existed = path.exists()
    if existed and path.read_text(encoding="utf-8") == normalized:
        return
    path.write_text(normalized, encoding="utf-8")
    (updated if existed else created).append(str(path))


def session_id_for(input_data: dict, objective: str) -> str:
    explicit = compact(input_data.get("session"))
    if explicit:
        return safe_slug(explicit)
    stamp = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    return f"video-{stamp}-{safe_slug(objective)[:36]}"


def markdown_list(items: list[str]) -> str:
    return "\n".join(f"- {item}" for item in items)


def make_plan_doc(state: dict) -> str:
    source = state["source"]
    source_lines = []
    if source.get("source_url"):
        source_lines.append(f"- Source URL: {source['source_url']}")
    if source.get("input_path"):
        source_lines.append(f"- Input path: {source['input_path']}")
    if not source_lines:
        source_lines.append("- Source: to be decided from user context")
    return f"""# Video Production Plan

Session: `{state['session']}`
Created: {state['created_at']}
Mode: {state['mode']}
Objective: {state['objective']}
Platform: {state['platform']}
Aspect ratio: {state['aspect_ratio']}
Target duration: {state['duration']} seconds

## Source

{chr(10).join(source_lines)}

## OpenShorts-Inspired Pipeline

{markdown_list(state['pipeline'])}

## Assistant Instructions

{markdown_list(state['assistant_instructions'])}

## Done

- Script is generated from user/project context.
- Storyboard has timed scenes, captions, hook overlay, and b-roll notes.
- Render plan has a concrete data contract and execution path.
- QA verifies duration, aspect ratio, readability, audio sync, claims, and output path.
"""


def make_script_doc(state: dict) -> str:
    return f"""# Script

Objective: {state['objective']}
Mode: {state['mode']}

The assistant must generate the actual script from repository context, user
context, source analysis, and the current objective. Do not treat this template
as final copy.

## Beat Contract

| Time | Purpose | Script | Visual |
| --- | --- | --- | --- |
| 0-3s | Hook | TBD | Hook overlay |
| 3-10s | Problem or setup | TBD | Primary visual |
| 10-22s | Solution or value | TBD | Product/clip/b-roll |
| 22-30s | Proof and CTA | TBD | CTA visual |

## Requirements

- Keep the first hook specific.
- Avoid unsupported claims.
- Match the target platform and duration.
- Prefer concrete product or source details over generic marketing copy.
"""


def make_storyboard_doc(state: dict) -> str:
    return f"""# Storyboard

Session: `{state['session']}`

## Scene Table

| Scene | Time | Visual | Audio/Text | Captions | Notes |
| --- | --- | --- | --- | --- | --- |
| 1 | TBD | Hook visual | TBD | Large, readable | Establish scroll-stopping reason |
| 2 | TBD | Main proof | TBD | Word-level or phrase-level | Keep subject centered |
| 3 | TBD | Payoff | TBD | No overlap with important UI | End with CTA |

## Visual Rules

- Design for 9:16 mobile unless the user asks otherwise.
- Keep captions away from platform UI-safe zones.
- Use hook overlays sparingly and test readability.
- Record any asset that must be generated, captured, or licensed.
"""


def make_assets_doc(state: dict) -> str:
    return f"""# Assets

## Required Inputs

- Objective: {state['objective']}
- Source URL: {state['source'].get('source_url') or 'none'}
- Input path: {state['source'].get('input_path') or 'none'}

## Asset Registry

| Asset | Type | Source | Status | Notes |
| --- | --- | --- | --- | --- |
| Source video/product | input | user/repository/web | pending | Needed before final render |
| Script | text | assistant | pending | Generate from context |
| Captions | timed text | transcript/script | pending | Word or phrase timing |
| Hook overlay | graphic/text | assistant/design | pending | Mobile readable |
| B-roll | image/video | generated/captured | pending | Match claims |
| Render output | video | renderer | pending | Verify duration/aspect/audio |

## Service Options

- Local FFmpeg for cutting, compositing, and subtitle burning.
- Remotion for composition previews and richer overlays.
- Optional model providers for script, images, voice, or video depending on
  configured model capabilities.
"""


def make_render_doc(state: dict) -> str:
    return f"""# Render Plan

## Target

- Aspect ratio: {state['aspect_ratio']}
- Platform: {state['platform']}
- Duration: {state['duration']} seconds

## Composition Data

```json
{{
  "videoUrl": "<source-or-rendered-asset>",
  "durationInFrames": 900,
  "fps": 30,
  "width": 1080,
  "height": 1920,
  "subtitles": null,
  "hook": null,
  "effects": null
}}
```

## Implementation Notes

- Prefer the repository's existing frontend/backend stack.
- Use FFmpeg for dependable media operations.
- Use Remotion when the project benefits from a typed composition layer.
- Persist render inputs and outputs for repeatable QA.

## Verification

- Probe video duration and dimensions.
- Review first, midpoint, and final frames.
- Check audio sync and peak levels.
- Confirm captions are readable on a phone-sized viewport.
"""


def make_qa_doc(state: dict) -> str:
    return f"""# Video QA

## Functional Checks

- [ ] Script matches objective and target audience.
- [ ] Storyboard covers the full duration.
- [ ] Captions are readable and synchronized.
- [ ] Hook overlay does not block important visual content.
- [ ] Output uses {state['aspect_ratio']} or the requested aspect ratio.
- [ ] Audio is present, synchronized, and not clipped.
- [ ] Claims are supported by product/source context.
- [ ] Final output path and metadata are recorded.

## Review Notes

Record render command, output file, sample frame checks, and any known risk.
"""


def make_reference_doc(state: dict) -> str:
    reference = read_asset("reference", "openshorts-reference")["content"]
    return f"""# OpenShorts Reference Notes

Reference repo: https://github.com/mutonby/openshorts

This TasteCode session uses OpenShorts as a workflow and architecture reference,
not as copied implementation code.

## Relevant Reference Summary

{reference}
"""


def assistant_instructions(mode: str, state: dict) -> list[str]:
    base = [
        "Inspect the active repository before changing dependencies or architecture.",
        "Generate the script/storyboard from the user's objective and available context.",
        "Implement the smallest production-grade workflow that fits the current project.",
        "Record evidence in the session QA file after rendering or verifying outputs.",
    ]
    if mode == "clip":
        base.insert(1, "If a source video is provided, plan transcript, moment detection, cutting, reframing, captions, and render output.")
    elif mode == "ugc":
        base.insert(1, "Analyze the product URL or brief before writing UGC copy, b-roll prompts, captions, and CTA.")
    elif mode == "youtube":
        base.insert(1, "Produce title, thumbnail, description, chapter, and publishing metadata variants.")
    return base




def pixelle_topic(input_data: dict) -> str:
    return first_text(input_data.get("topic"), input_data.get("objective"), input_data.get("prompt"), input_data.get("args"))


def pixelle_bool(input_data: dict, key: str, default: bool = False) -> bool:
    return parse_bool(input_data.get(key), default)


def pixelle_backend(input_data: dict) -> dict:
    backend_url = compact(input_data.get("backend_url") or input_data.get("api_url") or input_data.get("url"))
    image_api_url = compact(
        input_data.get("image_api_url")
        or input_data.get("image_url")
        or os.environ.get("PIXELLE_IMAGE_API_URL")
        or "http://localhost:4598/v1/images/generations"
    )
    if not backend_url:
        backend_url = compact(os.environ.get("PIXELLE_BACKEND_URL") or os.environ.get("PIXELLE_VIDEO_URL"))
    mode = compact(input_data.get("backend") or input_data.get("backend_mode") or "")
    if not mode:
        mode = "remote" if backend_url else "local"
    if mode not in {"local", "remote", "dry_run"}:
        fail("pixelle backend must be one of: local, remote, dry_run")
    return {"mode": mode, "backend_url": backend_url, "image_api_url": image_api_url}


def pixelle_service_dir(input_data: dict) -> Path:
    raw = compact(input_data.get("service_dir") or os.environ.get("PIXELLE_VIDEO_DIR") or "$HOME/.tastecode/services/pixelle-video")
    return Path(os.path.expandvars(raw)).expanduser().resolve()


def pixelle_config_path(input_data: dict, service_dir: Path) -> Path:
    raw = compact(input_data.get("config_path") or input_data.get("config") or "")
    if raw:
        path = Path(os.path.expandvars(raw)).expanduser()
        if not path.is_absolute():
            path = service_dir / path
        return path.resolve()
    return (service_dir / "config.yaml").resolve()


def pixelle_output_root(input_data: dict, paths: dict) -> Path:
    raw = compact(
        input_data.get("pixelle_output_dir")
        or input_data.get("output_dir")
        or os.environ.get("TASTECODE_VIDEO_TMP")
        or os.environ.get("TASTECODE_TMP_DIR")
        or "$HOME/.tastecode/tmp"
    )
    root = Path(os.path.expandvars(raw)).expanduser()
    if not root.is_absolute():
        root = paths["workspace"] / root
    root = root.resolve()
    if root.name == "pixelle" and root.parent.name == "video":
        return root
    if root.name == "video":
        return root / "pixelle"
    return root / "video" / "pixelle"


def pixelle_session_dir(paths: dict, input_data: dict, topic: str) -> tuple[str, Path]:
    explicit = compact(input_data.get("session"))
    if explicit:
        session = safe_slug(explicit)
    else:
        stamp = datetime.now(timezone.utc).strftime("%Y%m%d-%H%M%S")
        session = f"{safe_slug(topic or 'pixelle-video')}-{stamp}"
    return session, (pixelle_output_root(input_data, paths) / session).resolve()


def redacted_env_names() -> list[str]:
    return ["OPENAI_API_KEY", "DASHSCOPE_API_KEY", "DEEPSEEK_API_KEY", "PIXELLE_API_KEY", "COMFYUI_API_KEY", "RUNNINGHUB_API_KEY", "HF_TOKEN"]


def pixelle_redact_text(text: str) -> str:
    redacted = str(text or "")
    for name in redacted_env_names():
        value = os.environ.get(name)
        if value:
            redacted = redacted.replace(value, "<redacted>")
    return redacted


def run_pixelle_command(cmd: list[str], timeout: int = 20, cwd: Path | None = None) -> dict:
    try:
        result = subprocess.run(
            cmd,
            cwd=str(cwd) if cwd else None,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            timeout=timeout,
            check=False,
        )
        return {
            "ok": result.returncode == 0,
            "returncode": result.returncode,
            "stdout": pixelle_redact_text(result.stdout),
            "stderr": pixelle_redact_text(result.stderr),
            "timed_out": False,
        }
    except subprocess.TimeoutExpired as exc:
        return {
            "ok": False,
            "returncode": None,
            "stdout": pixelle_redact_text(exc.stdout or ""),
            "stderr": pixelle_redact_text(exc.stderr or "") + "\ncommand timed out",
            "timed_out": True,
        }


def pixelle_checkout_state(service_dir: Path) -> str:
    if not service_dir.exists():
        return "missing"
    if not service_dir.is_dir():
        return "invalid"
    markers = [
        service_dir / ".git",
        service_dir / "README.md",
        service_dir / "pyproject.toml",
        service_dir / "start_web.sh",
    ]
    if not any(path.exists() for path in markers):
        return "invalid"
    return "present"


def ensure_pixelle_config(config_path: Path) -> dict:
    if config_path.exists():
        return {"created": False, "path": str(config_path), "status": "present"}
    config_path.parent.mkdir(parents=True, exist_ok=True)
    config_path.write_text(pixelle_config_example(), encoding="utf-8")
    return {"created": True, "path": str(config_path), "status": "created"}


def ensure_pixelle_checkout(input_data: dict, service_dir: Path) -> dict:
    state = pixelle_checkout_state(service_dir)
    repo_url = compact(input_data.get("repo_url") or os.environ.get("PIXELLE_VIDEO_REPO") or "https://github.com/AIDC-AI/Pixelle-Video.git")
    if state == "present":
        return {"status": "present", "attempted": False, "service_dir": str(service_dir), "repo_url": repo_url}
    if state == "invalid":
        return {"status": "invalid", "attempted": False, "service_dir": str(service_dir), "repo_url": repo_url, "error": "service_dir exists but does not look like Pixelle-Video"}
    parent = service_dir.parent
    parent.mkdir(parents=True, exist_ok=True)
    result = run_pixelle_command(["git", "clone", repo_url, str(service_dir)], timeout=int(input_data.get("clone_timeout") or 120))
    status = "cloned" if result.get("ok") else "clone_failed"
    return {"status": status, "attempted": True, "service_dir": str(service_dir), "repo_url": repo_url, "result": result}


def pixelle_command_preview(input_data: dict, job_path: Path, service_dir: Path, config_path: Path, backend: dict) -> dict:
    topic = pixelle_topic(input_data)
    image_request = {
        "kind": "image_generation_request",
        "method": "POST",
        "url": backend.get("image_api_url") or "http://localhost:4598/v1/images/generations",
        "headers": {"Content-Type": "application/json", "Authorization": "Bearer ${PIXELLE_API_KEY:-<redacted>}"},
        "body": {
            "prompt": topic,
            "size": compact(input_data.get("image_size") or input_data.get("size") or "1024x1024"),
            "n": int_value(input_data, "image_count", 1, 1, 8),
        },
    }
    if backend["mode"] == "remote" and backend.get("backend_url"):
        return {
            "kind": "remote_request",
            "method": "POST",
            "url": backend["backend_url"].rstrip("/") + "/api/videos/generate",
            "headers": {"Authorization": "Bearer ${PIXELLE_API_KEY:-<redacted>}"},
            "body": {
                "topic": topic,
                "style": compact(input_data.get("style") or input_data.get("template")),
                "aspect_ratio": compact(input_data.get("aspect_ratio") or "9:16"),
                "duration": int_value(input_data, "duration", 30, 5, 600),
            },
            "image_generation": image_request,
        }
    return {
        "kind": "local_manual_steps",
        "image_generation": image_request,
        "commands": [
            f"cd {service_dir}",
            f"cp config.example.yaml {config_path}  # edit locally; do not commit secrets",
            "./start_web.sh  # or use Pixelle-Video's documented Docker/uv startup",
            f"# Generate still images through {image_request['url']}",
            f"# Submit the video job described in {job_path} through the Pixelle web/API UI",
        ],
    }


def pixelle_config_example() -> str:
    return """# Pixelle-Video example config fragment generated by TasteCode.
# Do not place real secrets in this repository unless it is your private config path.
llm:
  provider: openai-compatible
  api_key_env: OPENAI_API_KEY
image_video:
  comfyui_url: http://127.0.0.1:8188
  comfyui_api_key_env: COMFYUI_API_KEY
tts:
  provider: edge-tts
output:
  directory: ./outputs
"""


def make_pixelle_readme(job: dict, helper_path: Path, command_preview: dict) -> str:
    return f"""# Pixelle-Video TasteCode Session

This folder contains a safe handoff for a Pixelle-Video short-video job. TasteCode does not vendor Pixelle-Video and does not run model/GPU generation unless you explicitly configure and confirm it.

## Job

- Topic: {job.get('topic') or '(setup/check only)'}
- Backend: {job.get('backend_mode')}
- Aspect ratio: {job.get('aspect_ratio')}
- Duration: {job.get('duration')} seconds
- Style/template: {job.get('style') or '(default)'}

## Files

- `job.json` — normalized job metadata.
- `status.json` — current readiness/run status.
- `pixelle.config.example.yaml` — no-secret config sketch.
- Helper: `{helper_path}`

## Next steps

1. Run `{helper_path} status` to inspect local readiness without network access.
2. If needed, clone/install Pixelle-Video manually or with explicit helper commands.
3. Put real secrets only in your Pixelle config or environment; do not paste them into TasteCode prompts.
4. Use the command/request preview in `status.json` to submit the job when ready.

## Preview

```json
{json.dumps(command_preview, ensure_ascii=False, indent=2)}
```
"""


def write_pixelle_helper(helper_path: Path, service_dir: Path) -> None:
    helper_path.parent.mkdir(parents=True, exist_ok=True)
    script = f"""#!/bin/sh
set -eu
SERVICE_DIR="${{PIXELLE_VIDEO_DIR:-{service_dir}}}"
REPO_URL="${{PIXELLE_VIDEO_REPO:-https://github.com/AIDC-AI/Pixelle-Video.git}}"
redact_env() {{
  for name in OPENAI_API_KEY DASHSCOPE_API_KEY DEEPSEEK_API_KEY PIXELLE_API_KEY COMFYUI_API_KEY RUNNINGHUB_API_KEY HF_TOKEN; do
    eval "value=\\${{$name:-}}"
    if [ -n "$value" ]; then echo "$name=<set:redacted>"; else echo "$name=<unset>"; fi
  done
}}
checkout_state() {{
  if [ ! -e "$SERVICE_DIR" ]; then echo "missing"; return; fi
  if [ ! -d "$SERVICE_DIR" ]; then echo "invalid"; return; fi
  if [ -d "$SERVICE_DIR/.git" ] || [ -f "$SERVICE_DIR/README.md" ] || [ -f "$SERVICE_DIR/pyproject.toml" ] || [ -x "$SERVICE_DIR/start_web.sh" ]; then
    echo "present"
  else
    echo "invalid"
  fi
}}
case "${{1:-status}}" in
  status)
    echo "Pixelle-Video helper status"
    echo "service_dir=$SERVICE_DIR"
    command -v git >/dev/null 2>&1 && echo "git=available" || echo "git=missing"
    command -v python3 >/dev/null 2>&1 && echo "python3=available" || echo "python3=missing"
    command -v docker >/dev/null 2>&1 && echo "docker=available" || echo "docker=missing"
    echo "checkout=$(checkout_state)"
    [ -f "$SERVICE_DIR/config.yaml" ] && echo "config=present" || echo "config=missing"
    redact_env
    ;;
  ensure-checkout)
    state="$(checkout_state)"
    echo "checkout=$state"
    if [ "$state" = "missing" ]; then
      mkdir -p "$(dirname "$SERVICE_DIR")"
      git clone "$REPO_URL" "$SERVICE_DIR"
    elif [ "$state" = "invalid" ]; then
      echo "service_dir exists but does not look like Pixelle-Video: $SERVICE_DIR" >&2
      exit 1
    fi
    ;;
  ensure-config)
    config="${{2:-$SERVICE_DIR/config.yaml}}"
    if [ -f "$config" ]; then
      echo "config=present"
    else
      mkdir -p "$(dirname "$config")"
      cat >"$config" <<'YAML'
# Pixelle-Video example config fragment generated by TasteCode.
# Fill secrets locally via environment variables; do not commit real keys.
llm:
  provider: openai-compatible
  api_key_env: OPENAI_API_KEY
image_video:
  comfyui_url: http://127.0.0.1:8188
  comfyui_api_key_env: COMFYUI_API_KEY
tts:
  provider: edge-tts
output:
  directory: ./outputs
YAML
      echo "config=created"
    fi
    ;;
  submit)
    job="${{2:-}}"
    if [ -z "$job" ]; then echo "submit requires job.json" >&2; exit 2; fi
    if [ ! -f "$job" ]; then echo "job not found: $job" >&2; exit 2; fi
    if [ -x "$SERVICE_DIR/tastecode-submit.sh" ]; then
      cd "$SERVICE_DIR" && "$SERVICE_DIR/tastecode-submit.sh" "$job"
    elif [ -x "$SERVICE_DIR/start_web.sh" ]; then
      echo "checkout ready; submit $job through Pixelle-Video web/API. start_web.sh is available."
    else
      echo "no TasteCode submit adapter found; submit $job through Pixelle-Video after starting its documented service" >&2
      exit 3
    fi
    ;;
  watch)
    echo "watch_id=${{2:-}}"
    echo "Watch Pixelle progress in its service UI or generated output directory."
    ;;
  dry-run-job)
    echo "job_path=${{2:-}}"
    echo "Submit this job through Pixelle-Video after configuring models, TTS, and ComfyUI."
    ;;
  clone)
    "$0" ensure-checkout
    ;;
  install)
    echo "Install is intentionally manual. Review Pixelle-Video README, then run uv/pip/docker commands inside $SERVICE_DIR."
    echo "No dependencies were installed by this helper."
    ;;
  start-web)
    echo "Would start Pixelle web service from $SERVICE_DIR. Set PIXELLE_HELPER_CONFIRM=1 to run start_web.sh if present."
    if [ "${{PIXELLE_HELPER_CONFIRM:-}}" = "1" ] && [ -x "$SERVICE_DIR/start_web.sh" ]; then
      cd "$SERVICE_DIR" && ./start_web.sh
    fi
    ;;
  check-config)
    [ -f "${{2:-$SERVICE_DIR/config.yaml}}" ] && echo "config=present" || echo "config=missing"
    ;;
  *)
    echo "usage: $0 [status|ensure-checkout|ensure-config [config]|submit <job.json>|watch [id]|dry-run-job <job.json>|clone|install|start-web|check-config]" >&2
    exit 2
    ;;
esac
"""
    helper_path.write_text(script, encoding="utf-8")
    helper_path.chmod(0o755)


def pixelle_readiness(input_data: dict, service_dir: Path, config_path: Path, backend: dict) -> tuple[list[dict], list[str]]:
    checks: list[dict] = []
    warnings: list[str] = []
    def add(name: str, ok_value: bool, detail: str, required: bool = False):
        checks.append({"name": name, "ok": bool(ok_value), "detail": detail, "required": required})
        if required and not ok_value:
            warnings.append(detail)
    add("python3", bool(shutil.which("python3")), "python3 is available" if shutil.which("python3") else "python3 is missing", True)
    add("git", bool(shutil.which("git")), "git is available" if shutil.which("git") else "git is missing", False)
    add("service_dir", service_dir.exists(), f"service dir exists: {service_dir}" if service_dir.exists() else f"service dir missing: {service_dir}", False)
    add("config_path", config_path.exists(), f"config exists: {config_path}" if config_path.exists() else f"config missing: {config_path}", False)
    if backend["mode"] == "remote":
        add("backend_url", bool(backend.get("backend_url")), "backend_url configured" if backend.get("backend_url") else "backend_url not configured", pixelle_bool(input_data, "strict", False))
        if backend.get("backend_url") and pixelle_bool(input_data, "probe", False):
            try:
                req = Request(backend["backend_url"], method="GET", headers={"User-Agent": "TasteCode Pixelle check"})
                with urlopen(req, timeout=3) as resp:
                    add("backend_probe", 200 <= int(resp.status) < 500, f"backend responded with HTTP {resp.status}", False)
            except Exception as exc:
                add("backend_probe", False, f"backend probe failed: {exc}", pixelle_bool(input_data, "strict", False))
    return checks, warnings



def submit_pixelle_job(helper_path: Path, job_path: Path, session_dir: Path, service_dir: Path, input_data: dict) -> dict:
    log_path = session_dir / "submit.log"
    timeout = int(input_data.get("submit_timeout") or 20)
    result = run_pixelle_command([str(helper_path), "submit", str(job_path)], timeout=timeout)
    log_path.write_text(
        "# Pixelle submit log\n\n"
        f"service_dir={service_dir}\n"
        f"job_path={job_path}\n"
        f"returncode={result.get('returncode')}\n"
        f"timed_out={result.get('timed_out')}\n\n"
        "## stdout\n"
        f"{result.get('stdout') or ''}\n\n"
        "## stderr\n"
        f"{result.get('stderr') or ''}\n",
        encoding="utf-8",
    )
    output_dir = service_dir / "outputs"
    return {
        "status": "submitted" if result.get("ok") else "submit_failed",
        "ok": bool(result.get("ok")),
        "returncode": result.get("returncode"),
        "timed_out": result.get("timed_out"),
        "log_path": str(log_path),
        "expected_output_dir": str(output_dir),
        "stdout": compact(result.get("stdout"))[:800],
        "stderr": compact(result.get("stderr"))[:800],
    }

def create_pixelle_session(input_data: dict, action: str) -> None:
    topic = pixelle_topic(input_data)
    if action in {"pixelle", "pixelle_plan", "pixelle_run"} and not topic:
        fail("pixelle topic is required for plan/run actions; provide topic, objective, prompt, or args")
    paths = video_paths(input_data)
    service_dir = pixelle_service_dir(input_data)
    config_path = pixelle_config_path(input_data, service_dir)
    backend = pixelle_backend(input_data)
    session, session_dir = pixelle_session_dir(paths, input_data, topic or action)
    helper_path = (pixelle_output_root(input_data, paths) / "bin" / "pixelle-helper").resolve()
    duration = int_value(input_data, "duration", 30, 5, 600)
    plan_only = action == "pixelle_plan"
    dry_default = action in {"pixelle_plan", "pixelle_setup", "pixelle_check"}
    dry_run = pixelle_bool(input_data, "dry_run", dry_default)
    live_requested = action in {"pixelle", "pixelle_run"} and not dry_run and not plan_only
    session_dir.mkdir(parents=True, exist_ok=True)
    write_pixelle_helper(helper_path, service_dir)
    job_path = session_dir / "job.json"
    status_path = session_dir / "status.json"
    report_path = session_dir / "README.md"
    command_preview = pixelle_command_preview(input_data, job_path, service_dir, config_path, backend)
    checks, warnings = pixelle_readiness(input_data, service_dir, config_path, backend)

    checkout_result = {"status": pixelle_checkout_state(service_dir), "attempted": False, "service_dir": str(service_dir)}
    config_result = {"status": "present" if config_path.exists() else "missing", "created": False, "path": str(config_path)}
    submit_result = None
    status_value = "planned"

    if action == "pixelle_check":
        status_value = "checked"
    elif action == "pixelle_setup":
        config_result = ensure_pixelle_config(config_path) if pixelle_bool(input_data, "create_config", False) else config_result
        status_value = "helper_ready"
    elif dry_run or plan_only:
        status_value = "planned"
    elif live_requested:
        if backend["mode"] == "remote":
            status_value = "ready_for_remote_submission" if backend.get("backend_url") else "setup_required"
        else:
            checkout_result = ensure_pixelle_checkout(input_data, service_dir)
            if checkout_result.get("status") in {"missing", "invalid", "clone_failed"}:
                status_value = "setup_required"
            else:
                config_result = ensure_pixelle_config(config_path)
                if config_result.get("created"):
                    status_value = "config_required"
                else:
                    status_value = "pending_submit"

    now = utc_now()
    job = {
        "session": session,
        "created_at": now,
        "updated_at": now,
        "requested_action": action,
        "topic": topic,
        "style": compact(input_data.get("style") or input_data.get("template")),
        "template": compact(input_data.get("template") or input_data.get("style")),
        "aspect_ratio": compact(input_data.get("aspect_ratio") or "9:16"),
        "duration": duration,
        "backend_mode": backend["mode"],
        "backend_url": backend.get("backend_url", ""),
        "image_api_url": backend.get("image_api_url", ""),
        "service_dir": str(service_dir),
        "config_path": str(config_path),
        "expected_output_dir": str(session_dir),
        "checkout": checkout_result,
        "config": config_result,
        "dry_run": dry_run,
        "live_requested": live_requested,
        "secret_env_names": redacted_env_names(),
    }
    job_path.write_text(json.dumps(job, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

    if status_value == "pending_submit":
        submit_result = submit_pixelle_job(helper_path, job_path, session_dir, service_dir, input_data)
        status_value = submit_result["status"]
        job["submit"] = submit_result
        job["updated_at"] = utc_now()
        job_path.write_text(json.dumps(job, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

    status_doc = {
        "session": session,
        "status": status_value,
        "updated_at": utc_now(),
        "checks": checks,
        "warnings": warnings,
        "checkout": checkout_result,
        "config": config_result,
        "submit": submit_result,
        "command_preview": command_preview,
        "note": "TasteCode will submit to local Pixelle only when checkout and config are present; dry_run=true and pixelle_plan remain planning-only.",
    }
    status_path.write_text(json.dumps(status_doc, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    (session_dir / "pixelle.config.example.yaml").write_text(pixelle_config_example(), encoding="utf-8")
    report_path.write_text(make_pixelle_readme(job, helper_path, command_preview), encoding="utf-8")
    paths["tastecode"].mkdir(parents=True, exist_ok=True)
    paths["state"].write_text(json.dumps({**job, "status": status_value, "mode": "pixelle", "video_dir": str(session_dir), "tmp_output_root": str(pixelle_output_root(input_data, paths))}, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    if pixelle_bool(input_data, "strict", False) and any(not item.get("ok") and item.get("required") for item in checks):
        fail("pixelle strict readiness check failed; inspect generated status.json")
    next_steps = [
        f"{helper_path} status",
        f"Review {job_path}",
    ]
    if status_value == "setup_required":
        next_steps.append(f"{helper_path} ensure-checkout")
    elif status_value == "config_required":
        next_steps.append(f"Edit generated config at {config_path}, then rerun /video pixelle topic=\"{topic}\"")
    elif status_value == "submitted":
        next_steps.append(f"Watch Pixelle outputs under {service_dir / 'outputs'}")
    elif status_value == "submit_failed":
        next_steps.append(f"Inspect {submit_result.get('log_path') if submit_result else status_path}")
    else:
        next_steps.append("Configure Pixelle-Video secrets via env/config outside TasteCode prompts")
    ok({
        "action": action,
        "status": status_value,
        "mode": "pixelle",
        "session": session,
        "session_dir": str(session_dir),
        "job_path": str(job_path),
        "status_path": str(status_path),
        "report_path": str(report_path),
        "helper_path": str(helper_path),
        "dry_run": dry_run,
        "live_requested": live_requested,
        "checkout": checkout_result,
        "config": config_result,
        "submit": submit_result,
        "checks": checks,
        "warnings": warnings,
        "command_preview": command_preview,
        "next_steps": next_steps,
    })


def create_session(input_data: dict, action: str) -> None:
    mode = mode_from_action(action, input_data)
    objective = objective_from_input(input_data)
    if not objective:
        objective = "short-form video production task"
    paths = video_paths(input_data)
    session = session_id_for(input_data, objective)
    video_dir = paths["video"] / session
    duration = int(input_data.get("duration") or (45 if mode == "clip" else 30))
    state = {
        "session": session,
        "created_at": utc_now(),
        "updated_at": utc_now(),
        "mode": mode,
        "objective": objective,
        "platform": compact(input_data.get("platform")) or "all",
        "aspect_ratio": compact(input_data.get("aspect_ratio")) or "9:16",
        "duration": duration,
        "workspace": str(paths["workspace"]),
        "planning_dir": str(paths["planning"]),
        "video_dir": str(video_dir),
        "source": source_from_input(input_data),
        "pipeline": pipeline_for_mode(mode),
        "assistant_instructions": [],
        "reference_repo": "https://github.com/mutonby/openshorts",
    }
    state["assistant_instructions"] = assistant_instructions(mode, state)

    created: list[str] = []
    updated: list[str] = []
    write_doc(video_dir / "PLAN.md", make_plan_doc(state), created, updated)
    write_doc(video_dir / "SCRIPT.md", make_script_doc(state), created, updated)
    write_doc(video_dir / "STORYBOARD.md", make_storyboard_doc(state), created, updated)
    write_doc(video_dir / "ASSETS.md", make_assets_doc(state), created, updated)
    write_doc(video_dir / "RENDER_PLAN.md", make_render_doc(state), created, updated)
    write_doc(video_dir / "QA.md", make_qa_doc(state), created, updated)
    write_doc(video_dir / "OPENSHORTS_REFERENCE.md", make_reference_doc(state), created, updated)

    paths["tastecode"].mkdir(parents=True, exist_ok=True)
    paths["state"].write_text(json.dumps(state, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

    ok({
        "action": "plan",
        "status": "ready",
        "mode": mode,
        "session": session,
        "objective": objective,
        "workspace": str(paths["workspace"]),
        "planning_dir": str(paths["planning"]),
        "video_dir": str(video_dir),
        "source": state["source"],
        "pipeline": state["pipeline"],
        "created": created,
        "updated": updated,
        "assistant_instructions": state["assistant_instructions"],
        "recommended_assets": recommended_assets(mode),
        "guide_commands": guide_commands(mode),
        "reference_repo": state["reference_repo"],
    })


def load_state(input_data: dict):
    paths = video_paths(input_data)
    session = compact(input_data.get("session"))
    state_path = paths["state"]
    if session:
        candidate = paths["video"] / safe_slug(session) / "PLAN.md"
        if not candidate.exists():
            return None, paths
        if state_path.exists():
            try:
                state = json.loads(state_path.read_text(encoding="utf-8"))
                if state.get("session") == safe_slug(session):
                    return state, paths
            except json.JSONDecodeError:
                pass
        return {
            "session": safe_slug(session),
            "mode": "unknown",
            "objective": "unknown",
            "video_dir": str(candidate.parent),
            "pipeline": [],
            "assistant_instructions": [],
        }, paths
    if not state_path.exists():
        return None, paths
    try:
        return json.loads(state_path.read_text(encoding="utf-8")), paths
    except json.JSONDecodeError:
        fail(f"invalid video session metadata: {state_path}")


def status(input_data: dict) -> None:
    state, paths = load_state(input_data)
    if state is None:
        ok({
            "action": "status",
            "status": "not_started",
            "workspace": str(paths["workspace"]),
            "planning_dir": str(paths["planning"]),
            "video_dir": str(paths["video"]),
            "guide_commands": ["/video new \"<objective>\"", "/video ugc product_url=<url>", "/video clip <source>"],
        })
        return
    video_dir = Path(str(state.get("video_dir") or ""))
    artifacts = {}
    for name in ["PLAN.md", "SCRIPT.md", "STORYBOARD.md", "ASSETS.md", "RENDER_PLAN.md", "QA.md", "OPENSHORTS_REFERENCE.md"]:
        artifacts[name] = bool(video_dir and (video_dir / name).exists())
    ok({
        "action": "status",
        "status": "ready",
        "session": state.get("session", ""),
        "mode": state.get("mode", ""),
        "objective": state.get("objective", ""),
        "workspace": str(paths["workspace"]),
        "planning_dir": str(paths["planning"]),
        "video_dir": str(video_dir),
        "pipeline": state.get("pipeline", []),
        "artifacts": artifacts,
        "assistant_instructions": state.get("assistant_instructions", []),
        "guide_commands": guide_commands(str(state.get("mode") or "short")),
    })


def resolve_workspace_file(paths: dict, value: str, default: str = "") -> Path:
    raw = compact(value or default)
    if not raw:
        fail("path is required")
    path = Path(raw).expanduser()
    if not path.is_absolute():
        path = paths["workspace"] / path
    return path.resolve()


def parse_bool(value, default: bool = False) -> bool:
    if value is None:
        return default
    if isinstance(value, bool):
        return value
    return str(value).strip().lower() in {"1", "true", "yes", "on"}


def int_value(input_data: dict, key: str, default: int, minimum: int | None = None, maximum: int | None = None) -> int:
    try:
        value = int(input_data.get(key) or default)
    except (TypeError, ValueError):
        fail(f"{key} must be an integer")
    if minimum is not None and value < minimum:
        fail(f"{key} must be >= {minimum}")
    if maximum is not None and value > maximum:
        fail(f"{key} must be <= {maximum}")
    return value


def float_value(input_data: dict, key: str, default: float, minimum: float | None = None, maximum: float | None = None) -> float:
    try:
        value = float(input_data.get(key) or default)
    except (TypeError, ValueError):
        fail(f"{key} must be a number")
    if minimum is not None and value < minimum:
        fail(f"{key} must be >= {minimum}")
    if maximum is not None and value > maximum:
        fail(f"{key} must be <= {maximum}")
    return value


def target_dimensions(input_data: dict) -> tuple[int, int]:
    width = int_value(input_data, "target_width", 1080, 120, 4320)
    height_value = input_data.get("target_height")
    if height_value:
        height = int_value(input_data, "target_height", 1920, 120, 7680)
        return width, height
    aspect = compact(input_data.get("aspect_ratio") or "9:16")
    if ":" in aspect:
        left, right = aspect.split(":", 1)
        try:
            ratio = float(left) / float(right)
        except (TypeError, ValueError, ZeroDivisionError):
            fail("aspect_ratio must look like 9:16")
        height = int(round(width / ratio))
        return width, height
    return width, 1920


def ffmpeg_path() -> str:
    return shutil.which("ffmpeg") or ""


def ffprobe_path() -> str:
    return shutil.which("ffprobe") or ""


def run_command(cmd: list[str]) -> subprocess.CompletedProcess:
    return subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)


_FFMPEG_FILTERS: set[str] | None = None


def ffmpeg_filter_available(name: str) -> bool:
    global _FFMPEG_FILTERS
    if _FFMPEG_FILTERS is None:
        ffmpeg = ffmpeg_path()
        filters: set[str] = set()
        if ffmpeg:
            result = run_command([ffmpeg, "-hide_banner", "-filters"])
            if result.returncode == 0:
                for line in (result.stdout or "").splitlines():
                    parts = line.split()
                    if len(parts) >= 2 and re.match(r"^[A-Za-z0-9_]+$", parts[1]):
                        filters.add(parts[1])
        _FFMPEG_FILTERS = filters
    return name in _FFMPEG_FILTERS


def ffprobe_json(input_path: Path) -> dict:
    probe = ffprobe_path()
    if not probe:
        return {}
    cmd = [
        probe,
        "-v",
        "error",
        "-print_format",
        "json",
        "-show_streams",
        "-show_format",
        str(input_path),
    ]
    result = run_command(cmd)
    if result.returncode != 0:
        return {}
    try:
        return json.loads(result.stdout or "{}")
    except json.JSONDecodeError:
        return {}


def ratio_from_stream(value: str, default: float = 30.0) -> float:
    value = compact(value)
    if "/" in value:
        left, right = value.split("/", 1)
        try:
            denominator = float(right)
            if denominator == 0:
                return default
            return float(left) / denominator
        except ValueError:
            return default
    try:
        return float(value)
    except ValueError:
        return default


def video_metadata(input_path: Path) -> dict:
    data = ffprobe_json(input_path)
    streams = data.get("streams") or []
    video_stream = next((s for s in streams if s.get("codec_type") == "video"), {})
    audio_stream = next((s for s in streams if s.get("codec_type") == "audio"), None)
    format_data = data.get("format") or {}
    duration = 0.0
    try:
        duration = float(video_stream.get("duration") or format_data.get("duration") or 0)
    except (TypeError, ValueError):
        duration = 0.0
    return {
        "width": int(video_stream.get("width") or 0),
        "height": int(video_stream.get("height") or 0),
        "fps": ratio_from_stream(str(video_stream.get("avg_frame_rate") or video_stream.get("r_frame_rate") or ""), 30.0),
        "duration": duration,
        "has_audio": audio_stream is not None,
    }


def default_reframe_output(paths: dict, input_path: Path, target_width: int, target_height: int) -> Path:
    suffix = f"{target_width}x{target_height}.mp4"
    return paths["video"] / "outputs" / f"{safe_slug(input_path.stem)}-{suffix}"


def default_demo_output(paths: dict, input_path: Path, target_width: int, target_height: int) -> Path:
    suffix = f"demo-{target_width}x{target_height}.mp4"
    return paths["video"] / "outputs" / f"{safe_slug(input_path.stem)}-{suffix}"


def srt_timestamp(seconds: float) -> str:
    seconds = max(0.0, float(seconds or 0))
    millis = int(round((seconds - int(seconds)) * 1000))
    total_seconds = int(seconds)
    if millis >= 1000:
        total_seconds += 1
        millis = 0
    hours = total_seconds // 3600
    minutes = (total_seconds % 3600) // 60
    secs = total_seconds % 60
    return f"{hours:02d}:{minutes:02d}:{secs:02d},{millis:03d}"


def split_caption_lines(text: str, max_chars: int = 44) -> list[str]:
    text = compact(text)
    if not text:
        return []
    sentences = [compact(item) for item in re.split(r"(?<=[.!?])\s+", text) if compact(item)]
    lines: list[str] = []
    for sentence in sentences or [text]:
        current: list[str] = []
        for word in sentence.split():
            candidate = " ".join([*current, word])
            if current and len(candidate) > max_chars:
                lines.append(" ".join(current))
                current = [word]
            else:
                current.append(word)
        if current:
            lines.append(" ".join(current))
    return lines or [text[:max_chars]]


def demo_script_from_input(input_data: dict, input_path: Path, metadata: dict) -> str:
    explicit = first_text(
        input_data.get("script"),
        input_data.get("narration"),
        input_data.get("voiceover"),
        input_data.get("subtitle_text"),
        input_data.get("caption_text"),
    )
    if explicit:
        return explicit
    objective = first_text(input_data.get("objective"), input_data.get("prompt"), input_data.get("topic"), input_data.get("args"))
    if not objective:
        objective = safe_slug(input_path.stem).replace("-", " ")
    duration = float(metadata.get("duration") or 0)
    length = f" in about {int(round(duration))} seconds" if duration >= 5 else ""
    return " ".join([
        f"{objective}.",
        f"This mobile demo shows the application workflow{length}.",
        "The active window stays framed for a vertical screen.",
        "Use this output for a product demo, reel, or short.",
    ])


def write_srt_file(path: Path, captions: list[str], duration: float) -> str:
    captions = [compact(item) for item in captions if compact(item)]
    if not captions:
        return ""
    duration = max(float(duration or 0), len(captions) * 1.8)
    step = duration / max(len(captions), 1)
    blocks = []
    for index, caption in enumerate(captions, start=1):
        start = (index - 1) * step
        end = min(duration, start + max(1.4, step * 0.92))
        blocks.append(f"{index}\n{srt_timestamp(start)} --> {srt_timestamp(end)}\n{caption}")
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text("\n\n".join(blocks).rstrip() + "\n", encoding="utf-8")
    return str(path)


def synthesize_demo_audio(script: str, output_dir: Path, voice: str = "") -> dict:
    text = compact(script)
    if not text:
        return {"path": "", "method": "none", "warning": "No narration text was available for audio generation."}
    output_dir.mkdir(parents=True, exist_ok=True)
    limited = text[:900]
    say = shutil.which("say")
    if say:
        output_path = output_dir / "narration.aiff"
        cmd = [say, "-o", str(output_path)]
        if compact(voice):
            cmd.extend(["-v", compact(voice)])
        cmd.append(limited)
        result = run_command(cmd)
        if result.returncode == 0 and output_path.is_file() and output_path.stat().st_size > 0:
            return {"path": str(output_path), "method": "macos_say", "warning": ""}
        return {"path": "", "method": "macos_say", "warning": f"macOS say failed: {compact(result.stderr)[0:400]}"}

    espeak = shutil.which("espeak")
    if espeak:
        output_path = output_dir / "narration.wav"
        cmd = [espeak, "-w", str(output_path), limited]
        result = run_command(cmd)
        if result.returncode == 0 and output_path.is_file() and output_path.stat().st_size > 0:
            return {"path": str(output_path), "method": "espeak", "warning": ""}
        return {"path": "", "method": "espeak", "warning": f"espeak failed: {compact(result.stderr)[0:400]}"}

    return {"path": "", "method": "none", "warning": "No local text-to-speech command found; install macOS say or espeak to generate narration audio."}


def ffmpeg_filter_path(path: Path) -> str:
    escaped = str(path).replace("\\", "\\\\").replace(":", "\\:").replace("'", "\\'")
    return f"'{escaped}'"


def render_demo_final(
    base_video: Path,
    output_path: Path,
    subtitle_path: Path | None,
    narration_path: Path | None,
    burn_subtitles: bool,
    mux_subtitles: bool,
    crf: int,
    preset: str,
    warnings: list[str],
) -> dict:
    output_path.parent.mkdir(parents=True, exist_ok=True)
    ffmpeg = ffmpeg_path()
    has_subtitles = bool(subtitle_path and subtitle_path.is_file())
    has_narration = bool(narration_path and narration_path.is_file())
    if not ffmpeg:
        if base_video.resolve() != output_path.resolve():
            shutil.copy2(str(base_video), str(output_path))
        warnings.append("FFmpeg was unavailable; copied the reframed video without burned subtitles or muxed narration.")
        return {"subtitles_burned": False, "subtitle_track_muxed": False, "audio_generated": has_narration, "audio_muxed": False}

    if not has_subtitles and not has_narration:
        if base_video.resolve() != output_path.resolve():
            shutil.copy2(str(base_video), str(output_path))
        return {"subtitles_burned": False, "subtitle_track_muxed": False, "audio_generated": False, "audio_muxed": False}

    cmd = [ffmpeg, "-y", "-i", str(base_video)]
    narration_index = None
    if has_narration:
        narration_index = 1
        cmd.extend(["-i", str(narration_path)])
    subtitle_filter = ""
    if burn_subtitles and has_subtitles:
        if ffmpeg_filter_available("subtitles"):
            style = "\\,".join([
                "Fontsize=46",
                "Alignment=2",
                "MarginV=150",
                "PrimaryColour=&H00FFFFFF",
                "OutlineColour=&H90000000",
                "BackColour=&H90000000",
                "BorderStyle=3",
                "Outline=1",
                "Shadow=0",
            ])
            subtitle_filter = f"subtitles=filename={ffmpeg_filter_path(subtitle_path)}:force_style='{style}'"
        else:
            warnings.append("FFmpeg subtitles burn filter is unavailable; muxed captions as an MP4 timed-text subtitle track instead.")

    mux_subtitle_track = bool(has_subtitles and mux_subtitles and not subtitle_filter)
    subtitle_index = None
    if mux_subtitle_track:
        subtitle_index = 2 if has_narration else 1
        cmd.extend(["-i", str(subtitle_path)])

    if has_narration:
        video_filter = subtitle_filter + ",format=yuv420p" if subtitle_filter else "format=yuv420p"
        if subtitle_filter:
            cmd.extend([
                "-filter_complex",
                f"[0:v]{video_filter}[v];[{narration_index}:a]apad[a]",
                "-map",
                "[v]",
                "-map",
                "[a]",
                "-c:v",
                "libx264",
                "-preset",
                preset,
                "-crf",
                str(crf),
                "-pix_fmt",
                "yuv420p",
                "-c:a",
                "aac",
            ])
        else:
            cmd.extend([
                "-filter_complex",
                f"[{narration_index}:a]apad[a]",
                "-map",
                "0:v:0",
                "-map",
                "[a]",
                "-c:v",
                "copy",
                "-c:a",
                "aac",
            ])
            if mux_subtitle_track:
                cmd.extend(["-map", f"{subtitle_index}:0", "-c:s", "mov_text", "-metadata:s:s:0", "language=eng"])
        cmd.extend(["-shortest", str(output_path)])
    elif subtitle_filter:
        cmd.extend([
            "-vf",
            subtitle_filter + ",format=yuv420p",
            "-map",
            "0:v:0",
            "-map",
            "0:a?",
            "-c:v",
            "libx264",
            "-preset",
            preset,
            "-crf",
            str(crf),
            "-pix_fmt",
            "yuv420p",
            "-c:a",
            "aac",
            str(output_path),
        ])
    elif mux_subtitle_track:
        cmd.extend([
            "-map",
            "0:v:0",
            "-map",
            "0:a?",
            "-map",
            f"{subtitle_index}:0",
            "-c:v",
            "copy",
            "-c:a",
            "aac",
            "-c:s",
            "mov_text",
            "-metadata:s:s:0",
            "language=eng",
            str(output_path),
        ])
    else:
        if base_video.resolve() != output_path.resolve():
            shutil.copy2(str(base_video), str(output_path))
        if has_subtitles and not mux_subtitles:
            warnings.append("Generated subtitles as a sidecar SRT file but did not burn or mux them because mux_subtitles=false.")
        return {"subtitles_burned": False, "subtitle_track_muxed": False, "audio_generated": has_narration, "audio_muxed": False}

    result = run_command(cmd)
    if result.returncode != 0:
        if base_video.resolve() != output_path.resolve():
            shutil.copy2(str(base_video), str(output_path))
        warnings.append(f"FFmpeg demo composition failed; copied reframed video instead: {compact(result.stderr)[0:800]}")
        return {"subtitles_burned": False, "subtitle_track_muxed": False, "audio_generated": has_narration, "audio_muxed": False}
    return {
        "subtitles_burned": bool(subtitle_filter),
        "subtitle_track_muxed": mux_subtitle_track,
        "audio_generated": has_narration,
        "audio_muxed": has_narration,
    }


def write_demo_report(paths: dict, result: dict) -> str:
    report_dir = paths["video"] / "demos" / safe_slug(Path(result["output_path"]).stem)
    report = report_dir / "DEMO.md"
    warnings = result.get("warnings") or []
    warnings_text = markdown_list(warnings) if warnings else "- none"
    tracking = result.get("tracking") or {}
    tracking_text = "\n".join(f"- {key}: {value}" for key, value in tracking.items()) or "- none"
    zoom = result.get("zoom") or {}
    zoom_text = "\n".join(f"- {key}: {value}" for key, value in zoom.items()) or "- none"
    content = f"""# Mobile Demo Video

Input: `{result['input_path']}`
Output: `{result['output_path']}`
Target: {result['target_width']}x{result['target_height']}
Method: {result.get('method', '')}
Status: {result.get('status', 'complete')}

## Demo Structure

- Stage 1: Smart reframe keeps the active app/window visible in a 9:16 viewport.
- Stage 2: Captions are generated as readable, timed phrases without blocking the app UI.
- Stage 3: Optional local narration is generated and muxed without interrupting the original workflow.
- Stage 4: Final MP4 plus sidecar assets are written to stable planning paths.

## Generated Assets

- Final video: `{result.get('output_path', '')}`
- Subtitle SRT: `{result.get('subtitle_path', '') or 'not generated'}`
- Subtitles burned: {result.get('subtitles_burned', False)}
- Subtitle track muxed: {result.get('subtitle_track_muxed', False)}
- Narration audio: `{result.get('narration_path', '') or 'not generated'}`
- Audio method: {result.get('audio_method', 'none')}
- Audio muxed: {result.get('audio_muxed', False)}

## Narration Script

{result.get('script', '').strip()}

## Smooth Reframe Settings

- Focus mode: {result.get('focus_mode', 'window')}
- Zoom mode: {result.get('zoom_mode', 'auto')}
- Fit mode: {result.get('fit_mode', 'auto')}
- Frames processed: {result.get('frames_processed', 0)}
- Detections: {result.get('detections', 0)}
- Sampled frames: {result.get('sampled_frames', 0)}

### Focus Tracking

{tracking_text}

### Smart Zoom

{zoom_text}

## Warnings

{warnings_text}

## Quality Checks

- [ ] Output plays correctly on a 9:16 mobile viewport.
- [ ] Active application window remains visible during key interactions.
- [ ] Pan and zoom transitions ease smoothly without pulsing on small detector changes.
- [ ] Caption text stays inside the lower safe zone and remains readable.
- [ ] Narration is present and synchronized with the video duration when requested.
- [ ] The final video is suitable for demo, reel, or short-form publishing.
"""
    report.parent.mkdir(parents=True, exist_ok=True)
    report.write_text(content.rstrip() + "\n", encoding="utf-8")
    return str(report)


def write_reframe_report(paths: dict, result: dict) -> str:
    report_dir = paths["video"] / "reframes" / safe_slug(Path(result["output_path"]).stem)
    report = report_dir / "REFRAME.md"
    warnings = result.get("warnings") or []
    warnings_text = markdown_list(warnings) if warnings else "- none"
    tracking = result.get("tracking") or {}
    tracking_text = "\n".join(f"- {key}: {value}" for key, value in tracking.items()) or "- none"
    zoom = result.get("zoom") or {}
    zoom_text = "\n".join(f"- {key}: {value}" for key, value in zoom.items()) or "- none"
    content = f"""# Smart 9:16 Reframe

Input: `{result['input_path']}`
Output: `{result['output_path']}`
Method: {result['method']}
Focus mode: {result.get('focus_mode', 'auto')}
Zoom mode: {result.get('zoom_mode', 'auto')}
Fit mode: {result.get('fit_mode', 'auto')}
Target: {result['target_width']}x{result['target_height']}
Frames: {result.get('frames_processed', 0)}
Detections: {result.get('detections', 0)}
Sampled frames: {result.get('sampled_frames', 0)}

## Source

- Width: {result.get('source_width', 0)}
- Height: {result.get('source_height', 0)}
- FPS: {result.get('fps', 0)}
- Duration: {result.get('duration', 0)}
- Audio copied: {result.get('audio_copied', False)}

## Focus Tracking

{tracking_text}

## Smart Zoom

{zoom_text}

## Warnings

{warnings_text}

## Quality Checks

- [ ] Mouse/cursor, keyboard typing, or primary screen action remains inside the vertical crop for desktop recordings.
- [ ] Subject or active window remains inside the vertical frame after pan and zoom.
- [ ] Zoom changes are smooth and do not pulse during minor movement.
- [ ] Output aspect ratio is correct.
- [ ] Captions and overlays stay inside safe zones.
- [ ] Audio is present and synchronized when the input has audio.
"""
    report.parent.mkdir(parents=True, exist_ok=True)
    report.write_text(content.rstrip() + "\n", encoding="utf-8")
    return str(report)


def ffmpeg_background_reframe(input_path: Path, output_path: Path, target_width: int, target_height: int, crf: int, preset: str) -> dict:
    ffmpeg = ffmpeg_path()
    if not ffmpeg:
        fail("smart reframe requires ffmpeg for fallback rendering; install ffmpeg or provide OpenCV plus ffmpeg for audio muxing")
    output_path.parent.mkdir(parents=True, exist_ok=True)
    filter_graph = (
        f"[0:v]split=2[bgsrc][fgsrc];"
        f"[bgsrc]scale={target_width}:{target_height}:force_original_aspect_ratio=increase,"
        f"crop={target_width}:{target_height},boxblur=24:1[bg];"
        f"[fgsrc]scale={target_width}:{target_height}:force_original_aspect_ratio=decrease[fg];"
        f"[bg][fg]overlay=(W-w)/2:(H-h)/2,setsar=1[v]"
    )
    cmd = [
        ffmpeg,
        "-y",
        "-i",
        str(input_path),
        "-filter_complex",
        filter_graph,
        "-map",
        "[v]",
        "-map",
        "0:a?",
        "-c:v",
        "libx264",
        "-preset",
        preset,
        "-crf",
        str(crf),
        "-pix_fmt",
        "yuv420p",
        "-c:a",
        "aac",
        "-shortest",
        str(output_path),
    ]
    result = run_command(cmd)
    if result.returncode != 0:
        fail(f"ffmpeg reframe failed: {compact(result.stderr)[0:800]}")
    return {"method": "ffmpeg_background_fill", "command": " ".join(cmd), "frames_processed": 0, "detections": 0, "sampled_frames": 0, "audio_copied": True}


def detect_subject_box(cv2, gray, frame_width: int, frame_height: int, face_cascade, hog=None):
    candidates = []
    if face_cascade is not None and not face_cascade.empty():
        faces = face_cascade.detectMultiScale(gray, scaleFactor=1.1, minNeighbors=5, minSize=(32, 32))
        for x, y, w, h in faces:
            candidates.append((int(x), int(y), int(w), int(h), 2.0))
    if not candidates and hog is not None:
        rects, weights = hog.detectMultiScale(gray, winStride=(8, 8), padding=(8, 8), scale=1.05)
        for (x, y, w, h), weight in zip(rects, weights):
            candidates.append((int(x), int(y), int(w), int(h), float(weight)))
    if not candidates:
        return None
    center_x = frame_width / 2
    center_y = frame_height / 2
    def score(box):
        x, y, w, h, confidence = box
        box_center_x = x + w / 2
        box_center_y = y + h / 2
        distance = abs(box_center_x - center_x) / max(frame_width, 1) + abs(box_center_y - center_y) / max(frame_height, 1)
        return (w * h * confidence) / (1.0 + distance)
    return max(candidates, key=score)


def detect_cursor_box(cv2, gray, frame_width: int, frame_height: int):
    """Heuristic cursor detector for macOS/desktop screen recordings.

    We look for small, high-contrast components that resemble a mouse pointer or
    insertion caret. This intentionally avoids OS APIs so recorded videos work
    the same on macOS, Linux, and CI.
    """
    try:
        blurred = cv2.GaussianBlur(gray, (3, 3), 0)
        edges = cv2.Canny(blurred, 80, 180)
        contours, _ = cv2.findContours(edges, cv2.RETR_EXTERNAL, cv2.CHAIN_APPROX_SIMPLE)
    except Exception:
        return None
    candidates = []
    min_area = max(8, int(frame_width * frame_height * 0.000015))
    max_area = max(200, int(frame_width * frame_height * 0.006))
    for contour in contours:
        x, y, w, h = cv2.boundingRect(contour)
        area = w * h
        if area < min_area or area > max_area:
            continue
        if w < 3 or h < 8 or w > frame_width * 0.16 or h > frame_height * 0.16:
            continue
        aspect = w / max(h, 1)
        if aspect < 0.08 or aspect > 3.2:
            continue
        pad = max(2, int(max(w, h) * 0.35))
        x0 = max(0, x - pad)
        y0 = max(0, y - pad)
        x1 = min(frame_width, x + w + pad)
        y1 = min(frame_height, y + h + pad)
        patch = gray[y0:y1, x0:x1]
        if patch.size == 0:
            continue
        contrast = float(patch.max()) - float(patch.min())
        if contrast < 80:
            continue
        extent = cv2.contourArea(contour) / max(area, 1)
        # Cursor/caret shapes are usually sparse high-contrast geometry. Prefer
        # larger contrast and avoid huge filled rectangles such as windows.
        score = contrast * (1.0 + min(area, max_area) / max(max_area, 1)) * (1.4 - min(extent, 1.0))
        candidates.append((x, y, w, h, score))
    if not candidates:
        return None
    return max(candidates, key=lambda item: item[4])


def detect_motion_box(cv2, gray, previous_gray, frame_width: int, frame_height: int):
    """Detect the active screen region for keyboard typing, menus, and UI motion."""
    if previous_gray is None:
        return None
    try:
        delta = cv2.absdiff(gray, previous_gray)
        _, thresh = cv2.threshold(delta, 24, 255, cv2.THRESH_BINARY)
        kernel = cv2.getStructuringElement(cv2.MORPH_RECT, (7, 7))
        thresh = cv2.morphologyEx(thresh, cv2.MORPH_CLOSE, kernel, iterations=2)
        contours, _ = cv2.findContours(thresh, cv2.RETR_EXTERNAL, cv2.CHAIN_APPROX_SIMPLE)
    except Exception:
        return None
    boxes = []
    min_area = max(24, int(frame_width * frame_height * 0.00008))
    for contour in contours:
        x, y, w, h = cv2.boundingRect(contour)
        area = w * h
        if area < min_area:
            continue
        if w > frame_width * 0.95 and h > frame_height * 0.95:
            continue
        boxes.append((x, y, w, h, area))
    if not boxes:
        return None
    # Merge nearby motion so typing text, popovers, or dragged windows become a
    # single action target rather than a noisy set of tiny boxes.
    x0 = min(box[0] for box in boxes)
    y0 = min(box[1] for box in boxes)
    x1 = max(box[0] + box[2] for box in boxes)
    y1 = max(box[1] + box[3] for box in boxes)
    score = sum(box[4] for box in boxes)
    return (x0, y0, x1 - x0, y1 - y0, float(score))


def detect_window_box(cv2, gray, frame_width: int, frame_height: int):
    """Find a likely active app/browser/window region in a desktop recording."""
    try:
        blurred = cv2.GaussianBlur(gray, (5, 5), 0)
        edges = cv2.Canny(blurred, 60, 160)
        kernel = cv2.getStructuringElement(cv2.MORPH_RECT, (9, 9))
        closed = cv2.morphologyEx(edges, cv2.MORPH_CLOSE, kernel, iterations=2)
        contours, _ = cv2.findContours(closed, cv2.RETR_EXTERNAL, cv2.CHAIN_APPROX_SIMPLE)
    except Exception:
        return None
    frame_area = max(1, frame_width * frame_height)
    candidates = []
    for contour in contours:
        x, y, w, h = cv2.boundingRect(contour)
        area = w * h
        if area < frame_area * 0.045 or area > frame_area * 0.94:
            continue
        if w < frame_width * 0.20 or h < frame_height * 0.16:
            continue
        if w > frame_width * 0.98 and h > frame_height * 0.98:
            continue
        contour_area = cv2.contourArea(contour)
        rectangularity = contour_area / max(area, 1)
        if rectangularity < 0.18:
            continue
        center_x = x + w / 2
        center_y = y + h / 2
        center_bias = 1.0 - min(
            0.75,
            abs(center_x - frame_width / 2) / max(frame_width, 1)
            + abs(center_y - frame_height / 2) / max(frame_height, 1),
        )
        score = area * (0.7 + rectangularity) * max(center_bias, 0.25)
        candidates.append((x, y, w, h, float(score)))
    if not candidates:
        return None
    return max(candidates, key=lambda item: item[4])


def clamp_float(value: float, minimum: float, maximum: float) -> float:
    return max(minimum, min(maximum, value))


def box_center(box: tuple[float, float, float, float, float]) -> tuple[float, float]:
    x, y, w, h, _ = box
    return x + w / 2, y + h / 2


def scale_box(box: tuple[float, float, float, float, float], scale: float) -> tuple[float, float, float, float, float]:
    x, y, w, h, score = box
    return x * scale, y * scale, w * scale, h * scale, score


def expand_box(box: tuple[float, float, float, float, float], padding: float, frame_width: int, frame_height: int) -> tuple[float, float, float, float, float]:
    x, y, w, h, score = box
    pad_x = w * padding
    pad_y = h * padding
    x0 = clamp_float(x - pad_x, 0, frame_width)
    y0 = clamp_float(y - pad_y, 0, frame_height)
    x1 = clamp_float(x + w + pad_x, 0, frame_width)
    y1 = clamp_float(y + h + pad_y, 0, frame_height)
    return x0, y0, max(1.0, x1 - x0), max(1.0, y1 - y0), score


def combined_focus_box(boxes: list[tuple[tuple[int, int, int, int, float], float, str]]) -> tuple[float, float, float, float, float] | None:
    if not boxes:
        return None
    max_weight = max(max(item[1], 0.001) for item in boxes)
    selected = [item for item in boxes if item[1] >= max_weight * 0.50]
    x0 = min(item[0][0] for item in selected)
    y0 = min(item[0][1] for item in selected)
    x1 = max(item[0][0] + item[0][2] for item in selected)
    y1 = max(item[0][1] + item[0][3] for item in selected)
    score = sum(item[0][4] * max(item[1], 0.001) for item in selected)
    return float(x0), float(y0), float(x1 - x0), float(y1 - y0), float(score)


def focus_kinds(boxes: list[tuple[tuple[int, int, int, int, float], float, str]]) -> set[str]:
    return {item[2] for item in boxes}


def weighted_focus_center(boxes: list[tuple[tuple[int, int, int, int, float], float, str]]) -> tuple[float, float] | None:
    if not boxes:
        return None
    total = sum(max(item[1], 0.001) for item in boxes)
    center_x = 0.0
    center_y = 0.0
    for item in boxes:
        box, weight = item[0], item[1]
        x, y, w, h, _ = box
        center_x += (x + w / 2) * weight
        center_y += (y + h / 2) * weight
    return center_x / total, center_y / total


def max_crop_size(frame_width: int, frame_height: int, target_ratio: float) -> tuple[float, float]:
    source_ratio = frame_width / max(frame_height, 1)
    if source_ratio > target_ratio:
        crop_h = frame_height
        crop_w = max(1, int(round(crop_h * target_ratio)))
        return float(crop_w), float(crop_h)
    crop_w = float(frame_width)
    crop_h = max(1.0, round(crop_w / target_ratio))
    return crop_w, float(crop_h)


def crop_size_for_focus(
    frame_width: int,
    frame_height: int,
    target_ratio: float,
    focus_box: tuple[float, float, float, float, float] | None,
    subject_padding: float,
    min_zoom: float,
    max_zoom: float,
) -> tuple[float, float, float, bool]:
    base_w, base_h = max_crop_size(frame_width, frame_height, target_ratio)
    min_zoom = clamp_float(min_zoom, 1.0, max_zoom)
    large_w = base_w / min_zoom
    large_h = base_h / min_zoom
    small_w = base_w / max(max_zoom, min_zoom)
    small_h = base_h / max(max_zoom, min_zoom)
    if focus_box is None:
        return large_w, large_h, base_w / max(large_w, 1.0), False
    padded = expand_box(focus_box, subject_padding, frame_width, frame_height)
    _, _, padded_w, padded_h, _ = padded
    if padded_w / max(padded_h, 1.0) > target_ratio:
        desired_w = padded_w
        desired_h = desired_w / target_ratio
    else:
        desired_h = padded_h
        desired_w = desired_h * target_ratio
    oversized = desired_w > large_w or desired_h > large_h
    crop_w = clamp_float(desired_w, small_w, large_w)
    crop_h = crop_w / target_ratio
    if crop_h > large_h:
        crop_h = large_h
        crop_w = crop_h * target_ratio
    if crop_h < small_h:
        crop_h = small_h
        crop_w = crop_h * target_ratio
    zoom = base_w / max(crop_w, 1.0)
    return crop_w, crop_h, zoom, oversized


def crop_box_for_center(frame_width: int, frame_height: int, target_ratio: float, center_x: float, center_y: float) -> tuple[int, int, int, int]:
    crop_w, crop_h = max_crop_size(frame_width, frame_height, target_ratio)
    return crop_box_for_center_and_size(frame_width, frame_height, center_x, center_y, crop_w, crop_h)


def crop_box_for_center_and_size(frame_width: int, frame_height: int, center_x: float, center_y: float, crop_w: float, crop_h: float) -> tuple[int, int, int, int]:
    crop_w = int(round(clamp_float(crop_w, 1, frame_width)))
    crop_h = int(round(clamp_float(crop_h, 1, frame_height)))
    x1 = int(round(center_x - crop_w / 2))
    y1 = int(round(center_y - crop_h / 2))
    x1 = max(0, min(frame_width - crop_w, x1))
    y1 = max(0, min(frame_height - crop_h, y1))
    return x1, y1, crop_w, crop_h


def should_contain_focus(fit_mode: str, oversized: bool, kinds: set[str]) -> bool:
    if fit_mode in {"off", "crop"}:
        return False
    if fit_mode in {"contain", "fit"}:
        return oversized
    return oversized and bool(kinds & {"window", "motion", "subject"})


def render_reframed_frame(cv2, frame, x1: int, y1: int, crop_w: int, crop_h: int, target_width: int, target_height: int, contain_box=None):
    crop = frame[y1:y1 + crop_h, x1:x1 + crop_w]
    output_frame = cv2.resize(crop, (target_width, target_height), interpolation=cv2.INTER_AREA)
    if contain_box is None:
        return output_frame

    fx, fy, fw, fh, _ = contain_box
    sx0 = int(round(clamp_float(fx, 0, frame.shape[1] - 1)))
    sy0 = int(round(clamp_float(fy, 0, frame.shape[0] - 1)))
    sx1 = int(round(clamp_float(fx + fw, sx0 + 1, frame.shape[1])))
    sy1 = int(round(clamp_float(fy + fh, sy0 + 1, frame.shape[0])))
    focus_crop = frame[sy0:sy1, sx0:sx1]
    if focus_crop.size == 0:
        return output_frame

    bg = cv2.GaussianBlur(output_frame, (0, 0), 18)
    bg = cv2.addWeighted(bg, 0.72, output_frame, 0.28, 0)
    max_overlay_w = max(1, int(target_width * 0.94))
    max_overlay_h = max(1, int(target_height * 0.90))
    scale = min(max_overlay_w / max(focus_crop.shape[1], 1), max_overlay_h / max(focus_crop.shape[0], 1))
    overlay_w = max(1, int(round(focus_crop.shape[1] * scale)))
    overlay_h = max(1, int(round(focus_crop.shape[0] * scale)))
    overlay = cv2.resize(focus_crop, (overlay_w, overlay_h), interpolation=cv2.INTER_AREA)
    ox = (target_width - overlay_w) // 2
    oy = (target_height - overlay_h) // 2
    bg[oy:oy + overlay_h, ox:ox + overlay_w] = overlay
    return bg


def mux_audio(input_path: Path, video_only_path: Path, output_path: Path, crf: int, preset: str) -> bool:
    ffmpeg = ffmpeg_path()
    if not ffmpeg:
        shutil.move(str(video_only_path), str(output_path))
        return False
    cmd = [
        ffmpeg,
        "-y",
        "-i",
        str(video_only_path),
        "-i",
        str(input_path),
        "-map",
        "0:v:0",
        "-map",
        "1:a?",
        "-c:v",
        "libx264",
        "-preset",
        preset,
        "-crf",
        str(crf),
        "-pix_fmt",
        "yuv420p",
        "-c:a",
        "aac",
        "-shortest",
        str(output_path),
    ]
    result = run_command(cmd)
    if result.returncode != 0:
        shutil.move(str(video_only_path), str(output_path))
        return False
    try:
        video_only_path.unlink(missing_ok=True)
    except OSError:
        pass
    return True


def opencv_smart_reframe(input_path: Path, output_path: Path, target_width: int, target_height: int, input_data: dict) -> dict:
    try:
        import cv2
    except ImportError:
        fail("OpenCV is not installed; install opencv-python for action-aware smart reframing or use strategy=background with ffmpeg")

    cap = cv2.VideoCapture(str(input_path))
    if not cap.isOpened():
        fail(f"could not open video: {input_path}")
    source_width = int(cap.get(cv2.CAP_PROP_FRAME_WIDTH) or 0)
    source_height = int(cap.get(cv2.CAP_PROP_FRAME_HEIGHT) or 0)
    fps = float(cap.get(cv2.CAP_PROP_FPS) or 30.0)
    frame_count = int(cap.get(cv2.CAP_PROP_FRAME_COUNT) or 0)
    if source_width <= 0 or source_height <= 0:
        fail("could not read source video dimensions")

    sample_interval = int_value(input_data, "sample_interval", 3, 1, 120)
    smoothing = float_value(input_data, "smoothing", 0.16, 0.01, 1.0)
    zoom_smoothing = float_value(input_data, "zoom_smoothing", max(0.06, smoothing * 0.65), 0.01, 1.0)
    dead_zone = float_value(input_data, "dead_zone", 0.08, 0.0, 0.5)
    zoom_dead_zone = float_value(input_data, "zoom_dead_zone", 0.07, 0.0, 0.5)
    subject_padding = float_value(input_data, "subject_padding", 0.22, 0.0, 2.0)
    min_zoom = float_value(input_data, "min_zoom", 1.0, 1.0, 8.0)
    max_zoom = float_value(input_data, "max_zoom", 2.4, 1.0, 8.0)
    if max_zoom < min_zoom:
        fail("max_zoom must be >= min_zoom")
    zoom_mode = compact(input_data.get("zoom_mode") or "auto").lower()
    if zoom_mode in {"none", "disabled"}:
        zoom_mode = "off"
    if zoom_mode not in {"auto", "fit", "off"}:
        fail("zoom_mode must be one of: auto, fit, off")
    fit_mode_raw = input_data.get("fit_mode")
    if fit_mode_raw is None and input_data.get("window_fit") is not None:
        fit_mode = "contain" if parse_bool(input_data.get("window_fit"), True) else "crop"
    else:
        fit_mode = compact(fit_mode_raw or "auto").lower()
    if fit_mode not in {"auto", "contain", "fit", "crop", "off"}:
        fail("fit_mode must be one of: auto, contain, fit, crop, off")
    detect_people = parse_bool(input_data.get("detect_people"), False)
    focus_mode = compact(input_data.get("focus_mode") or "auto").lower()
    if focus_mode not in {"auto", "subject", "action", "cursor", "motion", "window"}:
        fail("focus_mode must be one of: auto, subject, action, cursor, motion, window")
    crf = int_value(input_data, "crf", 20, 0, 51)
    preset = compact(input_data.get("preset") or "veryfast")

    face_cascade = None
    cascade_path = getattr(cv2.data, "haarcascades", "") + "haarcascade_frontalface_default.xml"
    if cascade_path and Path(cascade_path).exists():
        face_cascade = cv2.CascadeClassifier(cascade_path)
    hog = None
    if detect_people:
        hog = cv2.HOGDescriptor()
        hog.setSVMDetector(cv2.HOGDescriptor_getDefaultPeopleDetector())

    output_path.parent.mkdir(parents=True, exist_ok=True)
    temp_dir = Path(tempfile.mkdtemp(prefix="tastecode-video-reframe-"))
    temp_video = temp_dir / "video-only.mp4"
    writer = cv2.VideoWriter(str(temp_video), cv2.VideoWriter_fourcc(*"mp4v"), fps, (target_width, target_height))
    if not writer.isOpened():
        cap.release()
        fail("could not create output video writer")

    target_ratio = target_width / target_height
    base_crop_w, base_crop_h = max_crop_size(source_width, source_height, target_ratio)
    current_x = target_x = source_width / 2
    current_y = target_y = source_height / 2
    current_crop_w = target_crop_w = base_crop_w / min_zoom
    current_crop_h = target_crop_h = base_crop_h / min_zoom
    current_contain_box = None
    target_contain = False
    target_focus_box = None
    detections = 0
    sampled_frames = 0
    processed = 0
    subject_hits = 0
    cursor_hits = 0
    motion_hits = 0
    window_hits = 0
    zoom_min = None
    zoom_max = 0.0
    zoom_total = 0.0
    zoom_samples = 0
    contain_frames = 0
    oversized_focus_samples = 0
    last_focus = "center"
    previous_gray = None

    while True:
        ok_frame, frame = cap.read()
        if not ok_frame:
            break
        if processed % sample_interval == 0:
            sampled_frames += 1
            scale = min(1.0, 720.0 / max(source_width, source_height))
            if scale < 1.0:
                resized = cv2.resize(frame, (int(source_width * scale), int(source_height * scale)))
            else:
                resized = frame
            gray = cv2.cvtColor(resized, cv2.COLOR_BGR2GRAY)
            focus_boxes = []

            if focus_mode in {"auto", "subject"}:
                subject_box = detect_subject_box(cv2, gray, resized.shape[1], resized.shape[0], face_cascade, hog)
                if subject_box is not None:
                    focus_boxes.append((subject_box, 3.0, "subject"))
                    subject_hits += 1
                    last_focus = "subject"

            if focus_mode in {"auto", "action", "cursor"}:
                cursor_box = detect_cursor_box(cv2, gray, resized.shape[1], resized.shape[0])
                if cursor_box is not None:
                    # Cursor is often the best proxy for a macOS screen recording's action.
                    focus_boxes.append((cursor_box, 3.5 if focus_mode in {"cursor", "action"} else 2.4, "cursor"))
                    cursor_hits += 1
                    last_focus = "cursor"

            if focus_mode in {"auto", "action", "window"}:
                window_box = detect_window_box(cv2, gray, resized.shape[1], resized.shape[0])
                if window_box is not None:
                    focus_boxes.append((window_box, 3.2 if focus_mode == "window" else 2.1, "window"))
                    window_hits += 1
                    if last_focus not in {"cursor", "subject"} or focus_mode in {"window", "action"}:
                        last_focus = "window"

            if focus_mode in {"auto", "action", "motion"}:
                motion_box = detect_motion_box(cv2, gray, previous_gray, resized.shape[1], resized.shape[0])
                if motion_box is not None:
                    focus_boxes.append((motion_box, 2.6 if focus_mode in {"motion", "action"} else 1.5, "motion"))
                    motion_hits += 1
                    if last_focus not in {"cursor", "subject"} or focus_mode in {"motion", "action"}:
                        last_focus = "motion"

            focus_center = weighted_focus_center(focus_boxes)
            combined_box = combined_focus_box(focus_boxes)
            kinds = focus_kinds(focus_boxes)
            if focus_center is not None:
                inv = 1.0 / scale
                target_x = focus_center[0] * inv
                target_y = focus_center[1] * inv
                target_focus_box = scale_box(combined_box, inv) if combined_box is not None else None
                if zoom_mode == "off":
                    target_crop_w, target_crop_h = base_crop_w / min_zoom, base_crop_h / min_zoom
                    target_zoom = base_crop_w / max(target_crop_w, 1.0)
                    oversized = False
                else:
                    target_crop_w, target_crop_h, target_zoom, oversized = crop_size_for_focus(
                        source_width,
                        source_height,
                        target_ratio,
                        target_focus_box,
                        subject_padding,
                        min_zoom,
                        max_zoom,
                    )
                if oversized:
                    oversized_focus_samples += 1
                target_contain = should_contain_focus(fit_mode, oversized, kinds)
                if target_contain and target_focus_box is not None:
                    current_contain_box = expand_box(target_focus_box, subject_padding, source_width, source_height)
                else:
                    current_contain_box = None
                detections += 1
            else:
                target_focus_box = None
                target_contain = False
                current_contain_box = None
                target_crop_w, target_crop_h = base_crop_w / min_zoom, base_crop_h / min_zoom
                target_zoom = base_crop_w / max(target_crop_w, 1.0)
            previous_gray = gray

        zoom_delta_w = abs(target_crop_w - current_crop_w) / max(current_crop_w, 1.0)
        zoom_delta_h = abs(target_crop_h - current_crop_h) / max(current_crop_h, 1.0)
        pan_delta = max(abs(target_x - current_x) / max(base_crop_w, 1.0), abs(target_y - current_y) / max(base_crop_h, 1.0))
        adaptive_smoothing = smoothing
        adaptive_zoom_smoothing = zoom_smoothing
        # Tiny target changes are usually detector noise, so glide very slowly;
        # larger subject jumps still ease in instead of snapping.
        if max(zoom_delta_w, zoom_delta_h) < zoom_dead_zone * 1.4 and pan_delta < dead_zone * 0.75:
            adaptive_smoothing = max(0.01, smoothing * 0.55)
            adaptive_zoom_smoothing = max(0.01, zoom_smoothing * 0.55)
        elif max(zoom_delta_w, zoom_delta_h) > 0.26 or pan_delta > 0.22:
            adaptive_smoothing = min(0.30, smoothing * 1.55)
            adaptive_zoom_smoothing = min(0.22, zoom_smoothing * 1.35)

        if zoom_delta_w > zoom_dead_zone:
            current_crop_w += (target_crop_w - current_crop_w) * adaptive_zoom_smoothing
            current_crop_h = current_crop_w / target_ratio
        if zoom_delta_h > zoom_dead_zone:
            current_crop_h += (target_crop_h - current_crop_h) * adaptive_zoom_smoothing
            current_crop_w = current_crop_h * target_ratio

        x1, y1, crop_w, crop_h = crop_box_for_center_and_size(source_width, source_height, current_x, current_y, current_crop_w, current_crop_h)
        if abs(target_x - current_x) > crop_w * dead_zone:
            current_x += (target_x - current_x) * adaptive_smoothing
        if abs(target_y - current_y) > crop_h * dead_zone:
            current_y += (target_y - current_y) * adaptive_smoothing
        x1, y1, crop_w, crop_h = crop_box_for_center_and_size(source_width, source_height, current_x, current_y, current_crop_w, current_crop_h)
        contain_box = current_contain_box if target_contain else None
        if contain_box is not None:
            contain_frames += 1
        output_frame = render_reframed_frame(cv2, frame, x1, y1, crop_w, crop_h, target_width, target_height, contain_box)
        writer.write(output_frame)
        zoom_value = base_crop_w / max(crop_w, 1)
        zoom_min = zoom_value if zoom_min is None else min(zoom_min, zoom_value)
        zoom_max = max(zoom_max, zoom_value)
        zoom_total += zoom_value
        zoom_samples += 1
        processed += 1

    writer.release()
    cap.release()
    audio_copied = mux_audio(input_path, temp_video, output_path, crf, preset)
    shutil.rmtree(temp_dir, ignore_errors=True)
    warnings = []
    if detections == 0:
        warnings.append("No face/person, cursor, typing, or motion action detections found; crop followed the center frame.")
    elif subject_hits == 0 and cursor_hits == 0 and motion_hits > 0:
        warnings.append("Focused on motion/keyboard UI changes because no face/person or cursor candidate was found.")
    if contain_frames > 0:
        warnings.append("Used contain fit on oversized focus regions so the active subject/window could remain visible inside the vertical frame.")
    if not audio_copied:
        warnings.append("FFmpeg was unavailable or muxing failed; output may not include source audio.")
    return {
        "method": "opencv_action_aware_tracking_zoom_fit",
        "focus_mode": focus_mode,
        "zoom_mode": zoom_mode,
        "fit_mode": fit_mode,
        "frames_processed": processed,
        "detections": detections,
        "sampled_frames": sampled_frames,
        "audio_copied": audio_copied,
        "warnings": warnings,
        "source_width": source_width,
        "source_height": source_height,
        "fps": round(fps, 3),
        "frame_count": frame_count,
        "tracking": {
            "subject_hits": subject_hits,
            "cursor_hits": cursor_hits,
            "window_hits": window_hits,
            "motion_or_keyboard_hits": motion_hits,
            "last_focus": last_focus,
            "sample_interval": sample_interval,
            "smoothing": smoothing,
            "dead_zone": dead_zone,
        },
        "zoom": {
            "min_zoom": round(float(zoom_min or 1.0), 3),
            "max_zoom": round(float(zoom_max or 1.0), 3),
            "avg_zoom": round(float(zoom_total / max(zoom_samples, 1)), 3),
            "configured_min_zoom": min_zoom,
            "configured_max_zoom": max_zoom,
            "subject_padding": subject_padding,
            "zoom_smoothing": zoom_smoothing,
            "zoom_dead_zone": zoom_dead_zone,
            "oversized_focus_samples": oversized_focus_samples,
            "contain_fit_frames": contain_frames,
        },
    }


def run_reframe(input_data: dict, write_report: bool = True) -> dict:
    paths = video_paths(input_data)
    source = source_from_input(input_data)
    if source.get("source_url") and not source.get("input_path"):
        fail("reframe needs a local input_path; download or ingest the video before reframing")
    input_path = resolve_workspace_file(paths, input_data.get("input_path") or source.get("input_path") or input_data.get("url") or "")
    if not input_path.is_file():
        fail(f"input video not found: {input_path}")
    target_width, target_height = target_dimensions(input_data)
    output_raw = compact(input_data.get("output_path") or input_data.get("output") or "")
    output_path = resolve_workspace_file(paths, output_raw, str(default_reframe_output(paths, input_path, target_width, target_height)))
    strategy = compact(input_data.get("strategy") or "smart").lower()
    crf = int_value(input_data, "crf", 20, 0, 51)
    preset = compact(input_data.get("preset") or "veryfast")
    metadata = video_metadata(input_path)

    if strategy in {"background", "fallback", "blur", "letterbox"}:
        result = ffmpeg_background_reframe(input_path, output_path, target_width, target_height, crf, preset)
    else:
        try:
            result = opencv_smart_reframe(input_path, output_path, target_width, target_height, input_data)
        except SystemExit:
            raise
        except Exception as exc:
            if strategy in {"smart", "auto"} and ffmpeg_path():
                result = ffmpeg_background_reframe(input_path, output_path, target_width, target_height, crf, preset)
                result["warnings"] = [f"OpenCV smart tracking failed; used background fallback: {exc}"]
            else:
                fail(f"smart reframe failed: {exc}")

    focus_mode = compact(input_data.get("focus_mode") or "auto").lower()
    if metadata:
        result.setdefault("source_width", metadata.get("width", 0))
        result.setdefault("source_height", metadata.get("height", 0))
        result.setdefault("fps", round(float(metadata.get("fps") or 0), 3))
        result.setdefault("duration", round(float(metadata.get("duration") or 0), 3))
    result.setdefault("zoom_mode", compact(input_data.get("zoom_mode") or "auto").lower())
    if input_data.get("fit_mode") is not None:
        result.setdefault("fit_mode", compact(input_data.get("fit_mode") or "auto").lower())
    elif input_data.get("window_fit") is not None:
        result.setdefault("fit_mode", "contain" if parse_bool(input_data.get("window_fit"), True) else "crop")
    else:
        result.setdefault("fit_mode", "auto")
    result.update({
        "action": "reframe",
        "status": "complete",
        "input_path": str(input_path),
        "output_path": str(output_path),
        "target_width": target_width,
        "target_height": target_height,
        "workspace": str(paths["workspace"]),
        "planning_dir": str(paths["planning"]),
        "video_dir": str(paths["video"]),
        "focus_mode": result.get("focus_mode") or focus_mode,
    })
    result.setdefault("warnings", [])
    if write_report:
        result["report"] = write_reframe_report(paths, result)
    return result


def reframe_video(input_data: dict) -> None:
    ok(run_reframe(input_data))


def process_demo_video(input_data: dict) -> None:
    paths = video_paths(input_data)
    source = source_from_input(input_data)
    if source.get("source_url") and not source.get("input_path"):
        fail("demo needs a local input_path; download or ingest the desktop recording before processing")
    input_path = resolve_workspace_file(paths, input_data.get("input_path") or source.get("input_path") or input_data.get("url") or "")
    if not input_path.is_file():
        fail(f"input video not found: {input_path}")

    target_width, target_height = target_dimensions({**input_data, "aspect_ratio": input_data.get("aspect_ratio") or "9:16"})
    output_raw = compact(input_data.get("output_path") or input_data.get("output") or "")
    output_path = resolve_workspace_file(paths, output_raw, str(default_demo_output(paths, input_path, target_width, target_height)))
    crf = int_value(input_data, "crf", 20, 0, 51)
    preset = compact(input_data.get("preset") or "veryfast")
    metadata = video_metadata(input_path)
    duration = float(metadata.get("duration") or 0)
    warnings: list[str] = []
    workspace_demo_dir = paths["video"] / "demos" / safe_slug(output_path.stem)

    temp_dir = Path(tempfile.mkdtemp(prefix="tastecode-video-demo-"))
    try:
        base_video = temp_dir / "reframed.mp4"
        reframe_input = dict(input_data)
        reframe_input.update({
            "input_path": str(input_path),
            "output_path": str(base_video),
            "target_width": target_width,
            "target_height": target_height,
            "aspect_ratio": "9:16",
            "strategy": compact(input_data.get("strategy") or "smart"),
            "focus_mode": compact(input_data.get("focus_mode") or "window"),
            "zoom_mode": compact(input_data.get("zoom_mode") or "auto"),
            "fit_mode": compact(input_data.get("fit_mode") or "auto"),
            "sample_interval": input_data.get("sample_interval", 3),
            "smoothing": input_data.get("smoothing", 0.14),
            "zoom_smoothing": input_data.get("zoom_smoothing", 0.055),
            "dead_zone": input_data.get("dead_zone", 0.10),
            "zoom_dead_zone": input_data.get("zoom_dead_zone", 0.08),
            "subject_padding": input_data.get("subject_padding", 0.26),
        })
        reframe_result = run_reframe(reframe_input, write_report=False)
        if duration <= 0:
            frames = float(reframe_result.get("frame_count") or reframe_result.get("frames_processed") or 0)
            fps = float(reframe_result.get("fps") or 0)
            if frames > 0 and fps > 0:
                duration = frames / fps

        script = demo_script_from_input(input_data, input_path, {"duration": duration, **metadata})
        generate_subtitles = parse_bool(input_data.get("generate_subtitles"), True)
        burn_subtitles = parse_bool(input_data.get("burn_subtitles"), True)
        mux_subtitles = parse_bool(input_data.get("mux_subtitles"), True)
        generate_audio = parse_bool(input_data.get("generate_audio"), True)
        subtitle_path = None
        narration_path = None
        audio_method = "none"

        if generate_subtitles:
            captions = split_caption_lines(script, int_value(input_data, "caption_max_chars", 44, 24, 80) if "caption_max_chars" in input_data else 44)
            srt_path = workspace_demo_dir / "captions.srt"
            written = write_srt_file(srt_path, captions, duration)
            if written:
                subtitle_path = Path(written)
        else:
            burn_subtitles = False

        if generate_audio:
            audio_info = synthesize_demo_audio(script, workspace_demo_dir, compact(input_data.get("voice") or ""))
            audio_method = compact(audio_info.get("method") or "none")
            if compact(audio_info.get("path")):
                narration_path = Path(str(audio_info["path"]))
            if compact(audio_info.get("warning")):
                warnings.append(compact(audio_info["warning"]))

        final_info = render_demo_final(base_video, output_path, subtitle_path, narration_path, burn_subtitles, mux_subtitles, crf, preset, warnings)
        warnings.extend(reframe_result.get("warnings") or [])

        result = dict(reframe_result)
        result.update({
            "action": "demo",
            "status": "complete",
            "input_path": str(input_path),
            "output_path": str(output_path),
            "target_width": target_width,
            "target_height": target_height,
            "workspace": str(paths["workspace"]),
            "planning_dir": str(paths["planning"]),
            "video_dir": str(paths["video"]),
            "script": script,
            "subtitle_path": str(subtitle_path) if subtitle_path else "",
            "subtitles_generated": bool(subtitle_path),
            "burn_subtitles": burn_subtitles,
            "mux_subtitles": mux_subtitles,
            "narration_path": str(narration_path) if narration_path else "",
            "audio_method": audio_method,
            "warnings": warnings,
            **final_info,
        })
        result["report"] = write_demo_report(paths, result)
    finally:
        shutil.rmtree(temp_dir, ignore_errors=True)
    ok(result)


def main() -> None:
    input_data = read_input()
    action = compact(input_data.get("action") or "status").lower()
    aliases = {
        "assets": "list",
        "workflow": "run",
        "workflows": "run",
        "new_video": "new",
        "create": "new",
        "render": "render_plan",
        "render-plan": "render_plan",
        "smart-reframe": "reframe",
        "smart_reframe": "reframe",
        "9:16": "reframe",
        "916": "reframe",
        "app-demo": "demo",
        "app_demo": "demo",
        "desktop-demo": "demo",
        "desktop_demo": "demo",
        "mobile-demo": "demo",
        "mobile_demo": "demo",
        "story": "storyboard",
        "pixelle-plan": "pixelle_plan",
        "pixelle-setup": "pixelle_setup",
        "pixelle-check": "pixelle_check",
        "pixelle-run": "pixelle_run",
    }
    action = aliases.get(action, action)
    if action == "list":
        list_assets(input_data)
    elif action == "load":
        load_asset(input_data)
    elif action == "search":
        search_assets(input_data)
    elif action == "run":
        run_asset(input_data)
    elif action == "status":
        status(input_data)
    elif action == "reframe":
        reframe_video(input_data)
    elif action == "demo":
        process_demo_video(input_data)
    elif action in {"pixelle", "pixelle_plan", "pixelle_setup", "pixelle_check", "pixelle_run"}:
        create_pixelle_session(input_data, action)
    elif action in {"new", "plan", "short", "shorts", "generate", "ugc", "ai_short", "ai_shorts", "clip", "clip_generator", "youtube", "youtube_studio", "storyboard", "render_plan", "scaffold"}:
        create_session(input_data, action)
    else:
        fail(f"unknown video action: {action}")


if __name__ == "__main__":
    main()
