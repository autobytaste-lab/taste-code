#!/usr/bin/env bash
# TasteCode Go installer
#
# Detects the host OS, verifies the Go toolchain (go),
# builds the `tastecode` binary from this Go module, installs it to
# ~/.tastecode/bin, updates shell PATH files, and runs a post-install
# verification step. Supports Linux, macOS, and WSL.
#
# Usage:
#   ./tui-install.sh                # default build (fast)
#   ./tui-install.sh --release      # optimized release build (-ldflags -s -w)
#   ./tui-install.sh --no-verify    # skip post-install verification
#   ./tui-install.sh --help         # print usage
#
# Environment overrides:
#   TASTECODE_BUILD_PROFILE=debug|release   same as --release toggle
#   TASTECODE_SKIP_VERIFY=1                 same as --no-verify
#   TASTECODE_INSTALL_BIN_DIR=...           install destination for tastecode

set -euo pipefail

# ---------------------------------------------------------------------------
# Pretty printing
# ---------------------------------------------------------------------------

if [ -t 1 ] && command -v tput >/dev/null 2>&1 && [ "$(tput colors 2>/dev/null || echo 0)" -ge 8 ]; then
    COLOR_RESET="$(tput sgr0)"
    COLOR_BOLD="$(tput bold)"
    COLOR_DIM="$(tput dim)"
    COLOR_RED="$(tput setaf 1)"
    COLOR_GREEN="$(tput setaf 2)"
    COLOR_YELLOW="$(tput setaf 3)"
    COLOR_BLUE="$(tput setaf 4)"
    COLOR_CYAN="$(tput setaf 6)"
else
    COLOR_RESET=""
    COLOR_BOLD=""
    COLOR_DIM=""
    COLOR_RED=""
    COLOR_GREEN=""
    COLOR_YELLOW=""
    COLOR_BLUE=""
    COLOR_CYAN=""
fi

CURRENT_STEP=0
TOTAL_STEPS=9

step() {
    CURRENT_STEP=$((CURRENT_STEP + 1))
    printf '\n%s[%d/%d]%s %s%s%s\n' \
        "${COLOR_BLUE}" "${CURRENT_STEP}" "${TOTAL_STEPS}" "${COLOR_RESET}" \
        "${COLOR_BOLD}" "$1" "${COLOR_RESET}"
}

info()  { printf '%s  ->%s %s\n' "${COLOR_CYAN}" "${COLOR_RESET}" "$1"; }
ok()    { printf '%s  ok%s %s\n' "${COLOR_GREEN}" "${COLOR_RESET}" "$1"; }
warn()  { printf '%s  warn%s %s\n' "${COLOR_YELLOW}" "${COLOR_RESET}" "$1"; }
error() { printf '%s  error%s %s\n' "${COLOR_RED}" "${COLOR_RESET}" "$1" 1>&2; }

print_banner() {
    printf '%s\n' "${COLOR_RESET}"
    printf '%sTasteCode Go installer%s\n' "${COLOR_DIM}" "${COLOR_RESET}"
}

print_usage() {
    cat <<'EOF'
Usage: ./tui-install.sh [options]

Options:
  --release       Build with optimized release flags (strip symbols).
  --debug         Build the default profile (default, faster compile).
  --no-verify     Skip the post-install verification step.
  -h, --help      Show this help text and exit.

Environment overrides:
  TASTECODE_BUILD_PROFILE   debug | release
  TASTECODE_SKIP_VERIFY     set to 1 to skip verification
  TASTECODE_INSTALL_BIN_DIR install directory (default: ~/.tastecode/bin)
EOF
}

# ---------------------------------------------------------------------------
# Argument parsing
# ---------------------------------------------------------------------------

BUILD_PROFILE="${TASTECODE_BUILD_PROFILE:-debug}"
SKIP_VERIFY="${TASTECODE_SKIP_VERIFY:-0}"
TASTECODE_BIN_NAME="tastecode"

while [ "$#" -gt 0 ]; do
    case "$1" in
        --release)
            BUILD_PROFILE="release"
            ;;
        --debug)
            BUILD_PROFILE="debug"
            ;;
        --no-verify)
            SKIP_VERIFY="1"
            ;;
        -h|--help)
            print_usage
            exit 0
            ;;
        *)
            error "unknown argument: $1"
            print_usage
            exit 2
            ;;
    esac
    shift
done

case "${BUILD_PROFILE}" in
    debug|release) ;;
    *)
        error "invalid build profile: ${BUILD_PROFILE} (expected debug or release)"
        exit 2
        ;;
