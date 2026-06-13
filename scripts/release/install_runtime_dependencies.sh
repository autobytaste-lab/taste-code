#!/usr/bin/env bash
set -euo pipefail

runtime_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
inference_dir="$runtime_dir/inference"

log() { printf '==> %s\n' "$*"; }
warn() { printf 'warning: %s\n' "$*" >&2; }
have() { command -v "$1" >/dev/null 2>&1; }

if [[ "${TASTECODE_SKIP_RUNTIME_DEPS:-}" == "1" ]]; then
  log "Skipping TasteCode runtime dependency installation (TASTECODE_SKIP_RUNTIME_DEPS=1)"
  exit 0
fi

install_ubuntu_packages() {
  if [[ "${EUID:-$(id -u)}" -ne 0 ]]; then
    warn "Ubuntu package installation requires root; rerun with sudo if dependencies are missing."
    return 0
  fi
  export DEBIAN_FRONTEND=noninteractive
  log "Installing TasteCode runtime system dependencies with apt"
  apt-get update
  apt-get install -y --no-install-recommends \
    ca-certificates \
    curl \
    git \
    nodejs \
    npm \
    python3 \
    python3-pip \
    python3-venv
}

install_macos_packages() {
  if ! have brew; then
    warn "Homebrew is not installed; skipping automatic macOS dependency installation. Install Homebrew or install uv, Python, and Node.js manually."
    return 0
  fi
  log "Installing TasteCode runtime system dependencies with Homebrew"
  brew list uv >/dev/null 2>&1 || brew install uv
  brew list python >/dev/null 2>&1 || brew install python
  brew list node >/dev/null 2>&1 || brew install node
}

install_uv_user() {
  if have uv; then
    return 0
  fi
  if ! have curl; then
    warn "curl is not available; cannot install uv automatically."
    return 0
  fi
  log "Installing uv for the current user"
  curl -LsSf https://astral.sh/uv/install.sh | sh
  export PATH="$HOME/.local/bin:$HOME/.cargo/bin:$PATH"
}

case "$(uname -s | tr '[:upper:]' '[:lower:]')" in
  linux*)
    if have apt-get; then install_ubuntu_packages; fi
    ;;
  darwin*)
    install_macos_packages
    ;;
esac

install_uv_user

if [[ -d "$inference_dir" && -f "$inference_dir/pyproject.toml" ]]; then
  if have uv; then
    log "Installing TasteCode inference Python dependencies"
    (
      cd "$inference_dir"
      if uv sync --extra audio; then
        exit 0
      fi
      warn "uv sync --extra audio failed; retrying base dependency sync"
      uv sync || true
    )
  else
    warn "uv is not available; TasteCode inference dependencies will be installed on first successful uv run."
  fi
fi

log "TasteCode runtime dependency installation complete"
