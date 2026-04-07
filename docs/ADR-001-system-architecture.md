# ADR-001: System Architecture — Control Plane Layers

## Status

Accepted — 2026-04-07

> **Layers 1–4 implemented.** The CLI (ADR-002), pipeline engine, dispatcher, task model, and first
> golden-path workflow (`create service`, ADR-003) are all in production. The `.lobster` workflow
> definition format (ADR-004) is live for both `create-service` and `self-bootstrap`.
>
> **Remaining deferred:** `shiftctl setup` interactive wizard (dotfile linking TUI) and optional
> flow-state persistence (Layer 5). These are deferred, not abandoned.

---

## Context

shiftctl is a developer tool that:

- Bootstraps development environments (WSL2, Linux, macOS)
- Manages dotfiles and repositories within a "laidback workspace"
- Supports multiple interaction modes:
  - CLI (human)
  - TUI (interactive)
  - CI (machine / unattended)
  - MCP (programmatic / IDE integration)

The system must:

- Be deterministic and scriptable
- Provide a strong interactive UX when needed
- Integrate cleanly with automation systems
- Avoid duplication between human and machine logic

Additionally, concepts from OpenClaw (Lobster, TaskFlow) inform separation of concerns:

- Execution pipelines (deterministic)
- Workflow orchestration (stateful)
- Task abstraction (atomic work units)

### The Dockerfile Is the Architecture Statement

The Dockerfile is not a deployment detail — it is the canonical, executable proof of the architecture.
Its three build stages mirror the three architectural layers in execution order:

```
Stage 1 — shiftctl-builder  (golang:1.21-alpine)
  → Compiles the Go/Cobra CLI binary.  This is Layer 1.

Stage 2 — mcp-builder       (node:22-alpine)
  → Installs Node.js MCP proxy dependencies.  This is the multi-surface layer (ADR-004).

Stage 3 — laidback-dev      (ubuntu:24.04)
  → Copies both artifacts, then runs install.sh → shiftctl bootstrap.
    This is the first live exercise of the pipeline: the binary bootstraps the
    system that built it, using its own pipeline model.
```

When `docker build` completes, the resulting image is immediately usable as a dev environment with
shiftctl on `PATH` and the MCP server ready for VS Code (`.vscode/mcp.json`) and MCPorter.

### shiftctl Is Its Own First Customer

A key architectural invariant is that shiftctl **bootstraps itself according to its own internal working**.
`install.sh` is a minimal, pre-flight bootstrapper: it gathers just enough system information (OS,
arch, package manager, container context) for a clean setup, builds the shiftctl Go binary, and then
hands off unconditionally to shiftctl in **unattended (machine) mode**.

From that handoff point onwards, shiftctl drives its own setup via `shiftctl bootstrap`, which is
implemented as the first pipeline workflow:

```
install.sh
  └─ OS detection, prerequisites, mise, Go build
       └─ exec: shiftctl bootstrap --json-output   ← machine mode, pipeline model
            └─ pipeline.Execute([selfBootstrapTask])
                 └─ result envelope → exit
```

- `install.sh` scope: OS detection → prerequisites → Go build → hand off to `shiftctl bootstrap`.
- `shiftctl bootstrap` scope: workspace clone/refresh, git safe.directory, status envelope.
- The bootstrap is driven by `shiftctl/workflows/self-bootstrap.lobster` — the same format used for
  all other workflows.
- The Dockerfile runs this exact sequence at image build time, producing a reproducible dev environment.

**The first developer workflow after bootstrap is `shiftctl create service`**, which operates in
interactive (TUI resolver) or unattended (pipeline/CI) mode. This is the canonical golden-path
workflow and the live proof of Layers 2–4.

### Relation to Existing Architecture

This ADR builds on the control plane model described in `ARCHITECTURE.md` and the golden-path workflow
model in `docs/SHIFTSTACK.md`. The architecture defines:

- A single Go/Cobra control-plane binary (`github.com/laidback/shiftctl`, see ADR-002)
- A result envelope contract (`{status, operation, changed_count, warnings_count, error_code}`)
  enabling CI, MCP clients, and AI agents to parse outcomes without reading human output
