// Tests for passkeys as a second factor (src/lib/webauthn.ts verifier, src/lib/passkeys.ts ceremonies, the
// /api/auth/mfa/passkey* routes and /api/auth/mfa/verify). A small software authenticator built on node:crypto plays
// the browser + authenticator, so every check runs against real signatures.
// SECURITY focus: phishing resistance (wrong origin / RP ID refused), user verification required, replay (challenge
// single use, bound to its sign-in), cloned authenticators (sign count), only allowed algorithms, hostile CBOR, the
// password alone never signs in, removal needs password + a factor, API keys cannot add passkeys.
// Fixtures use random throwaway passwords only.
import { createHash, generateKeyPairSync, randomBytes, sign, type KeyObject } from "node:crypto";
import { beforeEach, describe, expect, it } from "vitest";
import { get, now, run, uid } from "@/lib/db";
import { hashPassword, sha256 } from "@/lib/crypto";
import { config, webauthnRelyingParty } from "@/lib/config";
import { SESSION_COOKIE, createApiKey, createSession } from "@/lib/auth";
import { resetRateLimits } from "@/lib/ratelimit";
import { mfaEnabled } from "@/lib/mfa";
import { PasskeyError, cborDecode, parseStoredKey, verifyAssertion, verifyRegistration } from "@/lib/webauthn";
import { POST as login } from "@/app/api/auth/login/route";
import { POST as verify } from "@/app/api/auth/mfa/verify/route";
import { POST as regOptions } from "@/app/api/auth/mfa/passkeys/options/route";
import { POST as regFinish } from "@/app/api/auth/mfa/passkeys/route";
import { DELETE as removeRoute } from "@/app/api/auth/mfa/passkeys/[id]/route";
import { POST as loginOptions } from "@/app/api/auth/mfa/passkey-options/route";
import { GET as status } from "@/app/api/auth/mfa/route";

const HOST = "app.test";
const ORIGIN = "https://app.test";
const RP = { origin: ORIGIN, rpId: "app.test" };
const none = { params: Promise.resolve({}) };
const b64u = (b: Uint8Array | Buffer) => Buffer.from(b).toString("base64url");

// ---- a tiny CBOR encoder for the test authenticator (definite lengths) ----
function head(major: number, n: number): Buffer {
  if (n < 24) return Buffer.from([(major << 5) | n]);
  if (n < 256) return Buffer.from([(major << 5) | 24, n]);
  if (n < 65536) return Buffer.from([(major << 5) | 25, n >> 8, n & 255]);
  const b = Buffer.alloc(5); b[0] = (major << 5) | 26; b.writeUInt32BE(n, 1); return b;
}
type Enc = number | string | Uint8Array | Map<number | string, Enc>;
function cbor(v: Enc): Buffer {
  if (typeof v === "number") return v >= 0 ? head(0, v) : head(1, -1 - v);
  if (typeof v === "string") { const s = Buffer.from(v, "utf8"); return Buffer.concat([head(3, s.length), s]); }
  if (v instanceof Uint8Array) return Buffer.concat([head(2, v.length), Buffer.from(v)]);
  const parts = [head(5, v.size)];
  for (const [k, x] of v) parts.push(cbor(k), cbor(x));
  return Buffer.concat(parts);
}

