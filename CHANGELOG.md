# Changelog

All notable changes to `laidback-system` are documented here.

## [0.1.0] - 2026-04-07

### Added

- Minimal `shiftctl` control plane with `status`, `workspace status`, and `bootstrap` commands.
- MCP compatibility server in `shiftmcp/` that exposes the same three operations over stdio.
- Result envelope support with `duration_ms` for CLI and MCP calls.
- Single-source `mise.toml` for tools, tasks, and local development workflow.
- Consolidated root Docker image that builds `shiftctl`, installs `shiftmcp`, and boots the repo with `install.sh`.
- Simplified `install.sh` that handles prerequisites, self-bootstrap, `mise install`, `shiftctl` build, and handoff.
- Managed `home/` dotfiles, reusable templates, schemas, hooks, and E2E tests kept as the example baseline.

### Changed

- Reset project versioning to `0.1.0` for fork-ready reuse.
- Switched VS Code MCP configuration to the Dockerized `shiftmcp` server.
- Removed Makefile, root Node package, split `mise` profiles, stale shell helpers, and duplicate MCP configs.

[0.1.0]: https://github.com/laidback/laidback-system/releases/tag/v0.1.0
