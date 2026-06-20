# Pixelle Video Auto-Generate Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make `/video pixelle topic="..."` submit a local Pixelle job when configured, otherwise bootstrap local Pixelle setup/config and explain the next action.

**Architecture:** Keep `/video` slash parsing thin and implement Pixelle lifecycle orchestration in `go/plugins/video/tools/video.py`. Add helper-backed local setup/config/submit operations, use session artifacts as the source of truth, and update docs/tests to make `pixelle` generate-if-ready while `pixelle_plan` remains safe.

**Tech Stack:** Python 3 standard library for the video plugin, POSIX shell helper generation, Go command registry tests, bundled TasteCode plugin manager tests.

---

## File structure

- Modify `go/plugins/video/tools/video.py`: Pixelle lifecycle helpers, action defaults, status model, session artifact fields, local submit handling, generated helper script.
- Modify `go/plugins/video/README.md`: command behavior and troubleshooting docs.
- Modify `go/plugins/video/plugin.json`: action descriptions for generate-if-ready vs plan-only behavior.
- Modify `go/internal/commands/slash_commands.go`: `/video help` examples only; keep command parsing thin.
- Modify `go/internal/commands/slash_commands_test.go`: update bundled end-to-end Pixelle expectations and add/adjust slash alias coverage.
- No new runtime dependency should be added.

---

### Task 1: Update slash command expectations and documentation strings

**Files:**
- Modify: `go/internal/commands/slash_commands.go`
- Modify: `go/internal/commands/slash_commands_test.go`

- [ ] **Step 1: Add Pixelle alias payload coverage**

In `go/internal/commands/slash_commands_test.go`, add these entries to the `tests` map inside `TestCommandRegistryVideoShortcutFriendlyAliases`:

```go
		`/video pixelle topic="hello"`:          {`"action": "pixelle"`, `"topic": "hello"`},
		`/video pixelle_plan topic="hello"`:     {`"action": "pixelle_plan"`, `"topic": "hello"`},
		`/video pixelle_run topic="hello"`:      {`"action": "pixelle_run"`, `"topic": "hello"`},
		`/video pixelle topic="hello" dry_run=true`: {`"action": "pixelle"`, `"topic": "hello"`, `"dry_run": true`},
```

- [ ] **Step 2: Run the alias test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/commands -run TestCommandRegistryVideoShortcutFriendlyAliases -count=1
```

Expected: PASS. This confirms the slash layer already stays thin and parses Pixelle commands correctly.

- [ ] **Step 3: Update `/video help` text**

In `go/internal/commands/slash_commands.go`, find `func (r *CommandRegistry) handleVideo`. Replace the Pixelle example lines in the help string with:

```text
  /video pixelle topic="hello"        # generate if local Pixelle is ready; bootstrap if not
  /video pixelle_plan topic="hello"   # planning only, no clone/run
  /video pixelle_check
  /video pixelle_setup
  /video pixelle_run topic="hello"
```

Keep the rest of the help text unchanged.

- [ ] **Step 4: Run command tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/commands -run 'TestCommandRegistryVideoShortcutFriendlyAliases|TestCommandRegistryVideoShortcutExecutesVideoPluginTool' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit Task 1**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/commands/slash_commands.go /Users/dev/autobytaste/taste-code/go/internal/commands/slash_commands_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover pixelle video slash aliases"
```

---

### Task 2: Add Python test harness commands for Pixelle behavior

**Files:**
- Modify: `go/plugins/video/tools/video.py`

This plugin currently has no separate Python test file. Use direct `python3 ...video.py '{json}'` commands as the executable tests for each behavior.

- [ ] **Step 1: Verify current plan-only behavior fails the new requirement**

Run:

```bash
WORK=/tmp/tastecode-pixelle-plan-check
rm -rf "$WORK"
python3 /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py '{"action":"pixelle","topic":"hello","workspace":"/tmp/tastecode-pixelle-plan-check"}' | tee /tmp/pixelle-current.json
python3 - <<'PY'
import json
p=json.load(open('/tmp/pixelle-current.json'))
assert p['ok'] is True
assert p['action'] == 'pixelle'
assert p['status'] != 'planned', p
PY
```

Expected before implementation: FAIL with `AssertionError` because current status is `planned`. This is the red test for changing `/video pixelle` default behavior.

- [ ] **Step 2: Verify `pixelle_plan` remains planning-only**

Run:

