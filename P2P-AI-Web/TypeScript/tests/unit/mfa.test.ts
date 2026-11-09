// Tests for TOTP (src/lib/totp.ts, RFC 6238 vectors) and the MFA flows (src/lib/mfa.ts + /api/auth routes).
// SECURITY focus: the password alone no longer signs in an MFA account; codes are one-time; brute force is
// throttled; recovery codes work once; changes need the password; API keys cannot change MFA; admin policy.
// Fixtures use random throwaway passwords only.
import { randomBytes } from "node:crypto";
import { beforeEach, describe, expect, it } from "vitest";
import { get, now, run, uid } from "@/lib/db";
import { hashPassword, sha256 } from "@/lib/crypto";
import { config } from "@/lib/config";
import { SESSION_COOKIE, createApiKey, createSession } from "@/lib/auth";
import { resetRateLimits } from "@/lib/ratelimit";
import { base32Decode, base32Encode, hotp, totp, verifyTotp } from "@/lib/totp";
import { POST as login } from "@/app/api/auth/login/route";
import { POST as verify } from "@/app/api/auth/mfa/verify/route";
import { POST as setup } from "@/app/api/auth/mfa/setup/route";
import { POST as enable } from "@/app/api/auth/mfa/enable/route";
import { POST as disable } from "@/app/api/auth/mfa/disable/route";
import { GET as status } from "@/app/api/auth/mfa/route";
import { GET as listUsers } from "@/app/api/users/route";
import { PATCH as patchUser } from "@/app/api/users/[id]/route";

const HOST = "app.test";
const none = { params: Promise.resolve({}) };

function mkUser(role: "user" | "admin" = "user") {
  const id = uid();
  const password = `T-${randomBytes(12).toString("hex")}`;
  const email = `${id.slice(0, 8)}@fixture.test`;
  run("INSERT INTO users(id,email,name,role,password_hash,created_at) VALUES(?,?,?,?,?,?)", id, email, "F", role, hashPassword(password), now());
  const s = createSession(id);
  return { id, email, password, ...s };
}

const req = (path: string, body: unknown, u?: { token: string; csrf: string }, method = "POST") =>
  new Request(`http://${HOST}${path}`, {
    method,
    headers: { host: HOST, "content-type": "application/json", ...(u ? { cookie: `${SESSION_COOKIE}=${u.token}`, "x-csrf-token": u.csrf } : {}) },
    body: body === undefined ? undefined : JSON.stringify(body),
  });

/** Enrolls MFA for a user through the real routes and returns the secret and recovery codes. */
async function enroll(u: ReturnType<typeof mkUser>) {
  const s = await (await setup(req("/api/auth/mfa/setup", { password: u.password }, u), none)).json() as { secret: string; otpauthUri: string };
  const r = await enable(req("/api/auth/mfa/enable", { code: totp(base32Decode(s.secret)) }, u), none);
  expect(r.status).toBe(200);
  return { secret: base32Decode(s.secret), uri: s.otpauthUri, codes: (await r.json()).recoveryCodes as string[] };
}

/** Moves the stored "last accepted step" back so the next test code is not treated as a replay. */
const allowNextCode = (userId: string) => run("UPDATE user_mfa SET last_step=0 WHERE user_id=?", userId);

beforeEach(() => {
  resetRateLimits();
  process.env.WEB_DATA_KEY = randomBytes(32).toString("base64");
  config.mfaRequireAdmin = false;
});

describe("TOTP (RFC 6238 test vectors, 6-digit truncation)", () => {
  it("matches the RFC vectors for SHA-1 and SHA-256", () => {
    const k1 = Buffer.from("12345678901234567890");
    const k256 = Buffer.from("12345678901234567890123456789012");
    expect(totp(k1, 59_000)).toBe("287082");
    expect(totp(k1, 1111111109_000)).toBe("081804");
    expect(totp(k1, 20000000000_000)).toBe("353130");
    expect(totp(k256, 59_000, "SHA256")).toBe("119246");
    expect(hotp(k1, 0)).toBe("755224"); // RFC 4226 Appendix D
  });

  it("accepts one step of drift, rejects older codes and malformed input", () => {
    const k = randomBytes(20);
    const t = 1_800_000_000_000;
    expect(verifyTotp(k, totp(k, t - 30_000), t)).not.toBeNull();
    expect(verifyTotp(k, totp(k, t + 30_000), t)).not.toBeNull();
    expect(verifyTotp(k, totp(k, t - 90_000), t)).toBeNull();
    for (const bad of ["", "12345", "1234567", "12a456", " 123456", "１２３４５６"]) expect(verifyTotp(k, bad, t)).toBeNull();
  });

  it("base32 round-trips and is strict", () => {
    const b = randomBytes(20);
    expect(base32Decode(base32Encode(b)).equals(b)).toBe(true);
    expect(() => base32Decode("ABC1")).toThrow();
  });
});

