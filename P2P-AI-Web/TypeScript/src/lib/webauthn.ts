// webauthn.ts - verifies passkeys (WebAuthn Level 3 "public-key" credentials) for the web app's own second factor:
// registration (navigator.credentials.create) and sign-in (navigator.credentials.get). passkeys.ts holds the stored
// credentials and the ceremonies; this file only checks what the browser sent. It is a TypeScript port of the account
// service's verifier (P2P-AI-Gateways/Go/internal/accounts/webauthn.go), with the same rules, so both services accept
// and refuse the same answers.
//
// Inputs: clientDataJSON, authenticatorData, attestationObject and signatures from the browser (untrusted, public
// internet), plus the challenge this server issued and the configured relying party (origin + RP ID).
// Outputs: a verified credential (id, SPKI public key, algorithm, sign count) or a thrown PasskeyError.
// Trust boundary: browser and authenticator (untrusted) -> this server.
// SECURITY:
//   * Phishing resistance: the origin in clientDataJSON must equal WEB_WEBAUTHN_ORIGIN and the authenticator's RP ID
//     hash must be SHA-256 of its host, so a look-alike site or a real-time phishing proxy cannot use an assertion
//     made for it (WebAuthn §7.1 steps 9-15, §7.2 steps 13-17; NIST SP 800-63B verifier-impersonation resistance,
//     the reason this closes the "TOTP is phishable" risk in docs/features/mfa.md). Framed use is refused (CWE-1021).
//   * Replay: each ceremony has its own 32-byte CSPRNG challenge, single use, short-lived, compared in constant time
//     (CWE-294, CWE-208).
//   * User presence AND user verification (PIN or biometric) are required (SP 800-63B 5.1.9).
//   * Algorithms: ES256 (P-256), EdDSA (Ed25519) and RS256 with RSA >= 3072 bits only (project crypto rules,
//     NIST SP 800-131A); anything else is refused (CWE-327). Signatures are checked by node:crypto (OpenSSL), never
//     by code of our own; EC points are imported through JWK, which OpenSSL checks lie on the curve.
//   * Cloned authenticators: a sign count that does not grow is refused (WebAuthn §6.1.1, CWE-294).
//   * Parsing: a minimal CBOR reader for what WebAuthn sends (definite lengths only, depth 8, at most 64 entries per
//     container, every length checked against the bytes left, sizes capped), so hostile input cannot exhaust memory or
//     crash the server (CWE-400, CWE-125, CWE-20).
//   * Attestation is not evaluated (the server asks for "none"), so no authenticator vendor is trusted or tracked.
// Dependencies: node:crypto only. A WebAuthn library was not added (CLAUDE.md section 2: the standard library does it
// safely, and the account service already uses the same approach).
import { createHash, createPublicKey, timingSafeEqual, verify as cryptoVerify, constants, type KeyObject } from "node:crypto";

/** COSE algorithm identifiers accepted (IANA COSE Algorithms registry). */
export const COSE_ES256 = -7;
export const COSE_EDDSA = -8;
export const COSE_RS256 = -257;
export const ALLOWED_ALGS = [COSE_ES256, COSE_EDDSA, COSE_RS256] as const;
const MIN_RSA_BITS = 3072;

// Authenticator data flags (WebAuthn §6.1).
const FLAG_UP = 0x01;
const FLAG_UV = 0x04;
const FLAG_BE = 0x08;
const FLAG_BS = 0x10;
const FLAG_AT = 0x40;
const FLAG_ED = 0x80;

/** One fixed error for every failed check; the reason is never shown to the caller (CWE-209). */
export class PasskeyError extends Error {
  constructor(readonly cloned = false) {
    super(cloned ? "passkey sign count did not increase" : "passkey check failed");
  }
}
const bad = () => new PasskeyError();

// ---- a minimal CBOR reader (RFC 8949), definite lengths only ----

const CBOR_MAX_DEPTH = 8;
const CBOR_MAX_ITEMS = 64;
export type Cbor = number | Uint8Array | string | Cbor[] | Map<number | string, Cbor> | boolean | null;

/** Decodes one CBOR item. @returns the item and the offset just after it. @throws PasskeyError on anything unusual. */
export function cborDecode(b: Uint8Array, off = 0): [Cbor, number] {
  return cborItem(b, off, 0);
}

