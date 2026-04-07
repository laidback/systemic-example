# Bootstrap Guide — Spinning Up a New Repository from the Minimal Base

> **Audience**: An agent or developer starting a new repository that follows the same architecture as
> laidback-system. This document describes the minimal technical baseline — every component that must
> be present before anything else can be built.
>
> **Reference implementation**: This repository (`laidback/laidback-system`) is the canonical example
> of all patterns described here.

---

## Table of Contents

1. [What the Minimal Base Is](#1-what-the-minimal-base-is)
2. [Component 1 — install.sh](#2-component-1--installsh)
3. [Component 2 — Dockerfile](#3-component-2--dockerfile)
4. [Component 3 — GitHub Actions CI](#4-component-3--github-actions-ci)
5. [Component 4 — Minimal Go CLI with status](#5-component-4--minimal-go-cli-with-status)
6. [Component 5 — Minimal MCP server in JavaScript](#6-component-5--minimal-mcp-server-in-javascript)
7. [Component 6 — mise for tools](#7-component-6--mise-for-tools)
8. [Component 7 — mcporter for testing](#8-component-7--mcporter-for-testing)
9. [Bootstrap Sequence](#9-bootstrap-sequence)
10. [Wiring It Together](#10-wiring-it-together)
11. [Closed Regulation Loops](#11-closed-regulation-loops)

---

## 1. What the Minimal Base Is

The minimal base is the smallest set of components that together produce a working developer
environment with:

- A single-command setup from a clean machine (`./install.sh`)
- A Docker image that proves the full stack is reproducible
- CI that validates all three artifacts (Go binary, MCP server, container image)
- An MCP tool surface immediately available in VS Code after `install.sh` runs
- A feedback loop: the binary validates its own environment and reports status

The base is intentionally minimal. Every additional workflow, command, or integration builds on top
of it without altering it.

### Repository layout for the minimal base

```
my-new-repo/
├── install.sh            # pre-flight bootstrapper (Component 1)
├── Dockerfile            # 3-stage build (Component 2)
├── mise.toml             # tool declarations (Component 6)
├── .github/
│   └── workflows/
│       └── ci.yml        # CI pipeline (Component 3)
├── .vscode/
│   └── mcp.json          # VS Code MCP server config
├── mymcp/                # Node.js MCP server (Component 5)
│   ├── package.json
│   ├── server.js
│   └── logger.js
└── myctl/                # Go CLI (Component 4)
    ├── go.mod
    └── cmd/myctl/
        └── main.go
```

---

## 2. Component 1 — install.sh

### Role

`install.sh` is a **minimal pre-flight bootstrapper**. Its scope is strictly:

1. Detect OS, architecture, package manager, and container context.
2. Install absolute prerequisites: `curl`, `git`, a shell (zsh or bash), and `mise`.
3. Build the Go CLI binary.
4. Hand off unconditionally to `myctl bootstrap` (machine mode, unattended).

It never owns business logic. Its scope ends the moment the Go binary exists on `PATH`.

### Key invariants

- **Idempotent**: running `install.sh` twice produces the same result.
- **No profile complexity at start**: defaults to `dev`, accepts no other value at first.
- **No interactive prompts in unattended mode**: detects TTY vs non-TTY; auto-selects machine mode.
- **Result**: calls `myctl bootstrap --json-output` and exits with the binary's exit code.

### Minimal implementation sketch

```bash
#!/usr/bin/env bash
set -euo pipefail

# 1. Detect context
LAIDBACK_PROFILE="${LAIDBACK_PROFILE:-dev}"
case "${LAIDBACK_PROFILE}" in
    dev) ;;
    *) echo "✗ invalid LAIDBACK_PROFILE: ${LAIDBACK_PROFILE}" >&2; exit 1 ;;
esac

# 2. Install prerequisites (OS-specific; apt / brew / pacman)
# ...

# 3. Install mise (from GitHub releases, not mise.run, to survive DNS blocks)
# MISE_VERSION="v2024.12.17"
# curl -fsSL "https://github.com/jdx/mise/releases/download/${MISE_VERSION}/mise-${MISE_VERSION}-linux-x64.tar.gz" | ...

# 4. mise install (provisions Go, Node, and any other tools declared in mise.toml)
mise install

# 5. Build Go binary
cd myctl && go build -o ~/.local/bin/myctl ./cmd/myctl && cd ..

# 6. Hand off to the binary in machine mode
exec myctl bootstrap --json-output
```

### Reference

See `install.sh` in this repository. The actual implementation handles arm64/amd64, WSL2, macOS,
container detection (`IS_CONTAINER` via `/.dockerenv`), and idempotency checks for the Go binary.

---

## 3. Component 2 — Dockerfile

### Role

The Dockerfile is not a deployment detail — it is the **canonical, executable proof of the
architecture**. A successful `docker build` means:

- The Go binary compiles on a clean machine (no local Go required)
- The MCP server dependencies install cleanly
- `install.sh` runs to completion in an Ubuntu environment

### Three-stage structure (required)

```dockerfile
# Stage 1: compile Go binary
FROM golang:1.21-alpine AS go-builder
WORKDIR /src
COPY myctl/go.mod myctl/go.sum ./
RUN go mod download
COPY myctl/ .
RUN CGO_ENABLED=0 go build -o /out/myctl ./cmd/myctl

# Stage 2: pre-install MCP Node.js dependencies
FROM node:22-alpine AS mcp-builder
WORKDIR /app
COPY mymcp/package.json mymcp/package-lock.json ./
RUN npm ci --omit=dev

# Stage 3: Ubuntu runtime — mirrors the developer's machine
FROM ubuntu:24.04
# ... set up user, install mise (from GitHub releases, not mise.run), install prerequisites
# Copy artifacts from stages 1 and 2
COPY --from=go-builder /out/myctl /home/laidback/.local/bin/myctl
COPY --from=mcp-builder /app/node_modules /workspace/my-repo/mymcp/node_modules
# Run install.sh — this is the first live exercise of the pipeline
RUN bash /workspace/my-repo/install.sh
```

### Key invariants

- **No `--build-arg` for profile**: the Dockerfile uses `MISE_ENV=docker` (auto-detected via
  `/.dockerenv`) for tool pinning. `LAIDBACK_PROFILE` defaults to `dev` inside the container.
- **mise installed from GitHub releases**: `curl https://mise.run` is blocked in many corporate
  environments. Download the tarball from `github.com/jdx/mise/releases` and verify its SHA256.
- **install.sh runs inside the container**: this validates the same bootstrapper used on developer
  machines, keeping the two environments in sync.

### Reference

See `Dockerfile` in this repository. The full implementation handles ARM64/AMD64, Zscaler TLS
interception, GitHub token pass-through as a Docker build secret, and a mise cache mount for faster
rebuilds.

---

## 4. Component 3 — GitHub Actions CI

### Role

CI validates all three artifacts on every push and PR:

1. **Go build job**: compiles the binary, runs `go vet` and `go test`.
2. **MCP build job**: runs `npm ci` in the MCP directory.
3. **Docker build job**: builds the container image and smoke-tests the binary from it.
4. **E2E job**: runs inside the container image; exercises the CLI and MCP surface end-to-end.

### Minimal `ci.yml` structure

```yaml
name: CI
on:
  push:
    branches: [main]
  pull_request:
    branches: [main]

env:
  MISE_ENV: ci   # loads mise.ci.toml for pinned tool versions; no LAIDBACK_PROFILE needed

jobs:
  build:
    runs-on: ubuntu-24.04
    steps:
      - uses: actions/checkout@<pin>
      - uses: actions/setup-go@<pin>
        with:
          go-version-file: myctl/go.mod
      - run: cd myctl && go build ./cmd/myctl && go vet ./... && go test ./...

  mcp-build:
    runs-on: ubuntu-24.04
    steps:
      - uses: actions/checkout@<pin>
      - uses: actions/setup-node@<pin>
        with:
          node-version: '22'
          cache: npm
          cache-dependency-path: mymcp/package-lock.json
      - run: cd mymcp && npm ci

  docker-build:
    needs: [build, mcp-build]
    runs-on: ubuntu-24.04
    steps:
      - uses: actions/checkout@<pin>
      - run: docker build --tag my-dev:ci .
      - run: docker run --rm --entrypoint myctl my-dev:ci --version

  e2e:
    needs: [docker-build]
    runs-on: ubuntu-24.04
    container:
      image: ghcr.io/<org>/my-dev:sha-${{ github.sha }}
    steps:
      - uses: actions/checkout@<pin>
      - name: Smoke-test CLI status
        run: |
          output="$(myctl status --json-output)"
          echo "$output" | grep -q '"status":"unchanged"'
      - name: Smoke-test MCP via mcporter
        run: |
          output="$(mcporter call myctl_status \
            --stdio "node server.js" \
            --cwd "/workspace/my-repo/mymcp" \
            --output json)"
          echo "$output" | grep -q '"status":"unchanged"'
```

### Key invariants

- **Pin all `uses:` to a commit SHA** — never use a mutable tag like `v4`.
- **Gate E2E on docker build** — E2E runs inside the container image that CI just built.
- **Smoke-test both surfaces** — CLI `--json-output` and MCP via mcporter, asserting the same
  result envelope.

### Reference

See `.github/workflows/ci.yml` in this repository.

---

## 5. Component 4 — Minimal Go CLI with status

### Role

The Go binary is the **control plane**. Its first command (`status`) provides a machine-readable
health check that CI, MCP, and human operators all use to verify the environment.

### Minimum viable command set

| Command | Purpose |
|---------|---------|
| `myctl --version` | Reports version string; used in CI smoke tests |
| `myctl status` | Human-readable status; exits 0 if healthy |
| `myctl status --json-output` | Emits Contract Spec v1 result envelope; used by CI, MCP, and mcporter |
| `myctl bootstrap` | Self-bootstrap pipeline (first pipeline workflow) |

### Contract Spec v1 result envelope (required)

Every command that mutates state or asserts status MUST emit a JSON envelope to stderr (for human
operators) and/or stdout (when `--json-output` is set):

```json
{
  "status": "unchanged",
  "operation": "status",
  "changed_count": 0,
  "warnings_count": 0,
  "error_code": ""
}
```

Valid `status` values: `unchanged` | `changed` | `failed`. This envelope is the closed
regulation loop: CI, the MCP server, and automated operators all assert on it.

### Module structure

```
myctl/
├── go.mod                              # module: github.com/<org>/myctl
├── cmd/myctl/
│   ├── main.go                         # Cobra root command
│   └── status.go                       # status sub-command
└── internal/
    ├── envelope/                       # Result envelope struct + JSON serialiser
    └── profile/                        # Profile resolution (currently: only "dev")
```

### Reference

See `shiftctl/` in this repository. The actual implementation adds `workspace status`, `bootstrap`,
`create service`, a dispatcher (`internal/dispatcher`), and a pipeline engine (`internal/pipeline`).

---

## 6. Component 5 — Minimal MCP server in JavaScript

### Role

The MCP server is the **multi-surface layer**. It exposes Go CLI sub-commands as MCP tools so that
VS Code Copilot, MCPorter, and OpenClaw can invoke them over the Model Context Protocol without
needing to manage argv directly.

It is a thin proxy — it owns no business logic. All logic lives in the Go binary.

### Location

The MCP server lives at the **top level** of the repository as a peer to the Go module:

```
mymcp/                    ← top-level, not nested inside the Go module
├── package.json
├── package-lock.json
├── server.js
├── logger.js
├── logger.test.js
└── .gitignore            (node_modules/)
```

### Minimum viable implementation

```js
// mymcp/server.js (ESM)
import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import { spawn } from "node:child_process";
import { z } from "zod";

const MYCTL_BIN = process.env.MYCTL_BIN || "myctl";

function runMyctl(...args) {
  return new Promise((resolve, reject) => {
    const chunks = [];
    const proc = spawn(MYCTL_BIN, ["--json-output", ...args], {
      stdio: ["ignore", "pipe", "inherit"],
    });
    proc.stdout.on("data", (d) => chunks.push(d));
    proc.on("close", (code) => resolve({
      stdout: Buffer.concat(chunks).toString("utf8").trim(),
      exitCode: code ?? 0,
    }));
    proc.on("error", reject);
  });
}

const server = new McpServer({ name: "myctl", version: "0.1.0" });

server.tool(
  "myctl_status",
  "Return current system status envelope",
  {},
  async () => {
    const { stdout } = await runMyctl("status");
    return { content: [{ type: "text", text: stdout }] };
  }
);

const transport = new StdioServerTransport();
await server.connect(transport);
```

### package.json

```json
{
  "name": "@myorg/mymcp",
  "version": "0.1.0",
  "private": true,
  "type": "module",
  "scripts": {
    "start": "node server.js",
    "test": "node --test \"*.test.js\""
  },
  "dependencies": {
    "@modelcontextprotocol/sdk": "^1.29.0",
    "zod": "^3.24.2"
  },
  "engines": { "node": ">=20" }
}
```

### VS Code integration (.vscode/mcp.json)

```json
{
  "servers": {
    "myctl": {
      "type": "stdio",
      "command": "node",
      "args": ["${workspaceFolder}/mymcp/server.js"]
    }
  }
}
```

After `install.sh` runs (which puts Node.js on `PATH` via mise), VS Code picks this up
automatically — no user configuration required.

### Reference

See `shiftmcp/` in this repository (`shiftmcp/server.js`, `shiftmcp/logger.js`).

---

## 7. Component 6 — mise for tools

### Role

mise is the **tool version manager**. It replaces asdf, nvm, pyenv, and similar per-tool managers
with a single config file. It is the single source of truth for which version of Go, Node.js,
kubectl, and every other tool is active.

### Minimum `mise.toml`

```toml
[tools]
go   = "1.21"
node = "lts"
jq   = "latest"
```

### Layered config files

| File | When used | Purpose |
|------|-----------|---------|
| `mise.toml` | Always | Base tool declarations (dev-friendly, may use `"latest"`) |
| `mise.docker.toml` | `MISE_ENV=docker` | Pinned versions for the container image |
| `mise.ci.toml` | `MISE_ENV=ci` | Pinned versions for CI reproducibility |

`MISE_ENV` is set by the Dockerfile (`ENV MISE_ENV=docker`) and by the CI workflow
(`env: MISE_ENV: ci`). Developer workstations use only `mise.toml`.

### Key invariant

`mise.ci.toml` must never contain `"latest"`. CI enforces this with a grep check:

```bash
if grep -v '^\s*#' mise.ci.toml | grep -q '"latest"'; then
  echo "ERROR: mise.ci.toml must not use 'latest'"
  exit 1
fi
```

### Reference

See `mise.toml`, `mise.docker.toml`, and `mise.ci.toml` in this repository. The `[tasks]` section
of `mise.toml` provides `build`, `test`, `docker:build`, `mcp:build`, and `e2e` as composable
development commands.

---

## 8. Component 7 — mcporter for testing

### Role

mcporter is the **MCP test harness**. It spawns an MCP server in `--stdio` mode, calls a named
tool, and returns the result as JSON. This is how CI verifies the MCP surface without needing a
running VS Code instance.

### Installation

```toml
# mise.toml
[tools]
"npm:mcporter" = "latest"
```

### Usage pattern

```bash
# Call a tool and assert on the result envelope
output="$(mcporter call myctl_status \
  --stdio "node server.js" \
  --cwd "/workspace/my-repo/mymcp" \
  --env "MYCTL_BIN=${MYCTL_BIN}" \
  --output json)"

echo "$output" | grep -q '"status":"unchanged"'
```

### What mcporter proves

A successful mcporter call demonstrates:

1. The MCP server starts cleanly (Node.js is on PATH, `node_modules` is installed).
2. The server can spawn the Go binary (`MYCTL_BIN` is on PATH).
3. The Go binary produces a valid result envelope.
4. The MCP server wraps the envelope correctly in MCP content format.

This is the full regulation loop: CI → mcporter → MCP server → Go binary → result envelope → CI
assertion.

### Reference

See `.github/workflows/ci.yml` (the E2E job's mcporter smoke tests) in this repository.

---

## 9. Bootstrap Sequence

This is the full sequence from a clean machine (or a fresh Docker build) to a working environment:

```
install.sh
  │
  ├─ 1. Detect: OS, arch, package manager, IS_CONTAINER
  ├─ 2. Install: curl, git, zsh, sudo
  ├─ 3. Install: mise (from GitHub releases tarball, SHA256-verified)
  ├─ 4. mise install  (provisions Go, Node.js, jq, and other tools from mise.toml)
  ├─ 5. Go build: myctl binary → ~/.local/bin/myctl
  └─ 6. Exec: myctl bootstrap --json-output
             │
             └─ 7. pipeline.Execute([bootstrapTask])
                        │
                        ├─ Clone / fast-forward pull repo under workspace
                        ├─ Register git safe.directory
                        └─ Emit result envelope {"status":"unchanged"} or {"status":"changed"}
```

In Docker, steps 3–5 are done at image-build time (stages 1 and 2 of the Dockerfile), so step 6
(the `myctl bootstrap` pipeline exercise) is the first thing that runs in the final image layer.

---

## 10. Wiring It Together

The following table summarises how each component connects to the others:

| From | To | How |
|------|----|-----|
| `install.sh` | `mise` | `mise install` provisions all tools |
| `install.sh` | Go binary | `go build` or pre-built binary from Dockerfile stage 1 |
| `install.sh` | MCP server | `node_modules` pre-installed by Dockerfile stage 2 |
| Go binary | result envelope | `--json-output` flag → stdout |
| MCP server | Go binary | `spawn(MYCTL_BIN, ["--json-output", ...args])` |
| VS Code | MCP server | `.vscode/mcp.json` → `node mymcp/server.js` |
| mcporter | MCP server | `--stdio "node server.js" --cwd mymcp/` |
| CI | Go binary | `go test ./...`, binary smoke test |
| CI | MCP server | `npm ci`, Dockerfile smoke test |
| CI | Full stack | E2E job inside container image; mcporter calls |

---

## 11. Closed Regulation Loops

The architecture is designed around closed feedback loops. Each loop is a check-then-act cycle
where the result is machine-readable and can be consumed by any surface:

```
Loop 1 — CLI health check:
  Developer/CI runs: myctl status --json-output
  Result: {"status":"unchanged"} → environment is healthy
  Asserted by: CI smoke test, E2E lane A

Loop 2 — MCP health check:
  CI runs: mcporter call myctl_status ...
  Result: {"status":"unchanged"} inside MCP content block
  Asserted by: CI E2E mcporter smoke test

Loop 3 — Container build loop:
  CI builds Docker image (runs install.sh inside)
  install.sh calls myctl bootstrap → emits result envelope
  CI smoke-tests the binary from the built image
  If any step fails, the loop opens and CI blocks the PR

Loop 4 — Idempotency loop:
  Running myctl bootstrap twice → same result envelope both times
  Asserted by: E2E lane A (smoke: install.sh idempotency)
```

These loops are what make the system self-validating. Adding new commands means adding a new loop:
the command must emit a result envelope, and CI must assert on it via both CLI and MCP surfaces.
