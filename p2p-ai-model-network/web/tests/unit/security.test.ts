// Adversarial tests for account lifecycle, sessions, CSRF, and quota/rate-limit fail-closed behaviour.
// Fixtures use throwaway, randomly generated passwords only; nothing here is a real credential.
import { randomBytes } from "node:crypto";
import { beforeEach, describe, expect, it } from "vitest";
import { all, db, get, getSettings, now, run, setSetting, uid } from "@/lib/db";
import { scryptSync } from "node:crypto";
import { hashPassword, needsRehash, passwordScheme, sha256, verifyPassword, type PasswordScheme } from "@/lib/crypto";
import { SESSION_COOKIE, authenticate, cookieHeaders, createApiKey, createSession, destroySession } from "@/lib/auth";
import { config } from "@/lib/config";
import { bootstrapAdmin } from "@/lib/seed";
import { authed, json } from "@/lib/http";
import { acquire, rateLimit, resetRateLimits } from "@/lib/ratelimit";
import { getLimits, recordUsage, reserveQuota, resetQuotaState } from "@/lib/usage";
import { startRun } from "@/lib/completion";
import { makeUsage } from "@/lib/tokens";
import { POST as login } from "@/app/api/auth/login/route";
import { POST as register } from "@/app/api/auth/register/route";
import { POST as logout } from "@/app/api/auth/logout/route";
import { PATCH as patchUser } from "@/app/api/users/[id]/route";
import { PATCH as patchSettings } from "@/app/api/settings/route";

const pw = () => `T-${randomBytes(12).toString("hex")}`;
const none = { params: Promise.resolve({}) };
const HOST = "app.test";

function mkUser(role: "user" | "admin" = "user", extra: { disabled?: number; cap?: number | null } = {}) {
  const id = uid();
  const password = pw();
  const email = `${id.slice(0, 8)}@fixture.test`;
  run("INSERT INTO users(id,email,name,role,password_hash,created_at,disabled,monthly_token_cap) VALUES(?,?,?,?,?,?,?,?)", id, email, "F", role, hashPassword(password), now(), extra.disabled ?? 0, extra.cap ?? null);
  return { id, email, password };
}

const req = (path: string, init: { method?: string; body?: unknown; headers?: Record<string, string> } = {}) =>
  new Request(`http://${HOST}${path}`, {
    method: init.method ?? "POST",
    headers: { host: HOST, "content-type": "application/json", ...init.headers },
    body: init.body === undefined ? undefined : JSON.stringify(init.body),
  });

const cookieOf = (res: Response) => (res.headers.getSetCookie().find((c) => c.startsWith(`${SESSION_COOKIE}=`)) ?? "").split(";")[0];

beforeEach(() => {
  resetRateLimits();
  resetQuotaState();
  config.trustProxy = false;
});

describe("password hashing", () => {
  it("uses salted argon2id, rejects malformed/forged hashes", () => {
    const p = pw();
    const a = hashPassword(p);
    const b = hashPassword(p);
    // argon2id on Node >= 24.7 (the image runs Node 26); scrypt N=2^15,r=8,p=3 on older runtimes.
    expect(a).toMatch(passwordScheme() === "argon2id" ? /^argon2id\$v=19\$m=19456,t=2,p=1\$/ : /^scrypt\$32768,8,3\$/);
    expect(a).not.toBe(b);
    expect(a).not.toContain(p);
    expect(verifyPassword(p, a)).toBe(true);
    for (const bad of ["", "plain", "scrypt$1$2", "md5$1$2$3"]) expect(verifyPassword(p, bad)).toBe(false);
  });
});

// A hash in the original format (scrypt N=2^15, r=8, p=1, written before 2026-11-08).
function originalScrypt(password: string) {
  const salt = randomBytes(16);
  const dk = scryptSync(password, salt, 64, { N: 2 ** 15, r: 8, p: 1, maxmem: 128 * 2 ** 15 * 8 * 2 });
  return ["scrypt", "32768", salt.toString("base64"), dk.toString("base64")].join("$");
}

