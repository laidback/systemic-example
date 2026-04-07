#!/usr/bin/env bash
# =============================================================================
# laidback-system/install.sh
#
# Minimal bootstrapper: gets the machine to a state where mise + shiftctl work.
# Everything beyond that (dotfiles, shell setup, workspace init) is handled by
# shiftctl bootstrap, which this script exec's as its final step.
#
# Flow:
#   1) Resolve workspace paths
#   2) Detect system (OS, arch, package manager)
#   3) Install prerequisites (bash 5+, curl, git, zsh, mise)
#   4) Bootstrap self (clone/pull laidback-system)
#   5) Bootstrap tools (mise install) + build shiftctl + handoff
#
# Idempotent: safe to re-run
# =============================================================================

set -o errexit
set -o errtrace
set -o pipefail
set -o nounset

TRACE="${TRACE:-false}"
[[ "$TRACE" == "true" ]] && set -o xtrace

# ---------- constants ----------
SCRIPT_NAME="$(basename "${BASH_SOURCE[0]}")"
export SCRIPT_NAME
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEFAULT_WORKSPACE="${HOME}/workspace"
LAIDBACK_WORKSPACE="${LAIDBACK_WORKSPACE:-$DEFAULT_WORKSPACE}"
LAIDBACK_SYSTEM="${LAIDBACK_SYSTEM:-${LAIDBACK_WORKSPACE}/github.com/laidback/laidback-system}"
LAIDBACK_HOME="${LAIDBACK_HOME:-${HOME}/.laidback}"
SHIFTCTL_BIN="${SHIFTCTL_BIN:-/usr/local/bin/shiftctl}"
INSTALL_FORCE="${INSTALL_FORCE:-false}"

OS=""
ARCH=""
PKG_MANAGER=""
IS_MACOS=false
export IS_LINUX=false
IS_WSL=false
IS_CONTAINER=false

# ---------- cli flags ----------
for arg in "$@"; do
  case "$arg" in
    --force) INSTALL_FORCE="true" ;;
    --source-only) ;;
    *) ;;
  esac
done

# ---------- logging ----------
info() { printf "▸ %s\n" "$*"; }
ok() { printf "✓ %s\n" "$*"; }
warn() { printf "! %s\n" "$*"; }
die() { printf "✗ %s\n" "$*" >&2; exit 1; }
section() { printf "\n%s\n" "$1"; }
item() { printf "  - %s\n" "$1"; }

# Error Handling
function handle_error() {
    local err=${err:-$?}
    local reason=${reason:-No 'reason' provided}
    local LINE _ FILE
    read -r LINE _ FILE < <(caller 0) || true
    FILE="${FILE#"${SCRIPT_DIR}"/}"
    message=$(printf "%s %s" "${FILE}:${LINE}" "${reason}")
    die "${message}"
}
trap 'handle_error' ERR

# ---------- helpers ----------
require_sudo_if_needed() {
  command -v sudo >/dev/null 2>&1 || die "sudo is required for package installation"
}

pkg_install() {
  case "$PKG_MANAGER" in
    brew) brew install "$@" ;;
    apt) sudo apt-get install -y "$@" ;;
    dnf) sudo dnf install -y "$@" ;;
    *) die "unsupported package manager: $PKG_MANAGER" ;;
  esac
}

# ---------- phase 1: resolve paths ----------
resolve_workspace() {
  section "Resolving workspace:"
  item "$LAIDBACK_WORKSPACE"
  item "$LAIDBACK_HOME"

  mkdir -p "$LAIDBACK_WORKSPACE"
  mkdir -p "$LAIDBACK_HOME"
  mkdir -p "${LAIDBACK_HOME}/secrets/age"
  chmod 700 "$LAIDBACK_HOME" "${LAIDBACK_HOME}/secrets" "${LAIDBACK_HOME}/secrets/age"
  export LAIDBACK_WORKSPACE
  export LAIDBACK_HOME
  ok "workspace resolved"
}

