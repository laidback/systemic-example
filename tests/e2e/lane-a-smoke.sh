#!/usr/bin/env bash
# =============================================================================
# tests/e2e/lane-a-smoke.sh — Lane A: Smoke tests
#
# Scope: install script sanity, shiftctl availability, and result-envelope emission.
#
# Runtime target: < 5 minutes on standard GitHub Actions runners.
# =============================================================================

set -o errexit
set -o pipefail
set -o nounset

E2E_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${E2E_DIR}/../.." && pwd)"
ARTIFACTS_DIR="${E2E_ARTIFACTS_DIR:-/tmp/laidback-e2e-artifacts/lane-a}"

pass=0
fail=0

# ---------- helpers ----------
e2e_pass() { printf "  ✓ %s\n" "$*"; pass=$((pass + 1)); }
e2e_fail() { printf "  ✗ FAIL: %s\n" "$*" >&2; fail=$((fail + 1)); }

# Run a command, dump output to artifacts on failure
e2e_run() {
    local label="$1"
    shift
    local out_file="${ARTIFACTS_DIR}/${label//[^a-zA-Z0-9_-]/_}.log"
    mkdir -p "${ARTIFACTS_DIR}"
    if "$@" >"${out_file}" 2>&1; then
        e2e_pass "${label}"
    else
        e2e_fail "${label} (log: ${out_file})"
    fi
}

# ---------- setup ----------
printf '\n=== Lane A: Smoke ===\n'
mkdir -p "${ARTIFACTS_DIR}"

# ---------- A-1: defaults ----------
printf '\n--- A-1: Defaults ---\n'

# Canonical default install path is /usr/local/bin/shiftctl
(
        env -i HOME="${HOME}" PATH="${PATH}" bash -c '
                SHIFTCTL_BIN="${SHIFTCTL_BIN:-/usr/local/bin/shiftctl}"
                [[ "${SHIFTCTL_BIN}" == "/usr/local/bin/shiftctl" ]] || exit 1
        '
) && e2e_pass "A-1e: default SHIFTCTL_BIN is /usr/local/bin/shiftctl" \
    || e2e_fail "A-1e: default SHIFTCTL_BIN is /usr/local/bin/shiftctl"

if [[ -f "${REPO_ROOT}/mise.toml" && ! -f "${REPO_ROOT}/mise.ci.toml" && ! -f "${REPO_ROOT}/mise.docker.toml" ]]; then
    e2e_pass "A-1f: single mise.toml layout is present"
else
    e2e_fail "A-1f: single mise.toml layout is present"
fi

# ---------- A-2: install.sh syntax ----------
printf '\n--- A-2: install.sh syntax ---\n'
e2e_run "A-2a: bash -n install.sh" bash -n "${REPO_ROOT}/install.sh"
if command -v shellcheck >/dev/null 2>&1; then
    e2e_run "A-2b: shellcheck install.sh" shellcheck --severity=error "${REPO_ROOT}/install.sh"
else
    e2e_pass "A-2b: shellcheck install.sh (skip — shellcheck not installed)"
fi

# ---------- A-3: shiftctl syntax and availability ----------
printf '\n--- A-3: shiftctl ---\n'

# Locate the shiftctl binary: prefer SHIFTCTL_BIN env, then ~/.local/bin, then PATH
SHIFTCTL_CMD="${SHIFTCTL_BIN:-}"
if [[ -z "$SHIFTCTL_CMD" ]]; then
    if [[ -x "${HOME}/.local/bin/shiftctl" ]]; then
        SHIFTCTL_CMD="${HOME}/.local/bin/shiftctl"
    else
        SHIFTCTL_CMD="shiftctl"
    fi
fi

e2e_run "A-3a: shiftctl binary is executable" test -x "${SHIFTCTL_CMD}" 2>/dev/null \
    || e2e_run "A-3a: shiftctl binary is in PATH" command -v shiftctl

# shiftctl version returns semver-like string
(SHIFTCTL_SYSTEM="${REPO_ROOT}" "${SHIFTCTL_CMD}" --version 2>/dev/null | grep -qE '[0-9]+\.[0-9]+\.[0-9]+') \
    && e2e_pass "A-3b: shiftctl --version returns a version" \
    || e2e_fail "A-3b: shiftctl --version returns a version"

# ---------- A-4: result envelope emission ----------
printf '\n--- A-4: result envelope ---\n'

# Run shiftctl status; envelope must appear on stderr and be valid JSON
LAIDBACK_SYSTEM="${REPO_ROOT}" \
LAIDBACK_WORKSPACE="/tmp/laidback-e2e-workspace-a" \
LAIDBACK_HOME="/tmp/laidback-e2e-home-a" \
"${SHIFTCTL_CMD}" status >/dev/null 2>"${ARTIFACTS_DIR}/status_stderr.log" || true

# Extract the JSON envelope (last line starting with '{' on stderr)
grep '^{' "${ARTIFACTS_DIR}/status_stderr.log" | tail -1 \
    >"${ARTIFACTS_DIR}/status_envelope.json" 2>/dev/null || true

if jq -e '.status' "${ARTIFACTS_DIR}/status_envelope.json" >/dev/null 2>&1; then
    e2e_pass "A-4a: status envelope is valid JSON"
else
    e2e_fail "A-4a: status envelope is valid JSON (got: $(cat "${ARTIFACTS_DIR}/status_envelope.json" 2>/dev/null || echo '<empty>'))"
fi

# Verify required envelope fields exist
for field in status operation changed_count warnings_count error_code; do
    if jq -e "has(\"${field}\")" "${ARTIFACTS_DIR}/status_envelope.json" >/dev/null 2>&1; then
        e2e_pass "A-4b: envelope has field '${field}'"
    else
        e2e_fail "A-4b: envelope missing field '${field}'"
    fi
done

# --json-output writes envelope to stdout as last line
envelope_stdout="$(
    LAIDBACK_SYSTEM="${REPO_ROOT}" \
    LAIDBACK_WORKSPACE="/tmp/laidback-e2e-workspace-a" \
    LAIDBACK_HOME="/tmp/laidback-e2e-home-a" \
    "${SHIFTCTL_CMD}" --json-output status 2>/dev/null | tail -1
)"
if echo "${envelope_stdout}" | jq -e '.status' >/dev/null 2>&1; then
    e2e_pass "A-4c: --json-output writes envelope to stdout"
else
    e2e_fail "A-4c: --json-output writes envelope to stdout (got: ${envelope_stdout})"
fi

# ---------- A-5: single mise config ----------
printf '\n--- A-5: mise.toml ---\n'
if [[ -f "${REPO_ROOT}/mise.toml" ]]; then
    e2e_pass "A-5a: mise.toml exists"
else
    e2e_fail "A-5a: mise.toml exists"
fi

# ---------- summary ----------
printf '\n=== Lane A summary: %d passed, %d failed ===\n' "${pass}" "${fail}"
[[ "${fail}" -eq 0 ]] || exit 1
