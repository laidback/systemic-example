/**
 * MCP server diagnostics logger.
 *
 * Writes structured JSON log lines to stderr so they never interfere with the
 * MCP stdio transport on stdout.
 *
 * Debug output is gated by the SHIFTCTL_MCP_DEBUG=1 environment variable.
 * Context values are passed through redact() before being serialised to
 * mask string values whose object keys look secret; free-form strings are not
 * otherwise scrubbed.
 */

/** Names that indicate a value is secret and should be replaced. */
const SECRET_KEY_RE =
  /token|secret|password|passwd|credential|auth(?:_key|orization)?|passphrase|api[_-]?key/i;

/**
 * Returns true when the key name suggests the value is secret.
 *
 * @param {string} key - object property name to test
 * @returns {boolean}
 */
export function isSecretKey(key) {
  return SECRET_KEY_RE.test(key);
}

/**
 * Recursively redact secret-looking values from a plain object, array, or
 * primitive.
 *
 * Object keys whose names match {@link isSecretKey} have their string values
 * replaced with "[REDACTED]".  Non-string values are left intact so that
 * structural information (booleans, numbers, nulls) is preserved.
 *
 * `Error` instances are handled explicitly: their non-enumerable `name`,
 * `message`, and (when present) `code` properties are serialised into a plain
 * object before applying the standard redaction rules, so that
 * `redact(new Error("…"))` never returns `{}`.
 *
 * @param {unknown} value - the value to redact
 * @returns {unknown} a new value with secrets masked
 */
export function redact(value) {
  if (value instanceof Error) {
    /** @type {Record<string, unknown>} */
    const serialized = {
      name: value.name,
      message: value.message,
    };
    // `code` is present on Node.js system errors (e.g. ENOENT)
    if ("code" in value) {
      serialized["code"] = /** @type {any} */ (value).code;
    }
    return redact(serialized);
  }
  if (Array.isArray(value)) {
    return value.map(redact);
  }
  if (value !== null && typeof value === "object") {
    /** @type {Record<string, unknown>} */
    const result = {};
    for (const [k, v] of Object.entries(value)) {
      result[k] =
        isSecretKey(k) && typeof v === "string" ? "[REDACTED]" : redact(v);
    }
    return result;
  }
  return value;
}

/**
 * Returns true when debug-level output is enabled.
 *
 * Enable by setting the environment variable:
 *   SHIFTCTL_MCP_DEBUG=1
 *
 * @returns {boolean}
 */
export function isDebugEnabled() {
  return process.env["SHIFTCTL_MCP_DEBUG"] === "1";
}

// ── internal write helper ─────────────────────────────────────────────────────

/**
 * @param {string} level
 * @param {string} message
 * @param {unknown} [context]
 */
function write(level, message, context) {
  /** @type {Record<string, unknown>} */
  const entry = {
    ts: new Date().toISOString(),
    logger: "shiftctl:mcp",
    level,
    msg: message,
  };
  if (context !== undefined) {
    entry["ctx"] = redact(context);
  }
  process.stderr.write(JSON.stringify(entry) + "\n");
}

// ── public API ────────────────────────────────────────────────────────────────

/**
 * Log an informational message. Always emitted.
 *
 * @param {string} message
 * @param {unknown} [context]
 */
export function info(message, context) {
  write("info", message, context);
}

/**
 * Log a debug message.
 *
 * Only emitted when {@link isDebugEnabled} returns true
 * (i.e. SHIFTCTL_MCP_DEBUG=1 is set).
 *
 * @param {string} message
 * @param {unknown} [context]
 */
export function debug(message, context) {
  if (!isDebugEnabled()) return;
  write("debug", message, context);
}

/**
 * Log an error message. Always emitted.
 *
 * @param {string} message
 * @param {unknown} [context]
 */
export function error(message, context) {
  write("error", message, context);
}
