#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat >&2 <<'EOF'
usage: verify_desktop_bundle.sh --platform PLATFORM --bundle PATH [--runtime PATH] [--app-exe PATH]

Verifies a built desktop payload is installable without a source checkout by
checking that the product executable and bundled TasteCode runtime are present
inside the release payload.
EOF
  exit 2
}

platform=""
bundle=""
runtime=""
app_exe=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --platform) platform="${2:-}"; shift 2 ;;
    --bundle) bundle="${2:-}"; shift 2 ;;
    --runtime) runtime="${2:-}"; shift 2 ;;
    --app-exe) app_exe="${2:-}"; shift 2 ;;
    -h|--help) usage ;;
    *) echo "error: unknown argument: $1" >&2; usage ;;
  esac
done

[[ -n "$platform" && -n "$bundle" ]] || usage
[[ -e "$bundle" ]] || { echo "error: bundle path not found: $bundle" >&2; exit 1; }

case "$platform" in
  macos)
    [[ -d "$bundle/Contents" ]] || { echo "error: macOS .app Contents directory missing: $bundle" >&2; exit 1; }
    app_exe="${app_exe:-$bundle/Contents/MacOS/tastecode_ui}"
    runtime="${runtime:-$bundle/Contents/Resources/tastecode-runtime/tastecode}"
    ;;
  ubuntu|linux)
    app_exe="${app_exe:-$bundle/tastecode_ui}"
    runtime="${runtime:-$bundle/tastecode-runtime/tastecode}"
    ;;
  windows)
    app_exe="${app_exe:-$bundle/tastecode_ui.exe}"
    runtime="${runtime:-$bundle/tastecode-runtime/tastecode.exe}"
    ;;
  *) echo "error: unsupported platform: $platform" >&2; exit 1 ;;
esac

[[ -f "$app_exe" ]] || { echo "error: app executable missing from product bundle: $app_exe" >&2; exit 1; }
[[ -f "$runtime" ]] || { echo "error: bundled TasteCode runtime missing from product bundle: $runtime" >&2; exit 1; }
runtime_dir="$(cd "$(dirname "$runtime")" && pwd)"
[[ -f "$runtime_dir/runtime-bundle.json" ]] || { echo "error: runtime bundle metadata missing: $runtime_dir/runtime-bundle.json" >&2; exit 1; }
[[ -f "$runtime_dir/install_runtime_dependencies.sh" ]] || { echo "error: runtime dependency installer missing: $runtime_dir/install_runtime_dependencies.sh" >&2; exit 1; }
if [[ "$platform" == "windows" ]]; then
  [[ -f "$runtime_dir/install_runtime_dependencies.ps1" ]] || { echo "error: Windows runtime dependency installer missing: $runtime_dir/install_runtime_dependencies.ps1" >&2; exit 1; }
fi
[[ -d "$runtime_dir/plugins" ]] || { echo "error: bundled plugins directory missing: $runtime_dir/plugins" >&2; exit 1; }
[[ -d "$runtime_dir/inference" ]] || { echo "error: bundled inference directory missing: $runtime_dir/inference" >&2; exit 1; }
if ! find "$runtime_dir/plugins" -name plugin.json -type f -print -quit | grep -q .; then
  echo "error: bundled plugins contain no plugin.json manifests: $runtime_dir/plugins" >&2
  exit 1
fi
[[ -f "$runtime_dir/inference/pyproject.toml" ]] || { echo "error: bundled inference pyproject.toml missing: $runtime_dir/inference/pyproject.toml" >&2; exit 1; }

case "$platform" in
  macos|ubuntu|linux)
    [[ -x "$app_exe" ]] || { echo "error: app executable is not executable: $app_exe" >&2; exit 1; }
    [[ -x "$runtime" ]] || { echo "error: bundled runtime is not executable: $runtime" >&2; exit 1; }
    ;;
esac

if [[ "$bundle" == *"/clients/flutter/"* || "$bundle" == *"/go/"* ]]; then
  echo "error: bundle path points into the source tree, not a release payload: $bundle" >&2
  exit 1
fi

echo "Verified self-contained $platform desktop bundle: $bundle"
