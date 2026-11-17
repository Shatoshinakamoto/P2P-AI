// File: decentralized/gateway/tests/accounts.test.ts
// Purpose: tests of the optional user accounts (accounts.ts, account_routes.ts): input rules, sign-up gate and limits,
//   generic sign-in errors and lockout, sessions (idle and absolute expiry, revocation), TOTP with replay protection,
//   the owner-only accounts file (written atomically, reloaded, damaged or group-readable files refused), and the gateway
//   flow: a session acts as the account's user key, never as admin; an API key is not an account; operator routes.
// Uses a low scrypt cost (2^10) so the suite runs fast; production uses 2^17. Fixtures are throwaway values only.
import test from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, rmSync, writeFileSync, chmodSync, statSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { defaultConfig } from "p2p-gateway/config";
import { KeyStore } from "p2p-gateway/core";
import { DecentralizedGateway } from "../src/dgateway.js";
import { defaultDConfig, dConfigFromEnv, DConfigError } from "../src/config.js";
import { AccountStore, AccountError, defaultAccountsConfig, normEmail, passwordProblem, IDLE_MS } from "../src/accounts.js";
import { base32Decode, hotp, STEP_S } from "../src/totp.js";

const ADMIN = "admin-key-0123456789abcdef";
const PW = "correct horse battery";
const tmp = () => { const dir = mkdtempSync(path.join(tmpdir(), "acct-")); return { dir, file: path.join(dir, "accounts.json") }; };
const rejects = async (p: Promise<unknown>, status: number, code?: string) => {
  await assert.rejects(p, (e: unknown) => e instanceof AccountError && e.status === status && (code === undefined || e.code === code));
};

test("input rules: email, password (SP 800-63B), and DGW_ACCOUNTS_* settings", () => {
  assert.equal(normEmail(" Alice@Example.ORG "), "alice@example.org");
  for (const bad of ["", "a@b", "no-at.example.org", "a b@example.org", "x@y.z", 5, "a@" + "b".repeat(250) + ".org", "a\n@example.org"]) assert.equal(normEmail(bad), "", String(bad));
  assert.equal(passwordProblem("short"), "Use at least 10 characters.");
  assert.equal(passwordProblem("x".repeat(129)), "Use at most 128 characters.");
  assert.match(passwordProblem("password123"), /common/); assert.match(passwordProblem("zzzzzzzzzzzz"), /common/);
  assert.match(passwordProblem("alice-secret-2026", "alice@example.org"), /email/);
  assert.equal(passwordProblem("ünïcödé pässwörd ✓"), ""); assert.equal(passwordProblem(PW, "bob@example.org"), "");
  assert.equal(dConfigFromEnv({}).accounts, null);
  assert.throws(() => dConfigFromEnv({ DGW_ACCOUNTS: "on" }), DConfigError, "file required");
  assert.throws(() => dConfigFromEnv({ DGW_ACCOUNTS: "on", DGW_ACCOUNTS_FILE: "relative.json" }), DConfigError);
  assert.throws(() => dConfigFromEnv({ DGW_ACCOUNTS: "yes", DGW_ACCOUNTS_FILE: "/x" }), DConfigError);
  assert.throws(() => dConfigFromEnv({ DGW_ACCOUNTS: "on", DGW_ACCOUNTS_FILE: "/x", DGW_ACCOUNTS_SIGNUP: "maybe" }), DConfigError);
  assert.throws(() => dConfigFromEnv({ DGW_ACCOUNTS: "on", DGW_ACCOUNTS_FILE: "/x", DGW_ACCOUNTS_MAX: "0" }), DConfigError);
  assert.throws(() => dConfigFromEnv({ DGW_ACCOUNTS: "on", DGW_ACCOUNTS_FILE: "/x", DGW_ACCOUNTS_SESSION_HOURS: "1.5" }), DConfigError);
  assert.deepEqual(dConfigFromEnv({ DGW_ACCOUNTS: "on", DGW_ACCOUNTS_FILE: "/x" }).accounts, { file: "/x", signup: "closed", max: 1000, monthlyCap: 200000, sessionHours: 12, hash: "scrypt", pbkdf2Iterations: 600000 });
  assert.deepEqual(dConfigFromEnv({ DGW_ACCOUNTS: "on", DGW_ACCOUNTS_FILE: "/x", DGW_ACCOUNTS_SIGNUP: "open", DGW_ACCOUNTS_MAX: "5", DGW_ACCOUNTS_MONTHLY_CAP: "none", DGW_ACCOUNTS_SESSION_HOURS: "2" }).accounts,
    { file: "/x", signup: "open", max: 5, monthlyCap: null, sessionHours: 2, hash: "scrypt", pbkdf2Iterations: 600000 });
  assert.equal(dConfigFromEnv({ DGW_ACCOUNTS: "on", DGW_ACCOUNTS_FILE: "/x", DGW_ACCOUNTS_HASH: "PBKDF2" }).accounts?.hash, "pbkdf2");
  // SECURITY: only the two allowed hashes (CWE-20); a typo or a weak name stops start-up.
  for (const bad of ["md5", "sha256", "bcrypt", "pbkdf2-sha1"]) assert.throws(() => dConfigFromEnv({ DGW_ACCOUNTS: "on", DGW_ACCOUNTS_FILE: "/x", DGW_ACCOUNTS_HASH: bad }), DConfigError);
});

