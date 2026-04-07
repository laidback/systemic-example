# ADR-005: shiftctl Execution Flow

## Status

Accepted — 2026-04-07

> **Normative reference.** This document records the information-flow contracts that govern every
> shiftctl invocation path: external callers (`mcporter → shiftmcp → shiftctl`) and internal
> execution (`shiftctl → os/exec → CLI tools`). It supersedes informal diagrams and serves as the
> authoritative trace to verify multi-surface parity.

---

## Context

ADR-001 established a layered architecture (CLI → Intent/Resolver → Pipeline → Task). ADR-002
collapsed the two-plane model into a single Go binary. ADR-003 and ADR-004 defined the golden-path
`create service` workflow and the `.lobster` multi-surface format. What was missing was a
**single document** that traces how data actually flows from an external caller all the way through
to the CLI tools spawned by the task layer — and back.

The need became concrete when:

- MCPorter smoke tests require a precise understanding of what each `spawn()` call in `shiftmcp`
  delivers on stdin/stdout/stderr and which process owns the result envelope.
- New task implementations (`scaffoldRepoTask`, `raisePRTask`) need a clear contract for how they
  integrate without breaking the Lobster/MCP/CLI parity invariant.
- Debugging flows across surfaces (mcporter → MCP → Go binary → `gh`) require knowing which
  stream carries what at each boundary.

---

## Decision

Record the execution flow as a normative ADR that:

1. Covers **both** entry paths: the outside path (mcporter → shiftmcp → shiftctl) and the inside
   path (shiftctl internals → os/exec → CLI tools).
2. Specifies **stdio mapping** at every process boundary.
3. Documents the **intent overlay order** and **mode detection** logic.
4. States the **key invariants** that all future task and tool implementations must uphold.

This document is kept co-located with the other ADRs in `docs/` and updated whenever a new
execution surface or subprocess contract is added.

---

## Surfaces and Entry Points

shiftctl operates on four surfaces. All converge on the same Go binary and the same pipeline model.

| Surface | Entry | Mode |
| --- | --- | --- |
| MCP / IDE | `mcporter call` → `shiftmcp/server.js` → `shiftctl` binary | machine |
| CLI human | `shiftctl create service [flags]` | interactive or machine |
| CI / machine | `shiftctl create service --json service.json` | machine |
| Lobster / OpenClaw | `.lobster` file interpreted by Lobster; each step spawns `shiftctl <subcommand>` | exec-per-step |

---

## Outside Path: mcporter → shiftmcp → shiftctl

```
mcporter (host process)
  │  stdio transport (JSON-RPC 2.0)
  │  e.g.: mcporter call shiftctl_create_service --stdio "node server.js" ...
  ▼
shiftmcp/server.js  (Node.js ESM, @modelcontextprotocol/sdk)
  │
  ├─ McpServer registers tools on startup:
  │    shiftctl_status              runShiftctl("status")
  │    shiftctl_workspace_status    runShiftctl("workspace", "status")
  │    shiftctl_create_service      runShiftctlWithStdin(jsonInput, "create", "service", "--json", "/dev/stdin")
  │    shiftctl_create_repo         runShiftctlWithStdin(context, "create", "repo")
  │    shiftctl_scaffold_repo       runShiftctlWithStdin(context, "scaffold", "repo")
  │    shiftctl_register_repo       runShiftctlWithStdin(context, "register", "repo")
  │    shiftctl_patch_platform_apps runShiftctlWithStdin(context, "patch", "platform-apps")
  │    shiftctl_raise_pr            runShiftctlWithStdin(context, "raise", "pr")
  │
  ├─ Tool call arrives via StdioServerTransport
  │    withDiagnostics() wraps every handler:
  │      → debug log "tool invoked"
  │      → handler()
  │      → debug log "tool completed" or error log "tool failed"
  │
  ├─ runShiftctl(...args):
  │    spawn(SHIFTCTL_BIN, ["--json-output", ...args], {stdio: ["ignore","pipe","inherit"]})
  │    stdin: closed (ignored)   stdout: piped   stderr: inherited
  │
  ├─ runShiftctlWithStdin(stdinJson, ...args):
  │    spawn(SHIFTCTL_BIN, ["--json-output", ...args], {stdio: ["pipe","pipe","inherit"]})
  │    stdin: stdinJson written then closed
  │    stdout: piped   stderr: inherited
  │
  ├─ Both helpers collect stdout chunks → Buffer.concat → UTF-8 string → trim
  │
  └─ toContent(stdout, exitCode):
       { content: [{ type: "text", text: stdout }], isError: exitCode !== 0 }
       returned to MCP client (mcporter)
```