function cborItem(b: Uint8Array, off: number, depth: number): [Cbor, number] {
  if (depth > CBOR_MAX_DEPTH || off >= b.length) throw bad();
  const major = b[off] >> 5;
  const info = b[off] & 0x1f;
  off++;
  let n: number;
  const need = (k: number) => { if (off + k > b.length) throw bad(); };
  if (info < 24) n = info;
  else if (info === 24) { need(1); n = b[off]; off += 1; }
  else if (info === 25) { need(2); n = (b[off] << 8) | b[off + 1]; off += 2; }
  else if (info === 26) { need(4); n = ((b[off] << 24) >>> 0) + (b[off + 1] << 16) + (b[off + 2] << 8) + b[off + 3]; off += 4; }
  else if (info === 27) {
    need(8);
    // SECURITY: values above 2^53 cannot be represented exactly and never occur in WebAuthn (CWE-190).
    const hi = ((b[off] << 24) >>> 0) + (b[off + 1] << 16) + (b[off + 2] << 8) + b[off + 3];
    const lo = ((b[off + 4] << 24) >>> 0) + (b[off + 5] << 16) + (b[off + 6] << 8) + b[off + 7];
    if (hi > 0x1fffff) throw bad();
    n = hi * 2 ** 32 + lo;
    off += 8;
  } else throw bad(); // SECURITY: indefinite lengths (31) and reserved values are refused (CWE-20)
  switch (major) {
    case 0: return [n, off];
    case 1: return [-1 - n, off];
    case 2:
    case 3: {
      // SECURITY: the length must fit in what is left (no huge allocation, CWE-400 / CWE-125).
      if (n > b.length - off) throw bad();
      const v = b.subarray(off, off + n);
      if (major === 3) {
        let s: string;
        try { s = new TextDecoder("utf-8", { fatal: true }).decode(v); } catch { throw bad(); }
        return [s, off + n];
      }
      return [Uint8Array.from(v), off + n];
    }
    case 4: {
      if (n > CBOR_MAX_ITEMS) throw bad();
      const out: Cbor[] = [];
      for (let i = 0; i < n; i++) { const [v, o] = cborItem(b, off, depth + 1); out.push(v); off = o; }
      return [out, off];
    }
    case 5: {
      if (n > CBOR_MAX_ITEMS) throw bad();
      const out = new Map<number | string, Cbor>();
      for (let i = 0; i < n; i++) {
        const [k, o1] = cborItem(b, off, depth + 1);
        if (typeof k !== "number" && typeof k !== "string") throw bad(); // only int and text keys occur in WebAuthn
        if (out.has(k)) throw bad(); // duplicate keys are invalid (RFC 8949 5.6)
        const [v, o2] = cborItem(b, o1, depth + 1);
        out.set(k, v);
        off = o2;
      }
      return [out, off];
    }
    case 7:
      if (info === 20) return [false, off];
      if (info === 21) return [true, off];
      if (info === 22) return [null, off];
      throw bad(); // floats and other simple values do not occur here
    default:
      throw bad(); // tags (6) are not used by WebAuthn
  }
}

// ---- base64url ----

/** Strict base64url (no padding) decode. @throws PasskeyError when the text is not canonical base64url or too long. */
export function b64uDecode(s: unknown, maxBytes = 16 << 10): Uint8Array {
  if (typeof s !== "string" || s.length > Math.ceil((maxBytes * 4) / 3) + 2 || !/^[A-Za-z0-9_-]*$/.test(s) || s.length % 4 === 1) throw bad();
  const out = Buffer.from(s, "base64url");
  // SECURITY: canonical form only, so one value has one spelling (credential ids are compared as text, CWE-20).
  if (out.toString("base64url") !== s) throw bad();
  return new Uint8Array(out);
}
export const b64uEncode = (b: Uint8Array) => Buffer.from(b).toString("base64url");

// ---- COSE keys ----

const b64 = (v: Cbor | undefined) => (v instanceof Uint8Array ? Buffer.from(v).toString("base64url") : "");

/**
 * Turns a COSE_Key map into a node:crypto public key.
 * @returns the key and its COSE algorithm. @throws PasskeyError for any other algorithm, curve or size.
 */
