# laidback-system

`laidback-system` is a fork-ready example repository for a single command, multi-surface control plane:

- `shiftctl` is the CLI and JSON surface.
- `shiftmcp` is the MCP surface.
- `mise.toml` is the single source of truth for tools and tasks.
- `Dockerfile` is the canonical reproducible runtime.

The current repository is intentionally minimal. It keeps only the bootstrap, status, and MCP layers needed to fork this into your own local platform starter.

## Quick Start

### 1. Local bootstrap

```bash
curl -fsSL https://raw.githubusercontent.com/laidback/laidback-system/master/install.sh | bash
```

### 2. Local development via mise

```bash
mise install
mise run setup
mise run shiftctl:status
```

### 3. Dockerized MCP runtime

```bash
mise run docker:build
docker run --rm -i --entrypoint node laidback-dev:latest \
  /workspace/github.com/laidback/laidback-system/shiftmcp/server.js
```

## What This Repo Does

`install.sh` is intentionally small and idempotent. It does five things:

1. Resolves workspace paths.
2. Detects the host system.
3. Installs prerequisites.
4. Clones or refreshes `laidback-system`.
5. Runs `mise install`, builds `shiftctl`, and hands off to `shiftctl bootstrap`.

That means dotfiles and environment behavior live in the repo, but the bootstrap script itself stays focused on getting to a working control plane quickly.

## Surfaces

### CLI

```bash
shiftctl status
shiftctl --json-output status
shiftctl workspace status
shiftctl bootstrap
```

### MCP

The VS Code MCP configuration in `.vscode/mcp.json` runs `shiftmcp` through Docker so the editor uses the same runtime as the image.

Exposed tools:

- `shiftctl_status`
- `shiftctl_workspace_status`
- `shiftctl_bootstrap`

### Docker

```bash
mise run docker:build
mise run docker:run
mise run docker:test
mise run docker:status
```

## Repository Layout

```text
laidback-system/
├── .vscode/mcp.json           # VS Code MCP wiring
├── Dockerfile                 # Canonical dev/runtime image
├── install.sh                 # Minimal bootstrap entrypoint
├── mise.toml                  # Single source of truth for tools and tasks
├── home/                      # Managed dotfiles and shell assets
├── hooks/                     # Repo guardrails such as pre-commit checks
├── schemas/                   # Kept example schemas
├── templates/                 # Kept example templates
├── tests/e2e/                 # Minimal end-to-end checks
├── shiftctl/                  # Go CLI
└── shiftmcp/                  # Node MCP compatibility server
```

## Forking This Repo

To turn this into your own example starter:

1. Fork the repository.
2. Rename the image, registry, and repo references in `mise.toml`, `Dockerfile`, and docs.
3. Adjust `home/`, `schemas/`, and `templates/` to match your environment.
4. Extend `shiftctl` and `shiftmcp` without reintroducing separate orchestration layers.

The design target is straightforward: one repo, one installer, one task file, one image, and one control plane available as CLI and MCP.

## Daily Usage

```bash
# Validate repository scripts/config
mise run validate

# Re-run machine bootstrap safely
./install.sh

# Check current setup status
shiftctl status
```

---

## Security Notes

- Never commit credentials/tokens.
- Global pre-commit hook scanning is installed from `hooks/pre-commit`.
- Use encrypted `.secrets.json` workflows where possible.

See `PRIVACY.md` for policy details.

---

## Documentation

- docs/CONTRACT_SPEC_v1.md
- docs/PROFILES.md
- docs/SHIFTSTACK.md