describe("MFA enrollment and sign-in", () => {
  it("enrollment needs the password, stores the seed encrypted, and signs out other sessions", async () => {
    const u = mkUser();
    const other = createSession(u.id);
    expect((await setup(req("/api/auth/mfa/setup", { password: "wrong-password" }, u), none)).status).toBe(401);
    const { secret, uri, codes } = await enroll(u);
    expect(uri).toMatch(/^otpauth:\/\/totp\/P2P%20AI%20Network:.+\?secret=[A-Z2-7]+&issuer=P2P\+AI\+Network&algorithm=SHA1&digits=6&period=30$/);
    expect(codes).toHaveLength(10);
    const row = get<{ secret_enc: string }>("SELECT secret_enc FROM user_mfa WHERE user_id=?", u.id)!;
    expect(row.secret_enc).not.toContain(base32Encode(secret));
    // ASVS V3.3.3: the other session is gone, the one that enrolled stays.
    expect(get("SELECT 1 x FROM sessions WHERE id_hash=?", sha256(other.token))).toBeUndefined();
    expect(get("SELECT 1 x FROM sessions WHERE id_hash=?", sha256(u.token))).toBeTruthy();
    const st = await (await status(req("/api/auth/mfa", undefined, u, "GET"), none)).json();
    expect(st).toMatchObject({ enabled: true, recoveryCodesLeft: 10 });
  });

  it("the password alone gives a challenge, not a session; the code completes sign-in once", async () => {
    const u = mkUser();
    const { secret, codes } = await enroll(u);
    allowNextCode(u.id);
    const r = await login(req("/api/auth/login", { email: u.email, password: u.password }), none);
    expect(r.status).toBe(200);
    expect(r.headers.getSetCookie()).toHaveLength(0);
    const { mfaRequired, challenge } = await r.json();
    expect(mfaRequired).toBe(true);
    const code = totp(secret);
    const ok = await verify(req("/api/auth/mfa/verify", { challenge, code }), none);
    expect(ok.status).toBe(200);
    expect(ok.headers.getSetCookie().some((c) => c.startsWith(`${SESSION_COOKIE}=`))).toBe(true);
    // The challenge is single use (even with another valid factor), and the same code cannot be replayed.
    expect((await verify(req("/api/auth/mfa/verify", { challenge, code: codes[0] }), none)).status).toBe(401);
    expect((await verify(req("/api/auth/mfa/verify", { challenge, code }), none)).status).toBe(401);
    const again = await (await login(req("/api/auth/login", { email: u.email, password: u.password }), none)).json();
    expect((await verify(req("/api/auth/mfa/verify", { challenge: again.challenge, code }), none)).status).toBe(401);
    expect(get("SELECT 1 x FROM audit_log WHERE actor=? AND action='mfa_code_replayed'", u.id)).toBeTruthy();
  });

  it("throttles wrong codes per user and expires challenges", async () => {
    const u = mkUser();
    const { secret } = await enroll(u);
    allowNextCode(u.id);
    const { challenge } = await (await login(req("/api/auth/login", { email: u.email, password: u.password }), none)).json();
    const statuses: number[] = [];
    for (let i = 0; i < 6; i++) statuses.push((await verify(req("/api/auth/mfa/verify", { challenge, code: "000000" }), none)).status);
    expect(statuses.slice(0, 5).every((s) => s === 401)).toBe(true);
    expect([401, 429]).toContain(statuses[5]);
    // Even the right code is refused now (challenge used up / user throttled).
    expect((await verify(req("/api/auth/mfa/verify", { challenge, code: totp(secret) }), none)).status).not.toBe(200);
    resetRateLimits();
    const c2 = (await (await login(req("/api/auth/login", { email: u.email, password: u.password }), none)).json()).challenge;
    run("UPDATE mfa_challenges SET expires_at=0 WHERE user_id=?", u.id);
    expect((await verify(req("/api/auth/mfa/verify", { challenge: c2, code: totp(secret) }), none)).status).toBe(401);
    for (const bad of ["", "x".repeat(43), "../../etc/passwd"]) expect((await verify(req("/api/auth/mfa/verify", { challenge: bad, code: "123456" }), none)).status).toBeGreaterThanOrEqual(400);
  });

  it("recovery codes sign in exactly once each", async () => {
    const u = mkUser();
    const { codes } = await enroll(u);
    const ch = async () => (await (await login(req("/api/auth/login", { email: u.email, password: u.password }), none)).json()).challenge;
    expect((await verify(req("/api/auth/mfa/verify", { challenge: await ch(), code: codes[0].toLowerCase() }), none)).status).toBe(200);
    expect((await verify(req("/api/auth/mfa/verify", { challenge: await ch(), code: codes[0] }), none)).status).toBe(401);
    expect(get<{ c: number }>("SELECT COUNT(*) c FROM mfa_recovery_codes WHERE user_id=? AND used_at IS NULL", u.id)!.c).toBe(9);
  });

  it("an unreadable seed (data key changed) fails closed; recovery codes still work", async () => {
    const u = mkUser();
    const { secret, codes } = await enroll(u);
    allowNextCode(u.id);
    process.env.WEB_DATA_KEY = randomBytes(32).toString("base64");
    const ch = async () => (await (await login(req("/api/auth/login", { email: u.email, password: u.password }), none)).json()).challenge;
    expect((await verify(req("/api/auth/mfa/verify", { challenge: await ch(), code: totp(secret) }), none)).status).toBe(401);
    expect((await verify(req("/api/auth/mfa/verify", { challenge: await ch(), code: codes[1] }), none)).status).toBe(200);
  });

  it("turning MFA off needs password and code, and is not possible with an API key", async () => {
    const u = mkUser();
    const { secret } = await enroll(u);
    allowNextCode(u.id);
    const key = createApiKey(u.id, "k").key;
    const viaKey = new Request(`http://${HOST}/api/auth/mfa/disable`, { method: "POST", headers: { host: HOST, "content-type": "application/json", authorization: `Bearer ${key}` }, body: JSON.stringify({ password: u.password, code: totp(secret) }) });
    expect((await disable(viaKey, none)).status).toBe(403);
    expect((await disable(req("/api/auth/mfa/disable", { password: u.password, code: "000000" }, u), none)).status).toBe(401);
    allowNextCode(u.id);
    resetRateLimits();
    // A valid code without the right password is not enough (re-authentication, ASVS V2.5).
    expect((await disable(req("/api/auth/mfa/disable", { password: "not-the-password", code: totp(secret) }, u), none)).status).toBe(401);
    expect(get("SELECT 1 x FROM user_mfa WHERE user_id=?", u.id)).toBeTruthy();
    allowNextCode(u.id);
    resetRateLimits();
    expect((await disable(req("/api/auth/mfa/disable", { password: u.password, code: totp(secret) }, u), none)).status).toBe(200);
    expect(get("SELECT 1 x FROM user_mfa WHERE user_id=?", u.id)).toBeUndefined();
    // Password-only sign-in works again.
    const r = await login(req("/api/auth/login", { email: u.email, password: u.password }), none);
    expect(r.headers.getSetCookie().some((c) => c.startsWith(`${SESSION_COOKIE}=`))).toBe(true);
  });

  it("setup is refused without a data key", async () => {
    delete process.env.WEB_DATA_KEY;
    const u = mkUser();
    expect((await setup(req("/api/auth/mfa/setup", { password: u.password }, u), none)).status).toBe(503);
  });
});

