/**
 * shiftctl MCP compat proxy (Node.js ESM)
 *
 * Thin compatibility layer that exposes shiftctl Cobra sub-commands as MCP
 * tools by spawning the Go binary. No shell interpolation: every invocation
 * uses spawn() with an explicit argv array.
 *
 * This layer exists while a native Go MCP server is not yet implemented
 * (ADR-002 §Out of scope). It will be superseded once a Go MCP transport is
 * available.
 *
 * Tools:
 *   shiftctl_status            — system status (read-only)
 *   shiftctl_workspace_status  — workspace paths and file status (read-only)
 *   shiftctl_bootstrap         — bootstrap or refresh laidback-system checkout
 *
 * Usage (via VS Code mcp.json):
 *   node shiftmcp/server.js
 *
 * Environment:
 *   SHIFTCTL_BIN         Override the shiftctl binary path (default: "shiftctl")
 *   SHIFTCTL_MCP_DEBUG=1 Enable debug-level diagnostic logging to stderr
 */

import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import { spawn } from "node:child_process";
import { z } from "zod";
import { info, debug, error, isDebugEnabled } from "./logger.js";

const SHIFTCTL_BIN = process.env.SHIFTCTL_BIN || "shiftctl";
const VERSION = "0.1.0";

/**
 * Invoke the shiftctl Go binary with the given sub-command argv.
 * --json-output is prepended so the result envelope is written to stdout.
 * Stderr (human-readable status lines) is inherited by this process.
 *
 * @param {...string} args  Sub-command and flags, e.g. "status" or "workspace", "status"
 * @returns {Promise<{stdout: string, exitCode: number}>}
 */
function runShiftctl(...args) {
  return new Promise((resolve, reject) => {
    const stdoutChunks = [];
    // --json-output before the subcommand so Cobra parses it as a root flag
    const argv = ["--json-output", ...args];
    const proc = spawn(SHIFTCTL_BIN, argv, {
      stdio: ["ignore", "pipe", "inherit"],
    });

    proc.stdout.on("data", (chunk) => stdoutChunks.push(chunk));
    proc.on("close", (code) => {
      resolve({
        stdout: Buffer.concat(stdoutChunks).toString("utf8").trim(),
        exitCode: code ?? 1,
      });
    });
    proc.on("error", reject);
  });
}

/** Wrap shiftctl output in MCP text content. */
function toContent(stdout, exitCode) {
  return {
    content: [{ type: "text", text: stdout || `exit_code=${exitCode}` }],
    isError: exitCode !== 0,
  };
}

// ---------------------------------------------------------------------------
// Diagnostic helper
// ---------------------------------------------------------------------------

/**
 * Wrap a tool handler with lifecycle diagnostics.
 *
 * - Logs an "invoked" debug entry (params are redacted by the logger).
 * - Logs a "completed" debug entry with duration_ms on success.
 * - Logs a "failed" error entry with duration_ms on failure, then re-throws.
 *
 * @template {Record<string, unknown>} T
 * @param {string} toolName
 * @param {(params: T) => Promise<unknown>} handler
 * @returns {(params: T) => Promise<unknown>}
 */
function withDiagnostics(toolName, handler) {
  return async (params) => {
    const start = performance.now();
    debug("tool invoked", { tool: toolName, params });
    try {
      const result = await handler(params);
      const duration_ms = Math.round(performance.now() - start);
      debug("tool completed", { tool: toolName, duration_ms });
      return result;
    } catch (err) {
      const duration_ms = Math.round(performance.now() - start);
      error("tool failed", {
        tool: toolName,
        duration_ms,
        error: err instanceof Error ? err.message : String(err),
      });
      throw err;
    }
  };
}

// ---------------------------------------------------------------------------
// MCP server
// ---------------------------------------------------------------------------

const server = new McpServer({ name: "shiftctl", version: VERSION });

server.tool(
  "shiftctl_status",
  "Show system status (read-only). " +
    "Returns a Contract Spec v1 result envelope JSON with profile and path info.",
  {},
  withDiagnostics("shiftctl_status", async () => {
    const { stdout, exitCode } = await runShiftctl("status");
    return toContent(stdout, exitCode);
  }),
);

server.tool(
  "shiftctl_workspace_status",
  "Show workspace configuration paths and file-system status (read-only). " +
    "Returns a Contract Spec v1 result envelope JSON plus resolved workspace paths.",
  {},
  withDiagnostics("shiftctl_workspace_status", async () => {
    const { stdout, exitCode } = await runShiftctl("workspace", "status");
    return toContent(stdout, exitCode);
  }),
);

server.tool(
  "shiftctl_bootstrap",
  "Bootstrap or refresh the laidback-system checkout. " +
    "Clones repository if missing, fast-forward pulls if present. " +
    "Returns a Contract Spec v1 result envelope with status=changed or status=unchanged.",
  { force: z.boolean().optional().default(false).describe("Allow replacement when path exists but is not a git checkout") },
  withDiagnostics("shiftctl_bootstrap", async ({ force }) => {
    const args = ["bootstrap"];
    if (force) args.push("--force");
    const { stdout, exitCode } = await runShiftctl(...args);
    return toContent(stdout, exitCode);
  }),
);

// ---------------------------------------------------------------------------
// Start over stdio
// ---------------------------------------------------------------------------

const transport = new StdioServerTransport();
try {
  await server.connect(transport);
  info("server started", { version: VERSION, debug: isDebugEnabled() });
} catch (err) {
  error("server failed to start", { error: err instanceof Error ? err.message : String(err) });
  process.exit(1);
}
