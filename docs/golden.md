# Golden Path — From First Bootstrap to First MCP Call

Authoritative documents for recreating this repository from scratch. Reading them in order gives
a skilled person or agent everything needed to go from an empty GitHub repository to a working
local MCP status call.

---

## Reading Order

| # | Document | What it covers |
|---|----------|----------------|
| 1 | [bootstrap.md](bootstrap.md) | The 7-component minimal base: `install.sh`, Dockerfile, CI, Go CLI, MCP server, mise, mcporter — the complete bootstrap sequence |
| 2 | [bootstrap-home.md](bootstrap-home.md) | The home layer: dotfiles, shell setup, core variables, MOTD, secrets layout |
| 3 | [ADR-001-system-architecture.md](ADR-001-system-architecture.md) | Control plane layered architecture: CLI → Resolver → Pipeline → Task |
| 4 | [ADR-002-build-system.md](ADR-002-build-system.md) | Build system decision: Go/Cobra binary, execution safety rules, MCP proxy positioning |
| 5 | [ADR-003-golden-path-workflow.md](ADR-003-golden-path-workflow.md) | First end-to-end workflow (`create service`): pipeline decomposition, rollback policy, forge abstraction |
| 6 | [ADR-004-workflow-definition.md](ADR-004-workflow-definition.md) | Workflow definition format: `.lobster` files, multi-surface execution, resolver loop protocol |

---

## The Minimal Stack

```
GitHub repo
  └─ install.sh          ← single-command setup from a clean machine
       └─ mise            ← tool version manager (Go, Node.js, jq, mcporter)
            └─ Go binary  ← statically compiled control-plane CLI (shiftctl)
                 └─ MCP server  ← Node.js ESM proxy exposing CLI as MCP tools
                      └─ VS Code / MCPorter  ← first MCP status call
```

The Dockerfile is the canonical proof: a successful `docker build` means the Go binary
compiles, the MCP server installs cleanly, and `install.sh` runs to completion. The E2E
CI job then calls `mcporter call shiftctl_status` from inside the container, closing the
regulation loop.

---

## Supporting Docs

- [CONTRACT_SPEC_v1.md](CONTRACT_SPEC_v1.md) — result envelope contract (`{status, operation, changed_count, …}`)
- [PROFILES.md](PROFILES.md) — profile and `MISE_ENV` model (`dev` / `docker` / `ci`)
- [SHIFTSTACK.md](SHIFTSTACK.md) — full stack topology and golden-path workflow model
- [../ARCHITECTURE.md](../ARCHITECTURE.md) — repository component model and high-level flow
