# ADR-004: Workflow Definition — `.lobster` + Multi-Surface Execution

## Status

Accepted — 2026-04-07

> **Implemented.** The `.lobster` workflow format, JSON Schema, dispatcher, and MCP tools are all
> shipped. `create-service.lobster` and `self-bootstrap.lobster` are the two live workflow files.
> The VS Code MCP server (`shiftmcp/server.js`) and `.vscode/mcp.json` are production-ready.
> MCPorter can invoke all MCP tools directly.

---

## Context

ADR-003 (Accepted) defines the five-task `create service` pipeline. During design, the question of
*how a workflow is specified* across multiple execution surfaces was deferred to this ADR:

- **OpenClaw / Lobster** — a platform automation agent that runs `.lobster` workflow files
- **VS Code Copilot (MCP)** — calls MCP tools exposed by `shiftmcp/server.js`
- **CLI interactive** — `shiftctl create service` with a resolver loop for missing fields
- **CI / machine** — `shiftctl create service --json service.json` with precomputed inputs

This ADR answers four interconnected questions raised during design:

1. Should the workflow file be *interpreter-executed* (Lobster reads and runs it) or *dispatched*
   (the Go binary reads and executes it)?
2. Does OpenClaw/Lobster call each task as a separate MCP tool, or call `shiftctl create service`
   as one tool and let Go handle sequencing?
3. What is the enrichment contract — what fields must the caller supply vs. what is derivable?
4. How do TUI and MCP surfaces both satisfy the same required-field contract (the resolver loop
   protocol)?

---

## Decision

### D1 — The `.lobster` file is the canonical workflow definition

