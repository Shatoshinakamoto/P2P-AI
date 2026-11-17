// Tests for per-user gateway credentials (src/lib/gateway-credentials.ts) and encryption at rest
// (src/lib/secretbox.ts), against a small in-process fake of the gateway's admin and chat API.
// SECURITY focus: each user gets a distinct key; keys are never stored in plaintext; a disabled user's key is
// revoked; a rejected key is replaced once; required mode fails closed; tampering and row swaps fail.
// Fixtures use random throwaway keys only; nothing here is a real credential.
import { createServer, type Server } from "node:http";
import { randomBytes } from "node:crypto";
import type { AddressInfo } from "node:net";
import { afterAll, beforeAll, beforeEach, describe, expect, it } from "vitest";
import { all, get, now, run, uid } from "@/lib/db";
import { hashPassword } from "@/lib/crypto";
import { config } from "@/lib/config";
import { open, parseDataKey, seal } from "@/lib/secretbox";
import { gatewayKeyInfo, perUserKeysEnabled, processRevocations, resetGatewayCredentialState, revokeUserGatewayKey, userGatewayKey } from "@/lib/gateway-credentials";
import { startRun } from "@/lib/completion";
import { resetQuotaState } from "@/lib/usage";
import { resetRateLimits } from "@/lib/ratelimit";
import { PATCH as patchUser } from "@/app/api/users/[id]/route";
import { createSession } from "@/lib/auth";

// ---- fake gateway: issues keys, deletes keys, and answers chat only for keys it knows
type FakeKey = { id: string; name: string; role: string; cap: number | null; secret: string };
const fake = { keys: new Map<string, FakeKey>(), chats: [] as string[], failIssue: false, failDelete: false, adminCalls: 0, lastAdminAuth: "" };
const ADMIN = `adm-${randomBytes(16).toString("hex")}`;
// A key_issuer key: the fake accepts it only on POST /v1/admin/keys and DELETE /v1/admin/keys/{id}, like the Go gateway.
const ISSUER = `iss-${randomBytes(16).toString("hex")}`;
let server: Server;

function body(req: import("node:http").IncomingMessage): Promise<string> {
  return new Promise((res) => { let b = ""; req.on("data", (c) => (b += c)); req.on("end", () => res(b)); });
}

beforeAll(async () => {
  server = createServer(async (req, res) => {
    const auth = (req.headers.authorization ?? "").replace(/^Bearer /, "");
    const send = (s: number, j: unknown) => { res.writeHead(s, { "content-type": "application/json" }); res.end(JSON.stringify(j)); };
    if (req.url?.startsWith("/v1/admin/")) {
      fake.adminCalls++;
      const keyRoute = (req.method === "POST" && req.url === "/v1/admin/keys") || (req.method === "DELETE" && /^\/v1\/admin\/keys\/[\w-]+$/.test(req.url));
      if (auth === ISSUER && !keyRoute) return send(403, { error: { message: "key_issuer" } });
      if (auth !== ADMIN && auth !== ISSUER) return send(401, { error: { message: "no" } });
      fake.lastAdminAuth = auth;
      if (req.method === "POST" && req.url === "/v1/admin/keys") {
        if (fake.failIssue) return send(500, { error: { message: "internal detail that must not leak" } });
        const b = JSON.parse(await body(req)) as { name: string; role: string; monthly_token_cap?: number };
        const k: FakeKey = { id: `k${randomBytes(5).toString("hex")}`, name: b.name, role: b.role, cap: b.monthly_token_cap ?? null, secret: `p2p-${randomBytes(24).toString("base64url")}` };
        fake.keys.set(k.id, k);
        return send(201, { id: k.id, name: k.name, role: k.role, monthly_cap: k.cap, key: k.secret });
      }
      const m = req.url.match(/^\/v1\/admin\/keys\/([\w-]+)$/);
      if (req.method === "DELETE" && m) {
        if (fake.failDelete) return send(503, {});
        return fake.keys.delete(m[1]) ? send(200, { deleted: true }) : send(404, {});
      }
      return send(404, {});
    }
    const known = [...fake.keys.values()].find((k) => k.secret === auth);
    if (req.method === "POST" && req.url === "/v1/chat/completions") {
      await body(req);
      if (!known) return send(401, { error: { message: "invalid or missing API key" } });
      fake.chats.push(known.id);
      res.writeHead(200, { "content-type": "text/event-stream", "x-p2p-job-id": "j1" });
      res.end(`data: ${JSON.stringify({ choices: [{ delta: { content: "hi" } }] })}\n\ndata: ${JSON.stringify({ usage: { prompt_tokens: 1, completion_tokens: 1, total_tokens: 2 } })}\n\ndata: [DONE]\n\n`);
      return;
    }
    if (req.method === "GET" && req.url === "/v1/jobs/j1") return known ? send(200, { tier: "edge", bytes_raw: 10, bytes_sent: 5 }) : send(404, {});
    return send(404, {});
  });
  await new Promise<void>((r) => server.listen(0, "127.0.0.1", r));
  config.gatewayUrl = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
});