### Data flow for `shiftctl_create_service`

```
mcporter
  → MCP tool call: { name, team, template, forge, visibility, ... }
  → shiftmcp Zod validation (KEBAB_CASE, JIRA_ID patterns)
  → JSON.stringify(input) written to shiftctl stdin
  → shiftctl --json-output create service --json /dev/stdin
  → stdout: human progress lines + result envelope JSON (last line)
  → shiftmcp: toContent(stdout, exitCode) → MCP response
  → mcporter: reads text content, checks isError
```

### Stdio mapping at the shiftmcp → shiftctl boundary

| Stream | Direction | Content |
| --- | --- | --- |
| stdin | shiftmcp → shiftctl | JSON intent (composite tool) or accumulated JSON context (task tools); closed for read-only tools |
| stdout | shiftctl → shiftmcp | Human progress lines followed by the Contract Spec v1 result envelope (last line) |
| stderr | shiftctl → terminal/log | Human-readable diagnostics; inherited — shiftmcp does not capture it |

---

## Inside Path: shiftctl → os/exec → CLI tools

### Entry and flag parsing

```
shiftctl --json-output create service --json /dev/stdin
  │
  ├─ cobra.Command.ExecuteC()
  │    PersistentPreRunE: validate --log-level
  │    globalFlags: {logLevel, jsonOutput: true}
  │
  └─ runCreateService(gf, cmd, flags)
```

### Intent resolution (Layer 2)

Intent is built by layered overlay — later sources win:

```
1. applyCreateServiceDefaults()
     forge="github", visibility="private", team="platform", template="go-service"

2. loadPersistedCreateServiceIntent()
     reads ~/.laidback/laidback.config.json
     fields: forge, visibility, platform_apps_repo, create_service.*

3. intentFromEnv()
     LAIDBACK_CREATE_SERVICE_NAME
     LAIDBACK_CREATE_SERVICE_TEAM
     LAIDBACK_CREATE_SERVICE_TEMPLATE
     LAIDBACK_CREATE_SERVICE_FORGE
     LAIDBACK_CREATE_SERVICE_VISIBILITY
     LAIDBACK_PLATFORM_APPS_REPO
     LAIDBACK_CREATE_SERVICE_JIRA_ID

4. loadCreateServiceIntent(flags.InputJSONPath)
     reads --json <path> or /dev/stdin
     strict field whitelist: {name, team, template, forge, visibility, platform_apps_repo, jira_id}

5. overlayCreateServiceFlagValues()
     --name, --team, --template, --forge, --visibility, --platform-apps-repo, --jira-id
     (only flags explicitly changed by the caller override)
```

### Mode detection

```
if --json supplied      → machine mode
elif --mode given       → use it (auto|machine|interactive)
elif stderr is TTY      → interactive mode
else                    → machine mode

machine:     missingRequiredFields() → resolutionSignal + envelope StatusFailed
interactive: resolveInteractiveFields() → prompt per missing field on stderr
```

### Guardrails (pre-flight, apply mode only)

```
guardrails.Run()
  ├─ ensureWorkspacePath(LAIDBACK_WORKSPACE)
  │    os.Stat() → check exists, is dir, owned by current uid
  │
  ├─ ensureTool("git", minVersion="2.30.0")
  │    exec.LookPath("git")
  │    exec.Command("git", "--version").Output() → extractSemver → semverAtLeast
  │
  ├─ ensureTool("gh" or "glab", minVersion="2.0.0" / "1.0.0")
  │    same pattern
  │
  └─ ensureForgeAuth(forge)
       exec.Command("gh", "auth", "status").Run()
       non-zero exit → &Error{Code: "auth_invalid"}
```

All guardrail failures produce a typed `*guardrails.Error` whose `.Code` maps directly to
`error_code` in the result envelope.

### Dispatcher and pipeline build (Layer 3)

```
resolveCreateServiceWorkflowFile()
  candidates (in order):
    $LAIDBACK_SYSTEM/shiftctl/workflows/create-service.lobster
    $CWD/workflows/create-service.lobster
    $CWD/shiftctl/workflows/create-service.lobster
  → returns first existing path

dispatcher.BuildPipeline(workflowFile, registry)
  ├─ os.ReadFile(workflowFile)
  ├─ yaml.NewDecoder().KnownFields(true).Decode(&WorkflowDef)
  │    validates: ≥1 step, no empty ids, no duplicate ids, no empty commands
  │
  ├─ for each step in WorkflowDef.Steps:
  │    task = registry[step.ID]   ← error if not found
  │    tasks = append(tasks, task)
  │
  └─ returns []pipeline.Task in .lobster step order

registry (buildCreateServiceRegistry):
  "create_repo"         → createRepoTask{intent, apply}
  "scaffold_repo"       → scaffoldRepoTask{intent}
  "register_repo"       → registerRepoTask{intent}
  "patch_platform_apps" → patchPlatformAppsTask{intent}
  "raise_pr"            → raisePRTask{intent}
```

