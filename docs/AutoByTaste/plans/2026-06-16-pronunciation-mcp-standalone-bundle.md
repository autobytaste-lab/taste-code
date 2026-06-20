# Pronunciation MCP Standalone Bundle Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a macOS-only standalone folder export for `go/plugins/pronunciation-mcp` that runs outside the TasteCode repo with local service code, UI source, model assets, validation scripts, and documentation.

**Architecture:** Add focused shell scripts inside `go/plugins/pronunciation-mcp/scripts/`: one source-side packager, one exported-bundle verifier, one standalone launcher, and two UI helpers. Keep the current Go MCP server and Python FastAPI service behavior stable, but make setup scripts skip model downloads when bundled models already exist. Document the standalone workflow in `STANDALONE.md` and verify it with shell-based fixture tests.

**Tech Stack:** POSIX/Bash shell on macOS, Go MCP binary, Python FastAPI service, Node/npm UI, existing plugin manifest and tests.

---

## Scope Check

The approved spec covers one coherent deliverable: a v1 macOS folder bundle for the existing pronunciation MCP plugin. It touches packaging, helper scripts, docs, and validation tests, but these pieces all support one testable feature. Keep implementation scoped to `go/plugins/pronunciation-mcp` plus tests/docs for that plugin.

## File Structure

- Create: `go/plugins/pronunciation-mcp/STANDALONE.md`
  - User guide for running the exported package without TasteCode.
- Create: `go/plugins/pronunciation-mcp/scripts/package_standalone.sh`
  - Source-side exporter that builds/verifies the binary, copies required files, copies model directories, writes `STANDALONE_MANIFEST.json`, and runs verification.
- Create: `go/plugins/pronunciation-mcp/scripts/verify_standalone.sh`
  - Bundle integrity checker used by both the packager and end users.
- Create: `go/plugins/pronunciation-mcp/scripts/start_standalone.sh`
  - Runtime convenience launcher for the exported folder.
- Create: `go/plugins/pronunciation-mcp/scripts/setup_ui.sh`
  - Installs UI npm dependencies in `ui/`.
- Create: `go/plugins/pronunciation-mcp/scripts/run_ui.sh`
  - Runs the local test UI.
- Modify: `go/plugins/pronunciation-mcp/scripts/setup_local_api.sh`
  - Add a no-redownload path when bundled required model directories exist.
- Create: `go/plugins/pronunciation-mcp/scripts/standalone_required_models.txt`
  - Required core model directory names for script reuse.
- Create: `go/plugins/pronunciation-mcp/scripts/standalone_optional_models.txt`
  - Optional AI model directory names for script reuse.
- Create: `go/plugins/pronunciation-mcp/scripts/tests/package_standalone_test.sh`
  - Shell fixture tests for packaging excludes and missing-model failures.
- Modify: `go/internal/plugin/plugin_test.go`
  - Add a lightweight test that required standalone scripts are present and executable in the bundled plugin.

## Shared Script Conventions

Use these conventions in every new shell script:

```bash
#!/usr/bin/env bash
set -euo pipefail
```

For plugin-root discovery in scripts that live under `scripts/`:

```bash
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PLUGIN_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
```

For user-facing errors:

```bash
fail() {
  echo "error: $*" >&2
  exit 1
}
```

---

### Task 1: Add model inventory files

**Files:**
- Create: `go/plugins/pronunciation-mcp/scripts/standalone_required_models.txt`
- Create: `go/plugins/pronunciation-mcp/scripts/standalone_optional_models.txt`

- [ ] **Step 1: Create required model inventory**

Create `go/plugins/pronunciation-mcp/scripts/standalone_required_models.txt` with exactly:

```text
whisper-large-v3-turbo
wav2vec2-large-960h-lv60-self
wav2vec2-finetuned-pronunciation-correction
```

- [ ] **Step 2: Create optional model inventory**

Create `go/plugins/pronunciation-mcp/scripts/standalone_optional_models.txt` with exactly:

```text
gemma-3n-E2B-it
Qwen2.5-VL-7B-Instruct
speecht5_tts
speecht5_hifigan
```

- [ ] **Step 3: Run inventory sanity check**

Run:

```bash
wc -l go/plugins/pronunciation-mcp/scripts/standalone_required_models.txt go/plugins/pronunciation-mcp/scripts/standalone_optional_models.txt
```

Expected: required file has `3` lines and optional file has `4` lines.

- [ ] **Step 4: Commit model inventories**

```bash
git -C . add go/plugins/pronunciation-mcp/scripts/standalone_required_models.txt go/plugins/pronunciation-mcp/scripts/standalone_optional_models.txt
git -C . commit -m "chore: define pronunciation standalone model inventory"
```

---

### Task 2: Add standalone verifier script

**Files:**
- Create: `go/plugins/pronunciation-mcp/scripts/verify_standalone.sh`

- [ ] **Step 1: Write verifier script**

Create `go/plugins/pronunciation-mcp/scripts/verify_standalone.sh`:

```bash
#!/usr/bin/env bash
set -euo pipefail

fail() {
  echo "error: $*" >&2
  exit 1
}

warn() {
  echo "warning: $*" >&2
}

usage() {
  cat <<'USAGE'
Usage: scripts/verify_standalone.sh [bundle-dir]

Checks a pronunciation-mcp standalone folder for required files, executable scripts,
model directories, and host prerequisites. Defaults to the parent directory of this
script when bundle-dir is omitted.
USAGE
}

if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
  usage
  exit 0
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEFAULT_BUNDLE_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
BUNDLE_DIR="${1:-$DEFAULT_BUNDLE_DIR}"
BUNDLE_DIR="$(cd "$BUNDLE_DIR" && pwd)"

[[ -d "$BUNDLE_DIR" ]] || fail "bundle directory does not exist: $BUNDLE_DIR"
[[ -f "$BUNDLE_DIR/plugin.json" ]] || fail "missing plugin.json"
[[ -f "$BUNDLE_DIR/README.md" ]] || fail "missing README.md"
[[ -f "$BUNDLE_DIR/STANDALONE.md" ]] || fail "missing STANDALONE.md"
[[ -f "$BUNDLE_DIR/.env.example" ]] || fail "missing .env.example"
[[ -x "$BUNDLE_DIR/bin/pronunciation-mcp" ]] || fail "missing executable bin/pronunciation-mcp"
[[ -f "$BUNDLE_DIR/python/requirements.txt" ]] || fail "missing python/requirements.txt"
[[ -d "$BUNDLE_DIR/python/pronunciation_api" ]] || fail "missing python/pronunciation_api"
[[ -f "$BUNDLE_DIR/ui/package.json" ]] || fail "missing ui/package.json"
[[ -f "$BUNDLE_DIR/ui/index.html" ]] || fail "missing ui/index.html"

for script in setup_local_api.sh run_local_api.sh start_standalone.sh setup_ui.sh run_ui.sh verify_standalone.sh; do
  [[ -x "$BUNDLE_DIR/scripts/$script" ]] || fail "missing executable scripts/$script"
done

REQUIRED_MODELS_FILE="$BUNDLE_DIR/scripts/standalone_required_models.txt"
OPTIONAL_MODELS_FILE="$BUNDLE_DIR/scripts/standalone_optional_models.txt"
[[ -f "$REQUIRED_MODELS_FILE" ]] || fail "missing scripts/standalone_required_models.txt"
[[ -f "$OPTIONAL_MODELS_FILE" ]] || fail "missing scripts/standalone_optional_models.txt"

while IFS= read -r model || [[ -n "$model" ]]; do
  [[ -n "$model" ]] || continue
  [[ -d "$BUNDLE_DIR/models/$model" ]] || fail "missing required model directory: models/$model"
done < "$REQUIRED_MODELS_FILE"

while IFS= read -r model || [[ -n "$model" ]]; do
  [[ -n "$model" ]] || continue
  [[ -d "$BUNDLE_DIR/models/$model" ]] || warn "optional model directory not present: models/$model"
done < "$OPTIONAL_MODELS_FILE"

for excluded in python/.venv ui/node_modules .pytest_cache .tmp; do
  [[ ! -e "$BUNDLE_DIR/$excluded" ]] || fail "excluded artifact is present: $excluded"
done

if find "$BUNDLE_DIR" -name '*.pid' -o -name '*.log' | grep -q .; then
  fail "bundle contains runtime PID/log files"
fi

for cmd in python3 ffmpeg node npm; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    warn "host prerequisite not found on PATH: $cmd"
  fi
done

if command -v python3 >/dev/null 2>&1; then
  python3 -m pip --version >/dev/null 2>&1 || warn "python3 is present but python3 -m pip is unavailable"
fi

if [[ ! -f "$BUNDLE_DIR/.env" ]]; then
  warn ".env is not present; copy .env.example to .env before runtime setup"
fi

if [[ -f "$BUNDLE_DIR/.env" ]] && ! grep -q 'PRONUNCIATION_MODEL_URL=http://127.0.0.1:18765/transcribe' "$BUNDLE_DIR/.env"; then
  warn ".env does not use the default local PRONUNCIATION_MODEL_URL"
fi

echo "standalone verification passed: $BUNDLE_DIR"
```

- [ ] **Step 2: Make verifier executable**

Run:

```bash
chmod +x go/plugins/pronunciation-mcp/scripts/verify_standalone.sh
```

- [ ] **Step 3: Run verifier against source plugin and confirm expected failure or warnings**

Run:

```bash
go/plugins/pronunciation-mcp/scripts/verify_standalone.sh go/plugins/pronunciation-mcp
```

Expected: it may fail if new standalone scripts are not created yet. The failure must name the first missing script, such as `missing executable scripts/start_standalone.sh`.

- [ ] **Step 4: Commit verifier**

```bash
git -C . add go/plugins/pronunciation-mcp/scripts/verify_standalone.sh
git -C . commit -m "feat: add pronunciation standalone verifier"
```

---

### Task 3: Add UI helper scripts

**Files:**
- Create: `go/plugins/pronunciation-mcp/scripts/setup_ui.sh`
- Create: `go/plugins/pronunciation-mcp/scripts/run_ui.sh`

- [ ] **Step 1: Create UI setup script**

Create `go/plugins/pronunciation-mcp/scripts/setup_ui.sh`:

```bash
#!/usr/bin/env bash
set -euo pipefail

fail() {
  echo "error: $*" >&2
  exit 1
}

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PLUGIN_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
UI_DIR="$PLUGIN_DIR/ui"

command -v node >/dev/null 2>&1 || fail "Node.js is required; install node before running UI setup"
command -v npm >/dev/null 2>&1 || fail "npm is required; install npm before running UI setup"
[[ -f "$UI_DIR/package.json" ]] || fail "missing ui/package.json at $UI_DIR"

cd "$UI_DIR"
if [[ -f package-lock.json ]]; then
  npm ci
else
  npm install
fi

echo "UI dependencies installed in $UI_DIR"
```

- [ ] **Step 2: Create UI run script**

Create `go/plugins/pronunciation-mcp/scripts/run_ui.sh`:

```bash
#!/usr/bin/env bash
set -euo pipefail

fail() {
  echo "error: $*" >&2
  exit 1
}

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PLUGIN_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
UI_DIR="$PLUGIN_DIR/ui"

command -v npm >/dev/null 2>&1 || fail "npm is required; install npm before running the UI"
[[ -f "$UI_DIR/package.json" ]] || fail "missing ui/package.json at $UI_DIR"
[[ -d "$UI_DIR/node_modules" ]] || fail "missing ui/node_modules; run scripts/setup_ui.sh first"

cd "$UI_DIR"
export VITE_PRONUNCIATION_API_URL="${VITE_PRONUNCIATION_API_URL:-http://127.0.0.1:18765}"
exec npm run dev -- --host 127.0.0.1
```

- [ ] **Step 3: Make UI scripts executable**

Run:

```bash
chmod +x go/plugins/pronunciation-mcp/scripts/setup_ui.sh go/plugins/pronunciation-mcp/scripts/run_ui.sh
```

- [ ] **Step 4: Run static syntax check**

Run:

```bash
bash -n go/plugins/pronunciation-mcp/scripts/setup_ui.sh
bash -n go/plugins/pronunciation-mcp/scripts/run_ui.sh
```

Expected: both commands exit 0 with no output.

- [ ] **Step 5: Commit UI scripts**

```bash
git -C . add go/plugins/pronunciation-mcp/scripts/setup_ui.sh go/plugins/pronunciation-mcp/scripts/run_ui.sh
git -C . commit -m "feat: add pronunciation standalone UI helpers"
```

---

### Task 4: Add standalone launcher

**Files:**
- Create: `go/plugins/pronunciation-mcp/scripts/start_standalone.sh`

- [ ] **Step 1: Create launcher script**

Create `go/plugins/pronunciation-mcp/scripts/start_standalone.sh`:

```bash
#!/usr/bin/env bash
set -euo pipefail

fail() {
  echo "error: $*" >&2
  exit 1
}

warn() {
  echo "warning: $*" >&2
}

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PLUGIN_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
PY_DIR="$PLUGIN_DIR/python"
VENV_DIR="${PRONUNCIATION_VENV_DIR:-$PY_DIR/.venv}"
API_HOST="${PRONUNCIATION_API_HOST:-127.0.0.1}"
API_PORT="${PRONUNCIATION_API_PORT:-18765}"
HEALTH_URL="http://$API_HOST:$API_PORT/health"

command -v python3 >/dev/null 2>&1 || fail "python3 is required; install Python 3 before starting standalone mode"
python3 -m pip --version >/dev/null 2>&1 || fail "python3 -m pip is required; install pip for Python 3"
command -v ffmpeg >/dev/null 2>&1 || fail "ffmpeg is required for phone audio normalization"
command -v node >/dev/null 2>&1 || warn "node is not on PATH; browser UI setup will not work until Node.js is installed"
command -v npm >/dev/null 2>&1 || warn "npm is not on PATH; browser UI setup will not work until npm is installed"

[[ -x "$PLUGIN_DIR/bin/pronunciation-mcp" ]] || fail "missing executable bin/pronunciation-mcp"
[[ -f "$PLUGIN_DIR/.env.example" ]] || fail "missing .env.example"
if [[ ! -f "$PLUGIN_DIR/.env" ]]; then
  cp "$PLUGIN_DIR/.env.example" "$PLUGIN_DIR/.env"
  echo "Created $PLUGIN_DIR/.env from .env.example"
fi

"$SCRIPT_DIR/verify_standalone.sh" "$PLUGIN_DIR"

if [[ ! -x "$VENV_DIR/bin/python" ]]; then
  fail "missing Python virtualenv at $VENV_DIR; run scripts/setup_local_api.sh first"
fi

cat <<INFO
Pronunciation MCP standalone bundle is ready.

Local API health URL:
  $HEALTH_URL

MCP stdio command for clients:
  $PLUGIN_DIR/bin/pronunciation-mcp

Browser UI commands:
  $PLUGIN_DIR/scripts/setup_ui.sh
  $PLUGIN_DIR/scripts/run_ui.sh

Optional local services not started by this launcher:
  Chat/LLM endpoint: ${LEARNING_CHAT_BASE_URL:-http://127.0.0.1:1234}
  TTS endpoint: ${LEARNING_TTS_BASE_URL:-http://127.0.0.1:8000}

Starting FastAPI service now. Press Ctrl-C to stop it.
INFO

exec "$SCRIPT_DIR/run_local_api.sh"
```

