#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TOOLS_DIR="${ROOT_DIR}/.tools/bin"
DART_PUB_CACHE_BIN="${HOME}/.pub-cache/bin"

mkdir -p "${TOOLS_DIR}"
export PATH="${TOOLS_DIR}:${DART_PUB_CACHE_BIN}:${PATH}"

install_go_tool() {
  local binary="$1"
  local module="$2"
  if command -v "${binary}" >/dev/null 2>&1; then
    return
  fi
  echo "Installing ${binary}..."
  GOBIN="${TOOLS_DIR}" go install "${module}"
}

install_dart_tool() {
  if command -v protoc-gen-dart >/dev/null 2>&1 &&
    dart pub global list | grep -q '^protoc_plugin 22\.5\.0$'; then
    return
  fi
  echo "Installing protoc-gen-dart..."
  dart pub global activate protoc_plugin 22.5.0
}

install_tools() {
  install_go_tool buf github.com/bufbuild/buf/cmd/buf@v1.50.0
  install_go_tool protoc-gen-go google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.11
  install_go_tool protoc-gen-go-grpc google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1
  install_dart_tool
}

install_tools

if [[ "${1:-}" == "--tools-only" ]]; then
  echo "Proto toolchain is ready."
  exit 0
fi

cd "${ROOT_DIR}"
rm -rf go/internal/grpcui/uiv1
rm -rf clients/flutter/tastecode_ui/lib/src/generated/proto
buf lint --path proto
buf generate --path proto