describe("password hash migration (docs/features/password-hashing.md)", () => {
  it("verifies every supported scheme, including the original scrypt format, and flags old ones for rehash", () => {
    const p = pw();
    const old = originalScrypt(p);
    expect(verifyPassword(p, old)).toBe(true);
    expect(verifyPassword(p + "x", old)).toBe(false);
    expect(needsRehash(old)).toBe(true);
    for (const scheme of ["scrypt", "pbkdf2", ...(passwordScheme() === "argon2id" ? ["argon2id"] : [])] as PasswordScheme[]) {
      const h = hashPassword(p, scheme);
      expect(verifyPassword(p, h)).toBe(true);
      expect(verifyPassword("wrong", h)).toBe(false);
    }
    expect(needsRehash(hashPassword(p))).toBe(false);
  });

  it("refuses stored parameters that would cost unbounded memory or are too weak", () => {
    const p = pw();
    const salt = Buffer.alloc(16, 1).toString("base64");
    const hash = Buffer.alloc(32, 2).toString("base64");
    const bad = [
      ["scrypt", "1048576,32,1"], // 4 GiB
      ["scrypt", "1024"], // too weak
      ["scrypt", "32769"], // not a power of two
      ["argon2id", "v=19", "m=999999999,t=2,p=1"],
      ["argon2id", "v=19", "m=19456,t=99,p=1"],
      ["pbkdf2-sha256", "1000"],
      ["pbkdf2-sha256", "99999999999"],
    ].map((parts) => [...parts, salt, hash].join("$"));
    for (const b of bad) {
      expect(verifyPassword(p, b)).toBe(false);
      expect(needsRehash(b)).toBe(true);
    }
  });

  it("login upgrades an original-format scrypt hash to the current scheme", async () => {
    const u = mkUser();
    const old = originalScrypt(u.password);
    run("UPDATE users SET password_hash=? WHERE id=?", old, u.id);
    const r = await login(req("/api/auth/login", { body: { email: u.email, password: u.password } }), none);
    expect(r.status).toBe(200);
    const current = get<{ password_hash: string }>("SELECT password_hash FROM users WHERE id=?", u.id)!.password_hash;
    expect(current).not.toBe(old);
    expect(needsRehash(current)).toBe(false);
    expect(verifyPassword(u.password, current)).toBe(true);
  });
});

describe("registration and roles", () => {
  it("is closed by default", async () => {
    expect(getSettings().registration_open).toBe("false");
    const r = await register(req("/api/auth/register", { body: { email: "x@fixture.test", name: "X", password: pw() } }), none);
    expect(r.status).toBe(403);
    expect(get("SELECT 1 FROM users WHERE email='x@fixture.test'")).toBeUndefined();
  });

  it("never lets the client choose a role, and ignores admin-looking emails/names", async () => {
    setSetting("registration_open", "true");
    try {
      for (const email of ["admin@fixture.test", "administrator+root@fixture.test", "root-admin@admin.fixture.test"]) {
        const r = await register(req("/api/auth/register", { body: { email, name: "admin", password: pw(), role: "admin", isAdmin: true } }), none);
        expect(r.status).toBe(201);
        expect((await r.json()).user.role).toBe("user");
        expect(get<{ role: string }>("SELECT role FROM users WHERE email=?", email)!.role).toBe("user");
      }
    } finally {
      setSetting("registration_open", "false");
    }
  });

  it("requires a strong password at registration", async () => {
    setSetting("registration_open", "true");
    try {
      const r = await register(req("/api/auth/register", { body: { email: "short@fixture.test", name: "S", password: "short" } }), none);
      expect(r.status).toBe(400);
    } finally {
      setSetting("registration_open", "false");
    }
  });
});