esac

# ---------------------------------------------------------------------------
# Troubleshooting hints
# ---------------------------------------------------------------------------

print_troubleshooting() {
    cat <<EOF

${COLOR_BOLD}Troubleshooting${COLOR_RESET}
${COLOR_DIM}---------------${COLOR_RESET}

  ${COLOR_BOLD}1. Go toolchain missing${COLOR_RESET}
     Install Go from https://go.dev/dl/ or via your package manager:
       macOS:   brew install go
       Ubuntu:  sudo apt-get update && sudo apt-get install -y golang
       Fedora:  sudo dnf install -y golang

  ${COLOR_BOLD}2. Go version too old${COLOR_RESET}
     This project requires Go 1.24 or later.
     Upgrade via https://go.dev/dl/ or:
       macOS:   brew upgrade go

  ${COLOR_BOLD}3. Linux: missing system packages${COLOR_RESET}
     The build needs git and ca-certificates.
     Debian/Ubuntu:
       sudo apt-get update && sudo apt-get install -y \\
         git ca-certificates build-essential
     Fedora/RHEL:
       sudo dnf install -y git ca-certificates gcc

  ${COLOR_BOLD}4. macOS: missing Xcode CLT${COLOR_RESET}
     Install the command line tools:
       xcode-select --install

  ${COLOR_BOLD}5. Windows users${COLOR_RESET}
     Run this script from inside a WSL distro (Ubuntu/Debian recommended).
     Native Windows builds are not supported by this installer.

  ${COLOR_BOLD}6. Build fails partway through${COLOR_RESET}
     Try a clean build:
       go mod tidy && go build ./...

  ${COLOR_BOLD}7. 'tastecode' not found after install${COLOR_RESET}
     The installer writes the binary to:
       ~/.tastecode/bin/${TASTECODE_BIN_NAME}
     Open a new shell, or run:
       export PATH="\$HOME/.tastecode/bin:\$PATH"

EOF
}

on_exit() {
    local exit_code="$?"
    if [ "${exit_code}" -ne 0 ]; then
        error "installation failed (exit ${exit_code})"
        print_troubleshooting
    fi
}

trap on_exit EXIT

# ---------------------------------------------------------------------------
# Helpers
# ---------------------------------------------------------------------------

require_cmd() {
    command -v "$1" >/dev/null 2>&1
}

resolve_module_root() {
    local dir
    dir="$(cd "$1" && pwd)"

    while [ "${dir}" != "/" ]; do
        if [ -f "${dir}/go.mod" ]; then
            printf '%s\n' "${dir}"
            return 0
        fi
        dir="$(dirname "${dir}")"
    done

    return 1
}

path_snippet_present() {
    local profile="$1"

    [ -f "${profile}" ] || return 1
    grep -F 'TasteCode PATH' "${profile}" >/dev/null 2>&1 || \
        grep -F '.tastecode/bin' "${profile}" >/dev/null 2>&1
}

ensure_path_in_shell_profile() {
    local profile="$1"

    if path_snippet_present "${profile}"; then
        ok "PATH already configured in ${profile}"
        return 0
    fi

    mkdir -p "$(dirname "${profile}")"
    touch "${profile}"
    {
        printf '\n'
        printf '# TasteCode PATH\n'
        printf 'export PATH="$HOME/.tastecode/bin:$PATH"\n'
    } >> "${profile}"
    ok "added ~/.tastecode/bin to PATH in ${profile}"
}

# ---------------------------------------------------------------------------
# Step 1: detect OS / arch / WSL
# ---------------------------------------------------------------------------

print_banner
step "Detecting host environment"

UNAME_S="$(uname -s 2>/dev/null || echo unknown)"
UNAME_M="$(uname -m 2>/dev/null || echo unknown)"
OS_FAMILY="unknown"
IS_WSL="0"

case "${UNAME_S}" in
    Linux*)
        OS_FAMILY="linux"
        if grep -qiE 'microsoft|wsl' /proc/version 2>/dev/null; then
            IS_WSL="1"
        fi
        ;;
    Darwin*)
        OS_FAMILY="macos"
        ;;
    MINGW*|MSYS*|CYGWIN*)
        OS_FAMILY="windows-shell"
        ;;
esac

info "uname:        ${UNAME_S} ${UNAME_M}"
info "os family:    ${OS_FAMILY}"
if [ "${IS_WSL}" = "1" ]; then
    info "wsl:          yes"