describe("admin MFA policy and reset", () => {
  it("MFA_REQUIRE_ADMIN blocks admin APIs until the admin enrolls", async () => {
    const a = mkUser("admin");
    config.mfaRequireAdmin = true;
    const r = await listUsers(req("/api/users", undefined, a, "GET"), none);
    expect(r.status).toBe(403);
    expect((await r.json()).error.code).toBe("mfa_required");
    await enroll(a);
    // enable signed out other sessions but kept this one
    expect((await listUsers(req("/api/users", undefined, a, "GET"), none)).status).toBe(200);
  });

  it("an admin can reset another user's MFA (signs them out) but not their own", async () => {
    const a = mkUser("admin");
    const u = mkUser();
    await enroll(u);
    const users = await (await listUsers(req("/api/users", undefined, a, "GET"), none)).json() as { users: { id: string; mfa: boolean }[] };
    expect(users.users.find((x) => x.id === u.id)!.mfa).toBe(true);
    const own = await patchUser(req(`/api/users/${a.id}`, { resetMfa: true }, a, "PATCH"), { params: Promise.resolve({ id: a.id }) });
    expect(own.status).toBe(400);
    const r = await patchUser(req(`/api/users/${u.id}`, { resetMfa: true }, a, "PATCH"), { params: Promise.resolve({ id: u.id }) });
    expect(r.status).toBe(200);
    expect(get("SELECT 1 x FROM user_mfa WHERE user_id=?", u.id)).toBeUndefined();
    expect(get("SELECT 1 x FROM sessions WHERE user_id=?", u.id)).toBeUndefined();
    expect(get("SELECT 1 x FROM audit_log WHERE actor=? AND action='mfa_reset_by_admin' AND detail=?", a.id, u.id)).toBeTruthy();
  });
});