describe("bootstrap admin", () => {
  beforeEach(() => { run("DELETE FROM users WHERE role='admin'"); });

  it("creates exactly one admin, once, and audits it", () => {
    expect(bootstrapAdmin("", pw() + pw())).toBe(false);
    expect(bootstrapAdmin("boot@fixture.test", "")).toBe(false);
    expect(bootstrapAdmin("boot@fixture.test", pw() + pw())).toBe(true);
    expect(bootstrapAdmin("boot2@fixture.test", pw() + pw())).toBe(false); // an admin already exists
    expect(all("SELECT 1 FROM users WHERE role='admin'")).toHaveLength(1);
    expect(get("SELECT 1 FROM audit_log WHERE action='bootstrap_admin'")).toBeTruthy();
  });

  it("rejects short and documented placeholder passwords", () => {
    expect(bootstrapAdmin("boot@fixture.test", "short")).toBe(false);
    expect(bootstrapAdmin("boot@fixture.test", "change-me-to-a-long-passphrase")).toBe(false);
    expect(get("SELECT 1 FROM users WHERE role='admin'")).toBeUndefined();
  });

  it("never promotes or modifies an existing account", () => {
    const u = mkUser("user");
    expect(bootstrapAdmin(u.email, pw() + pw())).toBe(false);
    expect(get<{ role: string }>("SELECT role FROM users WHERE id=?", u.id)!.role).toBe("user");
  });
});

describe("login", () => {
  beforeEach(() => { config.trustProxy = true; });
  // A fresh X-Forwarded-For per call keeps the per-IP limiter out of the way so the per-account throttle is what is tested.
  const attempt = (email: string, password: string, headers: Record<string, string> = {}) =>
    login(req("/api/auth/login", { body: { email, password }, headers: { "x-forwarded-for": `10.0.${Math.floor(Math.random() * 250)}.${Math.floor(Math.random() * 250)}`, ...headers } }), none);

  it("gives identical generic failures for wrong password, unknown user and disabled user", async () => {
    const u = mkUser();
    const d = mkUser("user", { disabled: 1 });
    const results = await Promise.all([attempt(u.email, pw()), attempt("nobody@fixture.test", pw()), attempt(d.email, d.password)]);
    const bodies = await Promise.all(results.map((r) => r.text()));
    expect(results.map((r) => r.status)).toEqual([401, 401, 401]);
    expect(new Set(bodies).size).toBe(1);
    expect(results.every((r) => r.headers.getSetCookie().length === 0)).toBe(true);
  });

  it("throttles brute force per account even when the right password follows, and success resets the counter", async () => {
    const u = mkUser();
    for (let i = 0; i < 8; i++) expect((await attempt(u.email, pw())).status).toBe(401);
    const blocked = await attempt(u.email, u.password);
    expect(blocked.status).toBe(429);
    expect(blocked.headers.get("retry-after")).toBeTruthy();

    const v = mkUser();
    for (let i = 0; i < 5; i++) await attempt(v.email, pw());
    expect((await attempt(v.email, v.password)).status).toBe(200);
    for (let i = 0; i < 7; i++) expect((await attempt(v.email, pw())).status).toBe(401); // counter was reset
  }, 30_000); // ten password hashes; slower with the scrypt fallback on Node 22

  it("blocks cross-origin and malformed-origin login (login CSRF)", async () => {
    const u = mkUser();
    expect((await attempt(u.email, u.password, { origin: "https://evil.example" })).status).toBe(403);
    expect((await attempt(u.email, u.password, { origin: "null" })).status).toBe(403);
    expect((await attempt(u.email, u.password, { origin: `http://${HOST}` })).status).toBe(200);
  });

  it("sets HttpOnly SameSite cookies, a random session id stored only as a hash", async () => {
    const u = mkUser();
    const r = await attempt(u.email, u.password);
    const set = r.headers.getSetCookie().find((c) => c.startsWith(`${SESSION_COOKIE}=`))!;
    expect(set).toMatch(/HttpOnly/i);
    expect(set).toMatch(/SameSite=(Lax|Strict)/i);
    const token = cookieOf(r).split("=")[1];
    expect(token.length).toBeGreaterThanOrEqual(40);
    expect(get("SELECT 1 FROM sessions WHERE id_hash=?", token)).toBeUndefined();
    expect(get("SELECT 1 FROM sessions WHERE id_hash=?", sha256(token))).toBeTruthy();
    expect(JSON.stringify(all("SELECT * FROM sessions"))).not.toContain(token);
  });

  it("marks cookies Secure when secure cookies are enabled (production default)", () => {
    const prev = config.secureCookies;
    config.secureCookies = true;
    try {
      for (const c of cookieHeaders("t", "c")) expect(c).toMatch(/; Secure/);
      for (const c of cookieHeaders(null, null)) expect(c).toMatch(/; Secure/);
    } finally {
      config.secureCookies = prev;
    }
  });
});

