#!/usr/bin/env bash
set -euo pipefail

usage() {
  local status="${1:-2}"
  cat >&2 <<'EOF'
usage: stage_runtime_bundle.sh --platform PLATFORM --arch ARCH --output DIR [--exe-name NAME]

Builds and stages a self-contained TasteCode runtime bundle containing:
  - Go runtime / CLI / TUI executable
  - bundled plugins from go/plugins
  - vendored inference sources from go/internal/inference

The output layout is:
  DIR/tastecode[.exe]
  DIR/plugins/...
  DIR/inference/...
  DIR/runtime-bundle.json
EOF
  exit "$status"
}

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GO_APP="$ROOT/go"
platform=""
arch=""
output=""
exe_name=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --platform) platform="${2:-}"; shift 2 ;;
    --arch) arch="${2:-}"; shift 2 ;;
    --output) output="${2:-}"; shift 2 ;;
    --exe-name) exe_name="${2:-}"; shift 2 ;;
    -h|--help) usage 0 ;;
    *) echo "error: unknown argument: $1" >&2; usage ;;
  esac
done

[[ -n "$platform" && -n "$arch" && -n "$output" ]] || usage

case "$platform" in
  macos|darwin) goos="darwin"; platform="macos" ;;
  ubuntu|linux) goos="linux"; platform="ubuntu" ;;
  windows|win32) goos="windows"; platform="windows" ;;
  *) echo "error: unsupported runtime platform: $platform" >&2; exit 1 ;;
esac
case "$arch" in
  arm64|aarch64) goarch="arm64"; arch="arm64" ;;
  x64|x86_64|amd64) goarch="amd64"; arch="x64" ;;
  *) echo "error: unsupported runtime arch: $arch" >&2; exit 1 ;;
esac
if [[ -z "$exe_name" ]]; then
  exe_name="tastecode"
  [[ "$goos" == "windows" ]] && exe_name="tastecode.exe"
fi

mkdir -p "$output"
rm -rf "$output/plugins" "$output/inference"

cgo_enabled="0"
if [[ "$goos" == "darwin" ]]; then
  cgo_enabled="1"
fi

echo "==> Building TasteCode runtime/TUI for $goos/$goarch"
(
  cd "$GO_APP"
  GOOS="$goos" GOARCH="$goarch" CGO_ENABLED="$cgo_enabled" \
    go build -trimpath -ldflags="-s -w" \
    -o "$output/$exe_name" \
    ./cmd/tastecode
)
if [[ "$goos" != "windows" ]]; then
  chmod +x "$output/$exe_name"
fi

copy_tree() {
  local src="$1"
  local dest="$2"
  [[ -d "$src" ]] || { echo "error: required bundle source missing: $src" >&2; exit 1; }
  mkdir -p "$(dirname "$dest")"
  if command -v rsync >/dev/null 2>&1; then
    rsync -a --delete \
      --exclude '.git/' \
      --exclude '.venv/' \
      --exclude 'venv/' \
      --exclude '__pycache__/' \
      --exclude '.pytest_cache/' \
      --exclude '.mypy_cache/' \
      --exclude '.ruff_cache/' \
      --exclude '.cache/' \
      --exclude 'node_modules/' \
      --exclude 'models/' \
      --exclude 'data/' \
      --exclude 'repositories/' \
      "$src/" "$dest/"
  else
    rm -rf "$dest"
    mkdir -p "$dest"
    (cd "$src" && tar \
      --exclude='.git' \
      --exclude='.venv' \
      --exclude='venv' \
      --exclude='__pycache__' \
      --exclude='.pytest_cache' \
      --exclude='.mypy_cache' \
      --exclude='.ruff_cache' \
      --exclude='.cache' \
      --exclude='node_modules' \
      --exclude='models' \
      --exclude='data' \
      --exclude='repositories' \
      -cf - .) | (cd "$dest" && tar -xf -)
  fi
}

echo "==> Staging bundled plugins"
stage_sanitized_plugins() {
  local src_root="$1"
  local dest_root="$2"
  [[ -d "$src_root" ]] || { echo "error: required bundle source missing: $src_root" >&2; exit 1; }
  rm -rf "$dest_root"
  mkdir -p "$dest_root"

  local plugin_dir plugin_name dest
  for plugin_dir in "$src_root"/*; do
    [[ -d "$plugin_dir" ]] || continue
    [[ -f "$plugin_dir/plugin.json" ]] || continue
    plugin_name="$(basename "$plugin_dir")"
    dest="$dest_root/$plugin_name"
    mkdir -p "$dest"

    cp "$plugin_dir/plugin.json" "$dest/plugin.json"

    # Ship descriptive/plugin asset content and runnable artifacts only. Do not
    # copy Go MCP implementation sources (for example go/plugins/mcpservers,
    # plugin cmd/ packages, root *.go files, or package source directories) into
    # desktop release bundles.
    for top_level in assets bin; do
      if [[ -e "$plugin_dir/$top_level" ]]; then
        copy_tree "$plugin_dir/$top_level" "$dest/$top_level"
      fi
    done

    for optional_file in install.sh README.md UPSTREAM-README.md SKILL.md LICENSE NOTICE; do
      if [[ -f "$plugin_dir/$optional_file" ]]; then
        cp "$plugin_dir/$optional_file" "$dest/$optional_file"
      fi
    done
  done
}
stage_sanitized_plugins "$GO_APP/plugins" "$output/plugins"

plugin_platform="$goos-$goarch"
build_go_plugin() {
  local package_path="$1"
  local dest="$2"
  mkdir -p "$(dirname "$dest")"
  (
    cd "$GO_APP"
    GOOS="$goos" GOARCH="$goarch" CGO_ENABLED="$cgo_enabled" \
      go build -trimpath -ldflags="-s -w" \
      -o "$dest" \
      "$package_path"
  )
  if [[ "$goos" != "windows" ]]; then
    chmod +x "$dest"
  fi
}

echo "==> Building bundled AutoByTaste plugin tools for $plugin_platform"
build_go_plugin ./plugins/superpower/cmd/superpower-tool "$output/plugins/superpower/bin/$plugin_platform/AutoByTaste-tool"
build_go_plugin ./plugins/superpower/cmd/tastecode-superpower-skills-mcp "$output/plugins/superpower/bin/$plugin_platform/tastecode-AutoByTaste-skills-mcp"
if [[ "$goos" != "windows" ]]; then
  ln -sf "$plugin_platform/AutoByTaste-tool" "$output/plugins/superpower/bin/AutoByTaste-tool"
  ln -sf "$plugin_platform/tastecode-AutoByTaste-skills-mcp" "$output/plugins/superpower/bin/tastecode-AutoByTaste-skills-mcp"
fi

echo "==> Staging vendored inference sources"
copy_tree "$GO_APP/internal/inference" "$output/inference"


echo "==> Staging runtime dependency installer"
cp "$ROOT/scripts/release/install_runtime_dependencies.sh" "$output/install_runtime_dependencies.sh"
chmod +x "$output/install_runtime_dependencies.sh"

python3 - "$output/runtime-bundle.json" <<PY
import json, os, sys
path = sys.argv[1]
data = {
    "platform": "$platform",
    "arch": "$arch",
    "goos": "$goos",
    "goarch": "$goarch",
    "executable": "$exe_name",
    "includes": ["go-runtime", "tui", "bundled-plugins", "inference", "dependency-installer"],
}
with open(path, "w", encoding="utf-8") as fh:
    json.dump(data, fh, indent=2)
    fh.write("\n")
PY

echo "Runtime bundle: $output"
