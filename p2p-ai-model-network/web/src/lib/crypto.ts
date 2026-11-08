// Password hashing, token generation and digests (Node crypto only; no third-party crypto).
//
// Password hashing (evaluation: docs/features/password-hashing.md):
//   * argon2id (default when the runtime has crypto.argon2Sync, Node >= 24.7; the image runs Node 26):
//     m = 19456 KiB, t = 2, p = 1, 16-byte salt, 32-byte tag - the OWASP Password Storage Cheat Sheet minimum
//     and RFC 9106's memory-constrained profile direction.
//   * scrypt (fallback on older Node, and PASSWORD_HASH=scrypt): N = 2^15, r = 8, p = 3 - the OWASP-listed
//     equivalent of its N = 2^17, r = 8, p = 1 minimum at a quarter of the memory per hash.
//   * pbkdf2-sha256 (PASSWORD_HASH=pbkdf2, for FIPS 140-3 deployments): 600 000 iterations (OWASP), NIST
//     SP 800-132. Neither Argon2 nor scrypt is a FIPS-approved algorithm; PBKDF2 is.
//   Stored hashes name their scheme and parameters, so old hashes keep verifying and are upgraded on the next
//   successful login (needsRehash), including the original "scrypt$32768$..." format (r = 8, p = 1).
// SECURITY: memory-hard KDFs with per-user CSPRNG salts (ASVS V2.4.1-V2.4.5, NIST SP 800-63B §5.1.1.2, CWE-916,
// CWE-759); constant-time compares (CWE-208); malformed or out-of-range stored parameters are refused instead of
// being run (a tampered hash cannot make verification cost unbounded memory/CPU, CWE-400).
import { createHash, pbkdf2Sync, randomBytes, scryptSync, timingSafeEqual } from "node:crypto";
import * as nodeCrypto from "node:crypto";

type Argon2Fn = (alg: "argon2id", p: { message: string | Buffer; nonce: Buffer; parallelism: number; tagLength: number; memory: number; passes: number }) => Buffer;
// crypto.argon2Sync exists from Node 24.7; resolved at run time so the module still loads on Node 22.
const argon2Sync = (nodeCrypto as unknown as { argon2Sync?: Argon2Fn }).argon2Sync;

export type PasswordScheme = "argon2id" | "scrypt" | "pbkdf2";

const ARGON = { m: 19456, t: 2, p: 1, len: 32 };
const SCRYPT = { N: 2 ** 15, r: 8, p: 3, len: 64 };
const PBKDF2_ITER = 600_000;

/** The scheme new hashes use: PASSWORD_HASH if set and usable, else argon2id when available, else scrypt. */
export function passwordScheme(): PasswordScheme {
  const want = (process.env.PASSWORD_HASH || "").trim().toLowerCase();
  if (want === "pbkdf2" || want === "pbkdf2-sha256") return "pbkdf2";
  if (want === "scrypt") return "scrypt";
  return argon2Sync ? "argon2id" : "scrypt";
}

const b64 = (b: Buffer) => b.toString("base64");
const scryptMem = (N: number, r: number, p: number) => 128 * N * r * (p + 1) + 1024 * 1024;

/** Hashes a password with the configured scheme. @returns a self-describing string (scheme$params$salt$hash). */
export function hashPassword(password: string, scheme: PasswordScheme = passwordScheme()): string {
  const salt = randomBytes(16);
  if (scheme === "argon2id" && argon2Sync) {
    const dk = argon2Sync("argon2id", { message: password, nonce: salt, parallelism: ARGON.p, tagLength: ARGON.len, memory: ARGON.m, passes: ARGON.t });
    return `argon2id$v=19$m=${ARGON.m},t=${ARGON.t},p=${ARGON.p}$${b64(salt)}$${b64(dk)}`;
  }
  if (scheme === "pbkdf2") {
    return `pbkdf2-sha256$${PBKDF2_ITER}$${b64(salt)}$${b64(pbkdf2Sync(password, salt, PBKDF2_ITER, 32, "sha256"))}`;
  }
  const { N, r, p, len } = SCRYPT;
  const dk = scryptSync(password, salt, len, { N, r, p, maxmem: scryptMem(N, r, p) });
  return `scrypt$${N},${r},${p}$${b64(salt)}$${b64(dk)}`;
}