describe("sessions", () => {
  const withCookie = (token: string, extra: Record<string, string> = {}) => req("/x", { method: "GET", headers: { cookie: `${SESSION_COOKIE}=${token}`, ...extra } });

  it("accepts a valid session and rejects forged, empty, expired, revoked and disabled-user sessions", () => {
    const u = mkUser();
    const { token } = createSession(u.id);
    expect(authenticate(withCookie(token))?.id).toBe(u.id);

    expect(authenticate(withCookie(randomBytes(32).toString("base64url")))).toBeNull();
    expect(authenticate(withCookie(sha256(token)))).toBeNull(); // the stored hash is not a credential
    expect(authenticate(withCookie(""))).toBeNull();
    expect(authenticate(req("/x", { method: "GET" }))).toBeNull();

    run("UPDATE sessions SET expires_at=? WHERE id_hash=?", now() - 1, sha256(token));
    expect(authenticate(withCookie(token))).toBeNull();

    const s2 = createSession(u.id);
    destroySession(s2.token);
    expect(authenticate(withCookie(s2.token))).toBeNull();

    const s3 = createSession(u.id);
    run("UPDATE users SET disabled=1 WHERE id=?", u.id);
    expect(authenticate(withCookie(s3.token))).toBeNull();
  });

  it("rejects a session whose user was deleted", () => {
    const u = mkUser();
    const { token } = createSession(u.id);
    run("DELETE FROM users WHERE id=?", u.id);
    expect(authenticate(withCookie(token))).toBeNull();
  });

  it("logout revokes the session server-side and clears cookies; cross-origin logout is refused", async () => {
    const u = mkUser();
    const { token } = createSession(u.id);
    const evil = await logout(req("/api/auth/logout", { headers: { cookie: `${SESSION_COOKIE}=${token}`, origin: "https://evil.example" } }), none);
    expect(evil.status).toBe(403);
    expect(authenticate(withCookie(token))?.id).toBe(u.id);
    const ok = await logout(req("/api/auth/logout", { headers: { cookie: `${SESSION_COOKIE}=${token}` } }), none);
    expect(ok.status).toBe(200);
    expect(ok.headers.getSetCookie().join(";")).toMatch(/Max-Age=0/);
    expect(authenticate(withCookie(token))).toBeNull();
  });

  it("bounds the number of live sessions per user (oldest evicted)", () => {
    const u = mkUser();
    const first = createSession(u.id).token;
    for (let i = 0; i < 12; i++) createSession(u.id);
    expect(get<{ c: number }>("SELECT COUNT(*) c FROM sessions WHERE user_id=?", u.id)!.c).toBe(10);
    expect(authenticate(withCookie(first))).toBeNull();
  });

  it("rejects API keys of disabled users and unknown keys", () => {
    const u = mkUser();
    const { key } = createApiKey(u.id, "k");
    const r = () => req("/x", { method: "GET", headers: { authorization: `Bearer ${key}` } });
    expect(authenticate(r())?.via).toBe("apikey");
    run("UPDATE users SET disabled=1 WHERE id=?", u.id);
    expect(authenticate(r())).toBeNull();
    expect(authenticate(req("/x", { method: "GET", headers: { authorization: "Bearer p2p_sk_forged" } }))).toBeNull();
  });
});