Each workflow is declared in a single `shiftctl/workflows/<name>.lobster` YAML file, following the
[OpenClaw Lobster workflow format](https://docs.openclaw.ai/tools/lobster#workflow-files-lobster).
This file is the single source of truth for *what the workflow does* — the steps, their ordering,
and the data that flows between them.

The canonical Lobster format (as used in the email-triage example):

```yaml
name: create-service

args:
  name:
    description: "Service name (kebab-case)"
  team:
    description: "Owning team slug"
  template:
    description: "Scaffold template name"
  forge:
    default: "github"

steps:
  - id: create_repo
    command: shiftctl create repo --name $args.name --team $args.team --template $args.template --forge $args.forge --json-output

  - id: scaffold_repo
    command: shiftctl scaffold repo --json-output
    stdin: $create_repo.stdout

  - id: register_repo
    command: shiftctl register repo --json-output
    stdin: $scaffold_repo.stdout

  - id: patch_platform_apps
    command: shiftctl patch platform-apps --json-output
    stdin: $register_repo.stdout

  - id: raise_pr
    command: shiftctl raise pr --json-output
    stdin: $patch_platform_apps.stdout
```

Key format points:
- Steps have `id` and `command` — no `type:` wrapper
- `stdin: $stepId.stdout` pipes the prior step's stdout to the next step's stdin
- `args:` at top level declares workflow inputs (with optional `default:`)
- `$args.<name>` interpolates a workflow arg in a command
- `approval: required` pauses execution and emits `needs_approval` (future use)
- `condition: $stepId.approved` gates a step on an approval result (future use)

### D2 — Interpreted vs dispatched — use both, deliberately

This is not a binary choice. The same `.lobster` file is consumed by two different executors:

**Interpreted path (Lobster/OpenClaw):** Lobster reads the `.lobster` file, spawns each `command:`
as a subprocess, and pipes `stdout → stdin` between steps. The Go binary implements the correct
atomic sub-commands. No Lobster-aware code lives in the Go binary.

**Dispatched path (Go binary reads `.lobster`):** `shiftctl create service` uses
`dispatcher.BuildPipeline` to read `shiftctl/workflows/create-service.lobster`, map step IDs to
registered Go task functions via a `Registry`, and execute them via `pipeline.Execute` — without
spawning sub-processes for each step. This is the path for CLI, CI, and MCP execution; Lobster is
not required.

```
OpenClaw surface:
  LLM: "run create-service.lobster with name=payments-api team=payments template=go-service"
  → Lobster interpreter → spawn shiftctl subcommands → pipe stdout/stdin → result envelope

CLI / CI surface:
  shiftctl create service --json service.json
  → dispatcher.BuildPipeline(create-service.lobster, registry)
  → pipeline.Execute([createRepo, scaffoldRepo, registerRepo, patchPlatformApps, raisePR])
  → result envelope

MCP surface (VS Code Copilot / MCPorter):
  shiftctl_create_service({name, team, template})
  → shiftmcp/server.js spawns shiftctl with --json-output
  → Go binary dispatches task functions via dispatcher
  → result envelope
```

All paths produce the same result envelope (Contract Spec v1). The workflow file is the single
source of truth — read by both the Lobster interpreter and the Go dispatcher.

The second live workflow, `shiftctl/workflows/self-bootstrap.lobster`, demonstrates that the pattern
generalises: it uses the same format with a single step (`self_bootstrap`) registered as the
`shiftctl bootstrap` task.

### D3 — Lobster as orchestrator saves tokens and hardens the process

Lobster is itself a tool that orchestrates multi-step pipelines deterministically, without an LLM
deciding the sequencing at each step:

- **Without Lobster:** the LLM calls `shiftctl_create_repo`, reads the result, calls
  `shiftctl_scaffold_repo`, reads the result… five round-trips, five opportunities for hallucination.
- **With Lobster:** the LLM makes one decision ("run this workflow with these args"). Lobster handles
  all five steps, all stdin/stdout piping, and all error propagation internally. The LLM only sees
  the final result envelope.

For this reason: **OpenClaw uses Lobster (the file path) for minimal token cost and maximum
determinism. VS Code Copilot uses the `shiftctl_create_service` composite MCP tool (one call,
Go handles sequencing internally). Both are equivalent one-call composites.** The individual
task-level MCP tools (`shiftctl_create_repo` etc.) exist for step-level debugging and partial
re-runs, not for normal workflow execution.

### D4 — Enrichment contract: AJV guarantees minimum input; gomplate derives the rest

```
caller supplies required fields  ← AJV validates schemas/<name>.schema.json
         ↓
first task step (create_repo)    ← enriches: adds forge defaults, derives org, normalises names
         ↓
each subsequent step              ← receives accumulated JSON via stdin, adds its output fields
         ↓
gomplate in scaffold/patch steps  ← derives per-template fields from accumulated context
```

Rules:
1. The JSON Schema (`schemas/create-service.schema.json`) defines the *minimum surface* the caller
   must supply. Enrichment is not the caller's job.
2. The orchestrator (Lobster or Go binary) only pipes context — it never derives fields.
3. The first step's command receives required args as CLI flags (from `$args.<name>`); all
   subsequent steps receive the accumulated JSON context via `stdin: $prevStep.stdout`.
4. Templates decide what is derived and how — not the schema, not the orchestrator.

This means: AJV validation is a precondition gate (no side effects before it passes); gomplate
enrichment is a pipeline side-effect (fields accumulate as the pipeline progresses).

### D5 — Resolver loop protocol: same required-field contract, different surfaces

All surfaces satisfy the same required-field contract — the `required` array in
`schemas/<name>.schema.json`. How they satisfy it differs:

| Surface | How missing required fields are resolved |
|---|---|
| **Lobster / OpenClaw** | OpenClaw's own resolution channel (e.g. chat prompt → user replies → args satisfied) |
| **MCP (VS Code Copilot)** | Zod schema on MCP tool mirrors the JSON Schema → Copilot prompts in-editor before calling; validated input arrives in one MCP call |
| **CLI interactive** | Go resolver loop: iterate over `required` fields absent from current intent → one TUI prompt per missing field → re-validate → execute |
| **CI / machine** | No resolution. Missing `required` fields = hard error (exit 1, no side effects). |

The JSON Schema is the single source of truth for "what constitutes valid minimum input." No surface
invents its own required-field list. The Zod schema in `shiftmcp/server.js` must mirror it.

### D6 — Each surface uses the workflow definition in a consistent way

| Surface | Execution model | Who resolves fields | One call or N calls? |
|---|---|---|---|
| **Lobster / OpenClaw** | Lobster interpreter reads `.lobster`; spawns each command; pipes stdout/stdin | OpenClaw channel | 1 (Lobster) |
| **MCP (VS Code Copilot / MCPorter)** | `shiftctl_create_service` composite tool; Go binary dispatches all 5 tasks via dispatcher | Copilot in-editor prompts (Zod schema) | 1 (MCP composite) |
| **CLI interactive** | `shiftctl create service`; Go dispatcher reads `.lobster` | TUI resolver loop (deferred) | 1 (single command) |
| **CI / machine** | `shiftctl create service --json`; Go dispatcher reads `.lobster` | None — hard error | 1 (single command) |

All four surfaces execute the same five tasks in the same order. The surface determines only how
missing inputs are resolved and what spawns the execution.

**IDE availability**: After `install.sh` runs, the MCP server is immediately available in VS Code
via `.vscode/mcp.json` (configured as the `shiftctl` server). MCPorter provides an invocation
runtime abstraction for both VS Code and OpenClaw surfaces.

### D7 — Zod schemas in the MCP server mirror the JSON Schema

The MCP `server.js` uses [Zod](https://zod.dev) to declare parameter schemas for MCP tools.
The Zod schema for `shiftctl_create_service` mirrors `schemas/create-service.schema.json`.
When a new workflow is added:

1. Add `schemas/<name>.schema.json` (canonical — used for AJV validation in CLI/CI and as the
   resolver loop's source of required fields)
2. Add `shiftctl/workflows/<name>.lobster` (Lobster-format workflow file)
3. Add the corresponding Zod schema and MCP tools in `shiftmcp/server.js`
4. The Zod and JSON Schema definitions must stay in sync; divergence is a bug

---

## Scope

### In scope

| Item | Notes |
|---|---|
| `schemas/create-service.schema.json` | JSON Schema (draft-07) for `create service` intent |
| `shiftctl/workflows/create-service.lobster` | Canonical Lobster workflow file (5 steps, correct format) |
| `shiftmcp/server.js` — composite + task-level tools | `shiftctl_create_service` + 5 task tools |
| This ADR | Establishes the convention for all future workflows |

### Out of scope (explicit)

| Item | Rationale |
|---|---|
| Go implementation of `create repo`, `scaffold repo`, etc. sub-commands | ADR-003 implementation work; separate PR |
| Interactive TUI resolver | ADR-001 §7; deferred |
| Approval gates in the workflow | Not required for initial composable automation (Lobster supports `approval: required` and `condition: $step.approved` — additive when needed) |
| Workflow discovery / auto-loading in Go binary | Next iteration; `.lobster` files are currently the spec and Lobster-interpreted; Go dispatch is a future optimisation |

---

## Consequences

### Positive

- Single canonical workflow file that works for all four surfaces without translation
- Adding a new workflow is mechanical: JSON Schema + `.lobster` + MCP tools
- Lobster users get token-efficient one-call automation; CLI/CI users get the same without Lobster
- The interpreted/dispatched duality means the format is not Lobster-only: the Go binary can
  run workflows in environments where Lobster is not installed
- Task-level MCP tools enable step-by-step debugging and partial re-runs
- The resolver loop protocol is surface-agnostic: all surfaces resolve the same required fields

### Negative / risks

- Zod and JSON Schema definitions must be kept in sync manually (no code generation yet)
- The `.lobster` format is controlled by OpenClaw; breaking changes to the format require
  updating all workflow files and the Go dispatcher
- The `command:` steps reference `shiftctl` sub-commands that do not exist yet — the `.lobster`
  files are currently forward-declarations until the Go implementation (ADR-003) catches up

---

## Alternatives Considered

### 1. Single workflow YAML format (not `.lobster`)

A custom `create-service.workflow.yaml` in a home-grown format.

Rejected: OpenClaw/Lobster cannot consume it without a translation layer. Adds a custom
parser/executor to the Go binary.

### 2. No workflow file — inline task dispatch in Go

The Go binary knows the five steps hardcoded in `createservice/runner.go`.

Rejected: Adding a new workflow requires a Go code change (compile cycle). Lobster cannot run
steps composably. No single artefact serves as documentation of the workflow.

### 3. Interpreted-only (no Go dispatch)

The `.lobster` file is only run by Lobster. CLI/CI users must have Lobster installed.

Rejected: CI environments typically do not have Lobster. The Go binary is a statically compiled
binary installed via `install.sh`; it must work standalone.

### 4. Dispatched-only (Go reads `.lobster`, Lobster not used)

The Go binary is the only executor. The `.lobster` format is just a config file.

Rejected: Lobster's token-saving, one-call orchestration for OpenClaw is a first-class use case.
The file must be a valid Lobster workflow.

---

## Implementation Strategy

| # | Item | Status |
|---|---|---|
| 1 | `schemas/create-service.schema.json` — JSON Schema for create service intent | ✅ Done |
| 2 | `shiftctl/workflows/create-service.lobster` — canonical Lobster workflow (5 steps) | ✅ Done |
| 3 | `shiftctl/workflows/self-bootstrap.lobster` — second live workflow (1 step) | ✅ Done |
| 4 | `shiftmcp/server.js` — composite tool `shiftctl_create_service` + 5 task-level tools | ✅ Done |
| 5 | `.vscode/mcp.json` — VS Code MCP server config for immediate IDE availability | ✅ Done |
| 6 | `shiftctl/internal/dispatcher` — Go dispatcher (`BuildPipeline` + `Registry`) | ✅ Done |
| 7 | `shiftctl/internal/pipeline` — `Task` interface + `Execute` (sequential + rollback) | ✅ Done |
| 8 | Standalone `shiftctl create repo`, `shiftctl scaffold repo`, etc. sub-commands | 🔲 Future (task functions exist; not yet exposed as standalone commands) |
| 9 | `shiftctl run <workflow.lobster>` — generic workflow runner sub-command | 🔲 Future |
| 10 | Interactive TUI resolver loop | 🔲 Deferred (ADR-001 §7) |

---

## References

- `docs/ADR-001-system-architecture.md` — target layered architecture
- `docs/ADR-002-build-system.md` — Go/Cobra binary (Layer 1)
- `docs/ADR-003-golden-path-workflow.md` — create service pipeline (Layers 2–4)
- `shiftctl/workflows/create-service.lobster` — canonical workflow definition (5 steps)
- `shiftctl/workflows/self-bootstrap.lobster` — second workflow (1 step; same format)
- `schemas/create-service.schema.json` — JSON Schema for create service intent
- `shiftmcp/server.js` — MCP compat proxy with composite + task tools
- `.vscode/mcp.json` — VS Code MCP server config
- `docs/CONTRACT_SPEC_v1.md` — result envelope contract
- [OpenClaw Lobster workflow format](https://docs.openclaw.ai/tools/lobster#workflow-files-lobster)

