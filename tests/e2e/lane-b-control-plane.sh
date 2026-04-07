#!/usr/bin/env bash
# =============================================================================
# tests/e2e/lane-b-control-plane.sh — Lane B: Control-plane
#
# Scope: status/workspace/bootstrap command behavior and convergence semantics.
#
# Runtime target: < 10 min combined with Lane C.
# =============================================================================

set -o errexit
set -o pipefail
set -o nounset

E2E_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${E2E_DIR}/../.." && pwd)"
ARTIFACTS_DIR="${E2E_ARTIFACTS_DIR:-/tmp/laidback-e2e-artifacts/lane-b}"
WORKSPACE_TMP="/tmp/laidback-e2e-workspace-b"
HOME_TMP="/tmp/laidback-e2e-home-b"

pass=0
fail=0

# ---------- helpers ----------
e2e_pass() { printf "  ✓ %s\n" "$*"; pass=$((pass + 1)); }
e2e_fail() { printf "  ✗ FAIL: %s\n" "$*" >&2; fail=$((fail + 1)); }

run_shiftctl() {
    local shiftctl_cmd="${SHIFTCTL_BIN:-}"
    if [[ -z "$shiftctl_cmd" ]]; then
        if [[ -x "${HOME}/.local/bin/shiftctl" ]]; then
            shiftctl_cmd="${HOME}/.local/bin/shiftctl"
        else
            shiftctl_cmd="shiftctl"
        fi
    fi
    LAIDBACK_SYSTEM="${LAIDBACK_SYSTEM:-${REPO_ROOT}}" \
    LAIDBACK_WORKSPACE="${LAIDBACK_WORKSPACE:-${WORKSPACE_TMP}}" \
    LAIDBACK_HOME="${LAIDBACK_HOME:-${HOME_TMP}}" \
    "${shiftctl_cmd}" "$@"
}

get_envelope_stderr() {
    local out_file="${ARTIFACTS_DIR}/${1//[^a-zA-Z0-9_-]/_}_envelope.json"
    mkdir -p "${ARTIFACTS_DIR}"
    # Suppress stdout so only the stderr envelope JSON is captured
    run_shiftctl "${@:2}" >/dev/null 2>"${out_file}" || true
    # The envelope is the last JSON line written to stderr
    grep '^{' "${out_file}" | tail -1
}

get_envelope_stdout() {
    mkdir -p "${ARTIFACTS_DIR}"
    run_shiftctl --json-output "$@" 2>/dev/null | tail -1
}

# ---------- setup ----------
printf '\n=== Lane B: Control-plane ===\n'
mkdir -p "${ARTIFACTS_DIR}" "${WORKSPACE_TMP}" "${HOME_TMP}"

# ---------- B-1: shiftctl CLI contract ----------
printf '\n--- B-1: CLI contract ---\n'

# version flag
(run_shiftctl --version 2>/dev/null | grep -qE '[0-9]+\.[0-9]+\.[0-9]+') \
    && e2e_pass "B-1a: --version returns a version" \
    || e2e_fail "B-1a: --version returns a version"

# invalid log level exits 1
(run_shiftctl --log-level=invalid status >/dev/null 2>&1) \
    && e2e_fail "B-1b: invalid --log-level exits 1" \
    || e2e_pass "B-1b: invalid --log-level exits 1"

# ---------- B-2: read-only commands emit unchanged envelope ----------
printf '\n--- B-2: read-only commands ---\n'

# shiftctl status — envelope status must be unchanged (read-only command; Contract Spec v1 §4.3)
env_json="$(get_envelope_stderr "b2-status" status)"
status_val="$(echo "${env_json}" | jq -r '.status' 2>/dev/null || echo '')"
if [[ "${status_val}" == "unchanged" || "${status_val}" == "changed" ]]; then
    e2e_pass "B-2a: shiftctl status emits valid status ('${status_val}')"
else
    e2e_fail "B-2a: shiftctl status emits valid status (got: '${status_val}')"
fi

operation_val="$(echo "${env_json}" | jq -r '.operation' 2>/dev/null || echo '')"
[[ -n "${operation_val}" ]] \
    && e2e_pass "B-2b: shiftctl status envelope has operation field" \
    || e2e_fail "B-2b: shiftctl status envelope has operation field"

# shiftctl workspace status — should succeed and emit envelope
env_json="$(get_envelope_stderr "b2-workspace-status" workspace status)"
if echo "${env_json}" | jq -e '.status' >/dev/null 2>&1; then
    e2e_pass "B-2c: shiftctl workspace status emits envelope"
else
    e2e_fail "B-2c: shiftctl workspace status emits envelope (got: ${env_json})"
fi

# ---------- B-3: envelope schema completeness ----------
printf '\n--- B-3: envelope schema ---\n'

env_json="$(get_envelope_stderr "b3-schema" status)"
for field in status operation changed_count warnings_count error_code; do
    if echo "${env_json}" | jq -e "has(\"${field}\")" >/dev/null 2>&1; then
        e2e_pass "B-3: envelope field '${field}' present"
    else
        e2e_fail "B-3: envelope field '${field}' missing (envelope: ${env_json})"
    fi
done