- [ ] **Step 2: Make launcher executable**

Run:

```bash
chmod +x go/plugins/pronunciation-mcp/scripts/start_standalone.sh
```

- [ ] **Step 3: Run syntax check**

Run:

```bash
bash -n go/plugins/pronunciation-mcp/scripts/start_standalone.sh
```

Expected: exits 0 with no output.

- [ ] **Step 4: Run launcher before setup to verify actionable failure**

Run:

```bash
go/plugins/pronunciation-mcp/scripts/start_standalone.sh
```

Expected if venv is absent: `error: missing Python virtualenv ... run scripts/setup_local_api.sh first`. If venv exists, stop the API with Ctrl-C after it starts.

- [ ] **Step 5: Commit launcher**

```bash
git -C . add go/plugins/pronunciation-mcp/scripts/start_standalone.sh
git -C . commit -m "feat: add pronunciation standalone launcher"
```

---

### Task 5: Make local API setup skip downloads when models are bundled

**Files:**
- Modify: `go/plugins/pronunciation-mcp/scripts/setup_local_api.sh`

- [ ] **Step 1: Inspect current setup script**

Run:

```bash
sed -n '1,120p' go/plugins/pronunciation-mcp/scripts/setup_local_api.sh
```

Expected: script creates venv, installs requirements, and always runs `PYTHONPATH="$PY_DIR" python -m pronunciation_api.download_model`.

- [ ] **Step 2: Replace the unconditional downloader tail**

In `go/plugins/pronunciation-mcp/scripts/setup_local_api.sh`, replace:

```bash
PYTHONPATH="$PY_DIR" python -m pronunciation_api.download_model
```

with:

```bash
REQUIRED_MODELS_FILE="$PLUGIN_DIR/scripts/standalone_required_models.txt"
missing_required_model=0
if [[ -f "$REQUIRED_MODELS_FILE" ]]; then
  while IFS= read -r model || [[ -n "$model" ]]; do
    [[ -n "$model" ]] || continue
    if [[ ! -d "$PLUGIN_DIR/models/$model" ]]; then
      missing_required_model=1
      echo "Missing required model directory: models/$model" >&2
    fi
  done < "$REQUIRED_MODELS_FILE"
fi

if [[ "${PRONUNCIATION_FORCE_MODEL_DOWNLOAD:-0}" == "1" || "$missing_required_model" == "1" ]]; then
  PYTHONPATH="$PY_DIR" python -m pronunciation_api.download_model
else
  echo "Required standalone model directories are present; skipping model download."
  echo "Set PRONUNCIATION_FORCE_MODEL_DOWNLOAD=1 to refresh model assets."
fi
```

- [ ] **Step 3: Run syntax check**

Run:

```bash
bash -n go/plugins/pronunciation-mcp/scripts/setup_local_api.sh
```

Expected: exits 0 with no output.

- [ ] **Step 4: Run setup in the source plugin if dependencies are acceptable**

Run only if it is acceptable to install/update the local venv:

```bash
cd go/plugins/pronunciation-mcp && scripts/setup_local_api.sh
```

Expected when required model directories exist: output includes `Required standalone model directories are present; skipping model download.`

- [ ] **Step 5: Commit setup change**

```bash
git -C . add go/plugins/pronunciation-mcp/scripts/setup_local_api.sh
git -C . commit -m "feat: skip bundled pronunciation model downloads"
```

---

### Task 6: Add source-side packaging script

**Files:**
- Create: `go/plugins/pronunciation-mcp/scripts/package_standalone.sh`

- [ ] **Step 1: Create packaging script**

Create `go/plugins/pronunciation-mcp/scripts/package_standalone.sh`:

```bash
#!/usr/bin/env bash
set -euo pipefail

fail() {
  echo "error: $*" >&2
  exit 1
}

warn() {
  echo "warning: $*" >&2
}

usage() {
  cat <<'USAGE'
Usage: scripts/package_standalone.sh <destination-dir>

Creates a macOS standalone pronunciation-mcp folder containing the Go MCP binary,
Python API source, UI source, scripts, docs, manifest, and local model assets.
USAGE
}

if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
  usage
  exit 0
fi

DEST="${1:-}"
[[ -n "$DEST" ]] || { usage >&2; exit 2; }

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PLUGIN_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
REPO_GO_DIR="$(cd "$PLUGIN_DIR/../.." && pwd)"

[[ "$(uname -s)" == "Darwin" ]] || fail "v1 standalone packaging supports macOS only"
[[ -f "$PLUGIN_DIR/plugin.json" ]] || fail "missing plugin.json; run from pronunciation-mcp source tree"
[[ -f "$PLUGIN_DIR/main.go" ]] || fail "missing main.go; run from pronunciation-mcp source tree"
[[ -f "$PLUGIN_DIR/.env.example" ]] || fail "missing .env.example"
[[ -f "$PLUGIN_DIR/STANDALONE.md" ]] || fail "missing STANDALONE.md"
[[ -f "$PLUGIN_DIR/README.md" ]] || fail "missing README.md"
[[ -d "$PLUGIN_DIR/python/pronunciation_api" ]] || fail "missing python/pronunciation_api"
[[ -f "$PLUGIN_DIR/python/requirements.txt" ]] || fail "missing python/requirements.txt"
[[ -f "$PLUGIN_DIR/ui/package.json" ]] || fail "missing ui/package.json"

DEST_PARENT="$(dirname "$DEST")"
mkdir -p "$DEST_PARENT"
DEST_PARENT="$(cd "$DEST_PARENT" && pwd)"
DEST_BASE="$(basename "$DEST")"
DEST="$DEST_PARENT/$DEST_BASE"

[[ "$DEST" != "$PLUGIN_DIR" ]] || fail "destination must not be the source plugin directory"
[[ "$DEST" != "$PLUGIN_DIR"/* ]] || fail "destination must not be inside the source plugin directory"

if [[ -e "$DEST" ]]; then
  fail "destination already exists: $DEST"
fi

REQUIRED_MODELS_FILE="$PLUGIN_DIR/scripts/standalone_required_models.txt"
OPTIONAL_MODELS_FILE="$PLUGIN_DIR/scripts/standalone_optional_models.txt"
[[ -f "$REQUIRED_MODELS_FILE" ]] || fail "missing scripts/standalone_required_models.txt"
[[ -f "$OPTIONAL_MODELS_FILE" ]] || fail "missing scripts/standalone_optional_models.txt"

while IFS= read -r model || [[ -n "$model" ]]; do
  [[ -n "$model" ]] || continue
  [[ -d "$PLUGIN_DIR/models/$model" ]] || fail "missing required model directory: models/$model"
done < "$REQUIRED_MODELS_FILE"

mkdir -p "$PLUGIN_DIR/bin"
if [[ ! -x "$PLUGIN_DIR/bin/pronunciation-mcp" ]]; then
  echo "Building bin/pronunciation-mcp for macOS..."
  (cd "$REPO_GO_DIR" && go build -o "$PLUGIN_DIR/bin/pronunciation-mcp" ./plugins/pronunciation-mcp)
fi
[[ -x "$PLUGIN_DIR/bin/pronunciation-mcp" ]] || fail "missing executable bin/pronunciation-mcp after build"

mkdir -p "$DEST"
mkdir -p "$DEST/bin" "$DEST/scripts" "$DEST/python" "$DEST/models" "$DEST/ui"

cp "$PLUGIN_DIR/plugin.json" "$DEST/plugin.json"
cp "$PLUGIN_DIR/README.md" "$DEST/README.md"
cp "$PLUGIN_DIR/STANDALONE.md" "$DEST/STANDALONE.md"
cp "$PLUGIN_DIR/.env.example" "$DEST/.env.example"
cp "$PLUGIN_DIR/bin/pronunciation-mcp" "$DEST/bin/pronunciation-mcp"
chmod +x "$DEST/bin/pronunciation-mcp"

for script in setup_local_api.sh run_local_api.sh start_standalone.sh setup_ui.sh run_ui.sh verify_standalone.sh package_standalone.sh; do
  [[ -f "$PLUGIN_DIR/scripts/$script" ]] || fail "missing scripts/$script"
  cp "$PLUGIN_DIR/scripts/$script" "$DEST/scripts/$script"
  chmod +x "$DEST/scripts/$script"
done
cp "$REQUIRED_MODELS_FILE" "$DEST/scripts/standalone_required_models.txt"
cp "$OPTIONAL_MODELS_FILE" "$DEST/scripts/standalone_optional_models.txt"

rsync -a --delete \
  --exclude '.venv' \
  --exclude '__pycache__' \
  --exclude '.pytest_cache' \
  "$PLUGIN_DIR/python/" "$DEST/python/"

rsync -a --delete \
  --exclude 'node_modules' \
  --exclude '.vite' \
  "$PLUGIN_DIR/ui/" "$DEST/ui/"

while IFS= read -r model || [[ -n "$model" ]]; do
  [[ -n "$model" ]] || continue
  rsync -a --delete "$PLUGIN_DIR/models/$model/" "$DEST/models/$model/"
done < "$REQUIRED_MODELS_FILE"

while IFS= read -r model || [[ -n "$model" ]]; do
  [[ -n "$model" ]] || continue
  if [[ -d "$PLUGIN_DIR/models/$model" ]]; then
    rsync -a --delete "$PLUGIN_DIR/models/$model/" "$DEST/models/$model/"
  else
    warn "optional model not found and not copied: models/$model"
  fi
done < "$OPTIONAL_MODELS_FILE"

cat > "$DEST/STANDALONE_MANIFEST.json" <<JSON
{
  "name": "pronunciation-mcp-standalone",
  "platform": "macos",
  "source_plugin": "pronunciation-mcp",
  "generated_at": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
  "mcp_command": "./bin/pronunciation-mcp",
  "local_api_url": "http://127.0.0.1:18765",
  "model_url": "http://127.0.0.1:18765/transcribe",
  "host_prerequisites": ["python3", "python3 -m pip", "ffmpeg", "node", "npm"],
  "required_models_file": "scripts/standalone_required_models.txt",
  "optional_models_file": "scripts/standalone_optional_models.txt"
}
JSON

find "$DEST" -name '.DS_Store' -delete
"$DEST/scripts/verify_standalone.sh" "$DEST"

echo "Standalone pronunciation MCP bundle created at: $DEST"
```