afterAll(async () => {
  config.gatewayUrl = "";
  config.gatewayAdminKey = "";
  config.gatewayKeyIssuerKey = "";
  config.gatewayKey = "";
  config.gatewayPerUserKeys = "auto";
  delete process.env.WEB_DATA_KEY;
  await new Promise<void>((r) => server.close(() => r()));
});

beforeEach(() => {
  resetRateLimits();
  resetQuotaState();
  resetGatewayCredentialState();
  fake.failIssue = false;
  fake.failDelete = false;
  config.gatewayAdminKey = ADMIN;
  config.gatewayKeyIssuerKey = "";
  config.gatewayKey = "";
  config.gatewayPerUserKeys = "auto";
  process.env.WEB_DATA_KEY = randomBytes(32).toString("base64");
});

function mkUser(role: "user" | "admin" = "user", cap: number | null = null) {
  const id = uid();
  run("INSERT INTO users(id,email,name,role,password_hash,created_at,monthly_token_cap) VALUES(?,?,?,?,?,?,?)", id, `${id.slice(0, 8)}@fixture.test`, "F", role, hashPassword(`T-${randomBytes(8).toString("hex")}`), now(), cap);
  return { id, ctx: { id, email: `${id.slice(0, 8)}@fixture.test`, name: "F", role, csrf: "", via: "session" as const } };
}

async function chat(ctx: ReturnType<typeof mkUser>["ctx"]) {
  const evs = [];
  for await (const ev of startRun(ctx, { model: "m", messages: [{ role: "user", content: "hi" }] }, { source: "web" })) evs.push(ev);
  return evs;
}

describe("secretbox (AES-256-GCM at rest)", () => {
  it("round-trips, uses a fresh IV, and binds the ciphertext to its label", () => {
    const a = seal("secret-value", "gateway-key:u1");
    const b = seal("secret-value", "gateway-key:u1");
    expect(a).not.toBe(b);
    expect(a).not.toContain("secret-value");
    expect(open(a, "gateway-key:u1")).toBe("secret-value");
    expect(open(a, "gateway-key:u2")).toBeNull(); // row swap fails
  });

  it("rejects tampering, a different key, and bad or placeholder keys", () => {
    const a = seal("secret-value", "x");
    const parts = a.split(".");
    const flipped = Buffer.from(parts[3], "base64url"); flipped[0] ^= 1;
    expect(open([...parts.slice(0, 3), flipped.toString("base64url"), parts[4]].join("."), "x")).toBeNull();
    process.env.WEB_DATA_KEY = randomBytes(32).toString("base64");
    expect(open(a, "x")).toBeNull();
    for (const bad of ["", "short", Buffer.alloc(32).toString("base64"), randomBytes(16).toString("base64"), randomBytes(33).toString("base64")]) {
      expect(() => parseDataKey(bad)).toThrow();
    }
    expect(parseDataKey(randomBytes(32).toString("base64url")).length).toBe(32);
  });
});

