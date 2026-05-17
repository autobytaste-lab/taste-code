#!/usr/bin/env python3
"""TasteCode voice workflow plugin tool.

This plugin exposes voice/audio workflow assets and creates persistent
`.planning/voice` sessions. Voice-Pro is used as a workflow reference only; this
file intentionally implements small wrappers and planning helpers rather than
vendoring Voice-Pro GPL implementation code.
"""

from __future__ import annotations

from datetime import datetime, timezone
import importlib.util
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
from urllib.parse import urlparse


ROOT = Path(os.environ.get("TASTECODE_PLUGIN_ROOT") or Path(__file__).resolve().parents[1])
ASSETS = ROOT / "assets"
KINDS = {
    "command": ASSETS / "commands",
    "workflow": ASSETS / "workflows",
    "agent": ASSETS / "agents",
    "reference": ASSETS / "references",
}

DEPENDENCY_COMMANDS = {
    "ffmpeg": ["ffmpeg", "-version"],
    "yt-dlp": ["yt-dlp", "--version"],
    "espeak": ["espeak", "--version"],
    "say": ["say", "--version"],
}

DEPENDENCY_MODULES = {
    "edge_tts": "edge_tts",
    "deep_translator": "deep_translator",
    "openai_whisper": "whisper",
    "faster_whisper": "faster_whisper",
    "whisper_timestamped": "whisper_timestamped",
    "whisperx": "whisperx",
    "demucs": "demucs",
    "kokoro": "kokoro",
    "f5_tts": "f5_tts",
    "e2_tts": "e2_tts",
    "cosyvoice": "cosyvoice",
    "torch": "torch",
}

