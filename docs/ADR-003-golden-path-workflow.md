# ADR-003: Golden-Path Workflow — Service Creation End-to-End

## Status

Accepted — 2026-04-07

> **Implemented.** `shiftctl create service` is shipped in `shiftctl/cmd/shiftctl/create_service.go`.
> The 5-task pipeline runs via `dispatcher.BuildPipeline` reading
> `shiftctl/workflows/create-service.lobster`. Machine mode is fully functional; interactive TUI
> resolver remains deferred (ADR-001 §7).

---

## Context

ADR-001 (Accepted) defines a layered architecture for shiftctl: CLI, Intent + Resolver, Pipeline
Execution Engine, Task Layer, and an optional Flow State layer. ADR-002 (Accepted) implements
Layer 1: the Go/Cobra CLI binary. `create service` was identified as the first end-to-end workflow
to validate the layered architecture in practice.

### What `create service` does

Creating a service involves a coordinated sequence of atomic tasks that together form a single coherent
operation:

1. **Create repository** — provision a new remote repository on GitHub (`gh`) or GitLab (`glab`).
2. **Scaffold repository** — clone the new repo locally and apply a template (via gomplate) to produce
   service boilerplate (code, CI, `.mise.toml`, `Makefile`, etc.).
3. **Register repository** — link the new repository into the workspace-managed repository registry
   (`~/.laidback/laidback.config.json` or a GitOps-managed config map).
4. **Create platform-app entry** — patch the `platform-apps` GitOps repository (e.g. ArgoCD/Flux app
   manifest) to introduce the new service.
5. **Raise pull request** — open a PR on the `platform-apps` repository for the platform-app patch,
   triggering review and automated reconciliation.