export function coseKey(m: Map<number | string, Cbor>): { key: KeyObject; alg: number } {
  const kty = m.get(1);
  const alg = m.get(3);
  const by = (k: number) => m.get(k);
  try {
    if (kty === 2 && alg === COSE_ES256) {
      const x = by(-2), y = by(-3);
      if (m.get(-1) !== 1 || !(x instanceof Uint8Array) || !(y instanceof Uint8Array) || x.length !== 32 || y.length !== 32) throw bad();
      // SECURITY: OpenSSL refuses a point that is not on P-256 when importing (invalid-curve attacks).
      return { key: createPublicKey({ key: { kty: "EC", crv: "P-256", x: b64(x), y: b64(y) }, format: "jwk" }), alg };
    }
    if (kty === 1 && alg === COSE_EDDSA) {
      const x = by(-2);
      if (m.get(-1) !== 6 || !(x instanceof Uint8Array) || x.length !== 32) throw bad();
      return { key: createPublicKey({ key: { kty: "OKP", crv: "Ed25519", x: b64(x) }, format: "jwk" }), alg };
    }
    if (kty === 3 && alg === COSE_RS256) {
      const n = by(-1), e = by(-2);
      if (!(n instanceof Uint8Array) || !(e instanceof Uint8Array) || n.length === 0 || e.length === 0 || e.length > 4 || n[0] === 0) throw bad();
      const key = createPublicKey({ key: { kty: "RSA", n: b64(n), e: b64(e) }, format: "jwk" });
      checkKey(key, alg);
      return { key, alg };
    }
  } catch (err) {
    if (err instanceof PasskeyError) throw err;
    throw bad(); // a key OpenSSL refuses (not on the curve, malformed) is a failed check
  }
  throw bad();
}

/** Checks that a stored or parsed key is a kind that alg allows (RSA >= 3072 bits, odd exponent >= 3, CWE-326). */
function checkKey(key: KeyObject, alg: number): void {
  const t = key.asymmetricKeyType;
  const d = key.asymmetricKeyDetails ?? {};
  if (alg === COSE_ES256 && t === "ec" && d.namedCurve === "prime256v1") return;
  if (alg === COSE_EDDSA && t === "ed25519") return;
  if (alg === COSE_RS256 && t === "rsa") {
    const e = Number(d.publicExponent ?? 0);
    if ((d.modulusLength ?? 0) >= MIN_RSA_BITS && e >= 3 && e % 2 === 1) return;
  }
  throw bad();
}

/** Reads a stored SPKI (base64) public key and checks it against its algorithm. */
export function parseStoredKey(spkiB64: string, alg: number): KeyObject {
  let key: KeyObject;
  try { key = createPublicKey({ key: Buffer.from(spkiB64, "base64"), format: "der", type: "spki" }); } catch { throw bad(); }
  checkKey(key, alg);
  return key;
}

/** Checks sig over msg with key for the COSE algorithm alg (node:crypto / OpenSSL). */
function verifySig(key: KeyObject, alg: number, msg: Uint8Array, sig: Uint8Array): boolean {
  try {
    if (alg === COSE_ES256) return cryptoVerify("sha256", msg, { key, dsaEncoding: "der" }, sig);
    if (alg === COSE_EDDSA) return cryptoVerify(null, msg, key, sig);
    if (alg === COSE_RS256) return cryptoVerify("sha256", msg, { key, padding: constants.RSA_PKCS1_PADDING }, sig);
  } catch {
    return false;
  }
  return false;
}

// ---- checks shared by both ceremonies ----

/** What a ceremony must match: the RP ID (host) and the exact origin of this web app. */
export type RelyingParty = { rpId: string; origin: string };

const sha = (b: Uint8Array | string) => createHash("sha256").update(b).digest();

function ctEqual(a: Uint8Array, b: Uint8Array): boolean {
  return a.length === b.length && a.length > 0 && timingSafeEqual(a, b);
}

/** Verifies clientDataJSON for one ceremony type and the expected challenge. */
function checkClientData(raw: Uint8Array, type: string, challenge: Uint8Array, rp: RelyingParty): void {
  if (raw.length === 0 || raw.length > 4096) throw bad();
  let cd: Record<string, unknown>;
  try { cd = JSON.parse(new TextDecoder("utf-8", { fatal: true }).decode(raw)) as Record<string, unknown>; } catch { throw bad(); }
  if (!cd || typeof cd !== "object" || Array.isArray(cd)) throw bad();
  // Unknown members are allowed: browsers add fields (WebAuthn §5.8.1.2 "other").
  const got = b64uDecode(cd.challenge, 64);
  if (cd.type !== type || !ctEqual(got, challenge)) throw bad();
  // SECURITY: the origin the browser saw must be this app (phishing resistance) and the page must not be framed by
  // another site (CWE-1021).
  if (cd.origin !== rp.origin || cd.crossOrigin === true || (cd.topOrigin !== undefined && cd.topOrigin !== rp.origin)) throw bad();
}