- Multi-surface parity: interactive CLI, JSON/machine mode, and MCP tools share the same pipeline
  and contracts (see ADR-004)
- A dispatcher (`shiftctl/internal/dispatcher`) that reads `.lobster` workflow files and maps step
  IDs to Go task functions — no subprocess-per-step in the dispatched path
- A pipeline engine (`shiftctl/internal/pipeline`) with rollback-on-failure semantics

ADR-002 (Accepted) replaced the former TypeScript workflow plane with a statically compiled Go binary,
eliminating the Node.js runtime dependency from the control plane and merging the two-plane model into
a single control plane. The Node.js MCP proxy (`shiftmcp/server.js`) is intentionally thin —
it exposes Cobra sub-commands as MCP tools via `spawn()` with explicit argv, without owning any
business logic.

**MCP and IDE integration are live.** The `.vscode/mcp.json` configuration exposes the `shiftctl`
MCP server to VS Code Copilot immediately after setup. MCPorter can also invoke the server directly.
This is not deferred future work — it is a first-class delivery of the multi-surface parity principle.

---

## Decision

Adopt a layered architecture with a unified execution pipeline and explicit resolution system:

```
CLI (Go/Cobra)                   ← Layer 1: DONE (ADR-002)
    ↓
Intent + Resolver Layer          ← Layer 2: DONE (ADR-003: machine mode; interactive TUI deferred)
    ↓
Pipeline Execution Engine        ← Layer 3: DONE (pipeline.Execute + dispatcher.BuildPipeline)
    ↓
Task Layer (atomic operations)   ← Layer 4: DONE (ADR-003: create service; bootstrap)
    ↓
Optional Flow State Layer        ← Layer 5: deferred (TaskFlow-lite; not yet needed)
```

---

## Architecture Overview

### 1. CLI Layer (Go/Cobra) — *Implemented (ADR-002)*

The CLI is the primary interface and API surface, implemented as a statically compiled Go binary using
the Cobra framework (module `github.com/laidback/shiftctl`, `shiftctl/cmd/shiftctl/main.go`).

Current commands:

```sh
shiftctl status                      # read-only system status
shiftctl workspace status            # workspace path resolution
shiftctl bootstrap [--repo-url] [--force]  # self-bootstrap pipeline
shiftctl create service [--json | --name --team --template ...]
```

Responsibilities:

- Command structure and flag parsing
- Mode detection (`--mode auto|machine|interactive`; falls back to TTY check)
- Output formatting (result envelope per Contract Spec v1 §3)
- Exec handoff to the pipeline engine (Layer 3) via the dispatcher (Layer 3.5)

`shiftctl setup` (dotfile-linking wizard) is a stub — it prints a placeholder and returns
`status=unchanged`. The interactive TUI resolver for `setup` is deferred (see Layer 2 below).

---

### 2. Intent + Resolver Layer — *Machine mode: Implemented (ADR-003). Interactive TUI: Deferred.*

All inputs map to a shared Intent Object. In Go this is a per-command struct:

```go
type CreateServiceIntent struct {
    Name   string
    JiraID string
    Repo   string
}
```

#### Input Sources

- JSON (`--json`)
- CLI flags
- TUI input
- MCP requests

#### Resolver System

Missing or incomplete fields are handled via resolvers. Resolver behaviour is mode-dependent:

| Mode        | Behavior                          |
| ----------- | --------------------------------- |
| machine     | fail fast                         |
| interactive | resolve via TUI                   |
| MCP         | resolve via API                   |

Example:

- Missing `jira_id`
  - Machine → error
  - Interactive → prompt via TUI (list/create ticket)
  - MCP → delegated resolution

The resolver layer acts before pipeline execution, keeping the execution engine free of conditional input-gathering logic.

---

### 3. Execution Modes — *Implemented*

#### Mode Detection

```
if --json supplied   → machine mode
elif --mode given    → use it (auto|machine|interactive)
elif stderr is TTY   → interactive mode
else                 → machine mode
```

#### Modes

| Mode        | Description                               |
| ----------- | ----------------------------------------- |
| machine     | deterministic, no prompts, CI-safe        |
| interactive | TUI-enabled resolution                    |
| auto        | selects based on context                  |