```bash
WORK=/tmp/tastecode-pixelle-plan-only
rm -rf "$WORK"
python3 /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py '{"action":"pixelle_plan","topic":"hello","workspace":"/tmp/tastecode-pixelle-plan-only","service_dir":"/tmp/tastecode-pixelle-plan-only/service"}' | tee /tmp/pixelle-plan-only.json
python3 - <<'PY'
import json, pathlib
p=json.load(open('/tmp/pixelle-plan-only.json'))
assert p['ok'] is True
assert p['status'] == 'planned', p
assert p['dry_run'] is True, p
assert not pathlib.Path('/tmp/tastecode-pixelle-plan-only/service/config.yaml').exists()
PY
```

Expected: PASS before and after implementation.

- [ ] **Step 3: Do not commit yet**

No files are changed in this task. Keep these commands available for later tasks.

---

### Task 3: Implement Pixelle lifecycle result helpers in `video.py`

**Files:**
- Modify: `go/plugins/video/tools/video.py`

- [ ] **Step 1: Add subprocess utility and redaction helpers**

In `go/plugins/video/tools/video.py`, near `redacted_env_names`, add:

```python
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
```

- [ ] **Step 2: Add checkout detection helper**

Below `run_pixelle_command`, add:

```python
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
```

- [ ] **Step 3: Add config creation helper**

Below `pixelle_checkout_state`, add:

```python
def ensure_pixelle_config(config_path: Path) -> dict:
    if config_path.exists():
        return {"created": False, "path": str(config_path), "status": "present"}
    config_path.parent.mkdir(parents=True, exist_ok=True)
    config_path.write_text(pixelle_config_example(), encoding="utf-8")
    return {"created": True, "path": str(config_path), "status": "created"}
```

- [ ] **Step 4: Add clone helper with test override support**

Below `ensure_pixelle_config`, add:

```python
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
```

- [ ] **Step 5: Run Python syntax check**

Run:

```bash
python3 -m py_compile /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py
```

Expected: PASS with no output.

- [ ] **Step 6: Commit Task 3**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add pixelle local lifecycle helpers"
```

---

### Task 4: Expand the generated Pixelle helper script

**Files:**
- Modify: `go/plugins/video/tools/video.py`

- [ ] **Step 1: Replace helper command cases**

In `write_pixelle_helper`, keep the existing shebang, `SERVICE_DIR`, `REPO_URL`, and `redact_env` function. Replace the `case` body with commands that include `ensure-checkout`, `ensure-config`, `submit`, and `watch`:

```sh
case "${1:-status}" in
  status)
    echo "Pixelle-Video helper status"
    echo "service_dir=$SERVICE_DIR"
    command -v git >/dev/null 2>&1 && echo "git=available" || echo "git=missing"
    command -v python3 >/dev/null 2>&1 && echo "python3=available" || echo "python3=missing"
    command -v docker >/dev/null 2>&1 && echo "docker=available" || echo "docker=missing"
    [ -d "$SERVICE_DIR/.git" ] && echo "checkout=present" || echo "checkout=missing"
    [ -f "$SERVICE_DIR/config.yaml" ] && echo "config=present" || echo "config=missing"
    redact_env
    ;;
  ensure-checkout)
    if [ -d "$SERVICE_DIR/.git" ]; then
      echo "checkout=present"
      exit 0
    fi
    if [ -e "$SERVICE_DIR" ]; then
      echo "checkout=invalid service_dir exists but is not a git checkout" >&2
      exit 3
    fi
    mkdir -p "$(dirname "$SERVICE_DIR")"
    git clone "$REPO_URL" "$SERVICE_DIR"
    ;;
  ensure-config)
    CONFIG_PATH="${2:-$SERVICE_DIR/config.yaml}"
    if [ -f "$CONFIG_PATH" ]; then
      echo "config=present path=$CONFIG_PATH"
      exit 0
    fi
    mkdir -p "$(dirname "$CONFIG_PATH")"
    cat > "$CONFIG_PATH" <<'YAML'
