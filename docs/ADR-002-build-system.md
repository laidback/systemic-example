# ADR-002: Build System — Go Control-Plane CLI

> **Status**: Accepted  
> **Date**: 2026-04-06  
> **Deciders**: Laidback Platform Team  
> **Supersedes**: implicit TypeScript workflow-plane design in `shiftctl/`

---

## Context

The `shiftctl/` sub-project was a TypeScript (Node.js) workflow engine providing golden-path
engineering workflows (create-service, create-project, etc.) and an MCP server surface. A parallel
`bin/shiftctl` Node script provided the operational control-plane commands (status, setup, workspace).

Pain points identified:

- Two overlapping entry points with different runtimes (`bin/shiftctl` Node CLI and `shiftctl/src/cli.ts`)
  created maintenance confusion.
- Node.js dependency tree (Ink, execa, AJV, Commander, MCP SDK, React) imposed install-time friction
  and a non-trivial attack surface for a control-plane tool.
- TypeScript workflow orchestration was tightly coupled to interactive Ink UI, complicating
  non-interactive/CI use.
- The MCP surface (`shiftctl/src/mcp/server.ts`) was aspirational: no client integration existed.
- Bash-task execution in the TS layer used `execa` — functionally equivalent to `os/exec` in Go
  but with a heavier runtime.

The decision is to perform a **hard-break rewrite**: replace the entire `shiftctl/` TypeScript project
and `bin/shiftctl` Node wrapper with a single Go (Cobra) binary.

---

## Decision

### D1 — Implementation language: Go with Cobra

`shiftctl` is rewritten as a **Go (Cobra)** control-plane CLI.

Rationale:
- Statically compiled Go binary: zero runtime dependencies, fast start-up, trivially cross-compiled.
- Cobra is the idiomatic Go CLI framework with first-class sub-command, persistent-flag, and help
  generation support.
- `os/exec` with argv arrays provides safe, injection-free external tool invocation matching the
  existing shell execution model.
- Single artifact simplifies install, packaging, and Docker layer caching.

### D2 — Bash-task execution model

All external tool invocations (gh, glab, fx, curl, git, kubectl, etc.) **MUST** use `os/exec` with
explicit argv slice arguments. Shell interpolation is **PROHIBITED**. Data is passed via environment
variables or stdin files — never via concatenated command strings.

### D3 — No AG-UI integration

AG-UI is **explicitly out of scope** for this CLI. The binary is a non-interactive control-plane tool.
Any future interactive surface (TUI, AI agent) will be a separate process that consumes `shiftctl`
via its JSON output mode.

This is a **breaking change**. The existing TypeScript shiftctl workflow project (`shiftctl/` TS sources,
`package.json`, `tsconfig.json`, `node_modules/`, `dist/`) is **deleted**. The Node-based
`bin/shiftctl` CLI wrapper is **removed**. No compatibility shim is provided.

Consumers of the old `shiftctl-wf` binary or MCP server must migrate to the new Go CLI or await a
future MCP implementation.

All repository-owned callers (`CI`, `mise` tasks, E2E lanes) have been updated to invoke the Go binary
directly. No `node bin/shiftctl` references remain.

### D5 — Go module path

The Go module lives at `shiftctl/` in this repository with module path:

```
github.com/laidback/shiftctl
```

Binary entrypoint: `shiftctl/cmd/shiftctl/main.go`

### D6 — Install mechanism

The Go binary is built and installed directly by `install.sh` using the Go toolchain (no `make` required
in the bootstrap path):

```bash
go build -o ~/.local/bin/shiftctl ./shiftctl/cmd/shiftctl
```

The default install destination is `~/.local/bin/shiftctl` (user space, Linux/XDG best practice).
Set `SHIFTCTL_BIN` to override (e.g., `/usr/local/bin/shiftctl` for system-wide installs — `install.sh`
will escalate via `sudo` automatically if the target directory is not writable).

The Makefile targets (`make shiftctl/build`, `make shiftctl/install`) remain available for manual builds
and CI pipelines. `make shiftctl/install` defaults to `/usr/local/bin` and validates writability before
proceeding.

---

## Scope

### In scope

| Item | Notes |
| ---- | ----- |
| `shiftctl status` | Read-only; emits Contract Spec v1 result envelope |
| `shiftctl workspace status` | Read-only; emits envelope + workspace config paths |
| `--json-output` flag | Writes envelope to stdout as last line |
| `--log-level` flag | debug/info/warn/error/fatal; default from `LAIDBACK_LOG_LEVEL` |
| Profile resolution | `LAIDBACK_PROFILE` env, CI auto-detect, default dev |
| Result envelope (§3) | `{status, operation, changed_count, warnings_count, error_code}` |
| Exit codes (§7) | 0 success, 1 failure, 2 degraded |
| Makefile build targets | `shiftctl/build`, `shiftctl/install`, `shiftctl/clean` |
| Node MCP compat proxy | `shiftmcp/server.js` — thin Node.js ESM layer that exposes Cobra sub-commands as MCP tools via `spawn()` with explicit argv; shipped and used by VS Code (`.vscode/mcp.json`) and MCPorter. Will be superseded once a native Go MCP transport is ready. |