Execution profiles (`LAIDBACK_PROFILE=dev|oci|ci`) are distinct from execution modes: profiles govern tool installation policy and gate strictness; modes govern runtime interactivity.

---

### 4. Pipeline Execution Engine — *Implemented*

Execution follows a deterministic pipeline driven by two packages:

- **`shiftctl/internal/pipeline`** — defines the `Task` interface (`Name()`, `Run(ctx)`, `Rollback(ctx)`)
  and `pipeline.Execute`, which runs tasks sequentially and rolls back in reverse on failure.
- **`shiftctl/internal/dispatcher`** — reads a `.lobster` YAML file, maps step IDs to registered
  `pipeline.Task` implementations via a `Registry`, and returns the ordered `[]Task` for execution.
  No subprocess is spawned per step in the dispatched path.

The `.lobster` file format (ADR-004) is the single source of truth for workflow step ordering. Both
the Lobster interpreter (OpenClaw surface) and the Go dispatcher (CLI/CI/MCP surface) consume the same
file.

All subprocess calls within tasks use `exec.Command(binary, args...)` — no shell interpolation
(ADR-002 D2). This constraint applies equally to task implementations.

This implements the golden-path pipeline pattern (collect → validate → expand → apply → emit)
described in `docs/SHIFTSTACK.md §Golden Path Workflow Model`.

---

### 5. Task Layer — *Implemented*

Tasks satisfy the `pipeline.Task` interface:

```go
type Task interface {
    Name() string
    Run(ctx context.Context) error
    Rollback(ctx context.Context) error
}
```

Live task implementations:

- `create service` pipeline: `createRepo`, `scaffoldRepo`, `registerRepo`, `patchPlatformApps`, `raisePR`
  (each a typed function in `shiftctl/cmd/shiftctl/create_service.go` wrapping `os/exec` calls)
- `bootstrap` pipeline: `selfBootstrapTask` (wraps `git clone` / `git pull` + `git config`)

Tasks do not orchestrate other tasks. External tools invoked: `gh`, `glab`, `git`, `gomplate`, `ajv`.

---

### 6. Optional Flow Layer (TaskFlow-lite) — *Deferred*

Introduced only when required:

- Long-running workflows
- Resumability
- Multi-step coordination

Responsibilities:

- Persist state
- Track progress
- Handle retries

Example:

```yaml
flow:
  id: create-service
  steps:
    - prepare
    - enrich
    - apply
```

---

### 7. Interactive Overlay (TUI) — *Deferred*

The TUI is a resolution layer, not a primary interface. Machine mode is fully implemented and is the
primary path for CI and MCP surfaces. The interactive TUI resolver is deferred until the resolver
layer is implemented for `shiftctl setup` and subsequent workflow commands.

When introduced, it is triggered only when:

- Required fields are missing and mode is `interactive`
- User explicitly passes `--mode interactive`

Example flow for `shiftctl create service` in interactive mode (future):

```
[ Step 1 ] Service Basics    — name, team
[ Step 2 ] Jira selection    — select/create/abort
[ Step 3 ] Repo selection    — existing or new
[ Step 4 ] Summary + confirm — diff preview before apply
```

The same command in pipeline mode (`--json service.json`) skips all prompts. Both paths share
identical intent objects, resolver contracts, and pipeline execution — the TUI is purely a resolution
adapter with no business logic of its own.

---

### 8. Approval Mechanism — *Future*

For sensitive operations:

```json
{
  "status": "needs_approval",
  "preview": {},
  "resumeToken": "abc123"
}
```

Resume:

```sh
shiftctl resume abc123 --approve
```

---

## Design Principles

1. **CLI is the API**
   All functionality must work without TUI.

2. **JSON is the contract**
   All layers communicate via structured data.

3. **Single execution pipeline**
   No separate logic for CLI, TUI, or MCP.

4. **Deterministic execution**
   No LLM or dynamic orchestration of steps.

5. **Resolvers handle uncertainty**
   Not the execution engine.

6. **Tasks are atomic**
   No embedded orchestration.