These steps cannot be meaningfully reordered or skipped (each step's output is an input to the next).
Together they implement the golden-path pipeline model described in `docs/SHIFTSTACK.md §Golden Path
Workflow Model`: collect → validate → expand → apply → emit.

### What the architecture requires

ADR-001 defines the execution contract:

- Each step is an **atomic task** (Layer 4): small, stateless, single-responsibility.
- Steps are composed into a **pipeline** (Layer 3): JSON in, JSON out, composable CLI units.
- Missing fields are resolved before execution by the **resolver layer** (Layer 2).
- The CLI layer (Layer 1) provides the `shiftctl create service` command surface.

This ADR defines how those layers are realised specifically for the `create service` workflow.

---

## Decision

### D1 — `shiftctl create service` as the first multi-task Go workflow command

`shiftctl create service` is implemented as a Go/Cobra sub-command under `github.com/laidback/shiftctl`.
The pipeline is driven by `dispatcher.BuildPipeline` reading
`shiftctl/workflows/create-service.lobster`, mapping step IDs to Go task functions:

```sh
shiftctl create service --name "payments-api" --team "payments" --template "go-service"
shiftctl create service --json service.json
```

This is a **mutation command**: it produces `status=changed` on success, `status=failed` on
unrecoverable error, and `status=unchanged` on idempotent re-run when all resources already exist.

### D2 — Pipeline decomposition via dispatcher + task functions

The workflow is dispatched via `dispatcher.BuildPipeline(workflowFile, registry)`, which reads the
`.lobster` YAML, maps each step ID to a registered `pipeline.Task` implementation, and returns the
ordered `[]Task` for `pipeline.Execute`. No sub-process is spawned per step in the dispatched path.

Each task function:

- Accepts the shared `createServiceIntent` struct.
- Uses `os/exec` with explicit argv slices (ADR-002 D2).
- Has no knowledge of sibling tasks or orchestration logic.

```
createRepo   → scaffoldRepo   → registerRepo   → patchPlatformApps   → raisePR
```

Tasks are isolated: failure stops the pipeline and triggers rollback in reverse order (§D5).

### D3 — Intent object and resolver contract

Input is normalised into `createServiceIntent` (lowercase — package-internal struct) before the
pipeline runs:

```go
type createServiceIntent struct {
    Name             string `json:"name"`
    Team             string `json:"team"`
    Template         string `json:"template"`
    Forge            string `json:"forge,omitempty"`
    Visibility       string `json:"visibility,omitempty"`
    PlatformAppsRepo string `json:"platform_apps_repo,omitempty"`
    JiraID           string `json:"jira_id,omitempty"`
}
```

Input sources (in precedence order, highest first):

1. CLI flags (`--name`, `--team`, `--template`, `--forge`, etc.)
2. `--json <path>` file (JSON); use `--json /dev/stdin` for piped input
3. Persisted laidback config (`~/.laidback/laidback.config.json`) for optional defaults
4. Resolver (interactive TUI or hard error in machine mode)

Mode detection: `--json` → machine; `--mode` flag overrides; stderr TTY → interactive; else machine.

In **machine mode**, all required fields must be present — missing required fields are a hard error.
In **interactive mode** (deferred; ADR-001 §7), missing fields are resolved via TUI prompts.

### D4 — Task definitions

Each task is a Go function in `shiftctl/cmd/shiftctl/create_service.go` registered in the
dispatcher's `Registry` under the step ID from `create-service.lobster`:

| Step ID | Go task function | External tools | Guardrails |
| ------- | ---------------- | -------------- | ---------- |
| `create_repo` | `buildCreateRepoTask` | `gh repo create` / `glab project create` | preflight: auth check; idempotency: skip if repo exists |
| `scaffold_repo` | `buildScaffoldRepoTask` | `git clone`, `gomplate` | validates template; renders into temp dir then moves |
| `register_repo` | `buildRegisterRepoTask` | internal (JSON write) | validates workspace config; backs up before mutation |
| `patch_platform_apps` | `buildPatchPlatformAppsTask` | `git`, `gomplate` | clones/reuses platform-apps repo; applies patch via template |
| `raise_pr` | `buildRaisePRTask` | `gh pr create` / `glab mr create` | preflight: dirty-tree check; idempotency: skip if open PR for same branch |

All external tool invocations use `exec.Command(binary, arg1, arg2, ...)` — no shell interpolation.
Credentials are sourced from environment variables or existing forge CLI auth state.

### D5 — Rollback policy

If any task in the pipeline fails:

1. The pipeline stops immediately (no subsequent tasks execute).
2. Tasks that expose a `Rollback(ctx)` function are called in reverse order.
3. `CreateRepo` and `RaisePR` expose rollback (delete the remote resource).
4. `ScaffoldRepo` exposes rollback (delete the local working directory).
5. `RegisterRepo` exposes rollback (restore the backup taken during the task).
6. `PatchPlatformApps` exposes rollback (reset the local branch and delete it).
7. Rollback failures are logged as warnings; the operation still exits with `status=failed`.

Where rollback is not feasible (e.g. the remote resource cannot be reached), the result envelope
documents which resources were left in a mutated state via `error_code` and human-readable stderr
output.

### D6 — Forge abstraction

The `--forge` flag (default: `github`) selects the underlying SCM implementation. Both forge
implementations satisfy the same `ForgeClient` interface:

```go
type ForgeClient interface {
    CreateRepo(name, team, visibility string) (RepoResult, error)
    RepoExists(name string) (bool, error)
    CreatePR(repo, branch, title, body string) (PRResult, error)
    PRExists(repo, branch string) (bool, error)
    DeleteRepo(name string) error
}
```

Implementations live in `shiftctl/internal/forge/github/` and `shiftctl/internal/forge/gitlab/`.
No other shiftctl code references forge-specific types directly.

### D7 — Template contract for scaffold and platform-app patch

Scaffold templates live under `shiftctl/templates/scaffold/<template-name>/`. Each template directory
contains gomplate-rendered files using the `.tmpl` extension. The `CreateServiceIntent` fields are
bound to the root gomplate context (`{{ .name }}`, `{{ .team }}`, etc.) following the existing
gomplate convention in this repository.

Platform-app patch templates live under `shiftctl/templates/platform-app/`. The patch template
produces a complete ArgoCD/Flux application manifest or equivalent, merged into the platform-apps
repo at a path derived from `{{ .name }}` and `{{ .team }}`.

### D8 — Result envelope

The `create service` command emits the Contract Spec v1 result envelope on completion:

```json
{
  "status": "changed",
  "operation": "create service",
  "changed_count": 5,
  "warnings_count": 0,
  "error_code": null
}
```

`changed_count` reflects the number of tasks that produced mutations (0–5). When the command is
re-run against an already-created service (all idempotency checks pass), `status` is `unchanged`
and `changed_count` is `0`.

---

## Scope

### In scope

| Item | Notes |
| ---- | ----- |
| `shiftctl create service` command | Cobra sub-command under `create` group |
| `CreateServiceIntent` struct + resolver scaffolding | Machine-mode only; interactive TUI deferred |
| Five pipeline tasks (create repo, scaffold, register, patch, PR) | Sequential; rollback on failure |
| `ForgeClient` interface + GitHub and GitLab implementations | Both forges required for initial release |
| Scaffold template contract and directory layout | At least one reference template (`go-service`) |
| Platform-app patch template | ArgoCD Application manifest as reference implementation |
| Idempotency for all five tasks | All tasks skip-if-exists |
| E2E lane D — `create service` | New lane against a test forge org / local GitLab instance |

### Out of scope (explicit)

| Item | Rationale |
| ---- | --------- |
| Interactive TUI resolver | ADR-001 §7; deferred until resolver layer is implemented |
| `create project` and other workflow commands | Separate future work; benefit from lessons learned here |
| Jira ticket creation / linking | Additive; can be a future task in the pipeline |
| AWS / Kubernetes provisioning | Infrastructure provisioning is out of scope for this workflow phase |
| Native Go MCP server | Node.js proxy is production-ready; native Go transport is future work |
| Full TaskFlow persistence | ADR-001 §6; deferred |

---

## Consequences

### Positive

- Delivers the first concrete developer-facing workflow, validating the ADR-001 layer model end to end.
- Establishes the task function contract, forge abstraction, and template conventions that subsequent
  workflows (`create project`, `start ticket`, etc.) can reuse directly.
- Machine-mode first design means CI automation and MCP clients can invoke the workflow directly
  (the Node.js MCP proxy and `.vscode/mcp.json` are production-ready).
- Rollback policy provides a safety net for partial failure without requiring distributed transaction
  semantics.

### Negative / risks

- Five external tool dependencies (`gh`/`glab`, `git`, `gomplate`) must be present at runtime.
  Preflight checks catch absence early, but the operator must configure forge auth before use.
- Rollback is best-effort for remote resources (repo deletion may fail if permissions are insufficient).
- The `platform-apps` repo path must be discoverable from config or flags; bootstrap of this config
  is a prerequisite the operator must satisfy before running the workflow.

---

## Alternatives Considered

### 1. Bash script pipeline (shiftstack-style)

A shell script calling `gh`, `glab`, `gomplate`, and `git` sequentially.

Rejected:
- No type safety; error handling is fragile.
- Contradicts ADR-002 D2 (no shell interpolation, `os/exec` only).
- Harder to unit-test individual pipeline stages.

### 2. Single monolithic Go function

One function in `cmd/shiftctl/create_service.go` doing all five operations inline.

Rejected:
- Prevents independent testing and reuse of individual tasks.
- Violates ADR-001 §5 (tasks must be atomic and non-orchestrating).

### 3. Separate `shiftctl create-repo`, `shiftctl scaffold`, etc. sub-commands piped together

Expose each task as a standalone CLI sub-command and compose them externally.

Deferred:
- Aligns with ADR-001 §4 (composable CLI pipeline) and will be implemented as a later enhancement,
  once the workflow is stable and the task contracts are proven.
- The initial implementation wraps the pipeline internally for ergonomics; the task functions are
  written as if they will be exposed as sub-commands in the future.

---

## Implementation Strategy

| # | Item | Status |
| - | ---- | ------ |
| 1 | `shiftctl/cmd/shiftctl/create_service.go` — `create service` sub-command, intent struct, mode detection | ✅ Done |
| 2 | Dispatcher integration — `dispatcher.BuildPipeline` reads `create-service.lobster`, maps to task registry | ✅ Done |
| 3 | Five pipeline task functions (create_repo, scaffold_repo, register_repo, patch_platform_apps, raise_pr) | ✅ Done |
| 4 | Rollback support via `pipeline.Execute` reverse rollback on failure | ✅ Done |
| 5 | `shiftctl/workflows/create-service.lobster` — canonical workflow definition | ✅ Done (ADR-004) |
| 6 | `tests/e2e/lane-d-create-service.sh` — E2E lane D | ✅ Done |
| 7 | MCP composite tool `shiftctl_create_service` in `shiftmcp/server.js` | ✅ Done (ADR-004) |
| 8 | `docs/CONTRACT_SPEC_v1.md §8` Lane D entry | 🔲 See ARCHITECTURE.md / CONTRACT_SPEC_v1 update |
| 9 | Interactive TUI resolver for missing fields | 🔲 Deferred (ADR-001 §7) |

---

## References

- `docs/ADR-001-system-architecture.md` — target layered architecture (layers 2–5 proposed)
- `docs/ADR-002-build-system.md` — Go/Cobra rewrite (implements Layer 1)
- `docs/SHIFTSTACK.md` — golden-path workflow model and full stack topology
- `docs/CONTRACT_SPEC_v1.md` — result envelope, exit codes, idempotency, E2E coverage contract
- `ARCHITECTURE.md` — control-plane model and workspace conventions
