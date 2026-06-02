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
