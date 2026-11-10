// Tests for GATEWAY_<NAME>_FILE secrets (CWE-526).
import { test } from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { ConfigError, MAX_SECRET_FILE_BYTES, configFromEnv, withSecretFiles } from "../src/config.js";

const dir = mkdtempSync(join(tmpdir(), "gwsecret-"));
const w = (name: string, body: string): string => { const p = join(dir, name); writeFileSync(p, body); return p; };

test("file supplies the value and validates", () => {
  const env = { GATEWAY_ADMIN_KEY_FILE: w("a", "admin-key-0123456789abc\n") };
  assert.equal(withSecretFiles(env).GATEWAY_ADMIN_KEY, "admin-key-0123456789abc");
  assert.equal(configFromEnv(env).adminKey, "admin-key-0123456789abc");
});

test("bad inputs are refused without leaking content", () => {
  const good = w("g", "admin-key-0123456789abc");
  const bad: Record<string, Record<string, string>> = {
    both: { GATEWAY_ADMIN_KEY_FILE: good, GATEWAY_ADMIN_KEY: "x" },
    missing: { GATEWAY_ADMIN_KEY_FILE: join(dir, "nope") },
    dir: { GATEWAY_ADMIN_KEY_FILE: dir },
    empty: { GATEWAY_ADMIN_KEY_FILE: w("e", "\n") },
    big: { GATEWAY_ADMIN_KEY_FILE: w("b", "a".repeat(MAX_SECRET_FILE_BYTES + 1)) },
  };
  for (const [name, env] of Object.entries(bad)) {
    assert.throws(() => withSecretFiles(env), (e: Error) => e instanceof ConfigError && !e.message.includes("admin-key-0123"), name);
  }
});
