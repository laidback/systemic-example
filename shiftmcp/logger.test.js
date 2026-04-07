/**
 * Unit tests for shiftmcp/logger.js
 *
 * Run with:  node --test logger.test.js
 */
import { test } from "node:test";
import assert from "node:assert/strict";
import { redact, isSecretKey, isDebugEnabled } from "./logger.js";

// ── isSecretKey ───────────────────────────────────────────────────────────────

test("isSecretKey: detects 'token'", () => {
  assert.equal(isSecretKey("token"), true);
});

test("isSecretKey: detects 'Token' (case-insensitive)", () => {
  assert.equal(isSecretKey("Token"), true);
});

test("isSecretKey: detects 'access_token'", () => {
  assert.equal(isSecretKey("access_token"), true);
});

test("isSecretKey: detects 'password'", () => {
  assert.equal(isSecretKey("password"), true);
});

test("isSecretKey: detects 'passwd'", () => {
  assert.equal(isSecretKey("passwd"), true);
});

test("isSecretKey: detects 'secret'", () => {
  assert.equal(isSecretKey("secret"), true);
});

test("isSecretKey: detects 'api_key'", () => {
  assert.equal(isSecretKey("api_key"), true);
});

test("isSecretKey: detects 'apikey'", () => {
  assert.equal(isSecretKey("apikey"), true);
});

test("isSecretKey: detects 'credential'", () => {
  assert.equal(isSecretKey("credential"), true);
});

test("isSecretKey: detects 'auth'", () => {
  assert.equal(isSecretKey("auth"), true);
});

test("isSecretKey: detects 'authorization'", () => {
  assert.equal(isSecretKey("authorization"), true);
});

test("isSecretKey: detects 'passphrase'", () => {
  assert.equal(isSecretKey("passphrase"), true);
});

test("isSecretKey: allows safe fields", () => {
  for (const safe of ["name", "team", "language", "tier", "project", "summary", "status"]) {
    assert.equal(isSecretKey(safe), false, `expected ${safe} to be safe`);
  }
});

// ── redact ────────────────────────────────────────────────────────────────────

test("redact: masks string value of secret key", () => {
  const input = { token: "abc123", name: "my-service" };
  const output = redact(input);
  assert.equal(output["token"], "[REDACTED]");
  assert.equal(output["name"], "my-service");
});

test("redact: masks password field", () => {
  const input = { password: "hunter2", username: "admin" };
  const output = redact(input);
  assert.equal(output["password"], "[REDACTED]");
  assert.equal(output["username"], "admin");
});

test("redact: masks api_key field", () => {
  const output = redact({ api_key: "sk-1234", model: "gpt-4" });
  assert.equal(output["api_key"], "[REDACTED]");
  assert.equal(output["model"], "gpt-4");
});

test("redact: does NOT mask non-string secret-keyed value (preserves null)", () => {
  const output = redact({ ticket_id: null });
  assert.equal(output["ticket_id"], null);
});

test("redact: does NOT mask non-string secret-keyed value (preserves number)", () => {
  const output = redact({ token_count: 42 });
  assert.equal(output["token_count"], 42);
});

test("redact: recursively masks nested objects", () => {
  const input = { outer: { inner: { token: "secret-val", safe: "ok" } } };
  const output = redact(input);
  assert.equal(output.outer.inner["token"], "[REDACTED]");
  assert.equal(output.outer.inner["safe"], "ok");
});

test("redact: handles arrays", () => {
  const input = [{ token: "t1" }, { name: "n1" }];
  const output = redact(input);
  assert.equal(output[0]["token"], "[REDACTED]");
  assert.equal(output[1]["name"], "n1");
});

test("redact: returns primitives unchanged", () => {
  assert.equal(redact("hello"), "hello");
  assert.equal(redact(42), 42);
  assert.equal(redact(null), null);
  assert.equal(redact(true), true);
});

// ── redact: Error instances ───────────────────────────────────────────────────

test("redact: serialises Error name and message (not empty object)", () => {
  const err = new Error("something went wrong");
  const output = redact(err);
  assert.equal(output["name"], "Error");
  assert.equal(output["message"], "something went wrong");
});

test("redact: serialises Error subclass with custom name", () => {
  class AuthError extends Error {
    constructor(msg) {
      super(msg);
      this.name = "AuthError";
    }
  }
  const output = redact(new AuthError("unauthorised"));
  assert.equal(output["name"], "AuthError");
  assert.equal(output["message"], "unauthorised");
});

test("redact: includes code property when present on Error", () => {
  const err = Object.assign(new Error("file not found"), { code: "ENOENT" });
  const output = redact(err);
  assert.equal(output["code"], "ENOENT");
  assert.equal(output["message"], "file not found");
});

test("redact: Error with no extra properties returns only name+message", () => {
  const output = redact(new TypeError("bad type"));
  assert.deepEqual(Object.keys(output).sort(), ["message", "name"]);
});

// ── isDebugEnabled ────────────────────────────────────────────────────────────

test("isDebugEnabled: false when env var unset", (t) => {
  const prev = process.env["SHIFTCTL_MCP_DEBUG"];
  delete process.env["SHIFTCTL_MCP_DEBUG"];
  t.after(() => {
    if (prev === undefined) delete process.env["SHIFTCTL_MCP_DEBUG"];
    else process.env["SHIFTCTL_MCP_DEBUG"] = prev;
  });
  assert.equal(isDebugEnabled(), false);
});

test("isDebugEnabled: true when SHIFTCTL_MCP_DEBUG=1", (t) => {
  const prev = process.env["SHIFTCTL_MCP_DEBUG"];
  process.env["SHIFTCTL_MCP_DEBUG"] = "1";
  t.after(() => {
    if (prev === undefined) delete process.env["SHIFTCTL_MCP_DEBUG"];
    else process.env["SHIFTCTL_MCP_DEBUG"] = prev;
  });
  assert.equal(isDebugEnabled(), true);
});

test("isDebugEnabled: false when SHIFTCTL_MCP_DEBUG=0", (t) => {
  const prev = process.env["SHIFTCTL_MCP_DEBUG"];
  process.env["SHIFTCTL_MCP_DEBUG"] = "0";
  t.after(() => {
    if (prev === undefined) delete process.env["SHIFTCTL_MCP_DEBUG"];
    else process.env["SHIFTCTL_MCP_DEBUG"] = prev;
  });
  assert.equal(isDebugEnabled(), false);
});