- [ ] **Step 2: Make packaging script executable**

Run:

```bash
chmod +x go/plugins/pronunciation-mcp/scripts/package_standalone.sh
```

- [ ] **Step 3: Run syntax check**

Run:

```bash
bash -n go/plugins/pronunciation-mcp/scripts/package_standalone.sh
```

Expected: exits 0 with no output.

- [ ] **Step 4: Run packaging to a temporary output**

Run:

```bash
rm -rf .tmp/pronunciation-standalone-test
go/plugins/pronunciation-mcp/scripts/package_standalone.sh .tmp/pronunciation-standalone-test
```

Expected: output ends with `Standalone pronunciation MCP bundle created at: .tmp/pronunciation-standalone-test`.

- [ ] **Step 5: Inspect temporary output excludes**

Run:

```bash
find .tmp/pronunciation-standalone-test \( -name node_modules -o -name .venv -o -name .pytest_cache -o -name '*.pid' -o -name '*.log' \) -print
```

Expected: no output.

- [ ] **Step 6: Commit packaging script**

```bash
git -C . add go/plugins/pronunciation-mcp/scripts/package_standalone.sh
git -C . commit -m "feat: package pronunciation standalone bundle"
```

---

### Task 7: Add standalone user documentation

**Files:**
- Create: `go/plugins/pronunciation-mcp/STANDALONE.md`
- Modify: `go/plugins/pronunciation-mcp/README.md`

- [ ] **Step 1: Create standalone guide**

Create `go/plugins/pronunciation-mcp/STANDALONE.md`:

```markdown
# Pronunciation MCP Standalone Bundle

This folder can run the pronunciation MCP plugin outside the TasteCode repository on macOS.

## Host prerequisites

Install these before setup:

- Python 3
- pip for Python 3 (`python3 -m pip --version`)
- ffmpeg
- Node.js
- npm

The package does not include a Python runtime, Python virtualenv, or `node_modules`.

## Included components

- `bin/pronunciation-mcp`: Go stdio MCP server.
- `python/pronunciation_api`: local FastAPI model service.
- `models/`: bundled local model assets.
- `ui/`: editable browser test UI source and optional built `dist` assets.
- `scripts/`: setup, run, verification, and UI helper scripts.
- `plugin.json`: MCP server manifest.

## Setup

From the bundle root:

```bash
scripts/verify_standalone.sh
scripts/setup_local_api.sh
scripts/setup_ui.sh
```

`setup_local_api.sh` creates `python/.venv` and installs Python dependencies. If required model directories are already bundled, it skips model downloads.

## Start the local API

```bash
scripts/start_standalone.sh
```

The launcher validates the bundle, checks prerequisites, and starts the FastAPI API at:

```text
http://127.0.0.1:18765
```

Health check:

```bash
curl http://127.0.0.1:18765/health
```

## MCP client command

Configure an MCP client to launch this command over stdio:

```text
/path/to/pronunciation-mcp-standalone/bin/pronunciation-mcp
```

Default model endpoint:

```text
PRONUNCIATION_MODEL_URL=http://127.0.0.1:18765/transcribe
```

## Browser UI

In a second terminal:

```bash
scripts/run_ui.sh
```

The UI uses the local API URL:

```text
http://127.0.0.1:18765
```

Override with:

```bash
VITE_PRONUNCIATION_API_URL=http://127.0.0.1:18765 scripts/run_ui.sh
```

## Local-only inference

The core pronunciation flow is local:

1. MCP client calls `pronunciation_check`.
2. `bin/pronunciation-mcp` sends audio bytes to `http://127.0.0.1:18765/transcribe`.
3. The Python API loads bundled models from `models/`.
4. The MCP server returns transcript scoring and feedback.

No hosted third-party inference is required for the core pronunciation flow.

## Optional LLM and TTS services

The bundle includes optional LLM, VLM, and TTS model directories when they were present at packaging time. The v1 launcher does not start separate OpenAI-compatible chat or TTS servers.

Default local endpoint expectations:

- Chat/LLM: `http://127.0.0.1:1234`
- TTS: `http://127.0.0.1:8000`

Start compatible local services separately if you need routes that depend on those endpoints. Routes with deterministic fallback behavior continue to use the fallback when the optional service is unavailable.

## Troubleshooting

### Missing Python virtualenv

Run:

```bash
scripts/setup_local_api.sh
```

### Missing required model directory

Recreate the standalone bundle from a source plugin that already has model assets under `models/`.

### FastAPI health check fails

Check whether port `18765` is already in use:

```bash
lsof -nP -iTCP:18765 -sTCP:LISTEN
```

Stop the conflicting process or set `PRONUNCIATION_API_PORT` consistently in `.env` and MCP configuration.

### UI setup fails

Check Node and npm:

```bash
node --version
npm --version
```

Then rerun:

```bash
scripts/setup_ui.sh
```

### Optional TTS or chat endpoint unavailable

Start a compatible local service at the configured endpoint, or use routes that do not require that optional service.
```

- [ ] **Step 2: Add standalone pointer to README**

In `go/plugins/pronunciation-mcp/README.md`, add this section near the top after the introductory paragraphs:

```markdown
## Standalone macOS folder bundle

This plugin can be exported as a macOS standalone folder that runs outside the TasteCode repository. The standalone package includes the Go MCP binary, Python FastAPI service source, UI source, scripts, docs, manifest, and bundled local model directories.

To create a bundle from this source tree:

```bash
scripts/package_standalone.sh /path/to/pronunciation-mcp-standalone
```

See `STANDALONE.md` for setup, launcher, MCP client, UI, and troubleshooting instructions.
```

- [ ] **Step 3: Run markdown grep checks**

Run:

```bash
grep -n "Standalone macOS folder bundle" go/plugins/pronunciation-mcp/README.md
grep -n "Host prerequisites" go/plugins/pronunciation-mcp/STANDALONE.md
```

Expected: both commands print a matching line.

- [ ] **Step 4: Commit docs**

```bash
git -C . add go/plugins/pronunciation-mcp/STANDALONE.md go/plugins/pronunciation-mcp/README.md
git -C . commit -m "docs: document pronunciation standalone bundle"
```

---

### Task 8: Add packaging fixture tests

**Files:**
- Create: `go/plugins/pronunciation-mcp/scripts/tests/package_standalone_test.sh`

- [ ] **Step 1: Create shell fixture test**

Create `go/plugins/pronunciation-mcp/scripts/tests/package_standalone_test.sh`:

```bash
#!/usr/bin/env bash
set -euo pipefail

fail() {
  echo "error: $*" >&2
  exit 1
}

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PLUGIN_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
WORK_DIR="$(mktemp -d)"
trap 'rm -rf "$WORK_DIR"' EXIT

assert_not_exists() {
  local path="$1"
  [[ ! -e "$path" ]] || fail "expected path to be absent: $path"
}

assert_exists() {
  local path="$1"
  [[ -e "$path" ]] || fail "expected path to exist: $path"
}

bash -n "$PLUGIN_DIR/scripts/package_standalone.sh"
bash -n "$PLUGIN_DIR/scripts/verify_standalone.sh"
bash -n "$PLUGIN_DIR/scripts/start_standalone.sh"
bash -n "$PLUGIN_DIR/scripts/setup_ui.sh"
bash -n "$PLUGIN_DIR/scripts/run_ui.sh"

OUT="$WORK_DIR/pronunciation-standalone"
"$PLUGIN_DIR/scripts/package_standalone.sh" "$OUT"

assert_exists "$OUT/plugin.json"
assert_exists "$OUT/STANDALONE.md"
assert_exists "$OUT/STANDALONE_MANIFEST.json"
assert_exists "$OUT/bin/pronunciation-mcp"
assert_exists "$OUT/python/pronunciation_api"
assert_exists "$OUT/ui/package.json"
assert_exists "$OUT/scripts/start_standalone.sh"
assert_exists "$OUT/scripts/verify_standalone.sh"
assert_exists "$OUT/models/whisper-large-v3-turbo"
assert_exists "$OUT/models/wav2vec2-large-960h-lv60-self"
assert_exists "$OUT/models/wav2vec2-finetuned-pronunciation-correction"

assert_not_exists "$OUT/python/.venv"
assert_not_exists "$OUT/ui/node_modules"
assert_not_exists "$OUT/.tmp"
assert_not_exists "$OUT/.pytest_cache"

if find "$OUT" -name '*.pid' -o -name '*.log' | grep -q .; then
  fail "export contains pid/log files"
fi