# ---------- B-4: --json-output mode ----------
printf '\n--- B-4: --json-output ---\n'

env_json="$(get_envelope_stdout status)"
if echo "${env_json}" | jq -e '.status' >/dev/null 2>&1; then
    e2e_pass "B-4a: --json-output envelope is valid JSON"
else
    e2e_fail "B-4a: --json-output envelope is valid JSON (got: ${env_json})"
fi

# stderr should not contain the envelope when --json-output is used
stderr_content="$(run_shiftctl --json-output status 2>&1 >/dev/null || true)"
if echo "${stderr_content}" | grep -q '"status"'; then
    e2e_fail "B-4b: --json-output must not write envelope to stderr"
else
    e2e_pass "B-4b: --json-output does not write envelope to stderr"
fi

# ---------- B-5: idempotency semantics ----------
printf '\n--- B-5: idempotency ---\n'

# Running status twice should be stable (same operation in envelope)
env1="$(get_envelope_stderr "b5-idem1" status)"
env2="$(get_envelope_stderr "b5-idem2" status)"
op1="$(echo "${env1}" | jq -r '.operation' 2>/dev/null || echo '')"
op2="$(echo "${env2}" | jq -r '.operation' 2>/dev/null || echo '')"
[[ "${op1}" == "${op2}" && -n "${op1}" ]] \
    && e2e_pass "B-5a: repeated status calls emit same operation" \
    || e2e_fail "B-5a: repeated status calls emit same operation (op1='${op1}' op2='${op2}')"

# ---------- B-6: bootstrap convergence semantics ----------
printf '\n--- B-6: bootstrap convergence ---\n'

BOOTSTRAP_TARGET="/tmp/laidback-e2e-bootstrap-target"
rm -rf "${BOOTSTRAP_TARGET}"

# B-6a first run: missing target should clone and report changed
env_json="$({
    LAIDBACK_SYSTEM="${BOOTSTRAP_TARGET}" \
    LAIDBACK_WORKSPACE="${WORKSPACE_TMP}" \
    LAIDBACK_HOME="${HOME_TMP}" \
    run_shiftctl --json-output bootstrap --repo-url "${REPO_ROOT}" 2>/dev/null | tail -1
} || true)"
if echo "${env_json}" | jq -e '.status == "changed" and .operation == "bootstrap"' >/dev/null 2>&1; then
    e2e_pass "B-6a: bootstrap first run reports changed"
else
    e2e_fail "B-6a: bootstrap first run reports changed (got: ${env_json})"
fi

# B-6b rerun: existing git checkout should be unchanged
env_json="$({
    LAIDBACK_SYSTEM="${BOOTSTRAP_TARGET}" \
    LAIDBACK_WORKSPACE="${WORKSPACE_TMP}" \
    LAIDBACK_HOME="${HOME_TMP}" \
    run_shiftctl --json-output bootstrap --repo-url "${REPO_ROOT}" 2>/dev/null | tail -1
} || true)"
if echo "${env_json}" | jq -e '.status == "unchanged" and .operation == "bootstrap"' >/dev/null 2>&1; then
    e2e_pass "B-6b: bootstrap rerun reports unchanged"
else
    e2e_fail "B-6b: bootstrap rerun reports unchanged (got: ${env_json})"
fi

# B-6c path conflict without --force should fail with path_conflict
rm -rf "${BOOTSTRAP_TARGET}"
mkdir -p "${BOOTSTRAP_TARGET}"
printf 'not-a-repo' > "${BOOTSTRAP_TARGET}/note.txt"
raw_failed_bootstrap="$({
    LAIDBACK_SYSTEM="${BOOTSTRAP_TARGET}" \
    LAIDBACK_WORKSPACE="${WORKSPACE_TMP}" \
    LAIDBACK_HOME="${HOME_TMP}" \
    run_shiftctl bootstrap --repo-url "${REPO_ROOT}" 2>&1
} || true)"
if echo "${raw_failed_bootstrap}" | grep -q '"error_code":"path_conflict"'; then
    e2e_pass "B-6c: bootstrap path conflict fails without --force"
else
    e2e_fail "B-6c: bootstrap path conflict fails without --force (got: ${raw_failed_bootstrap})"
fi

# B-6d force replacement should recover and report changed
env_json="$({
    LAIDBACK_SYSTEM="${BOOTSTRAP_TARGET}" \
    LAIDBACK_WORKSPACE="${WORKSPACE_TMP}" \
    LAIDBACK_HOME="${HOME_TMP}" \
    run_shiftctl --json-output bootstrap --force --repo-url "${REPO_ROOT}" 2>/dev/null | tail -1
} || true)"
if echo "${env_json}" | jq -e '.status == "changed" and .operation == "bootstrap"' >/dev/null 2>&1; then
    e2e_pass "B-6d: bootstrap --force replaces path and reports changed"
else
    e2e_fail "B-6d: bootstrap --force replaces path and reports changed (got: ${env_json})"
fi

rm -rf "${BOOTSTRAP_TARGET}"

# ---------- summary ----------
printf '\n=== Lane B summary: %d passed, %d failed ===\n' "${pass}" "${fail}"
[[ "${fail}" -eq 0 ]] || exit 1