describe("CSRF on authenticated routes", () => {
  const route = authed(async () => json({ ok: true }));
  const call = (token: string, headers: Record<string, string>) => route(req("/api/x", { headers: { cookie: `${SESSION_COOKIE}=${token}`, ...headers } }), none);

  it("requires the session-bound token and a same-origin Origin for cookie sessions", async () => {
    const u = mkUser();
    const { token, csrf } = createSession(u.id);
    expect((await call(token, {})).status).toBe(403);
    expect((await call(token, { "x-csrf-token": "wrong" })).status).toBe(403);
    expect((await call(token, { "x-csrf-token": csrf.slice(0, -1) })).status).toBe(403);
    expect((await call(token, { "x-csrf-token": csrf, origin: "https://evil.example" })).status).toBe(403);
    expect((await call(token, { "x-csrf-token": csrf, origin: "null" })).status).toBe(403);
    expect((await call(token, { "x-csrf-token": csrf, origin: `http://${HOST}` })).status).toBe(200);
    const other = createSession(mkUser().id);
    expect((await call(token, { "x-csrf-token": other.csrf })).status).toBe(403); // another session's token
  });

  it("returns 401 for forged/expired/revoked sessions before any handler runs", async () => {
    const u = mkUser();
    const { token, csrf } = createSession(u.id);
    expect((await call("forged", { "x-csrf-token": csrf })).status).toBe(401);
    run("UPDATE sessions SET expires_at=? WHERE id_hash=?", now() - 1, sha256(token));
    expect((await call(token, { "x-csrf-token": csrf })).status).toBe(401);
  });
});

describe("privilege escalation", () => {
  const asUser = (userId: string, path: string, method: string, body: unknown, extra: Record<string, string> = {}) => {
    const s = createSession(userId);
    return req(path, { method, body, headers: { cookie: `${SESSION_COOKIE}=${s.token}`, "x-csrf-token": s.csrf, ...extra } });
  };

  it("a regular user cannot change roles, caps or settings", async () => {
    const u = mkUser();
    const victim = mkUser();
    const self = await patchUser(asUser(u.id, `/api/users/${u.id}`, "PATCH", { role: "admin" }), { params: Promise.resolve({ id: u.id }) });
    expect(self.status).toBe(403);
    const other = await patchUser(asUser(u.id, `/api/users/${victim.id}`, "PATCH", { maxConcurrent: null, monthlyTokenCap: 1e12 }), { params: Promise.resolve({ id: victim.id }) });
    expect(other.status).toBe(403);
    expect(get<{ role: string }>("SELECT role FROM users WHERE id=?", u.id)!.role).toBe("user");
    expect((await patchSettings(asUser(u.id, "/api/settings", "PATCH", { registration_open: "true" }), none)).status).toBe(403);
    expect(getSettings().registration_open).toBe("false");
  });

  it("a disabled admin loses access immediately; admins cannot demote/disable themselves", async () => {
    const a = mkUser("admin");
    const s = createSession(a.id);
    const mk = (body: unknown) => req(`/api/users/${a.id}`, { method: "PATCH", body, headers: { cookie: `${SESSION_COOKIE}=${s.token}`, "x-csrf-token": s.csrf } });
    expect((await patchUser(mk({ role: "user" }), { params: Promise.resolve({ id: a.id }) })).status).toBe(400);
    expect((await patchUser(mk({ disabled: true }), { params: Promise.resolve({ id: a.id }) })).status).toBe(400);
    run("UPDATE users SET disabled=1 WHERE id=?", a.id);
    expect((await patchUser(mk({ maxConcurrent: 5 }), { params: Promise.resolve({ id: a.id }) })).status).toBe(401);
  });

  it("disabling a user via the admin API revokes their sessions", async () => {
    const a = mkUser("admin");
    const t = mkUser();
    const victimSession = createSession(t.id);
    const r = await patchUser(asUser(a.id, `/api/users/${t.id}`, "PATCH", { disabled: true }), { params: Promise.resolve({ id: t.id }) });
    expect(r.status).toBe(200);
    expect(authenticate(req("/x", { method: "GET", headers: { cookie: `${SESSION_COOKIE}=${victimSession.token}` } }))).toBeNull();
  });

  it("admin settings accept only explicit values; garbage is ignored, never stored as unlimited", async () => {
    const a = mkUser("admin");
    await patchSettings(asUser(a.id, "/api/settings", "PATCH", { default_daily_request_cap: "lots", default_max_concurrent: -4, default_monthly_token_cap: "unlimited", not_a_key: 1 }), none);
    const s = getSettings();
    expect(s.default_daily_request_cap).toBe("200");
    expect(s.default_max_concurrent).toBe("2");
    expect(s.default_monthly_token_cap).toBe("unlimited");
    expect("not_a_key" in s).toBe(false);
    setSetting("default_monthly_token_cap", "200000");
  });
});