test("FIPS option: DGW_ACCOUNTS_HASH=pbkdf2 stores PBKDF2-HMAC-SHA-256; switching either way re-hashes at sign-in, nobody is locked out", async () => {
  const { dir, file } = tmp(); const keys = new KeyStore("admin-x", 0);
  const fips = { ...defaultAccountsConfig(file), signup: "open" as const, hash: "pbkdf2" as const, pbkdf2Iterations: 2000 };
  const s = new AccountStore(fips, keys, 10);
  const a = await s.register("f@example.org", PW, "F", "ip");
  const stored = () => (JSON.parse(readFileSync(file, "utf8")).accounts as { id: string; hash: string }[]).find((x) => x.id === a.id)!.hash;
  assert.match(stored(), /^pbkdf2-sha256\$2000\$[A-Za-z0-9+/=]{24}\$[A-Za-z0-9+/=]{44}$/);
  assert.ok((await s.login("f@example.org", PW, undefined, "ip")).token);
  await rejects(s.login("f@example.org", "a wrong password", undefined, "ip"), 401, "invalid_credentials");
  // Back to scrypt: the PBKDF2 hash still verifies and is replaced by scrypt at the next sign-in.
  const s2 = new AccountStore({ ...fips, hash: "scrypt" }, keys, 10);
  assert.ok((await s2.login("f@example.org", PW, undefined, "ip")).token);
  assert.match(stored(), /^scrypt\$10\$8\$1\$/);
  // And to PBKDF2 again, now with more iterations: the scrypt hash verifies, then becomes PBKDF2 at the higher cost.
  const s3 = new AccountStore({ ...fips, pbkdf2Iterations: 3000 }, keys, 10);
  assert.ok((await s3.login("f@example.org", PW, undefined, "ip")).token);
  assert.match(stored(), /^pbkdf2-sha256\$3000\$/);
  assert.ok(!readFileSync(file, "utf8").includes(PW));
  // SECURITY: a file whose PBKDF2 count is out of range (too cheap or minutes per sign-in) is refused (CWE-916, CWE-400).
  for (const n of ["999", "99999999"]) {
    const doc = JSON.parse(readFileSync(file, "utf8")); doc.accounts[0].hash = stored().replace(/\$3000\$/, `$${n}$`);
    const bad = path.join(dir, `bad-${n}.json`); writeFileSync(bad, JSON.stringify(doc), { mode: 0o600 });
    assert.throws(() => new AccountStore({ ...fips, file: bad }, keys, 10), /invalid entry/);
  }
  rmSync(dir, { recursive: true, force: true });
});