### Pipeline execution (Layer 4)

```
pipeline.Execute(ctx, []Task)
  for each task:
    task.Run(ctx)
      OK  → executed = append(executed, task); ExecutedCount++
      ERR → FailedTask = task.Name()
              reverse rollback: executed[n..0].Rollback(ctx)
              RollbackError |= (rbErr != nil); WarningsCount++
              return Result immediately

  return Result{ExecutedCount, WarningsCount, FailedTask, RollbackError}
```

### Task execution: shiftctl → CLI tools via os/exec

All subprocess calls use `exec.Command(binary, args...)` — **no shell interpolation**, no `bash -c`,
no argv string concatenation.

**`createRepoTask.Run()`:**

```
exec.LookPath("gh") or exec.LookPath("glab")
  → not found: return error (pipeline fails, rollback triggered)

if dry-run: return nil   (preflight only)

if apply + github:
  exec.Command("gh", "repo", "create", intent.Name, "--confirm", "--private"|"--public")
  cmd.Stdout = os.Stdout; cmd.Stderr = os.Stderr; cmd.Run()

if apply + gitlab:
  exec.Command("glab", "repo", "create", intent.Name, "--private"|"--public")
  cmd.Stdout = os.Stdout; cmd.Stderr = os.Stderr; cmd.Run()
```

**`scaffoldRepoTask`, `registerRepoTask`, `patchPlatformAppsTask`, `raisePRTask` `.Run()`:**
Currently stubs (return nil). Intended implementations will call `git clone`, `gomplate`,
`gh pr create` / `glab mr create` via the same `exec.Command` pattern.

**`selfBootstrapTask` (`bootstrap` command):**

```
exec.Command("git", "rev-parse", "--is-inside-work-tree")
exec.Command("git", "pull", "--ff-only", "--quiet")
exec.Command("git", "rev-parse", "HEAD")
exec.Command("git", "clone", "--depth=1", repoURL, laidbackSystem)
exec.Command("git", "config", "--global", "--add", "safe.directory", laidbackSystem)
  all: cmd.Stdout = io.Discard, cmd.Stderr = io.Discard
```

### Result envelope emission

Every command path (success, failure, early exit) calls `envelope.Emit()` before returning:

```
envelope.Emit(Options{
  Operation:     "create service",          // Cobra CommandPath minus binary name
  Status:        "changed"|"unchanged"|"failed",
  ChangedCount:  pipelineResult.ExecutedCount,
  WarningsCount: pipelineResult.WarningsCount,
  ErrorCode:     "...",                     // short token; null when not failed
  JSONOutput:    gf.jsonOutput,
})

  json.Marshal(Envelope{...})
  if --json-output → fmt.Fprintln(os.Stdout, json)   ← last stdout line
  else             → fmt.Fprintln(os.Stderr, json)
```

shiftmcp reads this as the final line of the piped stdout and wraps it in the MCP text content block
returned to the caller.

---

## Lobster / OpenClaw Surface (exec-per-step)

When the `.lobster` file is consumed by the Lobster interpreter rather than the Go dispatcher, each
step spawns a separate `shiftctl` process. The stdout of each step becomes the stdin of the next,
accumulating JSON context:

```
Lobster reads create-service.lobster
  step 1: shiftctl create repo --name ... --json-output
            stdout → accumulated context JSON

  step 2: shiftctl scaffold repo --json-output
            stdin ← step 1 stdout;  stdout → enriched context

  step 3: shiftctl register repo --json-output
            stdin ← step 2 stdout;  stdout → enriched context

  step 4: shiftctl patch platform-apps --json-output
            stdin ← step 3 stdout;  stdout → enriched context

  step 5: shiftctl raise pr --json-output
            stdin ← step 4 stdout
            stdout → final context + Contract Spec v1 envelope (last line)
```

Step ordering is **identical** to the Go dispatcher path. The `.lobster` file is the single source
of truth for both surfaces (ADR-004 D1).

---

## End-to-End Information Flow