fi

case "${OS_FAMILY}" in
    linux|macos)
        ok "supported platform detected"
        ;;
    windows-shell)
        error "Detected a native Windows shell (MSYS/Cygwin/MinGW)."
        error "Please re-run this script from inside a WSL distribution."
        exit 1
        ;;
    *)
        error "Unsupported or unknown OS: ${UNAME_S}"
        error "Supported: Linux, macOS, and Windows via WSL."
        exit 1
        ;;
esac

# ---------------------------------------------------------------------------
# Step 2: locate the Go module
# ---------------------------------------------------------------------------

step "Locating the Go module"

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

if MODULE_ROOT="$(resolve_module_root "${SCRIPT_DIR}")"; then
    :
elif [ -f "${SCRIPT_DIR}/go/go.mod" ]; then
    MODULE_ROOT="${SCRIPT_DIR}/go"
else
    error "Could not find go.mod from ${SCRIPT_DIR}, ${SCRIPT_DIR}/go, or parent directories"
    exit 1
fi

if [ ! -f "${MODULE_ROOT}/go.mod" ]; then
    error "Could not find go.mod in the expected location: ${MODULE_ROOT}"
    exit 1
fi

MODULE_PATH="$(cd "${MODULE_ROOT}" && head -1 go.mod | awk '{print $2}')"
ok "module at ${MODULE_PATH}"

# ---------------------------------------------------------------------------
# Step 3: prerequisite checks
# ---------------------------------------------------------------------------

step "Checking prerequisites"

MISSING_PREREQS=0

if require_cmd go; then
    GO_VERSION="$(go version 2>/dev/null || echo 'unknown')"
    ok "${GO_VERSION}"
else
    error "go not found in PATH"
    MISSING_PREREQS=1
fi

# Validate Go version is >= 1.24 if we could detect it.
# Do numeric comparisons instead of lexical string comparisons so versions like
# 1.9 do not incorrectly compare as newer than 1.24.
if [ "${MISSING_PREREQS}" -eq 0 ]; then
    GO_MAJOR_MINOR="$(go version | grep -oE 'go[0-9]+\.[0-9]+' | head -1 | sed 's/^go//')"
    if [ -n "${GO_MAJOR_MINOR}" ]; then
        REQUIRED="1.24"
        GO_MAJOR="${GO_MAJOR_MINOR%%.*}"
        GO_MINOR="${GO_MAJOR_MINOR#*.}"
        REQUIRED_MAJOR="${REQUIRED%%.*}"
        REQUIRED_MINOR="${REQUIRED#*.}"

        if [ "${GO_MAJOR}" -lt "${REQUIRED_MAJOR}" ] || \
            { [ "${GO_MAJOR}" -eq "${REQUIRED_MAJOR}" ] && [ "${GO_MINOR}" -lt "${REQUIRED_MINOR}" ]; }; then
            error "Go ${REQUIRED} or later is required (found Go ${GO_MAJOR_MINOR})"
            MISSING_PREREQS=1
        else
            ok "Go version ${GO_MAJOR_MINOR} >= ${REQUIRED} — good"
        fi
    fi
fi

if require_cmd git; then
    ok "git found:  $(git --version 2>/dev/null || echo 'unknown')"
else
    warn "git not found — some workflows (login, session export) may degrade"
fi

if [ "${OS_FAMILY}" = "macos" ]; then
    if ! require_cmd cc && ! xcode-select -p >/dev/null 2>&1; then
        warn "Xcode command line tools not detected — run: xcode-select --install"
    fi
fi

if [ "${MISSING_PREREQS}" -ne 0 ]; then
    error "Missing required tools. See troubleshooting below."
    exit 1
fi

# ---------------------------------------------------------------------------
# Step 4: prepare the install destination
# ---------------------------------------------------------------------------

INSTALL_BIN_DIR="${TASTECODE_INSTALL_BIN_DIR:-${HOME}/.tastecode/bin}"
TASTECODE_BIN="${INSTALL_BIN_DIR}/${TASTECODE_BIN_NAME}"

step "Preparing the install destination"

mkdir -p "${INSTALL_BIN_DIR}"
ok "install directory ready: ${INSTALL_BIN_DIR}"

# ---------------------------------------------------------------------------
# Step 5: build and install the binary
# ---------------------------------------------------------------------------

step "Building and installing the tastecode binary (${BUILD_PROFILE})"