# ---------- phase 2: detect system ----------
resolve_system_setup() {
  section "Resolving system setup:"

  OS="$(uname -s)"
  ARCH="$(uname -m)"
  [[ "$OS" == "Darwin" ]] && IS_MACOS=true
  [[ "$OS" == "Linux" ]] && IS_LINUX=true
  [[ -f /proc/version ]] && grep -qi microsoft /proc/version && IS_WSL=true
  [[ -f /.dockerenv ]] && IS_CONTAINER=true

  if command -v brew >/dev/null 2>&1; then
    PKG_MANAGER="brew"
  elif command -v apt-get >/dev/null 2>&1; then
    PKG_MANAGER="apt"
  elif command -v dnf >/dev/null 2>&1; then
    PKG_MANAGER="dnf"
  else
    die "no supported package manager found (brew/apt/dnf)"
  fi

  item "os=$OS arch=$ARCH wsl=$IS_WSL container=$IS_CONTAINER pkg=$PKG_MANAGER"
  ok "system setup resolved"
}

# ---------- phase 3: prerequisites ----------
bootstrap_prerequisites() {
  section "Resolving prerequisites:"
  require_sudo_if_needed

  if $IS_MACOS && ! command -v brew >/dev/null 2>&1; then
    info "installing Homebrew"
    /bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"
    PKG_MANAGER="brew"
  fi

  if (( BASH_VERSINFO[0] < 5 )); then
    info "installing bash 5+"
    pkg_install bash
    exec "$(command -v bash)" "$0" "$@"
  fi

  for tool in curl git; do
    if ! command -v "$tool" >/dev/null 2>&1; then
      pkg_install "$tool"
    fi
    item "$tool - $(command -v "$tool")"
  done

  if ! command -v zsh >/dev/null 2>&1; then
    pkg_install zsh
  fi
  item "zsh - $(zsh --version 2>/dev/null || echo unknown)"

  if ! command -v mise >/dev/null 2>&1; then
    if [[ "$PKG_MANAGER" == "brew" ]]; then
      brew install mise
    else
      curl -fsSL https://mise.run | sh
      export PATH="${HOME}/.local/bin:${PATH}"
    fi
  fi

  # resolve mise if not already on PATH
  if ! command -v mise >/dev/null 2>&1; then
    local try_path="${MISE_INSTALL_PATH:-${HOME}/.local/bin/mise}"
    [[ -x "$try_path" ]] && export PATH="$(dirname "$try_path"):${PATH}"
  fi
  command -v mise >/dev/null 2>&1 || die "mise not found"
  item "mise - $(mise --version 2>/dev/null || echo unknown)"

  ok "prerequisites ready"
}

# ---------- phase 4: bootstrap self ----------
bootstrap_self() {
  section "Bootstrap self:"

  local repo_url="https://github.com/laidback/laidback-system"
  [[ -n "${GITHUB_TOKEN:-}" ]] && repo_url="https://oauth2:${GITHUB_TOKEN}@github.com/laidback/laidback-system"

  if [[ -d "${LAIDBACK_SYSTEM}/.git" ]]; then
    item "existing checkout detected"
    git -C "$LAIDBACK_SYSTEM" pull --ff-only --quiet || warn "pull failed, continuing"
  elif [[ -e "$LAIDBACK_SYSTEM" ]]; then
    if [[ "${INSTALL_FORCE}" != "true" ]]; then
      die "path exists but is not a git checkout: ${LAIDBACK_SYSTEM} (re-run with --force)"
    fi
    rm -rf "$LAIDBACK_SYSTEM"
    mkdir -p "$(dirname "$LAIDBACK_SYSTEM")"
    git clone --depth=1 "$repo_url" "$LAIDBACK_SYSTEM"
  else
    mkdir -p "$(dirname "$LAIDBACK_SYSTEM")"
    git clone --depth=1 "$repo_url" "$LAIDBACK_SYSTEM"
  fi

  git config --global --add safe.directory "$LAIDBACK_SYSTEM" || warn "failed to add safe.directory"
  ok "bootstrap self ready"
}