7. **State is optional**
   Introduced only when necessary.

8. **shiftctl is its own first customer**
   `shiftctl bootstrap` is the first command run using the pipeline/dispatcher model — it runs
   immediately after `install.sh` builds the binary. Every subsequent design decision is validated
   against the bootstrap dogfooding use case before developer-facing workflows are added.

9. **Closed regulation loops**
   Every operation emits a result envelope. Status commands give machine-readable health feedback.
   AI clients and CI systems close the loop: they can re-run operations and compare envelopes to
   detect and repair drift. The bootstrap itself is idempotent — running it twice is safe and the
   second run reports `status=unchanged`.

---

## Consequences

### Positive

- Clear separation of concerns
- Strong CI/CD compatibility
- Consistent behavior across interfaces
- Extensible (plugins, MCP, IDEs)
- Deterministic and debuggable

### Negative

- Requires disciplined design of JSON contracts
- Initial complexity in resolver system
- TUI must be carefully scoped to avoid bloat

---

## Alternatives Considered

### 1. TUI-first architecture (Ink-style)

Rejected:

- Breaks CI compatibility
- Adds runtime overhead
- Reduces portability

### 2. LLM-driven orchestration

Rejected:

- Non-deterministic
- Hard to debug
- Not suitable for infra tasks

### 3. Monolithic workflow engine (full TaskFlow)

Deferred:

- Too complex for initial scope
- Introduced only when needed

---

## Implementation Strategy

| # | Layer / Command | Status |
| - | --------------- | ------ |
| 1 | CLI (Go/Cobra) | ✅ Done — ADR-002 |
| 2 | `shiftctl bootstrap` — self-bootstrap pipeline (first live pipeline-model command) | ✅ Done |
| 3 | Intent struct + machine-mode resolver (`create service`) | ✅ Done — ADR-003 |
| 4 | Pipeline engine (`pipeline.Execute`) + dispatcher (`dispatcher.BuildPipeline`) | ✅ Done — ADR-004 |
| 5 | `shiftctl create service` — first developer golden-path workflow (machine + interactive modes) | ✅ Done — ADR-003 |
| 6 | MCP proxy + VS Code `.vscode/mcp.json` + MCPorter support | ✅ Done — ADR-004 |
| 7 | `shiftctl setup` interactive TUI wizard (dotfile linking, workspace init prompts) | 🔲 Deferred |
| 8 | Interactive TUI resolver overlay for `create service` and future commands | 🔲 Deferred |
| 9 | Approval mechanism (`needs_approval` / `resume`) | 🔲 Future |
| 10 | Optional flow-state persistence (TaskFlow-lite) | ⏸ Deferred (introduce only when needed) |

---

## Summary

shiftctl is designed as a:

> **deterministic intent-driven control plane for developer environments**

It combines:

- CLI-first design
- Resolver-based interactivity
- Pipeline-based execution
- Optional workflow state

This results in a system that is:

- usable by humans
- reliable in automation
- extensible across environments
- aligned with modern tooling patterns

**Bootstrap flow** (shiftctl as its own first customer):

```
install.sh           → OS detection, prereqs, mise, Go build, binary install
                           ↓ exec in machine mode (--json-output)
shiftctl bootstrap   → self-bootstrap pipeline (clone/refresh LAIDBACK_SYSTEM, git safe.directory)
                           ↓ result envelope → developer toolchain ready
shiftctl create service  → first developer golden-path workflow (TUI resolver or machine/CI mode)
```

The Dockerfile executes this exact flow at image build time, making the container the canonical
proof of the architecture.

---

## References

- `docs/ADR-002-build-system.md` — accepted Go/Cobra rewrite (implements Layer 1)
- `docs/ADR-003-golden-path-workflow.md` — first golden-path workflow (proposed; exercises layers 2–4)
- `ARCHITECTURE.md` — current control-plane architecture
- `docs/SHIFTSTACK.md` — full stack layer map and golden-path workflow model
- `docs/CONTRACT_SPEC_v1.md` — operational contracts (result envelope, profiles, exit codes)
- `docs/PROFILES.md` — profile selection and enforcement (`dev|oci|ci`)