describe("per-user gateway keys", () => {
  it("with GATEWAY_KEY_ISSUER_KEY, issues and revokes with the issuer key and needs no admin key", async () => {
    // SECURITY: least privilege (NIST AC-6): the web server can run per-user keys without the gateway admin key.
    config.gatewayAdminKey = "";
    config.gatewayKeyIssuerKey = ISSUER;
    expect(perUserKeysEnabled()).toBe(true);
    const u = mkUser("user", 1234);
    const evs = await chat(u.ctx);
    expect(evs.some((e) => e.type === "done")).toBe(true);
    expect(fake.lastAdminAuth).toBe(ISSUER);
    const row = get<{ key_id: string }>("SELECT key_id FROM gateway_credentials WHERE user_id=?", u.id)!;
    expect(fake.keys.get(row.key_id)?.role).toBe("user");
    // Revocation goes through the issuer key too.
    await revokeUserGatewayKey(u.id, null);
    expect(fake.keys.has(row.key_id)).toBe(false);
    expect(fake.lastAdminAuth).toBe(ISSUER);
    // With both set, the narrower issuer key is used.
    config.gatewayAdminKey = ADMIN;
    await chat(mkUser("user").ctx);
    expect(fake.lastAdminAuth).toBe(ISSUER);
  });

  it("auto mode is on only with an admin key and a data key; unknown values mean required", () => {
    expect(perUserKeysEnabled()).toBe(true);
    delete process.env.WEB_DATA_KEY;
    expect(perUserKeysEnabled()).toBe(false);
    config.gatewayPerUserKeys = "true";
    expect(() => perUserKeysEnabled()).toThrow(/not configured/);
  });

  it("gives each user a distinct role-user key with their cap, stored encrypted, and uses it for chat", async () => {
    const a = mkUser("user", 5000);
    const b = mkUser("user", 7000);
    await chat(a.ctx);
    await chat(b.ctx);
    const ka = gatewayKeyInfo(a.id)!;
    const kb = gatewayKeyInfo(b.id)!;
    expect(ka.keyId).not.toBe(kb.keyId);
    expect(fake.keys.get(ka.keyId)).toMatchObject({ role: "user", cap: 5000, name: `web-user-${a.id}` });
    expect(fake.keys.get(kb.keyId)).toMatchObject({ role: "user", cap: 7000 });
    expect(fake.chats.slice(-2)).toEqual([ka.keyId, kb.keyId]);
    // SECURITY: the database never holds the plaintext key.
    const stored = get<{ secret_enc: string }>("SELECT secret_enc FROM gateway_credentials WHERE user_id=?", a.id)!.secret_enc;
    expect(stored).not.toContain(fake.keys.get(ka.keyId)!.secret);
    expect(stored).toMatch(/^v1\./);
    // A second chat reuses the key.
    await chat(a.ctx);
    expect(gatewayKeyInfo(a.id)!.keyId).toBe(ka.keyId);
  });

  it("issues one key for a burst of first requests", async () => {
    const u = mkUser();
    const before = fake.keys.size;
    const keys = await Promise.all([userGatewayKey(u.id), userGatewayKey(u.id), userGatewayKey(u.id)]);
    expect(new Set(keys).size).toBe(1);
    expect(fake.keys.size).toBe(before + 1);
  });

  it("rotates the key when the user's cap changes and deletes the old one on the gateway", async () => {
    const u = mkUser("user", 1000);
    await chat(u.ctx);
    const old = gatewayKeyInfo(u.id)!.keyId;
    run("UPDATE users SET monthly_token_cap=2000 WHERE id=?", u.id);
    await chat(u.ctx);
    const next = gatewayKeyInfo(u.id)!.keyId;
    expect(next).not.toBe(old);
    expect(fake.keys.get(next)!.cap).toBe(2000);
    await processRevocations(true);
    expect(fake.keys.has(old)).toBe(false);
    expect(all("SELECT 1 FROM gateway_key_revocations WHERE key_id=?", old)).toHaveLength(0);
  });

  it("admins get a role-user key with the gateway default cap, never an admin key", async () => {
    const a = mkUser("admin");
    await chat(a.ctx);
    expect(fake.keys.get(gatewayKeyInfo(a.id)!.keyId)).toMatchObject({ role: "user", cap: null });
  });

  it("replaces a key the gateway no longer accepts, once", async () => {
    const u = mkUser();
    await chat(u.ctx);
    const old = gatewayKeyInfo(u.id)!.keyId;
    fake.keys.delete(old); // operator deleted it on the gateway
    const evs = await chat(u.ctx);
    expect(evs.some((e) => e.type === "done")).toBe(true);
    expect(gatewayKeyInfo(u.id)!.keyId).not.toBe(old);
  });

  it("re-issues when the data key changed (old ciphertext unreadable)", async () => {
    const u = mkUser();
    await chat(u.ctx);
    const old = gatewayKeyInfo(u.id)!.keyId;
    process.env.WEB_DATA_KEY = randomBytes(32).toString("base64");
    await chat(u.ctx);
    expect(gatewayKeyInfo(u.id)!.keyId).not.toBe(old);
    await processRevocations(true);
    expect(fake.keys.has(old)).toBe(false);
  });

  it("fails closed when a key cannot be issued, without leaking the gateway's error and without the shared key", async () => {
    config.gatewayKey = `svc-${randomBytes(8).toString("hex")}`; // a shared key exists but must not be used
    fake.failIssue = true;
    const u = mkUser();
    const err = await chat(u.ctx).then(() => null, (e: unknown) => e as { status: number; code: string; message: string });
    expect(err).toMatchObject({ status: 502, code: "gateway_credential_failed" });
    expect(err!.message).not.toMatch(/internal detail/);
    expect(fake.chats.filter((id) => id === "kshared")).toHaveLength(0);
    expect(gatewayKeyInfo(u.id)).toBeNull();
  });

  it("required mode without a data key refuses chat", async () => {
    config.gatewayPerUserKeys = "true";
    delete process.env.WEB_DATA_KEY;
    const u = mkUser();
    await expect(chat(u.ctx)).rejects.toMatchObject({ status: 503 });
  });

  it("false mode uses the shared service key (legacy)", async () => {
    config.gatewayPerUserKeys = "false";
    const shared = await (async () => {
      const k = { id: "kshared", name: "svc", role: "user", cap: null, secret: `p2p-${randomBytes(24).toString("base64url")}` };
      fake.keys.set(k.id, k);
      return k;
    })();
    config.gatewayKey = shared.secret;
    const u = mkUser();
    await chat(u.ctx);
    expect(fake.chats.at(-1)).toBe("kshared");
    expect(gatewayKeyInfo(u.id)).toBeNull();
    fake.keys.delete("kshared");
  });

  it("disabling a user revokes their key at once and retries the gateway delete until it succeeds", async () => {
    const admin = mkUser("admin");
    const u = mkUser();
    await chat(u.ctx);
    const keyId = gatewayKeyInfo(u.id)!.keyId;
    fake.failDelete = true;
    const { token, csrf } = createSession(admin.id);
    const r = await patchUser(new Request(`http://app.test/api/users/${u.id}`, {
      method: "PATCH",
      headers: { host: "app.test", "content-type": "application/json", cookie: `p2p_session=${token}`, "x-csrf-token": csrf },
      body: JSON.stringify({ disabled: true }),
    }), { params: Promise.resolve({ id: u.id }) });
    expect(r.status).toBe(200);
    expect(gatewayKeyInfo(u.id)).toBeNull(); // the web app no longer has or uses it
    expect(fake.keys.has(keyId)).toBe(true); // gateway delete failed...
    expect(get("SELECT 1 x FROM gateway_key_revocations WHERE key_id=?", keyId)).toBeTruthy(); // ...so it is queued
    fake.failDelete = false;
    run("UPDATE gateway_key_revocations SET last_attempt_at=0 WHERE key_id=?", keyId);
    await processRevocations(true);
    expect(fake.keys.has(keyId)).toBe(false);
    const log = all<{ action: string }>("SELECT action FROM audit_log WHERE detail LIKE ?", `%${keyId}%`).map((x) => x.action);
    expect(log).toEqual(expect.arrayContaining(["gateway_key_issued", "gateway_key_revoked", "gateway_key_deleted"]));
    // SECURITY: no audit record contains a key secret.
    for (const row of all<{ detail: string }>("SELECT detail FROM audit_log")) expect(row.detail).not.toMatch(/p2p-[A-Za-z0-9_-]{20,}/);
  });
});