type Parsed = { scheme: PasswordScheme; salt: Buffer; hash: Buffer; derive: (pw: string, salt: Buffer, len: number) => Buffer; current: boolean };

const int = (s: string | undefined) => (s && /^\d{1,9}$/.test(s) ? Number(s) : NaN);

/**
 * Parses a stored hash and returns how to recompute it.
 * SECURITY: every parameter is bounded (allow-list), so a corrupted or attacker-written row cannot request a
 * huge memory or iteration cost (CWE-400) or a trivially weak one (CWE-916).
 */
function parse(stored: string): Parsed | null {
  const parts = stored.split("$");
  if (parts[0] === "argon2id" && parts.length === 5 && parts[1] === "v=19") {
    const m = /^m=(\d{1,7}),t=(\d{1,3}),p=(\d{1,2})$/.exec(parts[2]);
    if (!m || !argon2Sync) return null;
    const [mem, t, p] = [Number(m[1]), Number(m[2]), Number(m[3])];
    if (mem < 8 * 1024 || mem > 256 * 1024 || t < 1 || t > 10 || p < 1 || p > 8) return null;
    return {
      scheme: "argon2id", salt: Buffer.from(parts[3], "base64"), hash: Buffer.from(parts[4], "base64"),
      derive: (pw, salt, len) => argon2Sync("argon2id", { message: pw, nonce: salt, parallelism: p, tagLength: len, memory: mem, passes: t }),
      current: mem >= ARGON.m && t >= ARGON.t,
    };
  }
  if (parts[0] === "scrypt" && parts.length === 4) {
    // "N" (original format: r = 8, p = 1) or "N,r,p".
    const [n, r = "8", p = "1"] = parts[1].split(",");
    const [N, R, P] = [int(n), int(r), int(p)];
    // SECURITY: at most 128 MiB of scrypt memory (128 * N * r) for any stored row.
    if (!(N >= 2 ** 14 && N <= 2 ** 20 && (N & (N - 1)) === 0 && R >= 1 && R <= 32 && N * R <= 2 ** 20 && P >= 1 && P <= 16)) return null;
    return {
      scheme: "scrypt", salt: Buffer.from(parts[2], "base64"), hash: Buffer.from(parts[3], "base64"),
      derive: (pw, salt, len) => scryptSync(pw, salt, len, { N, r: R, p: P, maxmem: scryptMem(N, R, P) }),
      current: N * R * P >= SCRYPT.N * SCRYPT.r * SCRYPT.p,
    };
  }
  if (parts[0] === "pbkdf2-sha256" && parts.length === 4) {
    const iter = int(parts[1]);
    if (!(iter >= 100_000 && iter <= 10_000_000)) return null;
    return {
      scheme: "pbkdf2", salt: Buffer.from(parts[2], "base64"), hash: Buffer.from(parts[3], "base64"),
      derive: (pw, salt, len) => pbkdf2Sync(pw, salt, iter, len, "sha256"),
      current: iter >= PBKDF2_ITER,
    };
  }
  return null;
}

/** Verifies a password against any supported stored hash in constant time. Unknown or malformed hashes fail. */
export function verifyPassword(password: string, stored: string): boolean {
  const p = parse(stored);
  if (!p || p.salt.length < 16 || p.hash.length < 16 || p.hash.length > 128) return false;
  const dk = p.derive(password, p.salt, p.hash.length);
  return dk.length === p.hash.length && timingSafeEqual(dk, p.hash);
}

/**
 * True when a (verified) stored hash should be replaced: another scheme than the configured one, or weaker
 * parameters than today's. The login route rehashes right after a successful verification.
 */
export function needsRehash(stored: string): boolean {
  const p = parse(stored);
  return !p || p.scheme !== passwordScheme() || !p.current;
}

export const sha256 = (s: string) => createHash("sha256").update(s).digest("hex");
export const randomToken = (bytes = 32) => randomBytes(bytes).toString("base64url");

export function safeEqual(a: string, b: string): boolean {
  const ba = Buffer.from(a);
  const bb = Buffer.from(b);
  return ba.length === bb.length && timingSafeEqual(ba, bb);
}