# Pixelle-Video config generated by TasteCode.
# Replace placeholders or set the referenced environment variables locally.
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
    echo "config=created path=$CONFIG_PATH"
    ;;
  submit)
    JOB_PATH="${2:-}"
    if [ -z "$JOB_PATH" ] || [ ! -f "$JOB_PATH" ]; then
      echo "usage: $0 submit <job.json>" >&2
      exit 2
    fi
    if [ -x "$SERVICE_DIR/tastecode-submit.sh" ]; then
      cd "$SERVICE_DIR" && ./tastecode-submit.sh "$JOB_PATH"
      exit $?
    fi
    if [ -x "$SERVICE_DIR/start_web.sh" ]; then
      echo "submit=manual_start_web job_path=$JOB_PATH"
      echo "Start Pixelle with: cd $SERVICE_DIR && ./start_web.sh"
      echo "Then submit job JSON through the Pixelle UI/API."
      exit 0
    fi
    echo "submit=manual job_path=$JOB_PATH"
    echo "No known non-blocking Pixelle submit command was found."
    exit 0
    ;;
  watch)
    echo "Watch Pixelle outputs/logs in $SERVICE_DIR/outputs or the session status.json."
    ;;
  dry-run-job)
    echo "job_path=${2:-}"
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
    if [ "${PIXELLE_HELPER_CONFIRM:-}" = "1" ] && [ -x "$SERVICE_DIR/start_web.sh" ]; then
      cd "$SERVICE_DIR" && ./start_web.sh
    fi
    ;;
  check-config)
    [ -f "${2:-$SERVICE_DIR/config.yaml}" ] && echo "config=present" || echo "config=missing"
    ;;
  *)
    echo "usage: $0 [status|ensure-checkout|ensure-config [config]|submit <job.json>|watch [id]|dry-run-job <job.json>|clone|install|start-web|check-config]" >&2
    exit 2
    ;;
esac
```

In the Python f-string, escape shell braces as needed, following the existing helper style.

- [ ] **Step 2: Run syntax check**

Run:

```bash
python3 -m py_compile /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py
```

Expected: PASS.

- [ ] **Step 3: Generate helper and inspect commands**

Run:

```bash
WORK=/tmp/tastecode-pixelle-helper
rm -rf "$WORK"
python3 /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py '{"action":"pixelle_setup","workspace":"/tmp/tastecode-pixelle-helper","service_dir":"/tmp/tastecode-pixelle-helper/service"}' >/tmp/pixelle-helper.json
HELPER=/tmp/tastecode-pixelle-helper/.planning/video/pixelle/bin/pixelle-helper
"$HELPER" status
"$HELPER" dry-run-job /tmp/missing-job.json
```

Expected: `status` prints checkout/config status. `dry-run-job` prints the job path without failing.

- [ ] **Step 4: Commit Task 4**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py
git -C /Users/dev/autobytaste/taste-code commit -m "feat: expand pixelle helper lifecycle commands"
```

---

### Task 5: Implement generate-if-ready behavior for `pixelle`

**Files:**
- Modify: `go/plugins/video/tools/video.py`

- [ ] **Step 1: Add local submit helper**

Near the other Pixelle helpers, add:

```python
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
```

- [ ] **Step 2: Change dry-run defaults and live flag**

Inside `create_pixelle_session`, replace:

```python
    dry_default = action in {"pixelle", "pixelle_plan", "pixelle_setup", "pixelle_check"}
    dry_run = pixelle_bool(input_data, "dry_run", dry_default)
    live_requested = action == "pixelle_run" or pixelle_bool(input_data, "run", False)
    if live_requested and not dry_run and not pixelle_bool(input_data, "confirm_live", False):
        fail("pixelle_run requires confirm_live=true or dry_run=true; no live generation was started")
```

with:

```python
    plan_only = action == "pixelle_plan"
    dry_default = action in {"pixelle_plan", "pixelle_setup", "pixelle_check"}
    dry_run = pixelle_bool(input_data, "dry_run", dry_default)
    live_requested = action in {"pixelle", "pixelle_run"} and not dry_run and not plan_only
```

This removes the old `confirm_live=true` gate for the local default while preserving `dry_run=true` and `pixelle_plan`.

- [ ] **Step 3: Add lifecycle decisions before writing status**

Inside `create_pixelle_session`, after `checks, warnings = pixelle_readiness(...)`, insert:

```python
    checkout_result = {"status": pixelle_checkout_state(service_dir), "attempted": False, "service_dir": str(service_dir)}
    config_result = {"status": "present" if config_path.exists() else "missing", "created": False, "path": str(config_path)}
    submit_result = None
    status_value = "planned"

    if action == "pixelle_check":
        status_value = "checked"
    elif action == "pixelle_setup":
        write_pixelle_helper(helper_path, service_dir)
        config_result = ensure_pixelle_config(config_path) if pixelle_bool(input_data, "create_config", False) else config_result
        status_value = "helper_ready"
    elif dry_run or plan_only:
        status_value = "planned"
    elif live_requested:
        checkout_result = ensure_pixelle_checkout(input_data, service_dir)
        if checkout_result.get("status") in {"missing", "invalid", "clone_failed"}:
            status_value = "setup_required"
        else:
            config_result = ensure_pixelle_config(config_path)
            if config_result.get("created"):
                status_value = "config_required"
            else:
                status_value = "pending_submit"
```

