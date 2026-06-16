# Pronunciation MCP Standalone Folder Bundle Design

Date: 2026-06-16

## Summary

Create a macOS-only v1 standalone folder bundle for `go/plugins/pronunciation-mcp`. The bundle must be usable outside the TasteCode repository and must include the Go MCP server binary, Python FastAPI service source, browser UI source, local model assets, setup/run scripts, manifest, and standalone documentation.

The v1 package is a normal folder, not a container, app installer, or single executable. It assumes the host machine has Python 3, pip, ffmpeg, Node.js, and npm installed. After export, the core pronunciation flow must not require hosted third-party inference. Optional LLM, VLM, and TTS model assets are included, but v1 does not start compatible local chat/TTS servers automatically.

## Goals

- Export a standalone macOS folder from the existing pronunciation plugin source.
- Allow the exported folder to run without the TasteCode repository.
- Include model files directly so the package can work offline after copying.
- Keep the existing Go MCP server plus Python FastAPI service architecture.
- Include editable browser UI source and Node setup scripts.
- Add a convenience launcher for standalone users.
- Fail early with clear, actionable messages when prerequisites, binaries, models, or services are missing.

## Non-goals

- No Linux or Windows standalone support in v1.
- No Docker image or installer in v1.
- No fully self-contained Python runtime in v1.
- No bundled `node_modules` or Python `.venv` in the exported package.
- No automatic management of separate OpenAI-compatible LLM or TTS servers in v1.
- No plugin-manager-driven export command in v1, although the design should not block adding one later.

## Architecture

The standalone package preserves the current two-runtime architecture.

1. **Go MCP stdio server**
   - Binary path: `bin/pronunciation-mcp`.
   - Exposes `pronunciation_status` and `pronunciation_check`.
   - Communicates with the local model API through `PRONUNCIATION_MODEL_URL`, defaulting to `http://127.0.0.1:18765/transcribe`.

2. **Python FastAPI model/API service**
   - Source path: `python/pronunciation_api`.
   - Setup script: `scripts/setup_local_api.sh`.
   - Run script: `scripts/run_local_api.sh`.
   - Owns audio normalization, STT, pronunciation scoring, learning API routes, and model loading.

3. **Browser test UI**
   - Full UI source is included under `ui/`.
   - Existing `ui/dist` is included when present.
   - UI setup and run helpers use Node.js and npm on the host.

4. **Local model asset directories**
   - Required and optional model directories are copied into `models/`.
   - The package is intended to be offline-capable after export, so missing required model directories are packaging errors.

5. **Optional LLM/TTS services**
   - LLM, VLM, and TTS model files/config are included when present.
   - v1 does not start OpenAI-compatible chat or TTS servers.
   - Documentation and health/status output must explain endpoint expectations and failure modes.

The main new implementation surface is a manual packaging script plus standalone helper scripts and documentation. Existing runtime behavior should remain mostly unchanged.

## Exported Folder Layout

The export script should produce a folder shaped like this:

```text
pronunciation-mcp-standalone/
  plugin.json
  README.md
  STANDALONE.md
  STANDALONE_MANIFEST.json
  .env.example
  bin/
    pronunciation-mcp
  scripts/
    setup_local_api.sh
    run_local_api.sh
    start_standalone.sh
    setup_ui.sh
    run_ui.sh
    verify_standalone.sh
  python/
    requirements.txt
    pronunciation_api/
    tests/
  models/
    whisper-large-v3-turbo/
    wav2vec2-large-960h-lv60-self/
    wav2vec2-finetuned-pronunciation-correction/
    gemma-3n-E2B-it/
    Qwen2.5-VL-7B-Instruct/
    speecht5_tts/
    speecht5_hifigan/
  ui/
    package.json
    package-lock.json
    index.html
    src/
    public/
    dist/
```

`runtime/`, `.cache/`, `python/.venv/`, `ui/node_modules/`, `.pytest_cache/`, `.tmp/`, PID files, and log files are runtime or dependency artifacts and must not be copied as active package state.

## Components

### `scripts/package_standalone.sh`

A source-side script in the pronunciation plugin directory. It creates the standalone destination folder.

Responsibilities:

- Validate that it is running from the pronunciation plugin source.
- Accept a destination path.
- Refuse unsafe destinations such as the source directory itself.
- Build or verify `bin/pronunciation-mcp` for macOS.
- Copy manifest, docs, Go binary, Python source, Python requirements, scripts, UI source/dist, `.env.example`, and model directories.
- Exclude transient artifacts: `.venv`, `node_modules`, `.pytest_cache`, runtime logs, PID files, `.tmp`, and generated caches.
- Fail if required core model directories are missing.
- Copy optional AI model directories when present and warn when configured optional directories are absent.
- Write `STANDALONE_MANIFEST.json`.
- Run `verify_standalone.sh` against the generated folder before reporting success.

### `scripts/start_standalone.sh`

A runtime convenience script inside the exported folder.

Responsibilities:

- Check for `python3`, pip through Python, `ffmpeg`, `node`, and `npm`.
- Ensure `.env` exists, copying `.env.example` when needed.
- Check model directory presence.
- Check whether the Python virtualenv exists.
- Tell the user to run `scripts/setup_local_api.sh` when setup is missing.
- Start the FastAPI service through `scripts/run_local_api.sh` when ready.
- Print the local API health URL, MCP command path, UI command, and optional local chat/TTS endpoint expectations.

### `scripts/setup_ui.sh` and `scripts/run_ui.sh`

UI helper scripts inside the exported folder.

Responsibilities:

- Install UI npm dependencies in `ui/` when needed.
- Run the local browser test UI.
- Keep the UI optional but fully supported outside TasteCode.

### `scripts/verify_standalone.sh`

A validation script usable both by the packager and by end users.

Responsibilities:

- Check required files and directories.
- Check binary executability.
- Check host prerequisites when running on a target machine.
- Check that `.env` can be created or already exists.
- Check required model directories.
- Report clear pass/fail output.

### `STANDALONE.md`

The primary user guide for the standalone package.

It must cover:

- Host prerequisites.
- Folder layout.
- Setup commands.
- How to start the local API.
- How to configure an MCP client to run `bin/pronunciation-mcp` over stdio.
- How to run the browser UI.
- Which flows are fully local.
- Optional local chat/TTS endpoint expectations.
- Troubleshooting for missing prerequisites, missing models, occupied ports, failed health checks, and unavailable optional services.

## Data Flow

### Packaging flow

1. Developer runs `scripts/package_standalone.sh <destination>` from the pronunciation plugin source.
2. Script validates the source tree and destination.
3. Script builds or verifies `bin/pronunciation-mcp` for macOS.
4. Script copies source files, scripts, docs, manifest, UI files, and model directories.
5. Script writes `STANDALONE_MANIFEST.json` with package version, plugin version, generated timestamp, included model directories, expected prerequisites, and default endpoints.
6. Script runs `verify_standalone.sh <destination>`.
7. Script reports the completed standalone folder path.

### Standalone setup flow

1. User copies the folder to a macOS machine.
2. User installs prerequisites if missing: Python 3, pip, ffmpeg, Node.js, and npm.
3. User runs `scripts/setup_local_api.sh` to create a local Python virtualenv and install dependencies.
4. Because models are bundled, setup must not redownload required models unless a model is missing or the user explicitly requests a refresh.
5. User optionally runs `scripts/setup_ui.sh` to install UI dependencies.

### Runtime flow

1. User runs `scripts/start_standalone.sh`.
2. Launcher validates prerequisites, `.env`, model directories, and Python virtualenv.
3. Launcher starts the FastAPI service via `scripts/run_local_api.sh`.
4. Launcher prints:
   - local API health URL,
   - MCP command path: `./bin/pronunciation-mcp`,
   - expected MCP server environment,
   - optional UI command: `scripts/run_ui.sh`,
   - optional local chat/TTS endpoint expectations.
5. An MCP client starts `bin/pronunciation-mcp` over stdio.
6. `pronunciation_check` reads audio input and sends audio bytes to the local FastAPI `/transcribe` endpoint.
7. The Python service performs local inference/scoring using bundled model files.
8. The Go MCP server returns the pronunciation assessment to the MCP client.

### Optional service flow

For LLM/TTS routes that expect OpenAI-compatible services, v1 does not start those services.

The bundle must make these facts clear:

- model files are included locally,
- compatible servers must be started separately,
- endpoints default to local URLs,
- deterministic fallback behavior is used where already implemented,
- routes fail with clear “local service unavailable” messages when no service is running.

## Error Handling and Validation