INSTALL_HINTS = {
    "ffmpeg": "Install ffmpeg with your OS package manager, e.g. brew install ffmpeg.",
    "yt-dlp": "pip install yt-dlp",
    "espeak": "Install espeak with your OS package manager, e.g. brew install espeak.",
    "say": "macOS built-in TTS command; no install needed on macOS.",
    "edge_tts": "pip install edge-tts",
    "deep_translator": "pip install deep-translator",
    "openai_whisper": "pip install openai-whisper",
    "faster_whisper": "pip install faster-whisper",
    "whisper_timestamped": "pip install whisper-timestamped",
    "whisperx": "pip install whisperx",
    "demucs": "pip install demucs",
    "kokoro": "Install kokoro following the model/package instructions for your platform.",
    "f5_tts": "Install F5-TTS following upstream model/package instructions and license terms.",
    "e2_tts": "Install E2-TTS following upstream model/package instructions and license terms.",
    "cosyvoice": "Install CosyVoice following upstream model/package instructions and license terms.",
    "torch": "Install PyTorch matching your CPU/GPU runtime: https://pytorch.org/get-started/locally/.",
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
    return slug[:64] or "voice"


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
    planning_dir = planning_dir.resolve()
    voice_dir = planning_dir / "voice"
    return {
        "workspace": workspace,
        "planning": planning_dir,
        "voice": voice_dir,
        "sessions": voice_dir / "sessions",
        "outputs": voice_dir / "outputs",
    }


def ensure_under_workspace(path: Path, workspace: Path, label: str) -> Path:
    resolved = path.expanduser().resolve()
    workspace = workspace.resolve()
    try:
        resolved.relative_to(workspace)
    except ValueError:
        fail(f"{label} must stay inside workspace: {resolved}")
    return resolved


def resolve_existing_input(input_data: dict, key: str = "input_path") -> Path:
    raw = compact(input_data.get(key))
    if not raw:
        fail(f"{key} is required")
    path = Path(raw).expanduser()
    if not path.is_absolute():
        path = workspace_path(input_data) / path
    path = path.resolve()
    if not path.exists():
        fail(f"{key} does not exist: {path}")
    return path


def session_dir(input_data: dict, objective: str = "voice workflow") -> Path:
    paths = planning_paths(input_data)
    requested = compact(input_data.get("session"))
    if requested:
        session_id = safe_slug(requested)
    else:
        stamp = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ")
        session_id = f"{stamp}-{safe_slug(objective)}"
    return paths["sessions"] / session_id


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
        "guide_commands": [
            "/voice plan \"<objective>\"",
            "/voice tts text=\"Hello\" engine=edge-tts",
            "/voice stt input_path=audio.mp3 engine=faster-whisper",
        ],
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


def dependency_status() -> dict:
    deps = {}
    for name, command in DEPENDENCY_COMMANDS.items():
        executable = shutil.which(command[0])
        available = executable is not None
        detail = ""
        if available:
            try:
                proc = subprocess.run(command, text=True, capture_output=True, timeout=5)
                detail = (proc.stdout or proc.stderr).splitlines()[0] if (proc.stdout or proc.stderr) else executable
            except Exception as exc:  # pragma: no cover - platform-specific
                detail = f"available but version check failed: {exc}"
        deps[name] = {"available": available, "path": executable or "", "detail": detail, "install": INSTALL_HINTS.get(name, "")}
    for name, module in DEPENDENCY_MODULES.items():
        available = importlib.util.find_spec(module) is not None
        deps[name] = {"available": available, "module": module, "install": INSTALL_HINTS.get(name, "")}
    return deps



def production_profiles(input_data: dict) -> dict:
    """Return curated dependency sets for safe production voice runtime builds.

    The build action intentionally writes setup assets and diagnostics instead of
    auto-downloading heavy model weights or executing consent-sensitive cloning
    runtimes. Users can run the generated scripts after reviewing licenses,
    hardware needs, and consent requirements.
    """
    return {
        "core": {
            "description": "Lightweight media, YouTube/audio extraction, translation, and edge TTS wrappers.",
            "pip": ["edge-tts", "deep-translator", "yt-dlp"],
            "system": ["ffmpeg"],
            "models": [],
        },
        "stt": {
            "description": "Speech-to-text production profile using Whisper-family engines.",
            "pip": ["faster-whisper", "openai-whisper", "whisper-timestamped"],
            "system": ["ffmpeg"],
            "models": ["Whisper model selected at runtime via model_size"],
        },
        "isolation": {
            "description": "Vocal/accompaniment separation with Demucs.",
            "pip": ["demucs"],
            "system": ["ffmpeg"],
            "models": ["Demucs default model downloaded by demucs on first use"],
        },
        "clone": {
            "description": "Consent-gated voice-cloning planning/runtime hooks for local engines.",
            "pip": ["torch"],
            "system": ["ffmpeg"],
            "models": ["F5-TTS/E2-TTS/CosyVoice models: install manually per upstream license"],
            "safety": "Requires consent_confirmed=true for clone planning; execution remains adapter-gated.",
        },
        "full": {
            "description": "Complete voice production environment minus heavyweight/manual model installs.",
            "pip": ["edge-tts", "deep-translator", "yt-dlp", "faster-whisper", "openai-whisper", "whisper-timestamped", "demucs", "torch"],
            "system": ["ffmpeg"],
            "models": ["Whisper runtime models", "Demucs default model", "Manual F5/E2/CosyVoice installs if legally/operationally approved"],
        },
    }


def write_executable(path: Path, content: str) -> None:
    path.write_text(content, encoding="utf-8")
    try:
        path.chmod(path.stat().st_mode | 0o111)
    except OSError:
        pass


def truthy(value) -> bool:
    if isinstance(value, bool):
        return value
    return str(value or "").strip().lower() in {"1", "true", "yes", "y", "on"}


def build_python_invocation(build_dir: Path) -> list[str]:
    venv_python = build_dir / ".venv" / "bin" / "python"
    if venv_python.exists():
        return [str(venv_python)]
    return [sys.executable]


def run_build_step(cmd: list[str], cwd: Path, timeout: int = 7200) -> dict:
    proc = subprocess.run(cmd, cwd=str(cwd), text=True, capture_output=True, timeout=timeout)
    return {
        "command": cmd,
        "returncode": proc.returncode,
        "stdout_tail": (proc.stdout or "")[-8000:],
        "stderr_tail": (proc.stderr or "")[-8000:],
    }


def write_model_prefetch_script(build_dir: Path, profile_name: str, model_size: str) -> Path:
    script = build_dir / "download_heavy_models.py"
    content = """#!/usr/bin/env python3
from __future__ import annotations
import json
import subprocess
import sys

MODEL_SIZE = __MODEL_SIZE__
PROFILE = __PROFILE__
results = []

def record(name, ok, detail):
    row = {"name": name, "ok": ok, "detail": detail}
    results.append(row)
    print(json.dumps(row, ensure_ascii=False), flush=True)

try:
    from faster_whisper import WhisperModel  # type: ignore
    WhisperModel(MODEL_SIZE, compute_type="auto")
    record("faster-whisper:" + MODEL_SIZE, True, "downloaded/available")
except Exception as exc:
    record("faster-whisper:" + MODEL_SIZE, False, repr(exc))

try:
    import whisper  # type: ignore
    whisper.load_model(MODEL_SIZE)
    record("openai-whisper:" + MODEL_SIZE, True, "downloaded/available")
except Exception as exc:
    record("openai-whisper:" + MODEL_SIZE, False, repr(exc))

if PROFILE in {"isolation", "full"}:
    try:
        proc = subprocess.run([sys.executable, "-m", "demucs", "--help"], text=True, capture_output=True, timeout=300)
        record("demucs", proc.returncode == 0, "module available; separation model downloads on first separation run")
    except Exception as exc:
        record("demucs", False, repr(exc))

print(json.dumps({"ok": all(r["ok"] for r in results), "results": results}, ensure_ascii=False, indent=2))
"""
    content = content.replace("__MODEL_SIZE__", json.dumps(model_size)).replace("__PROFILE__", json.dumps(profile_name))
    script.write_text(content, encoding="utf-8")
    write_executable(script, content)
    return script


def build(input_data: dict) -> None:
    profile_name = first_text(input_data.get("profile"), input_data.get("name"), input_data.get("args"), "full").lower()
    profiles = production_profiles(input_data)
    if profile_name not in profiles:
        fail(f"unknown build profile: {profile_name}; expected one of {', '.join(sorted(profiles))}")
    profile = profiles[profile_name]
    paths = planning_paths(input_data)
    build_dir = paths["voice"] / "build"
    build_dir.mkdir(parents=True, exist_ok=True)

    install_requested = truthy(input_data.get("install"))
    download_requested = truthy(input_data.get("download_heavy_models")) or truthy(input_data.get("download_models"))
    model_size = first_text(input_data.get("model_size"), "base")
    allow_clone_downloads = truthy(input_data.get("allow_clone_model_downloads")) and truthy(input_data.get("consent_confirmed"))

    pip_deps = list(dict.fromkeys(profile.get("pip", [])))
    requirements = "\n".join(pip_deps) + ("\n" if pip_deps else "")
    (build_dir / "requirements-voice.txt").write_text(requirements, encoding="utf-8")

    install_lines = [
        "#!/usr/bin/env bash",
        "set -euo pipefail",
        "cd \"$(dirname \"$0\")\"",
        "python3 -m venv .venv",
        "source .venv/bin/activate",
        "python -m pip install --upgrade pip",
        "if [ -s requirements-voice.txt ]; then python -m pip install -r requirements-voice.txt; fi",
        "echo 'Voice production Python environment is ready.'",
        "echo 'Install system dependencies manually if missing: " + ", ".join(profile.get("system", [])) + "'",
    ]
    write_executable(build_dir / "install_voice_runtime.sh", "\n".join(install_lines) + "\n")
    prefetch_script = write_model_prefetch_script(build_dir, profile_name, model_size)

    launcher = [
        "#!/usr/bin/env bash",
        "set -euo pipefail",
        "SCRIPT_DIR=\"$(cd \"$(dirname \"${BASH_SOURCE[0]}\")\" && pwd)\"",
        "if [ -f \"$SCRIPT_DIR/.venv/bin/activate\" ]; then source \"$SCRIPT_DIR/.venv/bin/activate\"; fi",
        f"export TASTECODE_PLUGIN_ROOT=\"{ROOT}\"",
        "python \"$TASTECODE_PLUGIN_ROOT/tools/voice.py\" \"$@\"",
    ]
    write_executable(build_dir / "voice_tool.sh", "\n".join(launcher) + "\n")

    if profile_name in {"clone", "full"}:
        (build_dir / "CLONE_MODEL_DOWNLOADS.md").write_text("""# Clone Model Downloads

Voice cloning model downloads are manual because F5-TTS, E2-TTS, and CosyVoice have different upstream licenses, checkpoints, hardware needs, and setup flows. Proceed only with explicit consent and rights to the reference voice.

Suggested next steps:

1. Confirm consent_confirmed=true for the project/persona.
2. Select one engine: F5-TTS, E2-TTS, or CosyVoice.
3. Follow upstream installation and checkpoint download instructions.
4. Add a vetted local adapter before enabling execution beyond planning.
""", encoding="utf-8")

    step_results = []
    if install_requested:
        step_results.append({"step": "install", **run_build_step(["bash", str(build_dir / "install_voice_runtime.sh")], build_dir, timeout=7200)})
    if download_requested:
        if not install_requested and not (build_dir / ".venv" / "bin" / "python").exists():
            step_results.append({"step": "install-before-download", **run_build_step(["bash", str(build_dir / "install_voice_runtime.sh")], build_dir, timeout=7200)})
        step_results.append({"step": "download_heavy_models", **run_build_step(build_python_invocation(build_dir) + [str(prefetch_script)], build_dir, timeout=7200)})

    deps = dependency_status()
    manifest = {
        "created": utc_now(),
        "profile": profile_name,
        "description": profile.get("description", ""),
        "build_dir": str(build_dir),
        "requirements": str(build_dir / "requirements-voice.txt"),
        "installer": str(build_dir / "install_voice_runtime.sh"),
        "launcher": str(build_dir / "voice_tool.sh"),
        "prefetch_script": str(prefetch_script),
        "install_requested": install_requested,
        "download_heavy_models_requested": download_requested,
        "model_size": model_size,
        "system_dependencies": profile.get("system", []),
        "python_dependencies": pip_deps,
        "model_notes": profile.get("models", []),
        "safety": profile.get("safety", "Voice cloning remains consent-gated and adapter/manual-install gated."),
        "clone_model_downloads": "manual-reviewed-required" if allow_clone_downloads else "manual",
        "dependency_status": deps,
        "step_results": step_results,
        "next_steps": [
            "Review generated requirements and upstream package/model licenses.",
            "Install system dependencies such as ffmpeg with your OS package manager.",
            "Run install_voice_runtime.sh to create the local Python environment if install was not requested.",
            "Run download_heavy_models.py from the build venv to prefetch Whisper models if download was not requested.",
            "Use /voice status to verify readiness before production jobs.",
        ],
    }
    (build_dir / "BUILD_MANIFEST.json").write_text(json.dumps(manifest, ensure_ascii=False, indent=2), encoding="utf-8")
    readme = f"""# Voice Production Build

Profile: `{profile_name}`

{profile.get('description', '')}

## Files

- `requirements-voice.txt` - Python runtime dependencies for this profile.
- `install_voice_runtime.sh` - Creates `.venv` and installs Python dependencies.
- `download_heavy_models.py` - Prefetches Whisper-family models and validates Demucs availability.
- `voice_tool.sh` - Launches the bundled voice plugin using the build venv.
- `BUILD_MANIFEST.json` - Dependency, model, safety, and next-step metadata.

## Full build commands

```bash
./install_voice_runtime.sh
./.venv/bin/python ./download_heavy_models.py
```

## Safety and licensing

Heavy STT/separation models can be prefetched with `download_heavy_models=true`. Voice cloning engines/checkpoints remain manual and consent-gated. Review upstream licenses, hardware requirements, and consent before enabling cloning downloads or execution.
"""
    (build_dir / "README.md").write_text(readme, encoding="utf-8")
    files = ["requirements-voice.txt", "install_voice_runtime.sh", "download_heavy_models.py", "voice_tool.sh", "BUILD_MANIFEST.json", "README.md"]
    if (build_dir / "CLONE_MODEL_DOWNLOADS.md").exists():
        files.append("CLONE_MODEL_DOWNLOADS.md")
    ok({"action": "build", "profile": profile_name, "mode": "built" if install_requested or download_requested else "scaffolded", "build_dir": str(build_dir), "manifest": str(build_dir / "BUILD_MANIFEST.json"), "files": files, "step_results": step_results, "dependencies": deps})


def status(input_data: dict) -> None:
    paths = planning_paths(input_data)
    sess = compact(input_data.get("session"))
    session_payload = None
    if sess:
        sd = paths["sessions"] / safe_slug(sess)
        status_file = sd / "STATUS.md"
        session_payload = {
            "id": sd.name,
            "path": str(sd),
            "exists": sd.is_dir(),
            "status": status_file.read_text(encoding="utf-8") if status_file.is_file() else "",
        }
    ok({
        "action": "status",
        "workspace": str(paths["workspace"]),
        "planning_dir": str(paths["voice"]),
        "dependencies": dependency_status(),
        "session": session_payload,
    })


def write_session_files(input_data: dict, workflow: str, objective: str) -> dict:
    sd = session_dir(input_data, objective)
    for sub in [sd, sd / "artifacts", sd / "audio", sd / "media", sd / "subtitles"]:
        sub.mkdir(parents=True, exist_ok=True)
    now = utc_now()
    inputs = dict(input_data)
    inputs.setdefault("objective", objective)
    inputs.setdefault("workflow", workflow)
    (sd / "INPUTS.json").write_text(json.dumps(inputs, ensure_ascii=False, indent=2), encoding="utf-8")
    (sd / "OUTPUTS.json").write_text(json.dumps({"created": now, "artifacts": []}, ensure_ascii=False, indent=2), encoding="utf-8")
    plan = f"""# Voice Workflow Plan: {objective}

- Created: {now}
- Workflow: `{workflow}`
- Workspace: `{planning_paths(input_data)['workspace']}`

## Goal

{objective}

## Inputs

```json
{json.dumps(inputs, ensure_ascii=False, indent=2)}
```

## Execution Checklist

1. Validate input media/text and output paths.
2. Check local dependency status with `/voice status`.
3. Select the lightest engine that satisfies the requested quality.
4. Keep artifacts under this session directory unless explicitly requested.
5. Record generated outputs in `OUTPUTS.json`.
6. For voice cloning, confirm consent and avoid impersonation misuse.

## Expected Artifacts

- Audio outputs in `audio/`
- Media outputs in `media/`
- Subtitle outputs in `subtitles/`
- Logs/manifests in `artifacts/`
"""
    (sd / "PLAN.md").write_text(plan, encoding="utf-8")
    (sd / "STATUS.md").write_text(f"# Status\n\nCreated: {now}\nState: planned\n", encoding="utf-8")
    return {"id": sd.name, "path": str(sd), "plan": str(sd / "PLAN.md")}


def plan(input_data: dict) -> None:
    objective = first_text(input_data.get("objective"), input_data.get("prompt"), input_data.get("args"), "Voice workflow")
    workflow = clean_name(first_text(input_data.get("name"), input_data.get("workflow"), "batch-pipeline"))
    session = write_session_files(input_data, workflow, objective)
    ok({"action": "plan", "objective": objective, "workflow": workflow, "session": session})


def scaffold(input_data: dict) -> None:
    paths = planning_paths(input_data)
    for path in [paths["voice"], paths["sessions"], paths["outputs"], paths["voice"] / "cache"]:
        path.mkdir(parents=True, exist_ok=True)
    readme = paths["voice"] / "README.md"
    if not readme.exists():
        readme.write_text("# Voice Planning Artifacts\n\nGenerated by TasteCode `/voice scaffold`.\n", encoding="utf-8")
    ok({"action": "scaffold", "planning_dir": str(paths["voice"]), "created": True})


def run_asset(input_data: dict) -> None:
    name = clean_name(first_text(input_data.get("name"), input_data.get("args"), "batch-pipeline"))
    command = read_asset("command", "voice")
    workflow = read_asset("workflow", name)
    references = [read_asset("reference", "voice-pro-reference"), read_asset("reference", "safety-and-licensing")]
    instructions = "\n".join([
        f"Run the bundled /voice workflow `{name}`.",
        "Inspect local dependency status before selecting engines.",
        "Prefer planning mode for heavy model downloads, GPU workflows, and voice cloning.",
        "Keep outputs under `.planning/voice` unless the user explicitly requests another workspace path.",
    ])
    ok({"action": "run", "name": name, "command": command, "workflow": workflow, "references": references, "instructions": instructions})


def dry_plan_action(input_data: dict, workflow: str, objective: str, extra: dict | None = None) -> None:
    session = write_session_files(input_data, workflow, objective)
    payload = {"action": workflow, "mode": "planned", "session": session, "dependencies": dependency_status()}
    if extra:
        payload.update(extra)
    ok(payload)


def append_status(session_path: str | Path, state: str, detail: str = "") -> None:
    sd = Path(session_path)
    status_file = sd / "STATUS.md"
    if not sd.is_dir():
        return
    with status_file.open("a", encoding="utf-8") as fh:
        fh.write(f"\n- {utc_now()} `{state}` {detail}\n")


def plan_payload(input_data: dict, workflow: str, objective: str, extra: dict | None = None) -> dict:
    session = write_session_files(input_data, workflow, objective)
    payload = {"action": workflow, "mode": "planned", "session": session, "dependencies": dependency_status()}
    if extra:
        payload.update(extra)
    return payload


def run_command(cmd: list[str], timeout: int = 1800) -> subprocess.CompletedProcess:
    return subprocess.run(cmd, text=True, capture_output=True, timeout=timeout)


def ffmpeg_extract_audio(input_data: dict, source: Path, output: Path, codec: str = "pcm_s16le") -> dict:
    deps = dependency_status()
    if not deps.get("ffmpeg", {}).get("available"):
        fail("ffmpeg is required for media audio extraction")
    output.parent.mkdir(parents=True, exist_ok=True)
    cmd = ["ffmpeg", "-y", "-i", str(source), "-vn"]
    if output.suffix.lower() == ".wav" or codec == "pcm_s16le":
        cmd.extend(["-acodec", "pcm_s16le", "-ar", "44100", "-ac", "2"])
    elif output.suffix.lower() == ".mp3":
        cmd.extend(["-acodec", "libmp3lame", "-q:a", "2"])
    cmd.append(str(output))
    proc = run_command(cmd, timeout=1800)
    if proc.returncode != 0:
        fail(f"ffmpeg failed: {proc.stderr or proc.stdout}")
    artifact = {"input_path": str(source), "output_path": str(output), "engine": "ffmpeg"}
    record_artifact(input_data, "extract_audio", artifact)
    return artifact



def output_path_for(input_data: dict, default_name: str, subdir: str = "outputs") -> Path:
    paths = planning_paths(input_data)
    raw = first_text(input_data.get("output_path"), input_data.get("output"))
    default_output = (paths["outputs"] if subdir == "outputs" else paths["voice"] / subdir) / default_name
    output = Path(raw or str(default_output)).expanduser()
    if not output.is_absolute():
        output = paths["workspace"] / output
    output = ensure_under_workspace(output, paths["workspace"], "output_path")
    output.parent.mkdir(parents=True, exist_ok=True)
    return output


def record_artifact(input_data: dict, action: str, artifact: dict) -> None:
    paths = planning_paths(input_data)
    paths["voice"].mkdir(parents=True, exist_ok=True)
    manifest = paths["voice"] / "OUTPUTS.jsonl"
    row = {"created": utc_now(), "action": action, **artifact}
    with manifest.open("a", encoding="utf-8") as fh:
        fh.write(json.dumps(row, ensure_ascii=False) + "\n")


def read_text_source(input_data: dict) -> str:
    text = first_text(input_data.get("text"), input_data.get("target_text"))
    text_path = compact(input_data.get("text_path"))
    if not text and text_path:
        path = resolve_existing_input(input_data, "text_path")
        text = path.read_text(encoding="utf-8")
    return text


def write_text_format(output: Path, text: str, fmt: str, segments: list | None = None) -> None:
    fmt = (fmt or output.suffix.lstrip(".") or "txt").lower()
    if fmt == "json":
        output.write_text(json.dumps({"text": text, "segments": segments or []}, ensure_ascii=False, indent=2), encoding="utf-8")
    elif fmt == "srt":
        if segments:
            output.write_text(segments_to_srt(segments), encoding="utf-8")
        else:
            output.write_text("1\n00:00:00,000 --> 00:00:05,000\n" + text.strip() + "\n", encoding="utf-8")
    elif fmt == "vtt":
        body = segments_to_vtt(segments) if segments else "WEBVTT\n\n00:00:00.000 --> 00:00:05.000\n" + text.strip() + "\n"
        output.write_text(body, encoding="utf-8")
    else:
        output.write_text(text, encoding="utf-8")


def format_ts(seconds: float, sep: str = ",") -> str:
    seconds = max(0.0, float(seconds or 0.0))
    h = int(seconds // 3600)
    m = int((seconds % 3600) // 60)
    s = int(seconds % 60)
    ms = int(round((seconds - int(seconds)) * 1000))
    return f"{h:02d}:{m:02d}:{s:02d}{sep}{ms:03d}"


def segments_to_srt(segments: list | None) -> str:
    lines = []
    for idx, seg in enumerate(segments or [], 1):
        lines.extend([
            str(idx),
            f"{format_ts(seg.get('start', 0), ',')} --> {format_ts(seg.get('end', 0), ',')}",
            compact(seg.get("text")),
            "",
        ])
    return "\n".join(lines)


def segments_to_vtt(segments: list | None) -> str:
    lines = ["WEBVTT", ""]
    for seg in segments or []:
        lines.extend([
            f"{format_ts(seg.get('start', 0), '.')} --> {format_ts(seg.get('end', 0), '.')}",
            compact(seg.get("text")),
            "",
        ])
    return "\n".join(lines)


SUPPORTED_STT_FORMATS = {"txt", "json", "srt", "vtt"}
AUDIO_EXTENSIONS = {".aac", ".aiff", ".aif", ".flac", ".m4a", ".mp3", ".ogg", ".opus", ".wav", ".weba", ".wma"}
VIDEO_EXTENSIONS = {".avi", ".m4v", ".mkv", ".mov", ".mp4", ".mpeg", ".mpg", ".webm", ".wmv"}


def stt_dependency_key(engine: str) -> str:
    if engine in {"faster-whisper", "faster_whisper"}:
        return "faster_whisper"
    if engine in {"whisper", "openai-whisper", "openai_whisper"}:
        return "openai_whisper"
    fail(f"unsupported STT engine: {engine}; supported engines: faster-whisper, whisper")


def missing_dependency_details(deps: dict, names: list[str]) -> list[dict]:
    missing = []
    for name in names:
        info = deps.get(name, {})
        if not info.get("available"):
            missing.append({
                "name": name,
                "install": info.get("install") or INSTALL_HINTS.get(name, "Install the missing dependency and retry."),
                "type": "command" if name in DEPENDENCY_COMMANDS else "python-module",
            })
    return missing


def actionable_missing_message(missing: list[dict], context: str) -> str:
    bits = [f"{item['name']} ({item.get('install') or 'install and retry'})" for item in missing]
    return f"{context} requires missing dependencies: " + "; ".join(bits)


def normalize_stt_format(input_data: dict) -> str:
    fmt = first_text(input_data.get("format"), "srt").lower().lstrip(".")
    if fmt not in SUPPORTED_STT_FORMATS:
        fail("format for stt/transcribe must be one of: txt, json, srt, vtt")
    return fmt


def prepare_stt_source(input_data: dict, source: Path, deps: dict, dry_or_validate: bool) -> tuple[Path, dict | None, list[dict]]:
    suffix = source.suffix.lower()
    is_audio_or_video = suffix in AUDIO_EXTENSIONS or suffix in VIDEO_EXTENSIONS
    if not is_audio_or_video:
        fail(f"input_path must be a local audio or video file for stt/transcribe; got extension {suffix or '(none)'}")
    missing = missing_dependency_details(deps, ["ffmpeg"])
    if missing:
        return source, None, missing
    if suffix in VIDEO_EXTENSIONS:
        paths = planning_paths(input_data)
        extracted = paths["voice"] / "cache" / f"{source.stem}-audio.wav"
        if dry_or_validate:
            return extracted, {"engine": "ffmpeg", "input_path": str(source), "output_path": str(extracted), "planned": True}, []
        artifact = ffmpeg_extract_audio(input_data, source, extracted)
        return extracted, artifact, []
    return source, None, []


def stt(input_data: dict) -> None:
    source = resolve_existing_input(input_data)
    engine = first_text(input_data.get("engine"), input_data.get("stt_engine"), "faster-whisper").lower()
    fmt = normalize_stt_format(input_data)
    output = output_path_for(input_data, f"{source.stem}.{fmt}")
    dry_run = truthy(input_data.get("dry_run"))
    validate = truthy(input_data.get("validate"))
    dry_or_validate = dry_run or validate
    deps = dependency_status()
    language = first_text(input_data.get("language"), input_data.get("source_language"), "auto")
    model_size = first_text(input_data.get("model_size"), "base")
    dependency_key = stt_dependency_key(engine)
    working_source, extraction, missing = prepare_stt_source(input_data, source, deps, dry_or_validate)
    missing.extend(missing_dependency_details(deps, [dependency_key]))

    plan_extra = {
        "input_path": str(source),
        "working_input_path": str(working_source),
        "output_path": str(output),
        "format": fmt,
        "engine": engine,
        "language": language,
        "model_size": model_size,
        "missing_dependencies": missing,
        "extraction": extraction,
    }
    if dry_or_validate:
        plan_extra["reason"] = "validate requested" if validate else "dry_run requested"
        dry_plan_action(input_data, "speech-to-text", "Transcribe local audio/video to text/subtitles", plan_extra)
        return
    if missing:
        fail(actionable_missing_message(missing, "stt/transcribe"))

    text = ""
    segments = []
    if dependency_key == "faster_whisper":
        from faster_whisper import WhisperModel  # type: ignore
        compute = first_text(input_data.get("compute_type"), "auto")
        model = WhisperModel(model_size, compute_type=compute)
        lang_arg = None if language == "auto" else language
        segs, info = model.transcribe(str(working_source), language=lang_arg)
        for seg in segs:
            item = {"start": float(seg.start), "end": float(seg.end), "text": seg.text.strip()}
            segments.append(item)
        text = "\n".join(seg["text"] for seg in segments)
        engine_name = "faster-whisper"
        detected_language = getattr(info, "language", language)
    else:
        import whisper  # type: ignore
        model = whisper.load_model(model_size)
        kwargs = {} if language == "auto" else {"language": language}
        result = model.transcribe(str(working_source), **kwargs)
        text = result.get("text", "")
        segments = result.get("segments", []) or []
        engine_name = "whisper"
        detected_language = result.get("language", language)

    write_text_format(output, text, fmt, segments)
    record_artifact(input_data, "stt", {
        "engine": engine_name,
        "input_path": str(source),
        "working_input_path": str(working_source),
        "output_path": str(output),
        "format": fmt,
        "language": detected_language,
        "segments": len(segments),
        "extraction": extraction,
    })
    ok({"action": "stt", "engine": engine_name, "input_path": str(source), "working_input_path": str(working_source), "output_path": str(output), "format": fmt, "segments": len(segments), "dry_run": False})


def translate(input_data: dict) -> None:
    text = read_text_source(input_data)
    if not text and compact(input_data.get("input_path")):
        text = resolve_existing_input(input_data).read_text(encoding="utf-8")
    if not text:
        fail("text, text_path, or input_path is required for translate")
    source = first_text(input_data.get("source_language"), input_data.get("language"), "auto")
    target = first_text(input_data.get("target_language"), "en")
    translator = first_text(input_data.get("translator"), input_data.get("engine"), "deep-translator")
    fmt = first_text(input_data.get("format"), "txt").lower()
    output = output_path_for(input_data, f"translation-{safe_slug(target)}.{fmt}")
    deps = dependency_status()
    dry_run = bool(input_data.get("dry_run"))
    if translator in {"deep-translator", "deep_translator", "google"} and deps["deep_translator"]["available"] and not dry_run:
        from deep_translator import GoogleTranslator  # type: ignore
        translated = GoogleTranslator(source="auto" if source == "auto" else source, target=target).translate(text)
        write_text_format(output, translated, fmt)
        record_artifact(input_data, "translate", {"output_path": str(output), "source_language": source, "target_language": target, "translator": "deep-translator"})
        ok({"action": "translate", "translator": "deep-translator", "output_path": str(output), "source_language": source, "target_language": target, "dry_run": False})
    else:
        dry_plan_action(input_data, "translate-subtitles", "Translate text or subtitle artifacts", {"output_path": str(output), "source_language": source, "target_language": target, "translator": translator, "reason": "dry_run requested or translation dependency unavailable"})


def isolate(input_data: dict) -> None:
    source = resolve_existing_input(input_data)
    paths = planning_paths(input_data)
    output_dir = Path(first_text(input_data.get("output_path"), input_data.get("output"), str(paths["outputs"] / "stems"))).expanduser()
    if not output_dir.is_absolute():
        output_dir = paths["workspace"] / output_dir
    output_dir = ensure_under_workspace(output_dir, paths["workspace"], "output_path")
    output_dir.mkdir(parents=True, exist_ok=True)
    deps = dependency_status()
    dry_run = bool(input_data.get("dry_run"))
    if deps["demucs"]["available"] and not dry_run:
        cmd = [sys.executable, "-m", "demucs", "-o", str(output_dir), str(source)]
        proc = subprocess.run(cmd, text=True, capture_output=True, timeout=3600)
        if proc.returncode != 0:
            fail(f"demucs failed: {proc.stderr or proc.stdout}")
        record_artifact(input_data, "isolate", {"input_path": str(source), "output_dir": str(output_dir), "engine": "demucs"})
        ok({"action": "isolate", "engine": "demucs", "input_path": str(source), "output_dir": str(output_dir), "dry_run": False, "stdout": proc.stdout[-4000:]})
    else:
        dry_plan_action(input_data, "isolate-vocals", "Separate vocals/accompaniment stems", {"input_path": str(source), "output_dir": str(output_dir), "reason": "dry_run requested or demucs unavailable"})


def tts(input_data: dict) -> None:
    text = read_text_source(input_data)
    if not text:
        fail("text or text_path is required for tts")
    engine = first_text(input_data.get("engine"), input_data.get("tts_engine"), "edge-tts").lower()
    voice = first_text(input_data.get("voice"), "en-US-AriaNeural")
    requested_format = first_text(input_data.get("format"), "").lower()
    suffix = ".wav" if engine in {"say", "macos-say", "espeak"} else ".mp3"
    if requested_format in {"mp3", "wav", "m4a"}:
        suffix = f".{requested_format}"
    output = output_path_for(input_data, f"{safe_slug(text[:48])}{suffix}")
    dry_run = bool(input_data.get("dry_run"))
    deps = dependency_status()

    if engine in {"edge-tts", "edge_tts", "edge"} and deps["edge_tts"]["available"] and not dry_run:
        cmd = [sys.executable, "-m", "edge_tts", "--text", text, "--voice", voice, "--write-media", str(output)]
        for key, flag in [("rate", "--rate"), ("pitch", "--pitch"), ("volume", "--volume")]:
            value = compact(input_data.get(key))
            if value:
                cmd.extend([flag, value])
        proc = run_command(cmd, timeout=300)
        if proc.returncode != 0:
            fail(f"edge-tts failed: {proc.stderr or proc.stdout}")
        record_artifact(input_data, "tts", {"engine": "edge-tts", "voice": voice, "output_path": str(output)})
        ok({"action": "tts", "engine": "edge-tts", "voice": voice, "output_path": str(output), "dry_run": False})
    elif engine in {"say", "macos-say"} and deps.get("say", {}).get("available") and not dry_run:
        output.parent.mkdir(parents=True, exist_ok=True)
        aiff = output.with_suffix(".aiff") if output.suffix.lower() != ".aiff" else output
        cmd = ["say", "-o", str(aiff), text]
        if voice:
            cmd[1:1] = ["-v", voice]
        proc = run_command(cmd, timeout=300)
        if proc.returncode != 0:
            fail(f"say failed: {proc.stderr or proc.stdout}")
        final = aiff
        if output != aiff:
            if deps.get("ffmpeg", {}).get("available"):
                proc = run_command(["ffmpeg", "-y", "-i", str(aiff), str(output)], timeout=300)
                if proc.returncode != 0:
                    fail(f"ffmpeg conversion failed: {proc.stderr or proc.stdout}")
                aiff.unlink(missing_ok=True)
                final = output
            else:
                final = aiff
        record_artifact(input_data, "tts", {"engine": "say", "voice": voice, "output_path": str(final)})
        ok({"action": "tts", "engine": "say", "voice": voice, "output_path": str(final), "dry_run": False})
    elif engine == "espeak" and deps.get("espeak", {}).get("available") and not dry_run:
        output.parent.mkdir(parents=True, exist_ok=True)
        wav = output if output.suffix.lower() == ".wav" else output.with_suffix(".wav")
        proc = run_command(["espeak", "-w", str(wav), text], timeout=300)
        if proc.returncode != 0:
            fail(f"espeak failed: {proc.stderr or proc.stdout}")
        final = wav
        if output != wav and deps.get("ffmpeg", {}).get("available"):
            proc = run_command(["ffmpeg", "-y", "-i", str(wav), str(output)], timeout=300)
            if proc.returncode != 0:
                fail(f"ffmpeg conversion failed: {proc.stderr or proc.stdout}")
            wav.unlink(missing_ok=True)
            final = output
        record_artifact(input_data, "tts", {"engine": "espeak", "output_path": str(final)})
        ok({"action": "tts", "engine": "espeak", "output_path": str(final), "dry_run": False})
    else:
        dry_plan_action(input_data, "tts", f"Generate TTS with {engine}", {
            "output_path": str(output),
            "engine": engine,
            "voice": voice,
            "reason": "dry_run requested or dependency unavailable; heavy engines such as kokoro/f5/e2/cosyvoice are planned, not auto-downloaded",
        })


def youtube(input_data: dict) -> None:
    url = first_text(input_data.get("url"), input_data.get("source_url"), input_data.get("video_url"))
    if not url:
        fail("url, source_url, or video_url is required")
    parsed = urlparse(url)
    if parsed.scheme not in {"http", "https"} or not parsed.netloc:
        fail("url must be an http(s) URL")
    paths = planning_paths(input_data)
    output_dir = paths["outputs"] / "downloads"
    output_dir.mkdir(parents=True, exist_ok=True)
    deps = dependency_status()
    dry_run = bool(input_data.get("dry_run"))
    media_format = first_text(input_data.get("format"), "").lower()
    if deps["yt-dlp"]["available"] and not dry_run:
        template = str(output_dir / "%(title).200B-%(id)s.%(ext)s")
        cmd = ["yt-dlp", "--no-playlist", "--print", "after_move:filepath", "-o", template, url]
        if media_format in {"mp3", "wav", "m4a", "audio"}:
            cmd.extend(["-x", "--audio-format", "mp3" if media_format == "audio" else media_format])
        proc = run_command(cmd, timeout=1800)
        if proc.returncode != 0:
            fail(f"yt-dlp failed: {proc.stderr or proc.stdout}")
        outputs = [line.strip() for line in proc.stdout.splitlines() if line.strip()]
        record_artifact(input_data, "youtube", {"url": url, "output_dir": str(output_dir), "outputs": outputs})
        ok({"action": "youtube", "output_dir": str(output_dir), "outputs": outputs, "stdout": proc.stdout[-4000:], "dry_run": False})
    else:
        dry_plan_action(input_data, "youtube-audio", f"Download/extract media from {parsed.netloc}", {"url": url, "output_dir": str(output_dir), "format": media_format or "best", "reason": "dry_run requested or yt-dlp unavailable"})


def extract_audio(input_data: dict) -> None:
    source = resolve_existing_input(input_data)
    fmt = first_text(input_data.get("format"), "wav").lower()
    if fmt not in {"wav", "mp3", "m4a"}:
        fail("format for extract_audio must be wav, mp3, or m4a")
    output = output_path_for(input_data, f"{source.stem}-audio.{fmt}")
    if bool(input_data.get("dry_run")):
        dry_plan_action(input_data, "extract-audio", "Extract audio from media with ffmpeg", {"input_path": str(source), "output_path": str(output)})
        return
    artifact = ffmpeg_extract_audio(input_data, source, output)
    ok({"action": "extract_audio", **artifact, "dry_run": False})


def clone(input_data: dict) -> None:
    if not bool(input_data.get("consent_confirmed")):
        fail("consent_confirmed=true is required for voice cloning planning")
    reference_audio = ""
    if compact(input_data.get("reference_audio")):
        reference_audio = str(resolve_existing_input(input_data, "reference_audio"))
    target_text = read_text_source(input_data)
    engine = first_text(input_data.get("engine"), input_data.get("tts_engine"), "f5-tts").lower()
    output = output_path_for(input_data, f"voice-clone-{safe_slug(target_text[:32] or engine)}.wav")
    dry_plan_action(input_data, "voice-clone", "Plan consent-gated zero-shot voice cloning", {
        "engine": engine,
        "reference_audio": reference_audio,
        "reference_text_provided": bool(compact(input_data.get("reference_text"))),
        "target_text_provided": bool(target_text),
        "output_path": str(output),
        "safety": "Execution is intentionally planning-only unless a vetted local cloning adapter is added and consent remains confirmed.",
    })


def dub(input_data: dict) -> None:
    source = resolve_existing_input(input_data) if compact(input_data.get("input_path")) else None
    source_language = first_text(input_data.get("source_language"), input_data.get("language"), "auto")
    target_language = first_text(input_data.get("target_language"), "en")
    stt_engine = first_text(input_data.get("stt_engine"), "faster-whisper")
    tts_engine = first_text(input_data.get("tts_engine"), input_data.get("engine"), "edge-tts")
    paths = planning_paths(input_data)
    output = output_path_for(input_data, f"dubbed-{safe_slug(target_language)}.mp4", subdir="outputs")
    steps = [
        {"step": "extract_audio", "engine": "ffmpeg", "required": source is not None},
        {"step": "transcribe", "engine": stt_engine, "source_language": source_language},
        {"step": "translate", "target_language": target_language, "translator": first_text(input_data.get("translator"), "deep-translator")},
        {"step": "synthesize", "engine": tts_engine, "voice": first_text(input_data.get("voice"), "en-US-AriaNeural")},
        {"step": "mux", "engine": "ffmpeg", "output_path": str(output)},
    ]
    extra = {"input_path": str(source) if source else "", "output_path": str(output), "steps": steps, "source_language": source_language, "target_language": target_language, "working_dir": str(paths["outputs"] / "dub")}
    dry_plan_action(input_data, "dub-video", "Create translated/dubbed media pipeline", extra)


def batch(input_data: dict) -> None:
    text_path = compact(input_data.get("text_path"))
    manifest = []
    if text_path:
        path = resolve_existing_input(input_data, "text_path")
        for line in path.read_text(encoding="utf-8").splitlines():
            line = line.strip()
            if line and not line.startswith("#"):
                manifest.append({"text": line, "action": first_text(input_data.get("mode"), "tts")})
    payload = plan_payload(input_data, "batch-pipeline", first_text(input_data.get("objective"), "Run batch voice production"), {"items": manifest, "item_count": len(manifest)})
    ok(payload)


def validate_and_plan_media(input_data: dict, workflow: str, objective: str) -> None:
    if compact(input_data.get("input_path")):
        path = resolve_existing_input(input_data)
        extra = {"input_path": str(path)}
    else:
        extra = {}
    dry_plan_action(input_data, workflow, objective, extra)


def main() -> None:
    input_data = read_input()
    action = compact(input_data.get("action") or "list").lower()
    aliases = {
        "new": "plan",
        "transcribe": "stt",
        "voice_clone": "clone",
        "dubbing": "dub",
        "download": "youtube",
        "separate": "isolate",
        "extract": "extract_audio",
        "extract-audio": "extract_audio",
        "extract_audio": "extract_audio",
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
    elif action == "plan":
        plan(input_data)
    elif action in {"status", "doctor"}:
        status(input_data)
    elif action == "scaffold":
        scaffold(input_data)
    elif action == "build":
        build(input_data)
    elif action == "tts":
        tts(input_data)
    elif action == "youtube":
        youtube(input_data)
    elif action == "stt":
        stt(input_data)
    elif action == "translate":
        translate(input_data)
    elif action == "clone":
        clone(input_data)
    elif action == "dub":
        dub(input_data)
    elif action == "extract_audio":
        extract_audio(input_data)
    elif action == "isolate":
        isolate(input_data)
    elif action == "batch":
        batch(input_data)
    else:
        fail(f"unknown action: {action}")


if __name__ == "__main__":
    main()