- [ ] **Step 4: Move job/status writing before submit and run submit after job exists**

Still in `create_pixelle_session`, remove the old `status_value = ...` block. Build `job` with additional fields:

```python
        "expected_output_dir": str(service_dir / "outputs"),
        "checkout": checkout_result,
        "config": config_result,
```

After writing `job_path`, if `status_value == "pending_submit"`, call:

```python
    if status_value == "pending_submit":
        submit_result = submit_pixelle_job(helper_path, job_path, session_dir, service_dir, input_data)
        status_value = submit_result["status"]
        job["submit"] = submit_result
        job["updated_at"] = utc_now()
        job_path.write_text(json.dumps(job, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
```

Then build `status_doc` with:

```python
        "checkout": checkout_result,
        "config": config_result,
        "submit": submit_result,
        "watch_command": f"{helper_path} watch {session}",
```

- [ ] **Step 5: Update returned JSON fields**

In the final `ok({...})`, include:

```python
        "checkout": checkout_result,
        "config": config_result,
        "submit": submit_result,
        "expected_output_dir": str(service_dir / "outputs"),
        "watch_command": f"{helper_path} watch {session}",
```

Replace the last next-step string with:

```python
            f"Rerun /video pixelle topic=\"{topic}\" after setup/config is ready" if status_value in {"setup_required", "config_required"} else f"{helper_path} watch {session}",
```

- [ ] **Step 6: Run the red test again with a fake local clone source**

Create a fake Pixelle repository and run `pixelle` against it:

```bash
FAKE=/tmp/fake-pixelle-repo
WORK=/tmp/tastecode-pixelle-autosetup
rm -rf "$FAKE" "$WORK"
mkdir -p "$FAKE"
cat > "$FAKE/README.md" <<'TXT'
Pixelle-Video fake repo
TXT
git -C "$FAKE" init
git -C "$FAKE" add README.md
git -C "$FAKE" commit -m init
python3 /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py "{\"action\":\"pixelle\",\"topic\":\"hello\",\"workspace\":\"$WORK\",\"service_dir\":\"$WORK/service\",\"repo_url\":\"$FAKE\"}" | tee /tmp/pixelle-autosetup.json
python3 - <<'PY'
import json, pathlib
p=json.load(open('/tmp/pixelle-autosetup.json'))
assert p['ok'] is True
assert p['status'] in {'config_required','setup_required'}, p
assert p['dry_run'] is False, p
assert p['live_requested'] is True, p
assert pathlib.Path('/tmp/tastecode-pixelle-autosetup/service/.git').exists()
assert pathlib.Path('/tmp/tastecode-pixelle-autosetup/service/config.yaml').exists()
PY
```

Expected after implementation: PASS.

- [ ] **Step 7: Verify `dry_run=true` remains planned**

Run:

```bash
WORK=/tmp/tastecode-pixelle-dryrun
rm -rf "$WORK"
python3 /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py '{"action":"pixelle","topic":"hello","dry_run":true,"workspace":"/tmp/tastecode-pixelle-dryrun","service_dir":"/tmp/tastecode-pixelle-dryrun/service"}' | tee /tmp/pixelle-dryrun.json
python3 - <<'PY'
import json, pathlib
p=json.load(open('/tmp/pixelle-dryrun.json'))
assert p['status'] == 'planned', p
assert p['dry_run'] is True, p
assert p['live_requested'] is False, p
assert not pathlib.Path('/tmp/tastecode-pixelle-dryrun/service').exists()
PY
```

Expected: PASS.

- [ ] **Step 8: Commit Task 5**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py
git -C /Users/dev/autobytaste/taste-code commit -m "feat: make pixelle generate when local backend is ready"
```

---

### Task 6: Add submit success and failure executable tests

**Files:**
- Modify: `go/plugins/video/tools/video.py` only if tests reveal a defect.

- [ ] **Step 1: Test submit success with a stub Pixelle checkout**

Run:

```bash
WORK=/tmp/tastecode-pixelle-submit-ok
rm -rf "$WORK"
mkdir -p "$WORK/service"
git -C "$WORK/service" init
cat > "$WORK/service/README.md" <<'TXT'
Fake Pixelle checkout
TXT
cat > "$WORK/service/config.yaml" <<'YAML'
llm:
  api_key_env: OPENAI_API_KEY