The bundle should fail early and explain missing pieces clearly.

### Packaging-time validation

`package_standalone.sh` must fail when:

- destination is missing or unsafe,
- source plugin files are missing,
- `bin/pronunciation-mcp` cannot be found or built,
- required model directories are missing,
- UI source files are missing,
- required scripts are missing,
- generated bundle fails `verify_standalone.sh`.

It may warn instead of failing when optional built assets such as `ui/dist` are missing, because UI source can still be run after `npm install`.

### Runtime validation

`start_standalone.sh` and `verify_standalone.sh` must check:

- `python3` exists,
- pip is available through Python,
- `ffmpeg` exists,
- `node` and `npm` exist,
- `python/.venv/bin/python` exists after setup,
- `bin/pronunciation-mcp` is executable,
- `.env` exists or can be copied from `.env.example`,
- `PRONUNCIATION_MODEL_URL` points to the local FastAPI endpoint by default,
- required model directories exist,
- port `18765` is free or already serving the expected local API.

### Model validation

The package distinguishes:

- **required core models**, needed for core pronunciation/STT/scoring;
- **bundled optional AI models**, LLM, VLM, and TTS assets included by design but not necessarily served by the v1 launcher.

If required core model files are missing, packaging or runtime setup must fail. If optional local service endpoints are not running, the launcher should warn and docs should explain how to start compatible servers.

### User-facing errors

Errors should be actionable. Examples:

- `Missing models/whisper-large-v3-turbo; run packaging from a source plugin with models already downloaded.`
- `Missing Python virtualenv; run scripts/setup_local_api.sh first.`
- `FastAPI service did not become healthy on http://127.0.0.1:18765/health.`
- `TTS endpoint http://127.0.0.1:8000 is not running; reference speech routes may fail.`

## Testing and Acceptance Criteria

### Tests and checks

1. **Packaging script dry run or fixture test**
   - Verify the script refuses to package when required files are missing.
   - Verify excludes are applied: no `.venv`, `node_modules`, `.pytest_cache`, runtime logs, `.tmp`, or PID files.

2. **Standalone integrity verification**
   - Run `scripts/verify_standalone.sh <exported-folder>`.
   - Confirm the binary, manifest, Python source, Python requirements, UI source, required model directories, and docs exist.

3. **Existing Go plugin tests**
   - Keep existing bundled plugin discovery tests passing.
   - Add or adjust tests only if manifest or script path expectations change.

4. **Python API smoke check**
   - After `setup_local_api.sh`, start the service.
   - Check `/health` returns OK.
   - Confirm health reports local model directories.
   - Confirm `/transcribe` remains local-only.

5. **MCP smoke check**
   - Run `bin/pronunciation-mcp` through an MCP smoke test or existing plugin smoke mechanism.
   - Confirm `pronunciation_status` works and reports local endpoint/settings without exposing secrets.

6. **UI smoke check**
   - Run `setup_ui.sh`.
   - Run `run_ui.sh`.
   - Confirm the UI can point at the local API.

### Acceptance criteria

The feature is complete when:

- A developer can run one packaging command from the repo and produce a standalone macOS folder.
- The exported folder can be moved outside the TasteCode repo and still contains all needed source, scripts, models, docs, manifest, and binary.
- The exported folder does not include transient dependency/runtime directories such as `.venv`, `node_modules`, `.tmp`, `.pytest_cache`, PID files, or logs.
- On a macOS machine with Python 3, pip, ffmpeg, Node.js, and npm installed, the user can run setup scripts and start the local FastAPI service.
- The MCP binary can be launched independently over stdio and can call the local FastAPI service.
- All AI model assets selected for v1 are included in `models/`.
- No hosted third-party inference is required by the core pronunciation flow.
- Optional LLM/TTS integrations are documented as local-compatible services that users start separately.
- Failures for missing models, missing prerequisites, or unavailable local services are clear and actionable.

## Implementation Notes

- Keep the v1 packaging script scoped to `go/plugins/pronunciation-mcp`.
- Avoid unrelated plugin manager refactoring.
- Prefer portable POSIX shell compatible with macOS default shell behavior.
- Use conservative copy logic that explicitly excludes dependency/runtime artifacts.
- Keep current MCP tool contracts stable.
- Do not commit or package secrets from `.env`; copy `.env.example` and let users create `.env` locally.