type Alg = "es256" | "ed25519" | "rs256" | "rs2048";
/** A software authenticator with one credential. */
class SoftKey {
  readonly credId = randomBytes(32);
  readonly priv: KeyObject;
  readonly pub: KeyObject;
  count = 0;
  constructor(readonly alg: Alg = "es256", readonly rpId = RP.rpId) {
    const kp = alg === "es256" ? generateKeyPairSync("ec", { namedCurve: "P-256" })
      : alg === "ed25519" ? generateKeyPairSync("ed25519")
      : generateKeyPairSync("rsa", { modulusLength: alg === "rs256" ? 3072 : 2048 });
    this.priv = kp.privateKey; this.pub = kp.publicKey;
  }
  coseKey(): Map<number | string, Enc> {
    const j = this.pub.export({ format: "jwk" }) as Record<string, string>;
    const d = (s: string) => Buffer.from(s, "base64url");
    if (this.alg === "es256") return new Map<number | string, Enc>([[1, 2], [3, -7], [-1, 1], [-2, d(j.x)], [-3, d(j.y)]]);
    if (this.alg === "ed25519") return new Map<number | string, Enc>([[1, 1], [3, -8], [-1, 6], [-2, d(j.x)]]);
    return new Map<number | string, Enc>([[1, 3], [3, -257], [-1, d(j.n)], [-2, d(j.e)]]);
  }
  authData(flags: number, extra = Buffer.alloc(0)): Buffer {
    const c = Buffer.alloc(4); c.writeUInt32BE(this.count, 0);
    return Buffer.concat([createHash("sha256").update(this.rpId).digest(), Buffer.from([flags]), c, extra]);
  }
  clientData(type: string, challenge: string, origin = ORIGIN, more: Record<string, unknown> = {}) {
    return Buffer.from(JSON.stringify({ type, challenge, origin, crossOrigin: false, ...more }));
  }
  /** Answer to navigator.credentials.create. */
  create(challenge: string, o: { origin?: string; flags?: number } = {}) {
    const idLen = Buffer.from([0, this.credId.length]);
    const att = Buffer.concat([Buffer.alloc(16), idLen, this.credId, cbor(this.coseKey())]);
    const ad = this.authData(o.flags ?? 0x45, att); // UP | UV | AT
    const attObj = cbor(new Map<number | string, Enc>([["fmt", "none"], ["attStmt", new Map()], ["authData", ad]]));
    return { id: b64u(this.credId), rawId: b64u(this.credId), type: "public-key", response: { clientDataJSON: b64u(this.clientData("webauthn.create", challenge, o.origin)), attestationObject: b64u(attObj) } };
  }
  /** Answer to navigator.credentials.get; bumps the counter unless `keepCount`. */
  get(challenge: string, o: { origin?: string; flags?: number; keepCount?: boolean; more?: Record<string, unknown> } = {}) {
    if (!o.keepCount) this.count++;
    const ad = this.authData(o.flags ?? 0x05); // UP | UV
    const cd = this.clientData("webauthn.get", challenge, o.origin, o.more);
    const msg = Buffer.concat([ad, createHash("sha256").update(cd).digest()]);
    const sig = this.alg === "ed25519" ? sign(null, msg, this.priv) : sign("sha256", msg, this.priv);
    return { id: b64u(this.credId), rawId: b64u(this.credId), type: "public-key", response: { clientDataJSON: b64u(cd), authenticatorData: b64u(ad), signature: b64u(sig) } };
  }
}

function mkUser() {
  const id = uid();
  const password = `T-${randomBytes(12).toString("hex")}`;
  const email = `${id.slice(0, 8)}@fixture.test`;
  run("INSERT INTO users(id,email,name,role,password_hash,created_at) VALUES(?,?,?,?,?,?)", id, email, "F", "user", hashPassword(password), now());
  return { id, email, password, ...createSession(id) };
}
const req = (path: string, body: unknown, u?: { token: string; csrf: string }, method = "POST") =>
  new Request(`http://${HOST}${path}`, {
    method,
    headers: { host: HOST, "content-type": "application/json", ...(u ? { cookie: `${SESSION_COOKIE}=${u.token}`, "x-csrf-token": u.csrf } : {}) },
    body: body === undefined ? undefined : JSON.stringify(body),
  });

/** Adds a passkey through the real routes. */
async function addPasskey(u: ReturnType<typeof mkUser>, key = new SoftKey(), name = "Laptop") {
  const o = await (await regOptions(req("/api/auth/mfa/passkeys/options", { password: u.password }, u), none)).json();
  const r = await regFinish(req("/api/auth/mfa/passkeys", { credential: key.create(o.challenge), name }, u), none);
  return { r, key, body: await r.json() };
}
/** Password step, then passkey options; returns the challenge and the passkey request options. */
async function startLogin(u: ReturnType<typeof mkUser>) {
  const l = await (await login(req("/api/auth/login", { email: u.email, password: u.password }), none)).json();
  const o = await (await loginOptions(req("/api/auth/mfa/passkey-options", { challenge: l.challenge }), none)).json();
  return { l, o };
}

beforeEach(() => {
  resetRateLimits();
  config.webauthn = RP;
  config.mfaRequireAdmin = false;
});

