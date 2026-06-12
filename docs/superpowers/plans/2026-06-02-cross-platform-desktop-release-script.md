# Cross-Platform Desktop Release Script Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a script-first desktop release system where local users and GitHub Actions call `scripts/build_release.sh` with a validated `.env.release` spec and receive normalized artifacts, checksum files, and `release.json`.

**Architecture:** Add one universal bash entry point that owns `.env.release` loading, validation, host checks, artifact naming, helper dispatch, checksum generation, and metadata generation. Keep platform helpers focused on native build mechanics: add bash helpers for Windows and Ubuntu, and adapt the existing macOS helper to write the normalized artifact path expected by the universal script. Update GitHub Actions to generate `.env.release` per matrix job and upload from `TASTECODE_RELEASE_OUTPUT_DIR`.

**Tech Stack:** Bash, PowerShell wrapper for existing Windows build logic, Flutter desktop builds, Go runtime build, GitHub Actions, Python one-file test harness for script validation.

---

## File structure

- Create `scripts/build_release.sh`
  - Universal public release entry point.
  - Loads repo-root `.env.release`.
  - Validates release kind, platform, architecture, package, version, output directory, and host OS.
  - Computes normalized artifact name.
  - Exports `TASTECODE_RELEASE_ARTIFACT_NAME` and `TASTECODE_RELEASE_ARTIFACT_PATH` for helper scripts.
  - Allows test-only helper override via `TASTECODE_RELEASE_HELPER_DIR` so validation and dispatch can be tested without native builds.
  - Dispatches to one platform helper.
  - Generates `.sha256` and `release.json` after the artifact exists.

- Create `scripts/build_windows_desktop_release.sh`
  - Bash helper for Windows desktop release builds.
  - Requires a Windows host.
  - Invokes existing `scripts/build_windows_desktop_release.ps1` with `-Arch`, `-OutputDir`, and an added `-Version` parameter.
  - Copies the final Inno installer to `TASTECODE_RELEASE_ARTIFACT_PATH` with the normalized `.exe` name.

- Modify `scripts/build_windows_desktop_release.ps1`
  - Add optional `[string]$Version` parameter.
  - Keep current pubspec fallback only when the parameter is empty.
  - Keep existing native Windows build behavior intact.

- Modify `scripts/build_macos_desktop_release.sh`
  - Accept `TASTECODE_RELEASE_OUTPUT_DIR`, `TASTECODE_RELEASE_VERSION`, `TASTECODE_RELEASE_ARCH`, and `TASTECODE_RELEASE_ARTIFACT_PATH` from the universal script.
  - Convert `x64` to Go `amd64` and native `x86_64` where needed.
  - Produce the normalized `.zip` artifact path expected by `scripts/build_release.sh`.

- Create `scripts/build_ubuntu_desktop_release.sh`
  - Bash helper for Ubuntu desktop `.deb` release builds.
  - Builds the Go runtime for Linux with `GOARCH=amd64` or `arm64`.
  - Builds the Flutter Linux desktop release.
  - Creates a minimal Debian package containing the Flutter release bundle under `/opt/tastecode` and a launcher at `/usr/bin/tastecode`.
  - Writes the final normalized `.deb` artifact to `TASTECODE_RELEASE_ARTIFACT_PATH`.

- Create `scripts/test_build_release.py`
  - Python test harness for release script validation and metadata behavior.
  - Uses a temporary workspace by copying `scripts/build_release.sh` and creating stub platform helpers.
  - Tests validation, helper dispatch, artifact naming, checksum generation, and `release.json` generation without running native builds.

- Modify `Makefile`
  - Add the release scripts to `check-scripts` syntax checks.
  - Add `check-release-scripts` target that runs `python3 scripts/test_build_release.py`.
  - Include `check-release-scripts` in `check`.

- Modify `.github/workflows/release.yml`
  - Keep existing Go binary job unchanged unless the implementer intentionally separates runtime-only and desktop release concerns.
  - Replace the single macOS desktop job with a desktop matrix for Windows, macOS, and Ubuntu x64/arm64.
  - Each matrix job writes `.env.release`, calls `scripts/build_release.sh`, uploads `dist/releases/*`, and lets workflow release upload happen outside the script.

---

### Task 1: Add universal release script validation and metadata generation

**Files:**
- Create: `scripts/build_release.sh`
- Test: `scripts/test_build_release.py`

- [ ] **Step 1: Write failing Python tests for missing env, invalid env, dispatch, checksum, and metadata**

Create `scripts/test_build_release.py` with this initial test harness:

```python
#!/usr/bin/env python3
import hashlib
import json
import os
import shutil
import stat
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SOURCE_SCRIPT = ROOT / "scripts" / "build_release.sh"


def write_file(path: Path, text: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")


def make_executable(path: Path) -> None:
    mode = path.stat().st_mode
    path.chmod(mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)


def make_workspace() -> Path:
    temp = Path(tempfile.mkdtemp(prefix="tastecode-release-test-"))
    (temp / "scripts").mkdir()
    shutil.copy2(SOURCE_SCRIPT, temp / "scripts" / "build_release.sh")
    make_executable(temp / "scripts" / "build_release.sh")
    return temp


def write_env(workspace: Path, **values: str) -> None:
    defaults = {
        "TASTECODE_RELEASE_KIND": "desktop",
        "TASTECODE_RELEASE_PLATFORM": "ubuntu",
        "TASTECODE_RELEASE_ARCH": "x64",
        "TASTECODE_RELEASE_PACKAGE": "deb",
        "TASTECODE_RELEASE_VERSION": "1.2.3",
        "TASTECODE_RELEASE_OUTPUT_DIR": "dist/releases",
    }
    defaults.update(values)
    write_file(workspace / ".env.release", "\n".join(f"{key}={value}" for key, value in defaults.items()) + "\n")


def write_stub_helper(workspace: Path, platform: str, extension: str) -> Path:
    helper_dir = workspace / "stub-helpers"
    helper_dir.mkdir(exist_ok=True)
    helper = helper_dir / f"build_{platform}_desktop_release.sh"
    write_file(
        helper,
        "#!/usr/bin/env bash\n"
        "set -euo pipefail\n"
        "echo \"helper:$TASTECODE_RELEASE_PLATFORM:$TASTECODE_RELEASE_ARCH:$TASTECODE_RELEASE_PACKAGE\" > \"$TASTECODE_RELEASE_OUTPUT_DIR/helper.log\"\n"
        "case \"$TASTECODE_RELEASE_ARTIFACT_PATH\" in\n"
        f"  *{extension}) ;;\n"
        "  *) echo \"bad artifact path: $TASTECODE_RELEASE_ARTIFACT_PATH\" >&2; exit 44 ;;\n"
        "esac\n"
        "printf 'artifact for %s/%s/%s\\n' \"$TASTECODE_RELEASE_PLATFORM\" \"$TASTECODE_RELEASE_ARCH\" \"$TASTECODE_RELEASE_PACKAGE\" > \"$TASTECODE_RELEASE_ARTIFACT_PATH\"\n",
    )
    make_executable(helper)
    return helper_dir


def run_release(workspace: Path, helper_dir: Path | None = None, extra_env: dict[str, str] | None = None) -> subprocess.CompletedProcess[str]:
    env = os.environ.copy()
    if helper_dir is not None:
        env["TASTECODE_RELEASE_HELPER_DIR"] = str(helper_dir)
    if extra_env:
        env.update(extra_env)
    return subprocess.run(
        ["bash", str(workspace / "scripts" / "build_release.sh")],
        cwd=workspace,
        env=env,
        text=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
    )


def assert_failed(result: subprocess.CompletedProcess[str], needle: str) -> None:
    if result.returncode == 0:
        raise AssertionError(f"expected failure, got success\nstdout={result.stdout}\nstderr={result.stderr}")
    combined = result.stdout + result.stderr
    if needle not in combined:
        raise AssertionError(f"expected {needle!r} in output\nstdout={result.stdout}\nstderr={result.stderr}")


def assert_success(result: subprocess.CompletedProcess[str]) -> None:
    if result.returncode != 0:
        raise AssertionError(f"expected success\nstdout={result.stdout}\nstderr={result.stderr}")


def test_missing_env_fails() -> None:
    workspace = make_workspace()
    result = run_release(workspace)
    assert_failed(result, ".env.release not found")


def test_invalid_version_fails() -> None:
    workspace = make_workspace()
    write_env(workspace, TASTECODE_RELEASE_VERSION="v1.2.3")
    result = run_release(workspace, extra_env={"TASTECODE_RELEASE_SKIP_HOST_CHECK": "1"})
    assert_failed(result, "expected MAJOR.MINOR.PATCH")


def test_invalid_package_combination_fails() -> None:
    workspace = make_workspace()
    write_env(workspace, TASTECODE_RELEASE_PLATFORM="windows", TASTECODE_RELEASE_PACKAGE="deb")
    result = run_release(workspace, extra_env={"TASTECODE_RELEASE_SKIP_HOST_CHECK": "1"})
    assert_failed(result, "invalid package")


def test_valid_ubuntu_dispatch_generates_checksum_and_release_json() -> None:
    workspace = make_workspace()
    write_env(workspace)
    helper_dir = write_stub_helper(workspace, "ubuntu", ".deb")
    result = run_release(workspace, helper_dir, {"TASTECODE_RELEASE_SKIP_HOST_CHECK": "1"})
    assert_success(result)

    output_dir = workspace / "dist" / "releases"
    artifact = output_dir / "tastecode-1.2.3-ubuntu-x64-deb.deb"
    checksum = output_dir / "tastecode-1.2.3-ubuntu-x64-deb.deb.sha256"
    metadata = output_dir / "release.json"
    if not artifact.exists():
        raise AssertionError(f"missing artifact: {artifact}")
    if not checksum.exists():
        raise AssertionError(f"missing checksum: {checksum}")
    digest = hashlib.sha256(artifact.read_bytes()).hexdigest()
    if not checksum.read_text(encoding="utf-8").startswith(digest):
        raise AssertionError("checksum file does not start with artifact sha256")
    data = json.loads(metadata.read_text(encoding="utf-8"))
    assert data["kind"] == "desktop"
    assert data["platform"] == "ubuntu"
    assert data["arch"] == "x64"
    assert data["package"] == "deb"
    assert data["version"] == "1.2.3"
    assert data["artifacts"][0]["path"] == "tastecode-1.2.3-ubuntu-x64-deb.deb"
    assert data["artifacts"][0]["sha256"] == digest


def test_windows_artifact_name_uses_exe_extension() -> None:
    workspace = make_workspace()
    write_env(
        workspace,
        TASTECODE_RELEASE_PLATFORM="windows",
        TASTECODE_RELEASE_ARCH="arm64",
        TASTECODE_RELEASE_PACKAGE="installer",
    )
    helper_dir = write_stub_helper(workspace, "windows", ".exe")
    result = run_release(workspace, helper_dir, {"TASTECODE_RELEASE_SKIP_HOST_CHECK": "1"})
    assert_success(result)
    artifact = workspace / "dist" / "releases" / "tastecode-1.2.3-windows-arm64-installer.exe"
    if not artifact.exists():
        raise AssertionError(f"missing artifact: {artifact}")


def test_macos_artifact_name_uses_zip_extension() -> None:
    workspace = make_workspace()
    write_env(
        workspace,
        TASTECODE_RELEASE_PLATFORM="macos",
        TASTECODE_RELEASE_ARCH="arm64",
        TASTECODE_RELEASE_PACKAGE="app",
    )
    helper_dir = write_stub_helper(workspace, "macos", ".zip")
    result = run_release(workspace, helper_dir, {"TASTECODE_RELEASE_SKIP_HOST_CHECK": "1"})
    assert_success(result)
    artifact = workspace / "dist" / "releases" / "tastecode-1.2.3-macos-arm64-app.zip"
    if not artifact.exists():
        raise AssertionError(f"missing artifact: {artifact}")


def main() -> int:
    tests = [name for name in sorted(globals()) if name.startswith("test_")]
    failed = 0
    for name in tests:
        try:
            globals()[name]()
            print(f"PASS {name}")
        except Exception as exc:
            failed += 1
            print(f"FAIL {name}: {exc}", file=sys.stderr)
    return 1 if failed else 0


if __name__ == "__main__":
    raise SystemExit(main())
```

