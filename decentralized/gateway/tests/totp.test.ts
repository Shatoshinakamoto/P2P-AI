// File: decentralized/gateway/tests/totp.test.ts
// Purpose: tests of the admin second factor: RFC 6238 vectors, one use per step, session expiry and cap, secret file safety,
//   and the gateway flow (admin key alone is not enough, login gives a session, wrong codes lock out).
import test from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, rmSync, writeFileSync, chmodSync, statSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { defaultConfig } from "p2p-gateway/config";
import { DecentralizedGateway } from "../src/dgateway.js";
import { defaultDConfig, dConfigFromEnv } from "../src/config.js";
import { AdminSecondFactor, hotp, base32Encode, base32Decode, setupSecret, loadSecret, STEP_S, MAX_SESSIONS } from "../src/totp.js";

const ADMIN = "admin-key-0123456789abcdef";
const RFC = Buffer.from("12345678901234567890"); // RFC 6238 appendix B test secret (SHA-1)

test("HOTP/TOTP match the RFC 6238 SHA-1 vectors and base32 round-trips", () => {
  for (const [t, code] of [[59, "287082"], [1111111109, "081804"], [1111111111, "050471"], [1234567890, "005924"], [2000000000, "279037"]] as const)
    assert.equal(hotp(RFC, Math.floor(t / STEP_S)), code);
  assert.deepEqual(base32Decode(base32Encode(RFC)), RFC);
  assert.equal(base32Decode("not base32!"), null);
});

function withSecret(): { dir: string; file: string } {
  const dir = mkdtempSync(path.join(tmpdir(), "totp-")); const file = path.join(dir, "totp.secret");
  writeFileSync(file, base32Encode(RFC) + "\n", { mode: 0o600 }); return { dir, file };
}

test("a code works once per step, the window is +-1 step, sessions expire and are capped", () => {
  const { dir, file } = withSecret(); let now = 1_000_000_000_000;
  const t = new AdminSecondFactor(file, () => now);
  const step = () => Math.floor(now / 1000 / STEP_S);
  assert.equal(t.verifyCode("12345"), false); assert.equal(t.verifyCode(123456 as any), false);
  const c = hotp(RFC, step());
  assert.equal(t.verifyCode(c), true);
  assert.equal(t.verifyCode(c), false, "replay of the same code");
  assert.equal(t.verifyCode(hotp(RFC, step() - 1)), false, "an older step than the last used one");
  assert.equal(t.verifyCode(hotp(RFC, step() + 1)), true, "next step (clock drift)");
  assert.equal(t.verifyCode(hotp(RFC, step() + 5)), false, "outside the window");
  const s = t.newSession()!; assert.ok(t.validSession(s.token)); assert.equal(t.validSession("adm-guess"), false);
  now += 901_000; assert.equal(t.validSession(s.token), false, "expired");
  for (let i = 0; i < MAX_SESSIONS; i++) assert.ok(t.newSession());
  assert.equal(t.newSession(), null);
  rmSync(dir, { recursive: true, force: true });
});

test("secret file: created owner-only and never overwritten; unsafe or malformed files are refused", () => {
  const dir = mkdtempSync(path.join(tmpdir(), "totp-")); const f = path.join(dir, "s");
  const uri = setupSecret(f); assert.match(uri, /^otpauth:\/\/totp\/P2P-AI:admin\?secret=[A-Z2-7]+&issuer=P2P-AI&digits=6&period=30$/);
  if (process.platform !== "win32") assert.equal(statSync(f).mode & 0o777, 0o600);
  assert.equal(setupSecret(f), uri, "the same secret on a second run");
  if (process.platform !== "win32") { chmodSync(f, 0o644); assert.throws(() => loadSecret(f), /group or others/); chmodSync(f, 0o600); }
  writeFileSync(f, "!!!\n", { mode: 0o600 }); assert.throws(() => loadSecret(f), /base32/);
  assert.throws(() => new AdminSecondFactor(path.join(dir, "missing")));
  rmSync(dir, { recursive: true, force: true });
});

test("DGW_ADMIN_TOTP_FILE is read from the environment", () => {
  assert.equal(dConfigFromEnv({}).adminTotpFile, "");
  assert.equal(dConfigFromEnv({ DGW_ADMIN_TOTP_FILE: "/x" }).adminTotpFile, "/x");
});

test("gateway: admin routes need the admin key AND a session from the TOTP login; wrong codes lock out", async () => {
  const { dir, file } = withSecret();
  const cfg = defaultConfig(); cfg.adminKey = ADMIN; cfg.authFailLimit = 3;
  const gw = new DecentralizedGateway(cfg, { ...defaultDConfig(), adminTotpFile: file });
  const port = await gw.listen(0, "127.0.0.1"); const base = `http://127.0.0.1:${port}`;
  const call = async (p: string, o: { method?: string; key?: string; session?: string; body?: object } = {}) => {
    const r = await fetch(base + p, { method: o.method ?? "GET", headers: { ...(o.key ? { Authorization: "Bearer " + o.key } : {}), ...(o.session ? { "X-P2P-Admin-Session": o.session } : {}),
      ...(o.body ? { "Content-Type": "application/json" } : {}) }, body: o.body ? JSON.stringify(o.body) : undefined });
    return { status: r.status, json: await r.json().catch(() => null) as any };
  };
  try {
    assert.equal((await call("/v1/admin/keys")).status, 401, "no key");
    const noSession = await call("/v1/admin/keys", { key: ADMIN });
    assert.equal(noSession.status, 401); assert.equal(noSession.json.error.code, "second_factor_required");
    assert.equal((await call("/v1/admin/overview", { key: ADMIN })).json.error.code, "second_factor_required");
    assert.equal((await call("/v1/models", { key: ADMIN })).status, 200, "non-admin routes are unchanged");
    const good = await call("/v1/admin/totp/login", { method: "POST", key: ADMIN, body: { code: hotp(RFC, Math.floor(Date.now() / 1000 / STEP_S)) } });
    assert.equal(good.status, 200); assert.equal(good.json.expires_in, 900);
    const keys = await call("/v1/admin/keys", { key: ADMIN, session: good.json.session });
    assert.equal(keys.status, 200, "base admin route works with key + session");
    assert.equal((await call("/v1/admin/overview", { key: ADMIN, session: good.json.session })).status, 200);
    assert.equal((await call("/v1/admin/keys", { key: "wrong-key", session: good.json.session })).status, 401, "session alone is not enough");
    // replaying the code is refused and three failures lock the address out
    for (let i = 0; i < 3; i++) assert.equal((await call("/v1/admin/totp/login", { method: "POST", key: ADMIN, body: { code: "000000" } })).status, 401);
    assert.equal((await call("/v1/admin/totp/login", { method: "POST", key: ADMIN, body: { code: "000000" } })).status, 429);
  } finally { await gw.close(); rmSync(dir, { recursive: true, force: true }); }
});
