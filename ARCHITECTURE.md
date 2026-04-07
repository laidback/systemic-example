# Architecture

## Overview

`laidback-system` is a minimal control-plane example built around one command surface and one compatibility transport:

- `shiftctl` is the primary CLI and JSON interface.
- `shiftmcp` is the MCP adapter for editor integration.

The repository keeps only the pieces needed to make those surfaces reproducible and easy to fork: `install.sh`, `mise.toml`, `Dockerfile`, and the supporting assets under `home/`, `hooks/`, `schemas/`, `templates/`, and `tests/`.

## Principles

1. One control plane.
2. One tracked `mise.toml`.
3. One canonical Docker image.
4. One bootstrap script.
5. Equivalent behavior across CLI, JSON, and MCP.
6. Safe re-runs with observable result envelopes.

## Runtime Flow

### Local bootstrap

1. `install.sh` resolves paths and host context.
2. It installs prerequisites.
3. It clones or refreshes the repository checkout.
4. It runs `mise install` from the root `mise.toml`.
5. It builds `shiftctl`.
6. It hands off to `shiftctl bootstrap --json-output`.

### CLI surface

The public `shiftctl` surface is intentionally small:

- `shiftctl status`
- `shiftctl workspace status`
- `shiftctl bootstrap`

All commands emit the shared result envelope, including `duration_ms`.

### MCP surface

`shiftmcp/server.js` is a thin Node compatibility layer that spawns the Go binary and exposes three MCP tools:

- `shiftctl_status`
- `shiftctl_workspace_status`
- `shiftctl_bootstrap`

VS Code runs that server through Docker via `.vscode/mcp.json`, so the editor uses the same runtime shape as the image.

### Docker surface

The root `Dockerfile` is the only image definition. It has three stages:

1. Build `shiftctl` with Go.
2. Install `shiftmcp` dependencies with Node.
3. Assemble the final Ubuntu-based runtime and run `install.sh`.

That keeps local and container behavior aligned and avoids maintaining a second MCP image contract.

## Components

### `install.sh`

Minimal bootstrap entrypoint. It stays focused on prerequisites, repo bootstrap, `mise install`, `shiftctl` build, and handoff.

### `mise.toml`

Single source of truth for:

- tool versions,
- developer tasks,
- image and registry vars,
- local environment defaults.

### `shiftctl/`

Go module containing the control-plane CLI, result envelope logic, status workflows, and bootstrap behavior.

### `shiftmcp/`

Node MCP adapter that maps MCP tool calls to `shiftctl` subprocess execution.

### `home/`

Tracked dotfiles and shell assets kept as examples for bootstrap-driven developer environments.

### `hooks/`, `schemas/`, `templates/`, `tests/`

Supporting example material for forks that want guardrails, validation inputs, scaffolding, and smoke tests.

## Repository Shape

```text
laidback-system/
├── .vscode/mcp.json
├── Dockerfile
├── install.sh
├── mise.toml
├── docs/
├── home/
├── hooks/
├── schemas/
├── templates/
├── tests/
├── shiftctl/
└── shiftmcp/
```

## Intentional Omissions

The slim version deliberately excludes:

- Makefile-based orchestration,
- split `mise` profile files,
- duplicate MCP configs,
- a separate root Node package,
- legacy shell helper scripts as a parallel control plane,
- removed workflow commands such as `create service`.

That reduction is intentional. This repository is meant to be forked and extended from a coherent minimal base, not preserved as a multi-path bootstrap framework.