YAML
cat > "$WORK/service/tastecode-submit.sh" <<'SH'
#!/bin/sh
set -eu
echo "job_id=fake-job-123"
echo "output=outputs/fake-job-123.mp4"
SH
chmod +x "$WORK/service/tastecode-submit.sh"
python3 /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py "{\"action\":\"pixelle\",\"topic\":\"hello\",\"workspace\":\"$WORK\",\"service_dir\":\"$WORK/service\"}" | tee /tmp/pixelle-submit-ok.json
python3 - <<'PY'
import json, pathlib
p=json.load(open('/tmp/pixelle-submit-ok.json'))
assert p['status'] == 'submitted', p
assert p['submit']['ok'] is True, p
assert 'fake-job-123' in p['submit']['stdout'], p
assert pathlib.Path(p['submit']['log_path']).exists(), p
PY
```

Expected: PASS.

- [ ] **Step 2: Test submit failure with a stub Pixelle checkout**

Run:

```bash
WORK=/tmp/tastecode-pixelle-submit-fail
rm -rf "$WORK"
mkdir -p "$WORK/service"
git -C "$WORK/service" init
cat > "$WORK/service/README.md" <<'TXT'
Fake Pixelle checkout
TXT
cat > "$WORK/service/config.yaml" <<'YAML'
llm:
  api_key_env: OPENAI_API_KEY
YAML
cat > "$WORK/service/tastecode-submit.sh" <<'SH'
#!/bin/sh
set -eu
echo "submission failed: fake" >&2
exit 42
SH
chmod +x "$WORK/service/tastecode-submit.sh"
python3 /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py "{\"action\":\"pixelle\",\"topic\":\"hello\",\"workspace\":\"$WORK\",\"service_dir\":\"$WORK/service\"}" | tee /tmp/pixelle-submit-fail.json
python3 - <<'PY'
import json, pathlib
p=json.load(open('/tmp/pixelle-submit-fail.json'))
assert p['status'] == 'submit_failed', p
assert p['submit']['ok'] is False, p
assert p['submit']['returncode'] == 42, p
assert pathlib.Path(p['submit']['log_path']).exists(), p
PY
```

Expected: PASS.

- [ ] **Step 3: Fix any defects discovered by these executable tests**

If either test fails, update `go/plugins/video/tools/video.py` only in the smallest way needed. Re-run both commands until they pass.

- [ ] **Step 4: Commit Task 6 if code changed**

If Step 3 changed code, run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py
git -C /Users/dev/autobytaste/taste-code commit -m "fix: handle pixelle submit outcomes"
```

If no code changed, skip the commit.

---

### Task 7: Update Go bundled plugin end-to-end expectations

**Files:**
- Modify: `go/internal/commands/slash_commands_test.go`

- [ ] **Step 1: Update Pixelle output expectations**

In `TestCommandRegistryVideoShortcutUsesBundledPluginEndToEnd`, replace the Pixelle expectation list:

```go
	for _, want := range []string{"Video Pixelle", "Action          pixelle", "Status          planned", "Session dir", "Job", "Next"} {
```

with:

```go
	for _, want := range []string{"Video Pixelle", "Action          pixelle", "Status", "Session dir", "Job", "Next"} {
```

Then add checks that the new default is not a dry-run plan:

```go
	if strings.Contains(pixelle, "Dry run         true") || strings.Contains(pixelle, "Live requested  false") {
		t.Fatalf("plain /video pixelle should not default to a dry-run plan:\n%s", pixelle)
	}
```

- [ ] **Step 2: Add an explicit plan-only assertion**

After the plain Pixelle block, add:

```go
	pixellePlan, err := reg.Execute(`/video pixelle_plan topic="hello"`)
	if err != nil {
		t.Fatalf("execute /video pixelle_plan: %v", err)
	}
	for _, want := range []string{"Video Pixelle", "Action          pixelle_plan", "Status          planned", "Dry run         true"} {
		if !strings.Contains(pixellePlan, want) {
			t.Fatalf("unexpected pixelle_plan output missing %q:\n%s", want, pixellePlan)
		}
	}
```