describe("WEB_WEBAUTHN_ORIGIN", () => {
  it("accepts an https origin or loopback http, refuses anything else", () => {
    expect(webauthnRelyingParty("")).toBeNull();
    expect(webauthnRelyingParty("https://ai.example.org")).toEqual({ origin: "https://ai.example.org", rpId: "ai.example.org" });
    expect(webauthnRelyingParty("https://ai.example.org:8443/")).toEqual({ origin: "https://ai.example.org:8443", rpId: "ai.example.org" });
    expect(webauthnRelyingParty("http://localhost:3000")).toEqual({ origin: "http://localhost:3000", rpId: "localhost" });
    for (const bad of ["http://ai.example.org", "https://ai.example.org/app", "https://u:p@ai.example.org", "https://ai.example.org?x=1", "ftp://x", "not a url", "http://127.0.0.1:3000", "https://10.0.0.1", "https://[::1]"]) {
      expect(() => webauthnRelyingParty(bad), bad).toThrow();
    }
  });
});

describe("webauthn.ts verifier", () => {
  const ch = randomBytes(32);
  it("registers and verifies ES256, Ed25519 and RS256-3072; refuses RSA-2048", () => {
    for (const alg of ["es256", "ed25519", "rs256"] as const) {
      const k = new SoftKey(alg);
      const a = k.create(b64u(ch));
      const c = verifyRegistration(a.rawId, a.response.clientDataJSON, a.response.attestationObject, ch, RP);
      expect(c.id).toBe(b64u(k.credId));
      const g = k.get(b64u(ch));
      expect(verifyAssertion(g.response.clientDataJSON, g.response.authenticatorData, g.response.signature, ch, parseStoredKey(c.publicKey, c.alg), c.alg, 0, RP)).toBe(1);
    }
    const weak = new SoftKey("rs2048").create(b64u(ch));
    expect(() => verifyRegistration(weak.rawId, weak.response.clientDataJSON, weak.response.attestationObject, ch, RP)).toThrow(PasskeyError);
  });

  it("refuses a phishing origin, another RP ID, a wrong challenge, a framed page and missing user verification", () => {
    const k = new SoftKey();
    const ok = k.create(b64u(ch));
    const c = verifyRegistration(ok.rawId, ok.response.clientDataJSON, ok.response.attestationObject, ch, RP);
    const key = parseStoredKey(c.publicKey, c.alg);
    const check = (g: ReturnType<SoftKey["get"]>, challenge = ch) => verifyAssertion(g.response.clientDataJSON, g.response.authenticatorData, g.response.signature, challenge, key, c.alg, 0, RP);
    expect(() => check(k.get(b64u(ch), { origin: "https://app.test.evil.example" }))).toThrow(PasskeyError);
    expect(() => check(k.get(b64u(ch), { more: { crossOrigin: true } }))).toThrow(PasskeyError);
    expect(() => check(k.get(b64u(ch), { more: { topOrigin: "https://evil.example" } }))).toThrow(PasskeyError);
    expect(() => check(k.get(b64u(ch), { flags: 0x01 }))).toThrow(PasskeyError); // UP only, no UV
    expect(() => check(k.get(b64u(ch)), randomBytes(32))).toThrow(PasskeyError);
    const other = new SoftKey("es256", "evil.example"); // same key material cannot be reused for another RP ID
    const reg = other.create(b64u(ch));
    expect(() => verifyRegistration(reg.rawId, reg.response.clientDataJSON, reg.response.attestationObject, ch, RP)).toThrow(PasskeyError);
    // A forged signature (one bit flipped) fails.
    const g = k.get(b64u(ch));
    const sig = Buffer.from(g.response.signature, "base64url"); sig[sig.length - 1] ^= 1;
    expect(() => verifyAssertion(g.response.clientDataJSON, g.response.authenticatorData, b64u(sig), ch, key, c.alg, 0, RP)).toThrow(PasskeyError);
  });

  it("refuses a sign count that does not grow (cloned authenticator) but allows synced passkeys that stay at 0", () => {
    const k = new SoftKey();
    const a = k.create(b64u(ch));
    const c = verifyRegistration(a.rawId, a.response.clientDataJSON, a.response.attestationObject, ch, RP);
    const key = parseStoredKey(c.publicKey, c.alg);
    const g = k.get(b64u(ch)); // count 1
    expect(() => verifyAssertion(g.response.clientDataJSON, g.response.authenticatorData, g.response.signature, ch, key, c.alg, 5, RP)).toThrow(expect.objectContaining({ cloned: true }));
    k.count = 0;
    const z = k.get(b64u(ch), { keepCount: true });
    expect(verifyAssertion(z.response.clientDataJSON, z.response.authenticatorData, z.response.signature, ch, key, c.alg, 0, RP)).toBe(0);
  });

  it("the CBOR reader refuses indefinite lengths, oversized lengths, deep nesting and duplicate keys", () => {
    for (const bad of [
      Buffer.from([0x5f]), // indefinite byte string
      Buffer.from([0x5a, 0xff, 0xff, 0xff, 0xff]), // 4 GiB byte string claimed, nothing there
      Buffer.from([0x98, 0x41]), // array of 65 items (over the cap)
      Buffer.from([0xa2, 0x01, 0x01, 0x01, 0x02]), // duplicate key 1
      Buffer.from([0xf9, 0x00, 0x00]), // half float
      Buffer.alloc(12, 0x81), // nested arrays deeper than 8
      Buffer.from([0xc0, 0x00]), // tag
    ]) expect(() => cborDecode(bad), bad.toString("hex")).toThrow(PasskeyError);
    expect(cborDecode(Buffer.from([0xa1, 0x20, 0x41, 0x07]))[0]).toEqual(new Map([[-1, new Uint8Array([7])]]));
  });
});