if [ "${BUILD_PROFILE}" = "release" ]; then
    LD_FLAGS="-s -w"
else
    LD_FLAGS=""
fi

info "running: go build ./cmd/tastecode/ (from ${MODULE_ROOT})"
info "installing binary to ${TASTECODE_BIN}"
info "this may take a few minutes on the first build"

(
    cd "${MODULE_ROOT}"
    if [ -n "${LD_FLAGS}" ]; then
        go build -ldflags="${LD_FLAGS}" -o "${TASTECODE_BIN}" ./cmd/tastecode/
    else
        go build -o "${TASTECODE_BIN}" ./cmd/tastecode/
    fi
)

if [ ! -x "${TASTECODE_BIN}" ]; then
    error "Expected binary not found at ${TASTECODE_BIN}"
    error "The build reported success but the binary is missing — check go output above."
    exit 1
fi

ok "built ${TASTECODE_BIN}"

# ---------------------------------------------------------------------------
# Step 6: install bundled plugins
# ---------------------------------------------------------------------------

step "Installing bundled plugins"

BUNDLED_SOURCE_DIR="${MODULE_ROOT}/plugins"
BUNDLED_TARGET_DIR="${HOME}/.tastecode/plugins/bundled"

if [ -d "${BUNDLED_SOURCE_DIR}" ]; then
    mkdir -p "$(dirname "${BUNDLED_TARGET_DIR}")"
    rm -rf "${BUNDLED_TARGET_DIR}"
    mkdir -p "${BUNDLED_TARGET_DIR}"
    cp -R "${BUNDLED_SOURCE_DIR}/." "${BUNDLED_TARGET_DIR}/"
    ok "bundled plugins installed to ${BUNDLED_TARGET_DIR}"
else
    warn "no bundled plugins directory found at ${BUNDLED_SOURCE_DIR}"
fi

# ---------------------------------------------------------------------------
# Step 7: configure shell PATH
# ---------------------------------------------------------------------------

step "Configuring shell PATH"

ensure_path_in_shell_profile "${HOME}/.zshrc"
ensure_path_in_shell_profile "${HOME}/.bashrc"

if [ -f "${HOME}/.bash_profile" ]; then
    ensure_path_in_shell_profile "${HOME}/.bash_profile"
fi

case ":${PATH}:" in
    *":${INSTALL_BIN_DIR}:"*)
        ok "${INSTALL_BIN_DIR} is available in the current PATH"
        ;;
    *)
        warn "${INSTALL_BIN_DIR} is not in the current shell PATH yet"
        info "open a new terminal or run: export PATH=\"\$HOME/.tastecode/bin:\$PATH\""
        ;;
esac

# ---------------------------------------------------------------------------
# Step 8: post-install verification
# ---------------------------------------------------------------------------

step "Verifying the installed binary"

if [ "${SKIP_VERIFY}" = "1" ]; then
    warn "verification skipped (--no-verify or TASTECODE_SKIP_VERIFY=1)"
else
    info "running: tastecode version"
    if VERSION_OUT="$("${TASTECODE_BIN}" version 2>&1)"; then
        ok "tastecode version -> ${VERSION_OUT}"
    else
        error "tastecode version failed:"
        printf '%s\n' "${VERSION_OUT}" 1>&2
        exit 1
    fi

    info "running: tastecode --help (smoke test)"
    if "${TASTECODE_BIN}" --help >/dev/null 2>&1; then
        ok "tastecode --help responded"
    else
        error "tastecode --help failed"
        exit 1
    fi
fi

# ---------------------------------------------------------------------------
# Step 9: next steps
# ---------------------------------------------------------------------------

step "Next steps"

cat <<EOF
${COLOR_GREEN}TasteCode is built and ready.${COLOR_RESET}

  Binary:  ${COLOR_BOLD}${TASTECODE_BIN}${COLOR_RESET}
  Profile: ${BUILD_PROFILE}
  PATH:    ${COLOR_BOLD}${INSTALL_BIN_DIR}${COLOR_RESET}

Try it out:

  ${COLOR_DIM}# interactive REPL${COLOR_RESET}
  tastecode

  ${COLOR_DIM}# one-shot prompt${COLOR_RESET}
  tastecode -- "summarize this repository"

Authentication:

  export ANTHROPIC_API_KEY="sk-ant-..."
  ${COLOR_DIM}# or use OAuth:${COLOR_RESET}
  tastecode login

For deeper docs, see go/README.md.
EOF

# clear the failure trap on clean exit
trap - EXIT