### Out of scope (explicit)

| Item | Rationale |
| ---- | --------- |
| AG-UI integration | Not applicable to a control-plane CLI |
| Native Go MCP server | Future work; the Node compat proxy is production-ready and bridges until then |
| TypeScript workflow engine | Deleted; workflows re-implemented in Go |
| Interactive Ink/TUI prompts | Not in scope for this rewrite phase (see ADR-001 Layer 7) |
| `create-project` and other workflow commands | Future; `create service` is done (ADR-003) |
| Migration / workflow compatibility shims | Hard-break by design (MCP proxy is transport, not a workflow compat shim) |

---

## Consequences

### Positive

- Single binary, no Node.js runtime requirement on target machines.
- Clean, reviewable execution model with safe argv-array tool invocations.
- Deterministic install path: `go build` + `make install` is reproducible.
- Reduced attack surface: no npm/Node dependency chain.
- Result envelope behavior is identical to Contract Spec v1 — existing CI consumers are unaffected.

### Negative / risks

- Existing users of `shiftctl-wf` (TypeScript binary) must migrate — **no migration path provided**.
- Go toolchain must be present on developer machines (already available via `mise.toml` or system Go).
- Workflow commands beyond `create service` (`create-project`, etc.) are not yet implemented.

---

## Implementation Notes

### Go module layout

```
shiftctl/
├── go.mod                          # module github.com/laidback/shiftctl
├── go.sum
├── cmd/
│   └── shiftctl/
│       ├── main.go                 # Cobra root + status/workspace/setup commands
│       ├── create_service.go       # create service sub-command + 5 pipeline tasks
│       └── self_bootstrap.go       # bootstrap sub-command + task implementation
├── internal/
│   ├── envelope/
│   │   └── envelope.go             # Result envelope builder (Contract Spec v1 §3)
│   ├── profile/
│   │   └── profile.go              # Profile resolution (PROFILES.md §2)
│   ├── dispatcher/
│   │   └── dispatcher.go           # .lobster workflow parser + pipeline.Task registry
│   └── pipeline/
│       └── pipeline.go             # Task interface + Execute (sequential + rollback)
├── workflows/
│   ├── create-service.lobster      # Golden-path create service workflow definition
│   └── self-bootstrap.lobster      # Self-bootstrap workflow definition
```

> **Note:** The Node.js MCP proxy lives at the repo root as `shiftmcp/` (not inside `shiftctl/`).
> See `shiftmcp/server.js` (ESM compat proxy) and `shiftmcp/logger.js`.

### Sub-command contract for `shiftctl status`

```json
{
  "status": "unchanged",
  "operation": "status",
  "changed_count": 0,
  "warnings_count": 0,
  "error_code": null
}
```

Exit code: `0` (read-only commands always return `unchanged`, Contract Spec v1 §4.3).

### Sub-command contract for `shiftctl workspace status`

Emits envelope `{"status":"unchanged","operation":"workspace status",...}` and prints resolved
workspace paths to stderr (or stdout under `--json-output`, so the envelope remains the last stdout line per Contract Spec v1 §3.2).

### Execution safety rule

All subprocess calls use `exec.Command(binary, args...)` with no shell. Example:

```go
cmd := exec.Command("git", "rev-parse", "--show-toplevel")
out, err := cmd.Output()
```

Shell string building (`exec.Command("bash", "-c", "git "+path)`) is **prohibited**.

### MCP positioning

The Node.js MCP proxy (`shiftmcp/server.js`) is **shipped and production-ready**. It is
configured as the `shiftctl` server in `.vscode/mcp.json` and can be invoked via MCPorter.
Control-plane policy remains owned by the Go binary — the proxy is a thin `spawn()` adapter with
no business logic.

A native Go MCP transport will eventually replace the proxy, but there is no timeline pressure:
the proxy fully satisfies the multi-surface parity requirement (see ADR-004).

| Alternative | Reason rejected |
| ----------- | --------------- |
| Keep TypeScript, add Go alongside | Dual-runtime complexity; contradicts simplification goal |
| Rewrite in Python | No static binary; slower startup; non-idiomatic for this ecosystem |
| Shell-only scripts with JSON output | Difficult to test, no type safety, harder to maintain |
| Deno (TypeScript compiled) | Unfamiliar runtime for ops engineers; fewer ecosystem tools |

---

## References

- [Contract Spec v1](CONTRACT_SPEC_v1.md) — result envelope, exit codes, idempotency
- [PROFILES.md](PROFILES.md) — profile selection and enforcement
- [ARCHITECTURE.md](../ARCHITECTURE.md) — control-plane and workflow-plane model
- Cobra CLI framework: <https://github.com/spf13/cobra>
