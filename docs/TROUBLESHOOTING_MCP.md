# Troubleshooting the shiftctl MCP Server

## Overview

The `shiftctl mcp-server` command starts an [MCP](https://modelcontextprotocol.io/) tool server that VS Code Copilot (and other MCP-capable clients) can call to run golden-path workflows.

Diagnostics are written to **stderr** so they never interfere with the MCP protocol on stdout.

---

## Enable debug logging

Set the environment variable `SHIFTCTL_MCP_DEBUG=1` before starting the server:

```sh
SHIFTCTL_MCP_DEBUG=1 shiftctl mcp-server
```

With this flag set, every tool invocation emits a structured JSON debug line:

```json
{"ts":"2026-04-07T10:00:00.000Z","logger":"shiftctl:mcp","level":"debug","msg":"tool invoked","ctx":{"tool":"create_service","params":{"name":"my-svc","team":"backend","language":"go","tier":"internal","ticket_id":null}}}
{"ts":"2026-04-07T10:00:01.234Z","logger":"shiftctl:mcp","level":"debug","msg":"tool completed","ctx":{"tool":"create_service"}}
```

Without the flag, only `info` and `error` lines are emitted (e.g. startup messages and failures).

---

## Log format

Every log entry is a single-line JSON object written to stderr:

| Field    | Type   | Description                                             |
|----------|--------|---------------------------------------------------------|
| `ts`     | string | ISO-8601 timestamp                                      |
| `logger` | string | Always `"shiftctl:mcp"`                                 |
| `level`  | string | `"info"`, `"debug"`, or `"error"`                       |
| `msg`    | string | Human-readable message                                  |
| `ctx`    | object | Optional structured context (present when relevant)     |

---

## Secret redaction

All log entries are passed through the `redact()` helper before being written.

Object keys whose names match any of the following patterns have their **string** values replaced with `"[REDACTED]"`:

- `token`, `access_token`, …
- `secret`
- `password`, `passwd`
- `api_key`, `apikey`, `api-key`
- `credential`
- `auth`, `authorization`, `auth_key`
- `passphrase`

Non-string values (e.g. `null`, numbers, booleans) are **not** redacted even when the key matches, so structural information is preserved.

Example — a hypothetical tool param with a secret key:

```json
// SHIFTCTL_MCP_DEBUG=1 output (secrets masked)
{"ts":"...","logger":"shiftctl:mcp","level":"debug","msg":"tool invoked","ctx":{"tool":"some_tool","params":{"api_key":"[REDACTED]","name":"my-svc"}}}
```

---

## Common issues

### Server starts but tools are not visible in VS Code

1. Verify the MCP configuration in `.vscode/mcp.json` points to the correct binary.
2. Reload VS Code (`Developer: Reload Window`) after updating the config.
3. Check that `shiftctl mcp-server` exits cleanly when run manually.

### Tool invocation returns `"status":"error"`

Run with `SHIFTCTL_MCP_DEBUG=1` and inspect the stderr output.  The `"error"` log entry includes the failure message (with secrets redacted):

```json
{"ts":"...","logger":"shiftctl:mcp","level":"error","msg":"tool failed","ctx":{"tool":"create_service","error":"GitLab API returned 403 Forbidden"}}
```

### Debug output appears in VS Code output channel

This is expected.  MCP clients typically capture the server's stderr and surface it in a dedicated output channel.  Filtering for `"logger":"shiftctl:mcp"` gives you only shiftctl log lines.

---

## Verbose protocol tracing

For low-level MCP protocol debugging (e.g. JSON-RPC message tracing), see the documentation for your MCP client.  shiftctl itself does not emit raw protocol messages.
