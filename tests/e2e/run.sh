#!/usr/bin/env bash
# =============================================================================
# tests/e2e/run.sh — Local E2E test runner
#
# Contract Spec v1 §8 — E2E Coverage Contract
#
# Usage:
#   ./tests/e2e/run.sh              # run lanes A and B (default)
#   ./tests/e2e/run.sh a            # run Lane A only
#   ./tests/e2e/run.sh b            # run Lane B only
#   ./tests/e2e/run.sh all          # run all lanes
#   LAIDBACK_E2E_LANES=a,b ./tests/e2e/run.sh  # run via env var
#
# Environment:
#   E2E_ARTIFACTS_DIR   path to write diagnostic artifacts (default: /tmp/laidback-e2e-artifacts)
#   LAIDBACK_E2E_LANES  comma-separated lane list: a,b (default: a,b)
# =============================================================================

set -o errexit
set -o pipefail
set -o nounset

E2E_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export E2E_ARTIFACTS_DIR="${E2E_ARTIFACTS_DIR:-/tmp/laidback-e2e-artifacts}"

# Determine which lanes to run
arg="${1:-}"
if [[ -n "${arg}" ]]; then
    LAIDBACK_E2E_LANES="${arg}"
fi
LAIDBACK_E2E_LANES="${LAIDBACK_E2E_LANES:-a,b}"

# Normalise: "all" → "a,b"
if [[ "${LAIDBACK_E2E_LANES}" == "all" ]]; then
    LAIDBACK_E2E_LANES="a,b"
fi

# ---------- helpers ----------
section() { printf '\n\033[1;34m%s\033[0m\n' "=== $* ==="; }
pass_msg() { printf '\033[0;32m✓ %s\033[0m\n' "$*"; }
fail_msg() { printf '\033[0;31m✗ %s\033[0m\n' "$*" >&2; }

start_time="${SECONDS}"
total_pass=0
total_fail=0

run_lane() {
    local lane="$1"
    local script=""
    # Use a glob in a controlled way to find the lane script
    for f in "${E2E_DIR}/lane-${lane}-"*.sh; do
        [[ -f "${f}" ]] && script="${f}" && break
    done
    if [[ -z "${script}" || ! -f "${script}" ]]; then
        fail_msg "Lane ${lane}: script not found in ${E2E_DIR}"
        total_fail=$((total_fail + 1))
        return
    fi

    section "Running Lane ${lane^^}: $(basename "${script}")"
    chmod +x "${script}"
    if bash "${script}"; then
        pass_msg "Lane ${lane^^} passed"
        total_pass=$((total_pass + 1))
    else
        fail_msg "Lane ${lane^^} FAILED — see artifacts in ${E2E_ARTIFACTS_DIR}/lane-${lane}"
        total_fail=$((total_fail + 1))
    fi
}

# ---------- run lanes ----------
section "Laidback-System E2E — profile: ${LAIDBACK_PROFILE:-dev}"
printf 'Lanes: %s\n' "${LAIDBACK_E2E_LANES}"
printf 'Artifacts: %s\n' "${E2E_ARTIFACTS_DIR}"
mkdir -p "${E2E_ARTIFACTS_DIR}"

IFS=',' read -ra LANES <<< "${LAIDBACK_E2E_LANES}"
for lane in "${LANES[@]}"; do
    lane="$(echo "${lane}" | tr -d ' ')"
    run_lane "${lane}"
done

# ---------- summary ----------
elapsed=$((SECONDS - start_time))
printf '\n'
section "E2E Summary"
printf 'Lanes run:   %s\n' "${LAIDBACK_E2E_LANES}"
printf 'Passed:      %d\n' "${total_pass}"
printf 'Failed:      %d\n' "${total_fail}"
printf 'Duration:    %ds\n' "${elapsed}"
printf 'Artifacts:   %s\n' "${E2E_ARTIFACTS_DIR}"

if [[ "${total_fail}" -gt 0 ]]; then
    fail_msg "${total_fail} lane(s) failed"
    exit 1
else
    pass_msg "All lanes passed"
fi