describe("passkey routes", () => {
  it("adding the first passkey turns MFA on, gives recovery codes once and signs out other sessions", async () => {
    const u = mkUser();
    const other = createSession(u.id);
    expect((await regOptions(req("/api/auth/mfa/passkeys/options", { password: "wrong-password" }, u), none)).status).toBe(401);
    const { r, body } = await addPasskey(u);
    expect(r.status).toBe(201);
    expect(body.recoveryCodes).toHaveLength(10);
    expect(mfaEnabled(u.id)).toBe(true);
    expect(get("SELECT 1 x FROM sessions WHERE id_hash=?", sha256(other.token))).toBeUndefined();
    const st = await (await status(req("/api/auth/mfa", undefined, u, "GET"), none)).json();
    expect(st).toMatchObject({ enabled: true, totp: false, passkeysAvailable: true, recoveryCodesLeft: 10 });
    expect(st.passkeys).toHaveLength(1);
    expect(JSON.stringify(st)).not.toMatch(/public_key|cred_id/);
    // A second passkey adds no new codes; the same authenticator twice is refused.
    const second = await addPasskey(u);
    expect(second.r.status).toBe(201);
    expect(second.body.recoveryCodes).toHaveLength(0);
    const o = await (await regOptions(req("/api/auth/mfa/passkeys/options", { password: u.password }, u), none)).json();
    expect(o.excludeCredentials).toHaveLength(2);
    expect((await regFinish(req("/api/auth/mfa/passkeys", { credential: second.key.create(o.challenge) }, u), none)).status).toBe(409);
  });

  it("the registration challenge is single use and an API key cannot add a passkey", async () => {
    const u = mkUser();
    const o = await (await regOptions(req("/api/auth/mfa/passkeys/options", { password: u.password }, u), none)).json();
    const k = new SoftKey();
    expect((await regFinish(req("/api/auth/mfa/passkeys", { credential: k.create(o.challenge) }, u), none)).status).toBe(201);
    expect((await regFinish(req("/api/auth/mfa/passkeys", { credential: new SoftKey().create(o.challenge) }, u), none)).status).toBe(400);
    const key = createApiKey(u.id, "k").key;
    const viaKey = new Request(`http://${HOST}/api/auth/mfa/passkeys/options`, { method: "POST", headers: { host: HOST, authorization: `Bearer ${key}`, "content-type": "application/json" }, body: JSON.stringify({ password: u.password }) });
    expect((await regOptions(viaKey, none)).status).toBe(403);
  });

  it("the password alone gives a challenge; a passkey completes sign-in once; replays and phishing fail", async () => {
    const u = mkUser();
    const { key } = await addPasskey(u);
    const { l, o } = await startLogin(u);
    expect(l).toMatchObject({ mfaRequired: true, methods: ["passkey", "recovery"] });
    expect(o.allowCredentials).toEqual([{ type: "public-key", id: b64u(key.credId) }]);
    const answer = key.get(o.challenge);
    const ok = await verify(req("/api/auth/mfa/verify", { challenge: l.challenge, passkey: answer }), none);
    expect(ok.status).toBe(200);
    expect(ok.headers.getSetCookie().some((c) => c.startsWith(`${SESSION_COOKIE}=`))).toBe(true);
    // Replaying the same answer on a new sign-in fails (new challenge, and the counter did not grow).
    const second = await startLogin(u);
    expect((await verify(req("/api/auth/mfa/verify", { challenge: second.l.challenge, passkey: answer }), none)).status).toBe(401);
    // A phishing page's answer (other origin) fails.
    const third = await startLogin(u);
    const phish = key.get(third.o.challenge, { origin: "https://app-test.example" });
    expect((await verify(req("/api/auth/mfa/verify", { challenge: third.l.challenge, passkey: phish }), none)).status).toBe(401);
    expect(get("SELECT 1 x FROM audit_log WHERE actor=? AND action='passkey_login_failed'", u.id)).toBeTruthy();
  });

  it("a passkey challenge only completes the sign-in it was made for, and another user's passkey fails", async () => {
    const a = mkUser();
    const b = mkUser();
    const { key: ka } = await addPasskey(a);
    await addPasskey(b);
    const s1 = await startLogin(a);
    const l2 = await (await login(req("/api/auth/login", { email: a.email, password: a.password }), none)).json();
    // s1's passkey options were replaced by the newer sign-in? No: options are made per challenge; l2 has none yet.
    expect((await verify(req("/api/auth/mfa/verify", { challenge: l2.challenge, passkey: ka.get(s1.o.challenge) }), none)).status).toBe(401);
    // B's sign-in cannot be completed with A's passkey.
    const sb = await startLogin(b);
    expect((await verify(req("/api/auth/mfa/verify", { challenge: sb.l.challenge, passkey: ka.get(sb.o.challenge) }), none)).status).toBe(401);
  });

  it("a cloned authenticator (sign count not growing) is refused and audited", async () => {
    const u = mkUser();
    const { key } = await addPasskey(u);
    const s1 = await startLogin(u);
    expect((await verify(req("/api/auth/mfa/verify", { challenge: s1.l.challenge, passkey: key.get(s1.o.challenge) }), none)).status).toBe(200);
    key.count = 0; // the clone starts from an old counter
    const s2 = await startLogin(u);
    expect((await verify(req("/api/auth/mfa/verify", { challenge: s2.l.challenge, passkey: key.get(s2.o.challenge) }), none)).status).toBe(401);
    expect(get("SELECT 1 x FROM audit_log WHERE actor=? AND action='passkey_clone_suspected'", u.id)).toBeTruthy();
  });

  it("removal needs the password and a code; removing the last factor turns MFA off and drops recovery codes", async () => {
    const u = mkUser();
    const { body } = await addPasskey(u);
    const id = (await (await status(req("/api/auth/mfa", undefined, u, "GET"), none)).json()).passkeys[0].id as string;
    const del = (b: unknown, path = `/api/auth/mfa/passkeys/${id}`) => removeRoute(req(path, b, u, "DELETE"), { params: Promise.resolve({ id: path.split("/").pop()! }) });
    expect((await del({ password: u.password })).status).toBe(401); // no second factor
    expect((await del({ password: "wrong-password", code: body.recoveryCodes[0] })).status).toBe(401);
    expect((await del({ password: u.password, code: body.recoveryCodes[0] }, `/api/auth/mfa/passkeys/${uid()}`)).status).toBe(404);
    expect((await del({ password: u.password, code: body.recoveryCodes[0] })).status).toBe(200);
    expect(mfaEnabled(u.id)).toBe(false);
    expect(get("SELECT 1 x FROM mfa_recovery_codes WHERE user_id=?", u.id)).toBeUndefined();
    // Password-only sign-in works again.
    const l = await login(req("/api/auth/login", { email: u.email, password: u.password }), none);
    expect(l.headers.getSetCookie().some((c) => c.startsWith(`${SESSION_COOKIE}=`))).toBe(true);
  });

  it("is off (503) without WEB_WEBAUTHN_ORIGIN and the verify route refuses mixed or malformed bodies", async () => {
    const u = mkUser();
    config.webauthn = null;
    expect((await regOptions(req("/api/auth/mfa/passkeys/options", { password: u.password }, u), none)).status).toBe(503);
    config.webauthn = RP;
    const { key } = await addPasskey(u);
    const { l, o } = await startLogin(u);
    const a = key.get(o.challenge);
    expect((await verify(req("/api/auth/mfa/verify", { challenge: l.challenge, code: "123456", passkey: a }), none)).status).toBe(400);
    expect((await verify(req("/api/auth/mfa/verify", { challenge: l.challenge, passkey: { ...a, response: { ...a.response, signature: "not base64!" } } }), none)).status).toBe(400);
  });
});