test("sign-up: closed by default, then open with checks, per-IP limit and total cap; each account gets a capped user key", async () => {
  const { dir, file } = tmp(); const keys = new KeyStore("admin-x", 0);
  const closed = new AccountStore(defaultAccountsConfig(file), keys, 10);
  await rejects(closed.register("a@example.org", PW, "A", "1.1.1.1"), 403, "signup_closed");
  const s = new AccountStore({ ...defaultAccountsConfig(file), signup: "open", max: 6, monthlyCap: 5000 }, keys, 10);
  const a = await s.register("Alice@Example.org", PW, "Alice", "1.1.1.1");
  assert.match(a.id, /^acct_[0-9a-f]{16}$/); assert.equal(a.email, "alice@example.org");
  const k = keys.keys.get(a.key_id)!; assert.equal(k.role, "user"); assert.equal(k.monthlyCap, 5000);
  await rejects(s.register("alice@example.org", PW, "Again", "1.1.1.1"), 409, "exists");
  await rejects(s.register("bob@example.org", "password123", "Bob", "1.1.1.1"), 400, "weak_password");
  await rejects(s.register("not-an-email", PW, "X", "1.1.1.1"), 400);
  await rejects(s.register("c@example.org", PW, "\u0007bell", "1.1.1.1"), 400);
  for (const n of ["b", "c", "d", "e"]) await s.register(`${n}@example.org`, PW, n, "1.1.1.1");
  await rejects(s.register("f@example.org", PW, "f", "1.1.1.1"), 429, "rate_limit_exceeded");
  await s.register("f@example.org", PW, "f", "2.2.2.2");
  await rejects(s.register("g@example.org", PW, "g", "3.3.3.3"), 403, "accounts_full");
  // the file is owner-only, holds no plaintext password, and reloads to the same accounts
  if (process.platform !== "win32") assert.equal(statSync(file).mode & 0o777, 0o600);
  const raw = readFileSync(file, "utf8"); assert.ok(!raw.includes(PW)); assert.match(raw, /scrypt\$10\$8\$1\$/);
  assert.equal(new AccountStore(defaultAccountsConfig(file), keys, 10).size, 6);
  rmSync(dir, { recursive: true, force: true });
});

test("sign-in: one generic error, lockout after 5 failures, sessions expire when idle or old, revoked on change", async () => {
  const { dir, file } = tmp(); let now = 1_800_000_000_000; const keys = new KeyStore("admin-x", 0);
  const s = new AccountStore({ ...defaultAccountsConfig(file), signup: "open", sessionHours: 2 }, keys, 10, () => now);
  const a = await s.register("a@example.org", PW, "A", "ip");
  const wrongPw = await s.login("a@example.org", "wrong password!", undefined, "ip").catch((e) => e);
  const noUser = await s.login("nobody@example.org", PW, undefined, "ip").catch((e) => e);
  assert.equal(wrongPw.message, noUser.message, "same answer for a wrong password and an unknown email (CWE-204)");
  assert.equal(wrongPw.code, "invalid_credentials");
  const r = await s.login("A@example.org", PW, undefined, "ip"); assert.match(r.token, /^dgs_[A-Za-z0-9_-]{43}$/); assert.equal(r.expires_in, 7200);
  assert.equal(s.session(r.token)?.account.id, a.id); assert.equal(s.session(r.token)?.key.id, a.key_id);
  assert.equal(s.session("dgs_guess"), null); assert.equal(s.session(ADMIN), null);
  now += IDLE_MS - 1000; assert.ok(s.session(r.token), "still alive inside the idle window (and slides it)");
  now += IDLE_MS + 1; assert.equal(s.session(r.token), null, "idle timeout");
  const r2 = await s.login("a@example.org", PW, undefined, "ip");
  for (let i = 0; i < 2; i++) { now += 50 * 60_000; assert.ok(s.session(r2.token)); }
  now += 50 * 60_000; assert.equal(s.session(r2.token), null, "absolute lifetime");
  // password change keeps this session and ends the others
  const t1 = (await s.login("a@example.org", PW, undefined, "ip")).token, t2 = (await s.login("a@example.org", PW, undefined, "ip")).token;
  await rejects(s.changePassword(a.id, t1, "wrong", "another good password"), 401);
  await rejects(s.changePassword(a.id, t1, PW, "short"), 400);
  await s.changePassword(a.id, t1, PW, "another good password");
  assert.ok(s.session(t1)); assert.equal(s.session(t2), null);
  await rejects(s.login("a@example.org", PW, undefined, "ip"), 401);
  // disabling ends sessions and refuses sign-in with the same generic answer
  s.setDisabled(a.id, true); assert.equal(s.session(t1), null);
  await rejects(s.login("a@example.org", "another good password", undefined, "ip"), 401, "invalid_credentials");
  s.setDisabled(a.id, false);
  // 5 failures lock the account for 15 minutes, even with the right password (earlier failures have aged out)
  now += 901_000;
  for (let i = 0; i < 5; i++) await rejects(s.login("a@example.org", "nope nope nope", undefined, "ip"), 401);
  await rejects(s.login("a@example.org", "another good password", undefined, "ip"), 429, "locked_out");
  now += 901_000; assert.ok(await s.login("a@example.org", "another good password", undefined, "ip"));
  // deleting removes the key and every session
  const t3 = (await s.login("a@example.org", "another good password", undefined, "ip")).token;
  assert.equal(s.remove(a.id), a.key_id); assert.equal(keys.keys.has(a.key_id), false); assert.equal(s.session(t3), null);
  rmSync(dir, { recursive: true, force: true });
});