- [ ] **Step 2: Run test to verify it fails before the universal script exists**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/test_build_release.py
```

Expected: FAIL because `scripts/build_release.sh` does not exist yet.

- [ ] **Step 3: Implement `scripts/build_release.sh`**

Create `scripts/build_release.sh`:

```bash
#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
ENV_FILE="$ROOT/.env.release"
APP_NAME="tastecode"

error() {
  echo "error: $*" >&2
  exit 1
}

require_value() {
  local name="$1"
  local value="${!name:-}"
  if [[ -z "$value" ]]; then
    error "$name is required"
  fi
}

if [[ ! -f "$ENV_FILE" ]]; then
  error ".env.release not found at repo root"
fi

set -a
# shellcheck disable=SC1090
source "$ENV_FILE"
set +a

required=(
  TASTECODE_RELEASE_KIND
  TASTECODE_RELEASE_PLATFORM
  TASTECODE_RELEASE_ARCH
  TASTECODE_RELEASE_PACKAGE
  TASTECODE_RELEASE_VERSION
  TASTECODE_RELEASE_OUTPUT_DIR
)
for name in "${required[@]}"; do
  require_value "$name"
done

case "$TASTECODE_RELEASE_KIND" in
  desktop) ;;
  *) error "unsupported TASTECODE_RELEASE_KIND \"$TASTECODE_RELEASE_KIND\"; expected: desktop" ;;
esac

case "$TASTECODE_RELEASE_PLATFORM" in
  windows|macos|ubuntu) ;;
  *) error "unsupported TASTECODE_RELEASE_PLATFORM \"$TASTECODE_RELEASE_PLATFORM\"; expected one of: windows, macos, ubuntu" ;;
esac

case "$TASTECODE_RELEASE_ARCH" in
  x64|arm64) ;;
  *) error "unsupported architecture \"$TASTECODE_RELEASE_ARCH\"; expected one of: x64, arm64" ;;
esac

case "$TASTECODE_RELEASE_PLATFORM:$TASTECODE_RELEASE_PACKAGE" in
  windows:installer) extension="exe" ;;
  macos:app) extension="zip" ;;
  ubuntu:deb) extension="deb" ;;
  windows:*) error "invalid package \"$TASTECODE_RELEASE_PACKAGE\" for platform \"windows\"; expected \"installer\"" ;;
  macos:*) error "invalid package \"$TASTECODE_RELEASE_PACKAGE\" for platform \"macos\"; expected \"app\"" ;;
  ubuntu:*) error "invalid package \"$TASTECODE_RELEASE_PACKAGE\" for platform \"ubuntu\"; expected \"deb\"" ;;
  *) error "invalid release platform/package combination" ;;
esac

if [[ ! "$TASTECODE_RELEASE_VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  error "invalid TASTECODE_RELEASE_VERSION \"$TASTECODE_RELEASE_VERSION\"; expected MAJOR.MINOR.PATCH"
fi

host="$(uname -s | tr '[:upper:]' '[:lower:]')"
if [[ "${TASTECODE_RELEASE_SKIP_HOST_CHECK:-}" != "1" ]]; then
  case "$TASTECODE_RELEASE_PLATFORM:$host" in
    windows:mingw*|windows:msys*|windows:cygwin*) ;;
    macos:darwin*) ;;
    ubuntu:linux*) ;;
    windows:*) error "target platform \"windows\" must be built on Windows host" ;;
    macos:*) error "target platform \"macos\" must be built on macOS host" ;;
    ubuntu:*) error "target platform \"ubuntu\" must be built on Ubuntu host" ;;
  esac