describe("quota boundaries", () => {
  it("admins are explicitly unlimited; regular users get configured caps", () => {
    const a = mkUser("admin");
    const u = mkUser();
    expect(getLimits(a.id)).toMatchObject({ unlimited: true, monthlyTokenCap: null, dailyRequestCap: null, maxConcurrent: null });
    expect(getLimits(u.id)).toMatchObject({ unlimited: false, monthlyTokenCap: 200000, dailyRequestCap: 200, maxConcurrent: 2 });
    setSetting("default_monthly_token_cap", "5");
    try { expect(getLimits(u.id).monthlyTokenCap).toBe(5); } finally { setSetting("default_monthly_token_cap", "200000"); }
  });

  it("allows usage exactly at the cap and refuses one token over", () => {
    const u = mkUser("user", { cap: 100 });
    recordUsage({ userId: u.id, model: "m", usage: makeUsage(50, 20), durationMs: 1, source: "t" });
    reserveQuota(u.id, 30).release(); // 70 + 30 == 100 is allowed
    expect(() => reserveQuota(u.id, 31)).toThrow(/Monthly token cap/);
  });

  it("a cap of 0 blocks, it does not mean unlimited", () => {
    const u = mkUser("user", { cap: 0 });
    expect(() => reserveQuota(u.id, 1)).toThrow(/Monthly token cap/);
    run("UPDATE users SET monthly_token_cap=NULL, daily_request_cap=0 WHERE id=?", u.id);
    expect(() => reserveQuota(u.id, 1)).toThrow(/Daily request cap/);
  });

  it("invalid default-cap settings fail closed (503), never unlimited", () => {
    const u = mkUser();
    for (const bad of ["", "abc", "-1", "NaN", "1e3", "0x10"]) {
      run("INSERT INTO settings(key,value) VALUES('default_monthly_token_cap',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", bad);
      try { expect(() => reserveQuota(u.id, 1), bad).toThrow(/invalid/); } finally { setSetting("default_monthly_token_cap", "200000"); }
    }
  });

  it("unknown users are refused", () => {
    expect(() => reserveQuota(uid(), 1)).toThrow(/Unknown user/);
  });

  it("concurrent requests cannot jointly exceed the daily cap or token cap", async () => {
    const u = mkUser("user", { cap: 1000 });
    run("UPDATE users SET daily_request_cap=3 WHERE id=?", u.id);
    const outcomes = await Promise.all(Array.from({ length: 12 }, async () => { try { return reserveQuota(u.id, 10); } catch { return null; } }));
    expect(outcomes.filter(Boolean)).toHaveLength(3);
    outcomes.forEach((o) => o?.release());
    expect(() => reserveQuota(u.id, 10)).not.toThrow();

    const v = mkUser("user", { cap: 100 });
    const tok = await Promise.all(Array.from({ length: 10 }, async () => { try { return reserveQuota(v.id, 40); } catch { return null; } }));
    expect(tok.filter(Boolean)).toHaveLength(2); // 2 x 40 fits, a third would exceed 100
  });

  it("the concurrency gate is exact under parallel acquisition and releases are idempotent", async () => {
    const got = await Promise.all(Array.from({ length: 20 }, async () => { try { return acquire("k", 4); } catch { return null; } }));
    const slots = got.filter((g): g is () => void => !!g);
    expect(slots).toHaveLength(4);
    slots.forEach((r) => { r(); r(); });
    expect(() => acquire("k", 4)()).not.toThrow();
  });

  it("startRun enforces caps via the real pipeline: concurrent starts stop at max_concurrent", () => {
    const u = mkUser();
    run("UPDATE users SET max_concurrent=2 WHERE id=?", u.id);
    const ctx = { id: u.id, email: u.email, name: "F", role: "user" as const, csrf: "", via: "session" as const };
    const hosted = get<{ tag: string }>("SELECT m.tag FROM peer_models pm JOIN models m ON m.id=pm.model_id JOIN peers p ON p.id=pm.peer_id WHERE p.admin_status='active' LIMIT 1");
    const input = { model: hosted?.tag ?? "llama3.2:1b", messages: [{ role: "user" as const, content: "hi" }] };
    const a = startRun(ctx, input, { source: "web" });
    const b = startRun(ctx, input, { source: "web" });
    void a; void b;
    expect(() => startRun(ctx, input, { source: "web" })).toThrow(/concurrent/);
  });
});