- [ ] **Step 3: Run updated Go test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/commands -run TestCommandRegistryVideoShortcutUsesBundledPluginEndToEnd -count=1
```

Expected: PASS.

- [ ] **Step 4: Commit Task 7**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/commands/slash_commands_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "test: update pixelle auto-generate command expectations"
```

---

### Task 8: Update plugin metadata and README

**Files:**
- Modify: `go/plugins/video/plugin.json`
- Modify: `go/plugins/video/README.md`

- [ ] **Step 1: Update plugin action descriptions**

In `go/plugins/video/plugin.json`, update the Pixelle action descriptions:

- `pixelle_plan` / `pixelle`: distinguish generate-if-ready from planning-only. If the existing action id is `pixelle_plan` with action `pixelle`, change the label/description so users understand it may generate.
- `pixelle_setup`: mention helper/config setup.
- `pixelle_check`: mention readiness-only.
- `pixelle_run`: mention explicit generation alias.

Use wording like:

```json
"description": "Generate with local Pixelle when configured; otherwise bootstrap checkout/config and show next steps."
```

For a planning-only UI action, prefer action `pixelle_plan` and description:

```json
"description": "Scaffold a Pixelle-Video job without cloning, configuring, or generating."
```

- [ ] **Step 2: Update README examples**

In `go/plugins/video/README.md`, update the Pixelle examples to include:

```text
/video pixelle topic="Why reading changes your brain"
/video pixelle_plan topic="Why reading changes your brain"
/video pixelle topic="Why reading changes your brain" dry_run=true
/video pixelle_setup service_dir="$HOME/.tastecode/services/pixelle-video"
/video pixelle_check
/video pixelle_run topic="Launch teaser"
```

- [ ] **Step 3: Update troubleshooting text**

In the Pixelle troubleshooting section, change `service dir missing` text to say plain `/video pixelle` attempts an auto-clone, while `pixelle_plan` and `pixelle_check` do not. Change `pixelle_run without dry_run=true requires confirm_live=true` to state that local generation no longer requires `confirm_live=true`, and `dry_run=true` forces preview/planning only.

- [ ] **Step 4: Validate JSON**

Run:

```bash
python3 -m json.tool /Users/dev/autobytaste/taste-code/go/plugins/video/plugin.json >/tmp/video-plugin-json.txt
```

Expected: PASS with no stderr.

- [ ] **Step 5: Commit Task 8**

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/video/plugin.json /Users/dev/autobytaste/taste-code/go/plugins/video/README.md
git -C /Users/dev/autobytaste/taste-code commit -m "docs: update pixelle generate-if-ready workflow"
```

---

### Task 9: Final verification

**Files:**
- No planned modifications.

- [ ] **Step 1: Run Python compile check**

```bash
python3 -m py_compile /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py
```

Expected: PASS.

- [ ] **Step 2: Run core Pixelle executable checks**

```bash
WORK=/tmp/tastecode-pixelle-final-dryrun
rm -rf "$WORK"
python3 /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py '{"action":"pixelle","topic":"hello","dry_run":true,"workspace":"/tmp/tastecode-pixelle-final-dryrun","service_dir":"/tmp/tastecode-pixelle-final-dryrun/service"}' >/tmp/pixelle-final-dryrun.json
python3 - <<'PY'
import json
p=json.load(open('/tmp/pixelle-final-dryrun.json'))
assert p['status'] == 'planned', p
assert p['dry_run'] is True, p
PY
```

Expected: PASS.

- [ ] **Step 3: Run Go command tests**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/commands -run 'VideoShortcut' -count=1
```

Expected: PASS.

- [ ] **Step 4: Run broader Go smoke tests**

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/commands ./internal/webui -count=1
```

Expected: PASS.

- [ ] **Step 5: Inspect git status**

```bash
git -C /Users/dev/autobytaste/taste-code status --short
```

Expected: only intentional changes from committed tasks or pre-existing unrelated workspace changes. No uncommitted files from `/tmp` should appear.

- [ ] **Step 6: Commit any final verification-only fixes**

If Step 1-4 reveal a small fix, apply it, rerun affected tests, then commit:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/video/tools/video.py /Users/dev/autobytaste/taste-code/go/plugins/video/plugin.json /Users/dev/autobytaste/taste-code/go/plugins/video/README.md /Users/dev/autobytaste/taste-code/go/internal/commands/slash_commands.go /Users/dev/autobytaste/taste-code/go/internal/commands/slash_commands_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "fix: stabilize pixelle auto-generation workflow"
```

If no fixes are needed, do not create a commit.