test("TOTP: set-up needs a correct code, sign-in then needs a code, a code works once, turning off needs password and code", async () => {
  const { dir, file } = tmp(); let now = 1_800_000_000_000; const keys = new KeyStore("admin-x", 0);
  const s = new AccountStore({ ...defaultAccountsConfig(file), signup: "open" }, keys, 10, () => now);
  const a = await s.register("t@example.org", PW, "T", "ip");
  const setup = s.totpSetup(a.id); assert.match(setup.otpauth_url, /^otpauth:\/\/totp\/P2P-AI%3At%40example\.org\?secret=[A-Z2-7]+&issuer=P2P-AI/);
  const sec = base32Decode(setup.secret)!; const code = (d = 0) => hotp(sec, Math.floor(now / 1000 / STEP_S) + d);
  assert.throws(() => s.totpEnable(a.id, "000000"), AccountError);
  s.totpEnable(a.id, code());
  await rejects(s.login("t@example.org", PW, undefined, "ip"), 401, "totp_required");
  await rejects(s.login("t@example.org", PW, code(), "ip"), 401, "invalid_code"); // the enable step was already used
  now += STEP_S * 1000;
  assert.ok((await s.login("t@example.org", PW, code(), "ip")).token);
  await rejects(s.login("t@example.org", PW, code(), "ip"), 401, "invalid_code"); // replay (CWE-294)
  now += STEP_S * 1000;
  await rejects(s.totpDisable(a.id, "wrong password", code()), 401);
  await s.totpDisable(a.id, PW, code());
  assert.ok((await s.login("t@example.org", PW, undefined, "ip")).token);
  assert.ok(!readFileSync(file, "utf8").includes(PW));
  rmSync(dir, { recursive: true, force: true });
});

test("accounts file: damaged or group-readable files stop start-up (fail closed)", () => {
  const { dir, file } = tmp(); const keys = new KeyStore("admin-x", 0);
  writeFileSync(file, "{not json", { mode: 0o600 }); assert.throws(() => new AccountStore(defaultAccountsConfig(file), keys, 10), /not valid JSON/);
  writeFileSync(file, JSON.stringify({ version: 1, accounts: [{ id: "acct_x", email: "a@example.org" }] }), { mode: 0o600 });
  assert.throws(() => new AccountStore(defaultAccountsConfig(file), keys, 10), /invalid entry/);
  if (process.platform !== "win32") { writeFileSync(file, JSON.stringify({ version: 1, accounts: [] })); chmodSync(file, 0o644); assert.throws(() => new AccountStore(defaultAccountsConfig(file), keys, 10), /group or others/); }
  rmSync(dir, { recursive: true, force: true });
});