"$OUT/scripts/verify_standalone.sh" "$OUT"
echo "package_standalone_test passed"
```

- [ ] **Step 2: Make fixture test executable**

Run:

```bash
chmod +x go/plugins/pronunciation-mcp/scripts/tests/package_standalone_test.sh
```

- [ ] **Step 3: Run fixture test**

Run:

```bash
go/plugins/pronunciation-mcp/scripts/tests/package_standalone_test.sh
```

Expected: output ends with `package_standalone_test passed`.

- [ ] **Step 4: Commit fixture test**

```bash
git -C . add go/plugins/pronunciation-mcp/scripts/tests/package_standalone_test.sh
git -C . commit -m "test: cover pronunciation standalone packaging"
```

---

### Task 9: Add Go plugin test for standalone script presence

**Files:**
- Modify: `go/internal/plugin/plugin_test.go`

- [ ] **Step 1: Add script presence test**

Append this test to `go/internal/plugin/plugin_test.go`:

```go
func TestBundledPronunciationMCPStandaloneScriptsPresent(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	pluginRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "plugins", "pronunciation-mcp"))
	paths := []string{
		"STANDALONE.md",
		"scripts/package_standalone.sh",
		"scripts/verify_standalone.sh",
		"scripts/start_standalone.sh",
		"scripts/setup_ui.sh",
		"scripts/run_ui.sh",
		"scripts/standalone_required_models.txt",
		"scripts/standalone_optional_models.txt",
	}
	for _, rel := range paths {
		path := filepath.Join(pluginRoot, rel)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("missing pronunciation standalone asset %s: %v", rel, err)
		}
		if info.IsDir() {
			t.Fatalf("pronunciation standalone asset %s is a directory", rel)
		}
	}
	for _, rel := range []string{
		"scripts/package_standalone.sh",
		"scripts/verify_standalone.sh",
		"scripts/start_standalone.sh",
		"scripts/setup_ui.sh",
		"scripts/run_ui.sh",
	} {
		path := filepath.Join(pluginRoot, rel)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat executable standalone script %s: %v", rel, err)
		}
		if info.Mode()&0o111 == 0 {
			t.Fatalf("standalone script %s is not executable: mode %v", rel, info.Mode())
		}
	}
}
```

- [ ] **Step 2: Run the new Go test**

Run:

```bash
go test go/internal/plugin -run TestBundledPronunciationMCPStandaloneScriptsPresent -count=1
```

Expected: test passes.

- [ ] **Step 3: Run existing bundled pronunciation test**

Run:

```bash
go test go/internal/plugin -run TestBundledPronunciationMCPPluginManifestDiscovers -count=1
```

Expected: test passes.

- [ ] **Step 4: Commit Go test**

```bash
git -C . add go/internal/plugin/plugin_test.go
git -C . commit -m "test: require pronunciation standalone assets"
```

---

### Task 10: Full validation and cleanup

**Files:**
- Verify only; no planned source modifications unless validation reveals a defect in previous tasks.

- [ ] **Step 1: Run shell syntax checks for all standalone scripts**

Run:

```bash
for script in \
  go/plugins/pronunciation-mcp/scripts/package_standalone.sh \
  go/plugins/pronunciation-mcp/scripts/verify_standalone.sh \
  go/plugins/pronunciation-mcp/scripts/start_standalone.sh \
  go/plugins/pronunciation-mcp/scripts/setup_ui.sh \
  go/plugins/pronunciation-mcp/scripts/run_ui.sh \
  go/plugins/pronunciation-mcp/scripts/setup_local_api.sh \
  go/plugins/pronunciation-mcp/scripts/run_local_api.sh; do
  bash -n "$script"
done
```

Expected: exits 0 with no output.

- [ ] **Step 2: Run packaging fixture test**

Run:

```bash
go/plugins/pronunciation-mcp/scripts/tests/package_standalone_test.sh
```

Expected: output ends with `package_standalone_test passed`.

- [ ] **Step 3: Run Go plugin tests touched by this work**

Run:

```bash
go test go/internal/plugin -run 'TestBundledPronunciationMCP(PluginManifestDiscovers|StandaloneScriptsPresent)' -count=1
```

Expected: both tests pass.

- [ ] **Step 4: Build MCP binary explicitly**

Run:

```bash
cd go && go build -o go/plugins/pronunciation-mcp/bin/pronunciation-mcp ./plugins/pronunciation-mcp
```

Expected: exits 0 and writes executable binary.

- [ ] **Step 5: Create final temporary standalone bundle**

Run:

```bash
rm -rf .tmp/pronunciation-standalone-final
go/plugins/pronunciation-mcp/scripts/package_standalone.sh .tmp/pronunciation-standalone-final
```

Expected: verification passes and bundle path is printed.

- [ ] **Step 6: Run MCP binary status smoke manually if local MCP tooling is available**

If an MCP stdio smoke helper exists in the repo, run it against:

```text
.tmp/pronunciation-standalone-final/bin/pronunciation-mcp
```

Expected: `pronunciation_status` returns local endpoint settings and does not expose secrets. If no helper exists, record this as manually deferred and do not block completion on creating new MCP smoke tooling.

- [ ] **Step 7: Inspect git status**

Run:

```bash
git -C . status --short
```

Expected: only unrelated pre-existing working tree changes remain. New standalone implementation files should be committed.

- [ ] **Step 8: Final summary**

Report:

- package script path,
- standalone docs path,
- verification commands run,
- temporary bundle path,
- any optional model warnings,
- any pre-existing unrelated working tree changes left untouched.

## Self-Review

Spec coverage:

- Manual packaging script: Task 6.
- macOS-only folder bundle: Task 6 and Task 7.
- Go binary, Python source, UI source, docs, manifest, models: Task 6.
- Convenience launcher: Task 4.
- UI setup/run helpers: Task 3.
- Model download skip with bundled assets: Task 5.
- Validation and actionable failures: Task 2, Task 4, Task 6, Task 8.
- Standalone documentation: Task 7.
- Tests and acceptance checks: Task 8, Task 9, Task 10.
- No TasteCode repo needed after export: Task 6 copy layout and Task 7 docs.
- Optional LLM/TTS servers documented but not managed: Task 4 and Task 7.

Placeholder scan result: no `TBD`, `TODO`, `FIXME`, or unspecified implementation steps are intentionally present in this plan.

Type/name consistency:

- Script names match the spec and folder layout.
- Model inventory filenames are used consistently by setup, verifier, packager, and tests.
- Bundle metadata file name is consistently `STANDALONE_MANIFEST.json`.
