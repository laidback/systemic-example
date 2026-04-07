# Contract Spec v1 — Laidback-System Operational Contracts

> **Status**: Normative · **Version**: 1.0.0 · **Effective**: 2026-04-02
>
> This document defines normative operational contracts for `install.sh` and `shiftctl` commands.
> Conformance language follows [RFC 2119](https://www.rfc-editor.org/rfc/rfc2119): **MUST**, **MUST NOT**,
> **SHOULD**, **SHOULD NOT**, **MAY**.

---

## Table of Contents

1. [Scope and Purpose](#1-scope-and-purpose)
2. [Reproducibility Contract](#2-reproducibility-contract)
3. [Result Contract](#3-result-contract)
4. [Idempotency Contract](#4-idempotency-contract)
5. [Security Contract](#5-security-contract)
6. [Profile Contract](#6-profile-contract)
7. [Exit Code Contract](#7-exit-code-contract)
8. [E2E Coverage Contract](#8-e2e-coverage-contract)
9. [Glossary](#9-glossary)

---

## 1. Scope and Purpose

This specification governs all operational behaviour of `install.sh` and every `shiftctl` command across
both the **dev** and **CI** execution profiles. It establishes the minimum guarantees that all maintainers,
consumers, and CI systems can rely on without reading source code.

### 1.1 Covered artefacts

| Artefact | Covered by this spec |
| -------- | -------------------- |
| `install.sh` | Yes — all sections |
| `shiftctl` binary (Go/Cobra, module `github.com/laidback/shiftctl`; default install: `~/.local/bin/shiftctl`) | Yes — all sub-commands |
| `bin/scripts/*.sh` | Yes — indirectly (through `shiftctl`) |
| `Dockerfile` | Yes — build-time behaviour |
| `mise.toml` / `mise.docker.toml` / `mise.ci.toml` | Yes — version pinning requirements |

### 1.2 Out of scope

- `laidback-agents` and managed gitops/iac work repositories own their internal implementation contracts.
- Personal `~/.zshrc.local` or machine-local overrides are not governed by this spec.

### 1.3 Workspace-managed repository policy

- Repositories orchestrated by `shiftctl setup` **MUST** live under `${LAIDBACK_WORKSPACE}/github.com/laidback/*`.
- `LAIDBACK_WORKSPACE` and `LAIDBACK_SYSTEM` **MUST** be treated as canonical base variables.
- Managed gitops/iac work repositories **MUST** follow this framework's wrapper and naming/layout policy.

---

## 2. Reproducibility Contract

### 2.1 Tool version pinning

- In **CI profile**, all tools installed through `mise` **MUST** have explicit version pins in
  `mise.ci.toml`. The string `"latest"` **MUST NOT** appear in `mise.ci.toml`.
- In **dev profile**, tools **MAY** use `"latest"` where stability risk is acceptable, but **SHOULD**
  document any tool that is intentionally unpinned.
- Version pins **SHOULD** include the full semver string (e.g. `"1.2.3"`) or a locked commit SHA.

### 2.2 Supply chain verification

- Any external binary fetched at install time **MUST** be verified against a known-good checksum before
  execution in CI profile.
- The `mise` installer itself **MUST** be fetched with checksum verification in CI profile. Bare
  `curl | sh` patterns **MUST NOT** be used in CI profile.
- Git repositories cloned during install **MUST** be cloned with `--depth=1` and **MUST** reference an
  explicit tag, branch ref, or commit SHA — not a mutable `HEAD`.
- Checksum mismatch or missing verification **MUST** cause the installer to exit with code 1 in CI
  profile.

### 2.3 Locked vs convenience installs

| Rule | Dev profile | CI profile |
| ---- | ----------- | ---------- |
| `"latest"` in tool config | MAY | MUST NOT |
| Checksum verification | SHOULD | MUST |
| Git clone with explicit ref | SHOULD | MUST |
| Bare `curl \| sh` patterns | MAY (with warning) | MUST NOT |

---

## 3. Result Contract

Every `shiftctl` command **MUST** emit a machine-readable result envelope on exit. The envelope captures
the outcome of the operation so that CI pipelines can parse results without relying on human-readable
output or exit codes alone.

### 3.1 Envelope schema

```json
{
  "status":        "changed | unchanged | failed",
  "operation":     "<command-name>",
  "changed_count": 0,
  "warnings_count": 0,
  "error_code":    null
}
```

| Field | Type | Required | Description |
| ----- | ---- | -------- | ----------- |
| `status` | string | **MUST** | One of `changed`, `unchanged`, or `failed` |
| `operation` | string | **MUST** | The `shiftctl` sub-command path (e.g. `setup workspace`) |
| `changed_count` | integer | **MUST** | Number of resources mutated; 0 when status is `unchanged` |
| `warnings_count` | integer | **MUST** | Number of non-fatal warnings emitted |
| `error_code` | string or null | **MUST** | Short error token when status is `failed`; `null` otherwise |

### 3.2 Output modes

- By default, the envelope **MUST** be written to stderr so it does not pollute stdout-captured output.
- When `--json-output` is passed, the envelope **MUST** be written to stdout as valid JSON and **MUST**
  be the last line of stdout.
- Human-readable progress lines **MAY** precede the envelope on stdout when `--json-output` is active.

### 3.3 Envelope for `install.sh`

`install.sh` **SHOULD** emit a plain-text summary line of the form:

```text
status=changed changed_count=N warnings=M
```

Full JSON envelope is not required for `install.sh` in v1, but **MUST** be adopted in v2 if
machine-parseable CI integration is required for the installer.

---

## 4. Idempotency Contract

### 4.1 General rule

All `shiftctl` commands and all sections of `install.sh` **MUST** be safe to execute more than once on
the same machine without producing an error or materially different outcome.

### 4.2 Idempotency semantics

| Invocation | Expected `status` |
| ---------- | ----------------- |
| First run on a clean machine | `changed` (mutations occurred) |
| Second run immediately after | `unchanged` (nothing to do) |
| Run after a destructive external change | `changed` (repairs the drift) |
| Run with invalid input | `failed` (no partial mutation) |

### 4.3 Read-only commands

Commands classified as **read-only** (e.g. `shiftctl doctor`, `shiftctl status`) **MUST NOT** mutate
state under any circumstances. They **MUST** always return `status=unchanged` in their envelope.

### 4.4 Partial failure

If a command cannot complete atomically, it **SHOULD** roll back any mutations it has already applied.
Where rollback is not feasible, the command **MUST** emit `status=failed` and document which resources
were left in a mutated state.

---

## 5. Security Contract

### 5.1 Fail-closed gates

- `mise trust` failures **MUST** be fatal in CI profile (exit 1). In dev profile, a warning **SHOULD**
  be printed but execution **MAY** continue.
- Secret scan errors detected by the pre-commit hook or any `shiftctl` security scan **MUST** block
  the operation in CI profile and **MUST NOT** be silently ignored.
- Checksum mismatch on any downloaded asset **MUST** abort the install immediately in CI profile.

### 5.2 Secrets

- Credentials, tokens, and private keys **MUST NOT** be hardcoded in any script, config file, or
  Dockerfile within this repository.
- Dynamic secrets **MUST** be read from environment variables or from an external secrets store
  (e.g. sops-encrypted files, `age` vault).
- The pre-commit hook **MUST** be installed globally on developer machines via `install.sh` to catch
  accidental credential commits.

### 5.3 Container image security

- Dockerfile `RUN` instructions **MUST NOT** add setuid or setgid binaries.
- The container image **MUST** run as a non-root user in normal operation.
- SBOM and provenance attestations **SHOULD** be attached to images published from CI builds.

### 5.4 Trust boundary

- Scripts fetched at runtime **MUST** be pinned to a known ref and verified before execution.
- Third-party GitHub Actions referenced in `.github/workflows/` **MUST** be pinned to a commit SHA
  rather than a mutable tag.

---

## 6. Profile Contract

Full profile definitions and selection logic are documented in [docs/PROFILES.md](PROFILES.md). This
section defines the normative rules that govern profile behaviour.

### 6.1 Profile selection

- The active profile **MUST** be determinable from the environment variable `LAIDBACK_PROFILE`.
- When `LAIDBACK_PROFILE` is unset, the profile **MUST** default to `dev`.
- In GitHub Actions CI, `LAIDBACK_PROFILE` **MUST** be set to `ci` by the workflow.

### 6.2 Profile invariants

- **Dev profile**: prioritises convenience and fast iteration. Allows `"latest"` tool versions,
  non-fatal security warnings, and interactive prompts.
- **CI profile**: prioritises reproducibility and security. Requires locked versions, fail-closed gates,
  and non-interactive execution.

### 6.3 Profile coercion

- A script running in CI **MUST NOT** silently fall back to dev-profile behaviour when CI profile is
  active. Any missing CI-required configuration **MUST** cause an immediate exit with code 1.

---

## 7. Exit Code Contract

All `shiftctl` commands and `install.sh` **MUST** use the following exit codes:

| Code | Meaning |
| ---- | ------- |
| `0` | Success — operation completed, state is correct |
| `1` | Failure — unrecoverable error, operation did not complete |
| `2` | Degraded — operation completed with non-fatal warnings; review output |

- Exit code `2` **MAY** be treated as a failure by CI systems that require a strict pass/fail gate.
- No other exit codes **MAY** be used for operational outcomes. Signal-terminated exits follow OS
  convention and are outside the scope of this contract.

---

## 8. E2E Coverage Contract

Contract Spec v1 requires the following end-to-end test lanes to be maintained. Each lane **MUST** pass
in a clean environment before any change can be considered complete.

| Lane | Test file | Scope |
| ---- | --------- | ----- |
| A — Smoke | `tests/e2e/lane-a-smoke.sh` | Bootstrap idempotency (`install.sh` twice) |
| B — Control-plane | `tests/e2e/lane-b-control-plane.sh` | `shiftctl doctor`, `init`, `apply` convergence |
| C — Kind stack | `tests/e2e/lane-c-kind.sh` | Full Kind cluster + GitOps readiness |
| D — Create service | `tests/e2e/lane-d-create-service.sh` | `shiftctl create service` golden-path pipeline |

- Lane A **MUST** complete in under 5 minutes on standard GitHub Actions runners.
- Lanes B and C **SHOULD** complete in under 10 minutes combined.
- All lanes **MUST** be deterministic: the same input always produces the same outcome.
- On failure, all lanes **MUST** export diagnostic artefacts (logs, events) to a known output path.

---

## 9. Glossary

| Term | Definition |
| ---- | ---------- |
| **CI profile** | Execution mode selected when `LAIDBACK_PROFILE=ci`; enforces reproducibility and security gates |
| **dev profile** | Execution mode when `LAIDBACK_PROFILE=dev` or unset; prioritises developer convenience |
| **fail-closed** | Behaviour where the system refuses to proceed rather than silently degrading on error |
| **idempotent** | An operation that produces the same result when executed multiple times |
| **mise** | The tool version manager used for all developer CLI tooling in this project |
| **result envelope** | The machine-readable JSON object emitted by every `shiftctl` command |
| **shiftctl** | The Laidback CLI entry point (`bin/shiftctl`) that orchestrates setup flows |
| **SBOM** | Software Bill of Materials — a structured list of components in a software artefact |
| **supply chain** | The chain of tools, scripts, and external repos consumed during install |