describe("rate limit and meter failures fail closed", () => {
  it("rejects NaN/negative/zero-window limits instead of allowing everything", () => {
    for (const [l, w] of [[NaN, 1000], [-1, 1000], [5, NaN], [5, 0]] as const) {
      expect(() => rateLimit("bad", l, w)).toThrow(/configuration is invalid/);
    }
    expect(() => acquire("bad", NaN)).toThrow(/invalid/);
    expect(() => rateLimit("zero", 0, 1000)).toThrow(/Rate limit/); // zero means nothing allowed
  });

  it("a rate-limit setting corrupted to garbage blocks chat rather than unlimiting it", () => {
    const u = mkUser();
    run("INSERT INTO settings(key,value) VALUES('rate_limit_max_requests','junk') ON CONFLICT(key) DO UPDATE SET value=excluded.value");
    try {
      const ctx = { id: u.id, email: u.email, name: "F", role: "user" as const, csrf: "", via: "session" as const };
      expect(() => startRun(ctx, { model: "llama3.2:1b", messages: [{ role: "user", content: "hi" }] }, { source: "web" })).toThrow(/invalid/);
    } finally {
      run("DELETE FROM settings WHERE key='rate_limit_max_requests'");
    }
  });

  it("a database error while reading usage throws (never reports success or unlimited)", () => {
    const u = mkUser();
    db().exec("ALTER TABLE usage_events RENAME TO usage_events_x");
    try {
      expect(() => getLimits(u.id)).toThrow();
      expect(() => reserveQuota(u.id, 1)).toThrow();
    } finally {
      db().exec("ALTER TABLE usage_events_x RENAME TO usage_events");
    }
  });

  it("a failed meter write throws and still counts against the cap", () => {
    const u = mkUser("user", { cap: 100 });
    db().exec("ALTER TABLE usage_events RENAME TO usage_events_x");
    try {
      expect(() => recordUsage({ userId: u.id, model: "m", usage: makeUsage(60, 0), durationMs: 1, source: "t" })).toThrow();
    } finally {
      db().exec("ALTER TABLE usage_events_x RENAME TO usage_events");
    }
    expect(getLimits(u.id).monthlyTokensUsed).toBe(60);
    expect(() => reserveQuota(u.id, 50)).toThrow(/Monthly token cap/);
  });
});