fi

output_dir="$TASTECODE_RELEASE_OUTPUT_DIR"
if [[ "$output_dir" != /* ]]; then
  output_dir="$ROOT/$output_dir"
fi
mkdir -p "$output_dir"

artifact_name="${APP_NAME}-${TASTECODE_RELEASE_VERSION}-${TASTECODE_RELEASE_PLATFORM}-${TASTECODE_RELEASE_ARCH}-${TASTECODE_RELEASE_PACKAGE}.${extension}"
artifact_path="$output_dir/$artifact_name"
rm -f "$artifact_path" "$artifact_path.sha256" "$output_dir/release.json"

export TASTECODE_RELEASE_OUTPUT_DIR="$output_dir"
export TASTECODE_RELEASE_ARTIFACT_NAME="$artifact_name"
export TASTECODE_RELEASE_ARTIFACT_PATH="$artifact_path"

helper_dir="${TASTECODE_RELEASE_HELPER_DIR:-$SCRIPT_DIR}"
helper="$helper_dir/build_${TASTECODE_RELEASE_PLATFORM}_desktop_release.sh"
if [[ ! -x "$helper" ]]; then
  error "release helper is missing or not executable: $helper"
fi

if ! "$helper"; then
  status=$?
  echo "error: release helper failed: $helper" >&2
  exit "$status"
fi

if [[ ! -f "$artifact_path" ]]; then
  error "expected release artifact was not created: $artifact_path"
fi

sha256=""
if command -v sha256sum >/dev/null 2>&1; then
  sha256="$(sha256sum "$artifact_path" | awk '{print $1}')"
elif command -v shasum >/dev/null 2>&1; then
  sha256="$(shasum -a 256 "$artifact_path" | awk '{print $1}')"
else
  error "sha256sum or shasum is required to generate checksums"
fi
printf '%s  %s\n' "$sha256" "$artifact_name" > "$artifact_path.sha256"

python3 - "$output_dir/release.json" <<PY
import json
import sys

path = sys.argv[1]
data = {
    "kind": "$TASTECODE_RELEASE_KIND",
    "platform": "$TASTECODE_RELEASE_PLATFORM",
    "arch": "$TASTECODE_RELEASE_ARCH",
    "package": "$TASTECODE_RELEASE_PACKAGE",
    "version": "$TASTECODE_RELEASE_VERSION",
    "artifacts": [
        {
            "path": "$artifact_name",
            "sha256": "$sha256",
        }
    ],
}
with open(path, "w", encoding="utf-8") as fh:
    json.dump(data, fh, indent=2)
    fh.write("\n")
PY

echo "Release artifact: $artifact_path"
echo "Checksum:         $artifact_path.sha256"
echo "Metadata:         $output_dir/release.json"
```

- [ ] **Step 4: Make the universal script executable**

Run:

```bash
chmod +x /Users/dev/autobytaste/taste-code/scripts/build_release.sh
```

Expected: no output.

- [ ] **Step 5: Run release script tests and verify they pass**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/test_build_release.py
```

Expected: all tests print `PASS ...` and the command exits 0.

- [ ] **Step 6: Commit Task 1**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add scripts/build_release.sh scripts/test_build_release.py
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add release build script validation"
```

Expected: commit succeeds with only the two files from this task.

---

### Task 2: Add Makefile checks for release scripts

**Files:**
- Modify: `Makefile`
- Test: `scripts/test_build_release.py`

- [ ] **Step 1: Update `Makefile` targets**

Modify the top of `Makefile` so `check` includes release script tests and `check-scripts` parses the new bash scripts. The relevant Makefile content should become:

```make
SHELL := /usr/bin/env bash

.PHONY: check check-scripts check-release-scripts check-go check-flutter check-landing test build build-go build-flutter-macos build-flutter-ios build-flutter-macos-dmg monitor-stack-up monitor-stack-down monitor-infra-restart monitor-grafana-restart monitor-prometheus-up monitor-prometheus-down

check: check-scripts check-release-scripts check-go check-flutter check-landing

test: check

build: build-go build-flutter-macos build-flutter-ios

check-scripts:
	bash -n server.sh client.sh simulator.sh tui-install.sh scripts/start_monitor_stack.sh scripts/restart_monitor_infra.sh scripts/build_release.sh scripts/build_macos_desktop_release.sh scripts/build_windows_desktop_release.sh scripts/build_ubuntu_desktop_release.sh

check-release-scripts:
	python3 scripts/test_build_release.py
```

Keep the rest of the existing Makefile targets unchanged.

- [ ] **Step 2: Run syntax and release script checks**

Run:

```bash
make -C /Users/dev/autobytaste/taste-code check-scripts check-release-scripts
```

Expected: `bash -n` succeeds for all listed scripts that exist after later tasks. During this task, if `scripts/build_windows_desktop_release.sh` and `scripts/build_ubuntu_desktop_release.sh` do not exist yet, run only:

```bash
make -C /Users/dev/autobytaste/taste-code check-release-scripts
bash -n /Users/dev/autobytaste/taste-code/scripts/build_release.sh /Users/dev/autobytaste/taste-code/scripts/build_macos_desktop_release.sh
```

Expected: both commands exit 0.

- [ ] **Step 3: Commit Task 2**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add Makefile
git -C /Users/dev/autobytaste/taste-code commit -m "test: add release script checks"
```

Expected: commit succeeds with only `Makefile`.

---

### Task 3: Add Windows bash helper and version override

**Files:**
- Create: `scripts/build_windows_desktop_release.sh`
- Modify: `scripts/build_windows_desktop_release.ps1`
- Test: `scripts/test_build_release.py`

- [ ] **Step 1: Add a `Version` parameter to the Windows PowerShell script**

In `scripts/build_windows_desktop_release.ps1`, add this parameter after `[string]$OutputDir,`:

```powershell
  [string]$Version,
```

Then replace the existing version resolution block:

```powershell
$VersionLine = Select-String -Path (Join-Path $FlutterApp 'pubspec.yaml') -Pattern '^version:\s*(\S+)' | Select-Object -First 1
$Version = if ($VersionLine) { $VersionLine.Matches[0].Groups[1].Value.Split('+')[0] } else { 'dev' }
```

with:

```powershell
if ([string]::IsNullOrWhiteSpace($Version)) {
  $VersionLine = Select-String -Path (Join-Path $FlutterApp 'pubspec.yaml') -Pattern '^version:\s*(\S+)' | Select-Object -First 1
  $Version = if ($VersionLine) { $VersionLine.Matches[0].Groups[1].Value.Split('+')[0] } else { 'dev' }
}
```

- [ ] **Step 2: Create the Windows bash helper**

Create `scripts/build_windows_desktop_release.sh`:

```bash
#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PS_SCRIPT="$SCRIPT_DIR/build_windows_desktop_release.ps1"

: "${TASTECODE_RELEASE_ARCH:?TASTECODE_RELEASE_ARCH is required}"
: "${TASTECODE_RELEASE_VERSION:?TASTECODE_RELEASE_VERSION is required}"
: "${TASTECODE_RELEASE_OUTPUT_DIR:?TASTECODE_RELEASE_OUTPUT_DIR is required}"
: "${TASTECODE_RELEASE_ARTIFACT_PATH:?TASTECODE_RELEASE_ARTIFACT_PATH is required}"

case "$(uname -s | tr '[:upper:]' '[:lower:]')" in
  mingw*|msys*|cygwin*) ;;
  *) echo "error: Windows desktop release helper must run on Windows" >&2; exit 1 ;;
esac

if [[ ! -f "$PS_SCRIPT" ]]; then
  echo "error: expected PowerShell script was not found: $PS_SCRIPT" >&2
  exit 1
fi

powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$PS_SCRIPT" \
  -Arch "$TASTECODE_RELEASE_ARCH" \
  -OutputDir "$TASTECODE_RELEASE_OUTPUT_DIR" \
  -Version "$TASTECODE_RELEASE_VERSION"

installer="$TASTECODE_RELEASE_OUTPUT_DIR/installer/TasteCode-$TASTECODE_RELEASE_VERSION-windows-$TASTECODE_RELEASE_ARCH-setup.exe"
if [[ ! -f "$installer" ]]; then
  echo "error: expected Windows installer was not found: $installer" >&2
  exit 1
fi

cp -f "$installer" "$TASTECODE_RELEASE_ARTIFACT_PATH"
echo "Windows release artifact: $TASTECODE_RELEASE_ARTIFACT_PATH"
```

- [ ] **Step 3: Make the Windows helper executable**

Run:

```bash
chmod +x /Users/dev/autobytaste/taste-code/scripts/build_windows_desktop_release.sh
```

Expected: no output.

- [ ] **Step 4: Run syntax checks and release validation tests**

Run:

```bash
bash -n /Users/dev/autobytaste/taste-code/scripts/build_windows_desktop_release.sh
python3 /Users/dev/autobytaste/taste-code/scripts/test_build_release.py
```

Expected: both commands exit 0.

- [ ] **Step 5: Commit Task 3**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add scripts/build_windows_desktop_release.sh scripts/build_windows_desktop_release.ps1
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add windows release bash helper"
```

Expected: commit succeeds with only the Windows helper and PowerShell script changes.

---

### Task 4: Adapt macOS helper for normalized release output

**Files:**
- Modify: `scripts/build_macos_desktop_release.sh`
- Test: `scripts/test_build_release.py`

- [ ] **Step 1: Replace the macOS script configuration block**

In `scripts/build_macos_desktop_release.sh`, replace the variable block from `ROOT=...` through `ARCH=...` with:

```bash
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
FLUTTER_APP="$ROOT/clients/flutter/tastecode_ui"
GO_APP="$ROOT/go"
DIST="${TASTECODE_RELEASE_OUTPUT_DIR:-$ROOT/dist/macos}"
APP_NAME="TasteCode.app"
APP_BUILD_PATH="$FLUTTER_APP/build/macos/Build/Products/Release/tastecode_ui.app"
APP_DIST_PATH="$DIST/$APP_NAME"
ARCH="${TASTECODE_RELEASE_ARCH:-$(uname -m)}"
VERSION="${TASTECODE_RELEASE_VERSION:-dev}"
ARTIFACT_PATH="${TASTECODE_RELEASE_ARTIFACT_PATH:-$DIST/tastecode-$VERSION-macos-$ARCH-app.zip}"
```

- [ ] **Step 2: Replace architecture mapping**

Replace the existing macOS architecture `case` block with:

```bash
case "$ARCH" in
  arm64|aarch64) GOARCH=arm64 ;;
  x64|x86_64|amd64) GOARCH=amd64 ;;
  *) echo "Unsupported macOS arch: $ARCH" >&2; exit 1 ;;
esac
```

- [ ] **Step 3: Replace the final zip creation lines**

Replace:

```bash
/usr/bin/ditto -c -k --keepParent "$APP_DIST_PATH" "$DIST/TasteCode-macos-$GOARCH.zip"

echo "Release app: $APP_DIST_PATH"
echo "Release zip: $DIST/TasteCode-macos-$GOARCH.zip"
```

with:

```bash
rm -f "$ARTIFACT_PATH"
/usr/bin/ditto -c -k --keepParent "$APP_DIST_PATH" "$ARTIFACT_PATH"

echo "Release app: $APP_DIST_PATH"
echo "Release zip: $ARTIFACT_PATH"
```

- [ ] **Step 4: Run syntax checks and release validation tests**

Run:

```bash
bash -n /Users/dev/autobytaste/taste-code/scripts/build_macos_desktop_release.sh
python3 /Users/dev/autobytaste/taste-code/scripts/test_build_release.py
```

Expected: both commands exit 0.

- [ ] **Step 5: Commit Task 4**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add scripts/build_macos_desktop_release.sh
git -C /Users/dev/autobytaste/taste-code commit -m "feat: normalize macos release artifact output"
```

Expected: commit succeeds with only the macOS helper change.

---

### Task 5: Add Ubuntu desktop `.deb` helper

**Files:**
- Create: `scripts/build_ubuntu_desktop_release.sh`
- Test: `scripts/test_build_release.py`

- [ ] **Step 1: Create the Ubuntu helper**

Create `scripts/build_ubuntu_desktop_release.sh`:

```bash
#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
FLUTTER_APP="$ROOT/clients/flutter/tastecode_ui"
GO_APP="$ROOT/go"
DIST="${TASTECODE_RELEASE_OUTPUT_DIR:-$ROOT/dist/releases}"
ARCH="${TASTECODE_RELEASE_ARCH:?TASTECODE_RELEASE_ARCH is required}"
VERSION="${TASTECODE_RELEASE_VERSION:?TASTECODE_RELEASE_VERSION is required}"
ARTIFACT_PATH="${TASTECODE_RELEASE_ARTIFACT_PATH:?TASTECODE_RELEASE_ARTIFACT_PATH is required}"
PACKAGE_ROOT="$ROOT/dist/ubuntu-package/tastecode-$VERSION-$ARCH"
APP_PAYLOAD="$PACKAGE_ROOT/opt/tastecode"

case "$(uname -s | tr '[:upper:]' '[:lower:]')" in
  linux*) ;;
  *) echo "error: Ubuntu desktop release helper must run on Linux" >&2; exit 1 ;;
esac

case "$ARCH" in
  x64) GOARCH=amd64; FLUTTER_TARGET="linux-x64"; DEB_ARCH="amd64" ;;
  arm64) GOARCH=arm64; FLUTTER_TARGET="linux-arm64"; DEB_ARCH="arm64" ;;
  *) echo "Unsupported Ubuntu arch: $ARCH" >&2; exit 1 ;;
esac

if ! command -v flutter >/dev/null 2>&1; then
  echo "error: flutter is required to build the Ubuntu desktop app" >&2
  exit 1
fi
if ! command -v dpkg-deb >/dev/null 2>&1; then
  echo "error: dpkg-deb is required to build the Ubuntu .deb package" >&2
  exit 1
fi

runtime_dir="$FLUTTER_APP/linux/runner/resources/tastecode-runtime"
mkdir -p "$runtime_dir"

echo "==> Building TasteCode runtime for linux/$GOARCH"
(
  cd "$GO_APP"
  GOOS=linux GOARCH="$GOARCH" CGO_ENABLED=0 \
    go build -trimpath -ldflags="-s -w" \
    -o "$runtime_dir/tastecode" \
    ./cmd/tastecode
)
chmod +x "$runtime_dir/tastecode"

echo "==> Building Flutter Linux release"
flutter_args=(
  build linux --release
  --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765
  --dart-define=TASTECODE_BUNDLED_RUNTIME_HOST=127.0.0.1
  --dart-define=TASTECODE_BUNDLED_RUNTIME_PORT=8765
)
if flutter build linux -h 2>&1 | grep -q -- '--target-platform'; then
  flutter_args+=(--target-platform "$FLUTTER_TARGET")
elif [[ "$ARCH" == "arm64" ]]; then
  echo "error: this Flutter SDK does not support linux arm64 target-platform builds" >&2
  exit 1
fi
(
  cd "$FLUTTER_APP"
  flutter "${flutter_args[@]}"
)

build_bundle="$FLUTTER_APP/build/linux/x64/release/bundle"
if [[ "$ARCH" == "arm64" && -d "$FLUTTER_APP/build/linux/arm64/release/bundle" ]]; then
  build_bundle="$FLUTTER_APP/build/linux/arm64/release/bundle"
fi
if [[ ! -d "$build_bundle" ]]; then
  echo "error: expected Flutter Linux bundle was not found: $build_bundle" >&2
  exit 1
fi

rm -rf "$PACKAGE_ROOT"
mkdir -p "$APP_PAYLOAD" "$PACKAGE_ROOT/DEBIAN" "$PACKAGE_ROOT/usr/bin"
cp -R "$build_bundle/." "$APP_PAYLOAD/"

cat > "$PACKAGE_ROOT/DEBIAN/control" <<EOF
Package: tastecode
Version: $VERSION
Section: utils
Priority: optional
Architecture: $DEB_ARCH
Maintainer: TasteCode <dev@tastecode.ai>
Description: TasteCode desktop application
 TasteCode desktop application with bundled runtime.
EOF

cat > "$PACKAGE_ROOT/usr/bin/tastecode" <<'EOF'
#!/usr/bin/env sh
exec /opt/tastecode/tastecode_ui "$@"
EOF
chmod 0755 "$PACKAGE_ROOT/usr/bin/tastecode"

mkdir -p "$DIST"
rm -f "$ARTIFACT_PATH"
dpkg-deb --build "$PACKAGE_ROOT" "$ARTIFACT_PATH"
echo "Ubuntu release artifact: $ARTIFACT_PATH"
```

- [ ] **Step 2: Make the Ubuntu helper executable**

Run:

```bash
chmod +x /Users/dev/autobytaste/taste-code/scripts/build_ubuntu_desktop_release.sh
```

Expected: no output.

- [ ] **Step 3: Run syntax checks and release validation tests**

Run:

```bash
bash -n /Users/dev/autobytaste/taste-code/scripts/build_ubuntu_desktop_release.sh
python3 /Users/dev/autobytaste/taste-code/scripts/test_build_release.py
```

Expected: both commands exit 0.

- [ ] **Step 4: Run full Makefile release checks**

Run:

```bash
make -C /Users/dev/autobytaste/taste-code check-scripts check-release-scripts
```

Expected: both Make targets exit 0.

- [ ] **Step 5: Commit Task 5**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add scripts/build_ubuntu_desktop_release.sh Makefile
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add ubuntu desktop release helper"
```

Expected: commit succeeds with the Ubuntu helper and any Makefile adjustment not already committed.

---

### Task 6: Update GitHub Actions desktop release matrix

**Files:**
- Modify: `.github/workflows/release.yml`

- [ ] **Step 1: Replace the `build-macos-desktop` job with a desktop matrix job**

In `.github/workflows/release.yml`, replace the `build-macos-desktop` job with:

```yaml
  build-desktop:
    name: build-desktop-${{ matrix.platform }}-${{ matrix.arch }}
    runs-on: ${{ matrix.os }}
    strategy:
      fail-fast: false
      matrix:
        include:
          - platform: windows
            arch: x64
            package: installer
            os: windows-latest
          - platform: windows
            arch: arm64
            package: installer
            os: windows-latest
          - platform: macos
            arch: x64
            package: app
            os: macos-13
          - platform: macos
            arch: arm64
            package: app
            os: macos-14
          - platform: ubuntu
            arch: x64
            package: deb
            os: ubuntu-latest
          - platform: ubuntu
            arch: arm64
            package: deb
            os: ubuntu-24.04-arm
    steps:
      - uses: actions/checkout@v4

      - uses: actions/setup-go@v5
        with:
          go-version-file: go/go.mod
          cache-dependency-path: go/go.sum

      - uses: subosito/flutter-action@v2
        with:
          channel: stable
          cache: true

      - name: Install Linux desktop dependencies
        if: matrix.platform == 'ubuntu'
        run: |
          sudo apt-get update
          sudo apt-get install -y clang cmake ninja-build pkg-config libgtk-3-dev liblzma-dev dpkg-dev

      - name: Write release build spec
        shell: bash
        run: |
          version="${GITHUB_REF_NAME#v}"
          if [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
            version="0.0.0"
          fi
          cat > .env.release <<EOF
          TASTECODE_RELEASE_KIND=desktop
          TASTECODE_RELEASE_PLATFORM=${{ matrix.platform }}
          TASTECODE_RELEASE_ARCH=${{ matrix.arch }}
          TASTECODE_RELEASE_PACKAGE=${{ matrix.package }}
          TASTECODE_RELEASE_VERSION=$version
          TASTECODE_RELEASE_OUTPUT_DIR=dist/releases
          EOF

      - name: Build desktop release
        shell: bash
        run: scripts/build_release.sh

      - name: Upload workflow artifact
        uses: actions/upload-artifact@v4
        with:
          name: tastecode-${{ matrix.platform }}-${{ matrix.arch }}-${{ matrix.package }}
          path: dist/releases/*

      - name: Upload release assets
        if: startsWith(github.ref, 'refs/tags/')
        uses: softprops/action-gh-release@v2
        with:
          files: dist/releases/*
          fail_on_unmatched_files: true
```

- [ ] **Step 2: Fix heredoc indentation in the workflow**

YAML heredoc content must not include leading spaces in the generated `.env.release` values. If the exact block above writes leading spaces, replace the `cat` block with this `printf` block:

```yaml
          printf '%s\n' \
            'TASTECODE_RELEASE_KIND=desktop' \
            'TASTECODE_RELEASE_PLATFORM=${{ matrix.platform }}' \
            'TASTECODE_RELEASE_ARCH=${{ matrix.arch }}' \
            'TASTECODE_RELEASE_PACKAGE=${{ matrix.package }}' \
            "TASTECODE_RELEASE_VERSION=$version" \
            'TASTECODE_RELEASE_OUTPUT_DIR=dist/releases' \
            > .env.release
```

- [ ] **Step 3: Run local YAML sanity check if Ruby is available**

Run:

```bash
ruby -e 'require "yaml"; YAML.load_file(ARGV[0]); puts "workflow yaml ok"' /Users/dev/autobytaste/taste-code/.github/workflows/release.yml
```

Expected: `workflow yaml ok`. If Ruby is unavailable, run:

```bash
python3 - <<'PY'
from pathlib import Path
p = Path('/Users/dev/autobytaste/taste-code/.github/workflows/release.yml')
text = p.read_text(encoding='utf-8')
required = ['build-desktop', 'scripts/build_release.sh', 'TASTECODE_RELEASE_PLATFORM', 'dist/releases/*']
missing = [item for item in required if item not in text]
if missing:
    raise SystemExit(f'missing expected workflow text: {missing}')
print('workflow text check ok')
PY
```

Expected: `workflow text check ok`.

- [ ] **Step 4: Commit Task 6**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add .github/workflows/release.yml
git -C /Users/dev/autobytaste/taste-code commit -m "ci: build desktop releases from env spec"
```

Expected: commit succeeds with only the workflow change.

---

### Task 7: Final verification and documentation check

**Files:**
- Verify: `scripts/build_release.sh`
- Verify: `scripts/build_windows_desktop_release.sh`
- Verify: `scripts/build_macos_desktop_release.sh`
- Verify: `scripts/build_ubuntu_desktop_release.sh`
- Verify: `scripts/test_build_release.py`
- Verify: `.github/workflows/release.yml`
- Verify: `docs/AutoByTaste/specs/2026-06-02-cross-platform-desktop-release-script-design.md`

- [ ] **Step 1: Run all release script checks**

Run:

```bash
make -C /Users/dev/autobytaste/taste-code check-scripts check-release-scripts
```

Expected: both targets exit 0.

- [ ] **Step 2: Run a local stubbed full release path through the Python harness**

Run:

```bash
python3 /Users/dev/autobytaste/taste-code/scripts/test_build_release.py
```

Expected: all tests print `PASS ...` and the command exits 0.

- [ ] **Step 3: Manually verify `.env.release` rejection on the current host**

Run this on macOS or Linux:

```bash
cd /Users/dev/autobytaste/taste-code
cat > .env.release <<'EOF'
TASTECODE_RELEASE_KIND=desktop
TASTECODE_RELEASE_PLATFORM=windows
TASTECODE_RELEASE_ARCH=x64
TASTECODE_RELEASE_PACKAGE=installer
TASTECODE_RELEASE_VERSION=1.2.3
TASTECODE_RELEASE_OUTPUT_DIR=dist/releases
EOF
scripts/build_release.sh
```

Expected on non-Windows hosts: command fails with `target platform "windows" must be built on Windows host` before dispatching a helper.

Then remove the local release env file:

```bash
rm -f /Users/dev/autobytaste/taste-code/.env.release
```

Expected: `.env.release` is removed and is not committed.

- [ ] **Step 4: Confirm no accidental release env or artifacts are staged**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
```

Expected: no `.env.release`, `dist/`, or generated release artifacts are staged or untracked. Existing unrelated working-tree changes may still appear.

- [ ] **Step 5: Commit any final verification-only adjustments**

If Step 1-4 required small corrections, commit them:

```bash
git -C /Users/dev/autobytaste/taste-code add scripts/build_release.sh scripts/build_windows_desktop_release.sh scripts/build_macos_desktop_release.sh scripts/build_ubuntu_desktop_release.sh scripts/test_build_release.py Makefile .github/workflows/release.yml
git -C /Users/dev/autobytaste/taste-code commit -m "chore: finalize desktop release scripts"
```

Expected: commit succeeds if there are corrections. If there are no corrections, skip this commit.

---

## Self-review against spec

Spec coverage:

- Universal `scripts/build_release.sh`: Task 1.
- Required `.env.release`: Task 1 tests and implementation.
- Strict values and platform/package validation: Task 1.
- Matching host runner validation: Task 1 and Task 7 manual check.
- Platform helpers: Tasks 3, 4, and 5.
- Normalized artifact names: Task 1 tests and helper contracts in Tasks 3-5.
- Checksums and `release.json`: Task 1 tests and implementation.
- CI matrix writes `.env.release` and uses universal script: Task 6.
- CI upload remains workflow-owned: Task 6.
- Unsigned/no publish from scripts: Tasks 1 and 3-5 do not add signing, notarization, upload, or publish logic.

Placeholder scan:

- The plan contains no deferred implementation steps. Each code-changing task includes concrete code or exact replacement snippets.
- The plan uses test-only helper overrides and host-check bypass variables only in tests; production behavior remains strict.

Type and name consistency:

- Environment variable names match the spec: `TASTECODE_RELEASE_KIND`, `TASTECODE_RELEASE_PLATFORM`, `TASTECODE_RELEASE_ARCH`, `TASTECODE_RELEASE_PACKAGE`, `TASTECODE_RELEASE_VERSION`, `TASTECODE_RELEASE_OUTPUT_DIR`.
- Helper contract names are consistent: `TASTECODE_RELEASE_ARTIFACT_NAME`, `TASTECODE_RELEASE_ARTIFACT_PATH`, and `TASTECODE_RELEASE_HELPER_DIR`.
- Artifact naming format is consistent: `tastecode-<version>-<platform>-<arch>-<package>.<extension>`.