```
┌─────────────┐   stdio/JSON-RPC    ┌──────────────────────────────────┐
│  mcporter   │ ─────────────────→  │  shiftmcp/server.js              │
│  (host)     │ ←───────────────── │  McpServer (stdio transport)     │
└─────────────┘   MCP text content  │  Zod schema validation           │
                                    │  runShiftctl /                   │
                                    │  runShiftctlWithStdin            │
                                    └──────────────┬───────────────────┘
                                                   │ spawn()
                                                   │ argv: ["--json-output", subcmd, ...]
                                                   │ stdin:  JSON intent (piped)
                                                   │ stdout: piped back
                                                   │ stderr: inherited
                                                   ▼
                                    ┌──────────────────────────────────┐
                                    │  shiftctl (Go/Cobra binary)      │
                                    │                                  │
                                    │  1. flag parse + mode detect     │
                                    │  2. intent overlay (5 sources)   │
                                    │  3. guardrails (apply only)      │
                                    │  4. dispatcher.BuildPipeline     │
                                    │     reads .lobster YAML          │
                                    │  5. pipeline.Execute()           │
                                    │     sequential, rollback-on-     │
                                    │     failure                      │
                                    │  6. envelope.Emit() → stdout     │
                                    └──────────────┬───────────────────┘
                                                   │ exec.Command() — no shell
                                        ┌──────────┴──────────┐
                                        │                     │
                                        ▼                     ▼
                                   gh / glab              git / gomplate
                                   (forge CLI)            (scaffold / VCS)
                                   stdout → os.Stdout     stdout → io.Discard
                                   stderr → os.Stderr     stderr → io.Discard
```

---

## Key Invariants

Future task and tool implementations MUST uphold these invariants.

| Invariant | Where enforced |
| --- | --- |
| No shell interpolation — all subprocess calls use explicit argv arrays | `exec.Command(binary, args...)` in every task and guardrail |
| `--json-output` causes the result envelope on stdout (last line); without it, stderr | `envelope.Emit()` checks `JSONOutput`; shiftmcp always prepends `--json-output` |
| stdin is **closed** for read-only tools; **piped** for tools that accept JSON context | `runShiftctl` (ignore) vs `runShiftctlWithStdin` (pipe) in shiftmcp |
| stderr is inherited by spawned shiftctl — flows to terminal or log without capture | `stdio: ["pipe","pipe","inherit"]` in all shiftmcp `spawn()` calls |
| All operations are idempotent — second run returns `status=unchanged` | Per-task skip checks + Contract Spec v1 §4 |
| Every failure path emits an envelope before exit | Every `RunE` error branch calls `envelope.Emit()` before returning |
| `.lobster` step order is canonical for both Lobster and the Go dispatcher | `dispatcher.BuildPipeline` reads and respects the `.lobster` step list |
| All subprocess calls inside tasks use `os/exec`, never `bash -c` | ADR-002 D2; `runExternalCommand` helper enforces it |

---

## Consequences

### Positive

- Single document answers "what flows where" for any surface, removing guesswork when debugging
  cross-process issues.
- Invariant table gives implementers a checklist for new tasks and tools.
- Explicit stdio mapping prevents silent data loss from incorrect stream handling.

### Negative

- The document must be kept in sync with code changes (e.g. when stub tasks are fully implemented).
- The two-layer spawn chain (`mcporter → shiftmcp → shiftctl`) means failures must be traced across
  three processes; the inherited stderr stream mitigates this but does not eliminate it.

---

## References

- `docs/ADR-001-system-architecture.md` — layered architecture (CLI → Intent → Pipeline → Task)
- `docs/ADR-002-build-system.md` — Go/Cobra binary; no shell interpolation in subprocess calls
- `docs/ADR-003-golden-path-workflow.md` — five-task `create service` pipeline
- `docs/ADR-004-workflow-definition.md` — `.lobster` format and multi-surface parity
- `docs/CONTRACT_SPEC_v1.md` — result envelope schema, output modes, exit codes
- `shiftmcp/server.js` — `runShiftctl`, `runShiftctlWithStdin`, `withDiagnostics`, `toContent`
- `shiftctl/cmd/shiftctl/create_service.go` — intent overlay, mode detection, registry build
- `shiftctl/internal/pipeline/pipeline.go` — `Execute` with rollback-on-failure semantics
- `shiftctl/internal/dispatcher/dispatcher.go` — `BuildPipeline` from `.lobster` YAML
- `shiftctl/internal/guardrails/guardrails.go` — workspace, tool, and forge-auth pre-flight checks
- `shiftctl/internal/envelope/envelope.go` — `Emit` and stream routing
