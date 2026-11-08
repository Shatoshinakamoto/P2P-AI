// Encryption at rest for secrets the web app has to keep in its SQLite database (per-user gateway keys,
// MFA TOTP seeds). These are secrets the app must be able to read back, so they cannot be hashed.
//
// Inputs: the data key (WEB_DATA_KEY: base64 of exactly 32 random bytes, or WEB_DATA_KEY_FILE: path to a
// file holding that text), plaintext strings, and an "associated data" label naming where the value lives.
// Output: "v1.<key fingerprint>.<iv>.<ciphertext>.<tag>" (base64url parts), safe to store in SQLite.
// Trust boundary: the database file and its backups are treated as readable by an attacker; the data key is
// not stored with them (environment or a mounted secret file, never the database or the image).
// SECURITY:
//   * AES-256-GCM from Node's OpenSSL (FIPS 140-3 approved algorithm; NIST SP 800-38D), 96-bit random IV per
//     encryption, 128-bit tag. No home-made crypto (NIST SC-13, SC-28; CWE-311, CWE-327).
//   * The associated data binds each ciphertext to its row (e.g. "gateway-key:<user id>"), so a ciphertext
//     copied to another user's row fails to decrypt (CWE-639 style swap).
//   * The fingerprint (first 8 bytes of SHA-256 of the key) tells a wrong or rotated key apart from tampering
//     without revealing the key; callers treat both as "secret unavailable" and recover (re-issue).
//   * No key -> encryption is unavailable and callers fail closed; there is no built-in or default key
//     (CWE-798, CWE-321).
// Dependencies: node:crypto and node:fs only.
import { createCipheriv, createDecipheriv, createHash, randomBytes } from "node:crypto";
import { readFileSync } from "node:fs";

const VERSION = "v1";
let cached: { raw: string; key: Buffer | null; error: string | null } | null = null;

/**
 * Parses a base64 / base64url data key.
 * @param text the key text; surrounding whitespace is ignored.
 * @returns the 32-byte key.
 * @throws Error if it is not exactly 32 bytes or is all one repeated byte (an obvious placeholder).
 */
export function parseDataKey(text: string): Buffer {
  const t = text.trim();
  // SECURITY: allow-list the encoding before decoding, so junk is rejected instead of silently truncated.
  if (!/^[A-Za-z0-9+/_-]{43}={0,1}$/.test(t)) throw new Error("WEB_DATA_KEY must be base64 of exactly 32 bytes");
  const key = Buffer.from(t.replace(/-/g, "+").replace(/_/g, "/"), "base64");
  if (key.length !== 32) throw new Error("WEB_DATA_KEY must be base64 of exactly 32 bytes");
  if (key.every((b) => b === key[0])) throw new Error("WEB_DATA_KEY looks like a placeholder; generate it with a CSPRNG");
  return key;
}

/**
 * Loads the data key from WEB_DATA_KEY_FILE (preferred: a Docker/Kubernetes secret file) or WEB_DATA_KEY.
 * Reads the environment on each call (cached while unchanged) so tests and restarts pick up changes.
 * @returns the key, or null when none is configured or it is invalid (dataKeyError() says why).
 */
export function dataKey(): Buffer | null {
  const file = process.env.WEB_DATA_KEY_FILE || "";
  const inline = process.env.WEB_DATA_KEY || "";
  const raw = `${file}\u0000${inline}`;
  if (cached && cached.raw === raw) return cached.key;
  let key: Buffer | null = null;
  let error: string | null = null;
  try {
    // SECURITY: turbopackIgnore keeps the build tracer from treating this operator path as a project file;
    // without it Next.js copies the whole source tree (tests, docs, public/) into the standalone runtime image
    // (CIS Docker 4.3 / NIST CM-7 least functionality).
    if (file) key = parseDataKey(readFileSync(/*turbopackIgnore: true*/ file, "utf8"));
    else if (inline) key = parseDataKey(inline);
  } catch (e) {
    // SECURITY: the message never contains key material (only which rule failed, or that the file is unreadable).
    error = e instanceof Error && e.message.startsWith("WEB_DATA_KEY") ? e.message : "WEB_DATA_KEY_FILE could not be read";
    key = null;
  }
  cached = { raw, key, error };
  return key;
}

/** Why dataKey() returned null ("" when a key is loaded or none is configured). */
export function dataKeyError(): string {
  dataKey();
  return cached?.error ?? "";
}

const fingerprint = (key: Buffer) => createHash("sha256").update(key).digest().subarray(0, 8).toString("base64url");

/**
 * Encrypts a secret for storage.
 * @param plaintext the secret (UTF-8).
 * @param aad label binding the ciphertext to where it is stored, e.g. "gateway-key:<user id>".
 * @throws Error when no data key is configured (callers must fail closed).
 */
export function seal(plaintext: string, aad: string): string {
  const key = dataKey();
  if (!key) throw new Error("data key not configured");
  // SECURITY: fresh 96-bit IV from the CSPRNG for every encryption; GCM must never reuse an IV under one key.
  const iv = randomBytes(12);
  const c = createCipheriv("aes-256-gcm", key, iv);
  c.setAAD(Buffer.from(aad, "utf8"));
  const ct = Buffer.concat([c.update(plaintext, "utf8"), c.final()]);
  return [VERSION, fingerprint(key), iv.toString("base64url"), ct.toString("base64url"), c.getAuthTag().toString("base64url")].join(".");
}

/**
 * Decrypts a value written by seal().
 * @returns the plaintext, or null when the key is missing or different, the label does not match, or the
 *          value was modified. Callers treat null as "secret lost" and re-issue it (fail closed, never guess).
 */
export function open(sealed: string, aad: string): string | null {
  const key = dataKey();
  if (!key) return null;
  const parts = sealed.split(".");
  if (parts.length !== 5 || parts[0] !== VERSION || parts[1] !== fingerprint(key)) return null;
  try {
    const d = createDecipheriv("aes-256-gcm", key, Buffer.from(parts[2], "base64url"), { authTagLength: 16 });
    d.setAAD(Buffer.from(aad, "utf8"));
    d.setAuthTag(Buffer.from(parts[4], "base64url"));
    return Buffer.concat([d.update(Buffer.from(parts[3], "base64url")), d.final()]).toString("utf8");
  } catch {
    // SECURITY: authentication failure (tampering or wrong label) -> no plaintext (CWE-353).
    return null;
  }
}