# ---------- phase 5: tools + build + handoff ----------
bootstrap_tools_and_handoff() {
  section "Bootstrap tools:"

  local mise_toml="${LAIDBACK_SYSTEM}/mise.toml"
  [[ -f "$mise_toml" ]] || mise_toml="${SCRIPT_DIR}/mise.toml"
  [[ -f "$mise_toml" ]] || die "no mise.toml found"

  item "mise config: ${mise_toml}"
  mise trust "$mise_toml" >/dev/null 2>&1 \
    || warn "could not pre-trust ${mise_toml}; mise may prompt"

  # Pass GitHub token through for rate-limit avoidance
  local mise_github_token="${MISE_GITHUB_TOKEN:-${GITHUB_API_TOKEN:-${GITHUB_TOKEN:-}}}"

  item "mise install"
  (cd "$(dirname "$mise_toml")" \
    && MISE_CONFIG_FILE="$mise_toml" \
       GITHUB_TOKEN="$mise_github_token" \
       MISE_GITHUB_TOKEN="$mise_github_token" \
       GITHUB_API_TOKEN="$mise_github_token" \
       MISE_PYTHON_GITHUB_ATTESTATIONS=false \
       MISE_AQUA_GITHUB_ATTESTATIONS=false \
       MISE_GITHUB_ATTESTATIONS=false \
       mise install --quiet) \
    || warn "mise install had partial failures; continuing"

  # Activate mise for current shell
  if [[ -n "${ZSH_VERSION:-}" ]]; then
    eval "$(mise activate zsh 2>/dev/null || true)"
  else
    eval "$(mise activate bash 2>/dev/null || true)"
  fi

  # Ensure shims are on PATH
  local shims_dir="${MISE_DATA_DIR:-$HOME/.local/share/mise}/shims"
  export PATH="${shims_dir}:$PATH"

  ok "tools installed"

  # ── Build shiftctl ──
  section "Build shiftctl:"

  if [[ -x "$SHIFTCTL_BIN" ]]; then
    local ver
    if ver="$("$SHIFTCTL_BIN" --version 2>/dev/null)"; then
      item "shiftctl already installed: ${ver}"
      ok "shiftctl ready"
    fi
  fi

  if [[ ! -x "$SHIFTCTL_BIN" ]]; then
    command -v go >/dev/null 2>&1 || die "go toolchain not found"
    item "go version: $(go version)"

    local install_dir tmp_bin
    install_dir="$(dirname "$SHIFTCTL_BIN")"
    mkdir -p "$install_dir"
    tmp_bin="$(mktemp)"

    ( cd "${LAIDBACK_SYSTEM}/shiftctl" && go build -o "$tmp_bin" ./cmd/shiftctl ) \
      || { rm -f "$tmp_bin"; die "go build shiftctl failed"; }

    if [[ -w "$install_dir" ]]; then
      install -m 0755 "$tmp_bin" "$SHIFTCTL_BIN"
    else
      sudo install -m 0755 "$tmp_bin" "$SHIFTCTL_BIN"
    fi
    rm -f "$tmp_bin"
    ok "shiftctl built: ${SHIFTCTL_BIN}"
  fi

  # ── Handoff to shiftctl bootstrap ──
  section "Handing off to shiftctl bootstrap"
  [[ -x "$SHIFTCTL_BIN" ]] || die "shiftctl not found at $SHIFTCTL_BIN"

  if [[ "${INSTALL_FORCE}" == "true" ]]; then
    exec "$SHIFTCTL_BIN" bootstrap --force --json-output
  fi
  exec "$SHIFTCTL_BIN" bootstrap --json-output
}

# ---------- main ----------
main() {
  resolve_workspace
  resolve_system_setup
  bootstrap_prerequisites "$@"
  bootstrap_self
  bootstrap_tools_and_handoff
}

if [[ "${BASH_SOURCE[0]}" == "${0}" ]]; then
  main "$@"
fi
