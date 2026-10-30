// Password hashing, token generation and digests (Node crypto only; no third-party crypto).
// SECURITY: scrypt (memory-hard, NIST SP 800-132 / ASVS V2.4) with per-user salt; constant-time compares (CWE-208).
import { createHash, randomBytes, scryptSync, timingSafeEqual } from "node:crypto";

const N = 2 ** 15;
const KEYLEN = 64;

export function hashPassword(password: string): string {
  const salt = randomBytes(16);
  const dk = scryptSync(password, salt, KEYLEN, { N, r: 8, p: 1, maxmem: 128 * N * 8 * 2 });
  return `scrypt$${N}$${salt.toString("base64")}$${dk.toString("base64")}`;
}

export function verifyPassword(password: string, stored: string): boolean {
  const [scheme, n, saltB64, hashB64] = stored.split("$");
  if (scheme !== "scrypt" || !n || !saltB64 || !hashB64) return false;
  const expected = Buffer.from(hashB64, "base64");
  const Nn = Number(n);
  const dk = scryptSync(password, Buffer.from(saltB64, "base64"), expected.length, { N: Nn, r: 8, p: 1, maxmem: 128 * Nn * 8 * 2 });
  return dk.length === expected.length && timingSafeEqual(dk, expected);
}

export const sha256 = (s: string) => createHash("sha256").update(s).digest("hex");
export const randomToken = (bytes = 32) => randomBytes(bytes).toString("base64url");

export function safeEqual(a: string, b: string): boolean {
  const ba = Buffer.from(a);
  const bb = Buffer.from(b);
  return ba.length === bb.length && timingSafeEqual(ba, bb);
}