type AuthData = { flags: number; signCount: number; rest: Uint8Array };

function parseAuthData(b: Uint8Array, rp: RelyingParty): AuthData {
  if (b.length < 37 || b.length > 16 << 10) throw bad();
  if (!ctEqual(b.subarray(0, 32), sha(rp.rpId))) throw bad();
  const flags = b[32];
  const signCount = ((b[33] << 24) >>> 0) + (b[34] << 16) + (b[35] << 8) + b[36];
  // SECURITY: user present and user verified are both required (SP 800-63B multi-factor).
  if (!(flags & FLAG_UP) || !(flags & FLAG_UV)) throw bad();
  if (flags & FLAG_BS && !(flags & FLAG_BE)) throw bad(); // BS without BE is invalid (WebAuthn §6.1.3)
  return { flags, signCount, rest: b.subarray(37) };
}

// ---- registration ----

/** A verified registration. publicKey is SubjectPublicKeyInfo DER, base64 (what passkeys.ts stores). */
export type NewCredential = { id: string; publicKey: string; alg: number; signCount: number; synced: boolean };

/**
 * Checks a navigator.credentials.create() answer.
 * @param rawId credential id the browser reported (base64url)
 * @param clientDataJSON response.clientDataJSON (base64url)
 * @param attestationObject response.attestationObject (base64url)
 * @param challenge the challenge this server issued for this ceremony
 * @throws PasskeyError on any failed check
 */
export function verifyRegistration(rawId: string, clientDataJSON: string, attestationObject: string, challenge: Uint8Array, rp: RelyingParty): NewCredential {
  const id = b64uDecode(rawId, 1023);
  checkClientData(b64uDecode(clientDataJSON, 4096), "webauthn.create", challenge, rp);
  const att = b64uDecode(attestationObject);
  if (att.length === 0) throw bad();
  const [v, end] = cborDecode(att);
  if (end !== att.length || !(v instanceof Map)) throw bad();
  const ad = v.get("authData");
  if (!(ad instanceof Uint8Array) || typeof v.get("fmt") !== "string") throw bad();
  // The attestation statement is deliberately not evaluated: attestation "none", no vendor trusted (§7.1 step 21).
  const a = parseAuthData(ad, rp);
  if (!(a.flags & FLAG_AT)) throw bad();
  const r = a.rest;
  if (r.length < 18) throw bad();
  const idLen = (r[16] << 8) | r[17]; // after the 16-byte AAGUID
  // SECURITY: credential ids are 16..1023 bytes (WebAuthn §6.5.1); the length is checked before use.
  if (idLen < 16 || idLen > 1023 || r.length - 18 < idLen) throw bad();
  const credId = r.subarray(18, 18 + idLen);
  if (!ctEqual(credId, id)) throw bad();
  const [kv, after] = cborDecode(r, 18 + idLen);
  if (!(a.flags & FLAG_ED) && after !== r.length) throw bad(); // trailing bytes without the extension flag
  if (!(kv instanceof Map)) throw bad();
  const { key, alg } = coseKey(kv);
  const spki = key.export({ format: "der", type: "spki" });
  return { id: b64uEncode(credId), publicKey: spki.toString("base64"), alg, signCount: a.signCount, synced: !!(a.flags & FLAG_BE) };
}

// ---- sign-in ----

/**
 * Checks a navigator.credentials.get() answer against a stored credential.
 * @returns the authenticator's new sign count.
 * @throws PasskeyError (cloned = true when the sign count did not grow).
 */
export function verifyAssertion(clientDataJSON: string, authenticatorData: string, signature: string, challenge: Uint8Array, key: KeyObject, alg: number, storedCount: number, rp: RelyingParty): number {
  const cd = b64uDecode(clientDataJSON, 4096);
  checkClientData(cd, "webauthn.get", challenge, rp);
  const adBytes = b64uDecode(authenticatorData);
  const a = parseAuthData(adBytes, rp);
  const sig = b64uDecode(signature, 1024);
  if (sig.length === 0) throw bad();
  const msg = Buffer.concat([adBytes, sha(cd)]);
  if (!verifySig(key, alg, msg, sig)) throw bad();
  // SECURITY: a counter that does not grow means a cloned authenticator (WebAuthn §6.1.1). Synced passkeys report 0
  // every time; that is allowed only while the stored count is 0 too.
  if ((a.signCount !== 0 || storedCount !== 0) && a.signCount <= storedCount) throw new PasskeyError(true);
  return a.signCount;
}