test("gateway: a session acts as the account's own user key, never admin; API keys are not accounts; operator routes", async () => {
  const { dir, file } = tmp(); const pdir = mkdtempSync(path.join(tmpdir(), "acct-p-"));
  const cfg = defaultConfig(); cfg.adminKey = ADMIN; cfg.authFailLimit = 50;
  const gw = new DecentralizedGateway(cfg, { ...defaultDConfig(), projectsDir: pdir, accounts: { ...defaultAccountsConfig(file), signup: "open" } }, false, undefined, 10);
  const port = await gw.listen(0, "127.0.0.1"); const base = `http://127.0.0.1:${port}`;
  const call = async (p: string, o: { method?: string; key?: string; body?: object } = {}) => {
    const r = await fetch(base + p, { method: o.method ?? "GET", headers: { ...(o.key ? { Authorization: "Bearer " + o.key } : {}), ...(o.body ? { "Content-Type": "application/json" } : {}) }, body: o.body ? JSON.stringify(o.body) : undefined });
    return { status: r.status, json: await r.json().catch(() => null) as any };
  };
  try {
    assert.deepEqual((await call("/v1/accounts/config")).json, { enabled: true, signup: "open" });
    const reg = await call("/v1/accounts/register", { method: "POST", body: { email: "p@example.org", password: PW, name: "P" } });
    assert.equal(reg.status, 201); assert.equal(reg.json.account.email, "p@example.org");
    const bad = await call("/v1/accounts/login", { method: "POST", body: { email: "p@example.org", password: "nope nope nope" } });
    assert.equal(bad.status, 401); assert.equal(bad.json.error.message, "wrong email or password");
    const login = await call("/v1/accounts/login", { method: "POST", body: { email: "p@example.org", password: PW } });
    assert.equal(login.status, 200); const tok = login.json.token as string;
    // the session is the account's user key everywhere: usage, models, projects
    const usage = await call("/v1/usage", { key: tok }); assert.equal(usage.status, 200); assert.equal(usage.json.key_id, reg.json.account.key_id); assert.equal(usage.json.role, "user");
    assert.equal((await call("/v1/models", { key: tok })).status, 200);
    const prj = await call("/v1/projects", { method: "POST", key: tok, body: { name: "Mine", instructions: "" } }); assert.equal(prj.status, 201);
    // SECURITY: never admin (CWE-269), and an API key cannot use the account routes (CWE-287)
    assert.equal((await call("/v1/admin/keys", { key: tok })).status, 403);
    assert.equal((await call("/v1/admin/accounts", { key: tok })).status, 403);
    assert.equal((await call("/v1/accounts/me", { key: ADMIN })).status, 401);
    assert.equal((await call("/v1/accounts/me", { key: tok })).json.account.email, "p@example.org");
    // operator: list, create (one-time password returned once), disable (sessions end), delete (key and projects erased)
    const list = await call("/v1/admin/accounts", { key: ADMIN }); assert.equal(list.status, 200); assert.equal(list.json.accounts.length, 1);
    assert.ok(!JSON.stringify(list.json).includes("scrypt"), "no password hashes in the admin view");
    const made = await call("/v1/admin/accounts", { method: "POST", key: ADMIN, body: { email: "q@example.org", name: "Q" } });
    assert.equal(made.status, 201); assert.equal(typeof made.json.password, "string");
    assert.equal((await call("/v1/accounts/login", { method: "POST", body: { email: "q@example.org", password: made.json.password } })).status, 200);
    const id = reg.json.account.id as string;
    assert.equal((await call(`/v1/admin/accounts/${id}/disable`, { method: "POST", key: ADMIN })).json.account.disabled, true);
    assert.equal((await call("/v1/usage", { key: tok })).status, 401, "a disabled account's session ends at once");
    assert.equal((await call(`/v1/admin/accounts/${id}`, { method: "DELETE", key: ADMIN })).status, 200);
    assert.equal(gw.keys.keys.has(reg.json.account.key_id), false); assert.equal(gw.projects!.list(reg.json.account.key_id, false).length, 0);
    const audit = await call("/v1/admin/audit", { key: ADMIN });
    assert.ok(audit.json.events.some((e: any) => e.path === `/v1/admin/accounts/${id}` && e.method === "DELETE" && e.kind === "change"), "operator changes are audited");
    // logout ends the session
    const t2 = (await call("/v1/accounts/login", { method: "POST", body: { email: "q@example.org", password: made.json.password } })).json.token;
    assert.equal((await call("/v1/accounts/logout", { method: "POST", key: t2 })).status, 200);
    assert.equal((await call("/v1/usage", { key: t2 })).status, 401);
  } finally { await gw.close(); rmSync(dir, { recursive: true, force: true }); rmSync(pdir, { recursive: true, force: true }); }
});

test("gateway: account routes are 404 while DGW_ACCOUNTS is off", async () => {
  const cfg = defaultConfig(); cfg.adminKey = ADMIN;
  const gw = new DecentralizedGateway(cfg, defaultDConfig()); const port = await gw.listen(0, "127.0.0.1");
  try {
    for (const p of ["/v1/accounts/config", "/v1/admin/accounts"]) assert.equal((await fetch(`http://127.0.0.1:${port}${p}`, { headers: { Authorization: "Bearer " + ADMIN } })).status, 404);
  } finally { await gw.close(); }
});
