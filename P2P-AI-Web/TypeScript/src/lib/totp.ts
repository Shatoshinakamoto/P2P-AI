// Time-based one-time passwords (TOTP, RFC 6238 over HOTP, RFC 4226) and base32 (RFC 4648) for MFA.
//
// Purpose: the second factor for web sign-in (src/lib/mfa.ts). Any standard authenticator app works.
// Inputs: a shared secret (20 random bytes) and a 6-digit code typed by the user (untrusted).
// Outputs: generated codes (tests and the otpauth URI) and verification results.
// SECURITY:
//   * NIST SP 800-63B §5.1.4.1 / §5.1.5.1 (single-factor OTP device used as the second factor), OWASP ASVS V2.8
//     (time-based OTP), CWE-308 (single-factor auth) mitigation.
//   * HMAC from Node's OpenSSL (no custom crypto, NIST SC-13). Default HMAC-SHA-1 because that is what
//     authenticator apps implement interoperably (RFC 6238 default). HMAC-SHA-1 stays an approved MAC under
//     NIST SP 800-131A Rev. 2; SHA-1's collision weakness does not apply to HMAC. The project's standard bans
//     SHA-1 "for security" - this is a documented, stricter-rule conflict; MFA_TOTP_ALGORITHM=SHA256 is available
//     for authenticators that support it (docs/features/mfa.md).
//   * Codes are compared in constant time (CWE-208); input is allow-listed to exactly 6 digits.
//   * The caller enforces one-time use (replay) and attempt limits; this module returns the matched time step.
// Dependencies: node:crypto only.
import { createHmac, timingSafeEqual } from "node:crypto";

export type TotpAlgorithm = "SHA1" | "SHA256";
export const DIGITS = 6;
export const PERIOD_SEC = 30;

const B32 = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";

/** RFC 4648 base32 without padding (what otpauth URIs use). */
export function base32Encode(buf: Buffer): string {
  let bits = 0, value = 0, out = "";
  for (const b of buf) {
    value = (value << 8) | b;
    bits += 8;
    while (bits >= 5) {
      out += B32[(value >>> (bits - 5)) & 31];
      bits -= 5;
    }
  }
  if (bits > 0) out += B32[(value << (5 - bits)) & 31];
  return out;
}

/**
 * Decodes base32 (case-insensitive, spaces and padding ignored).
 * @throws Error on any character outside the alphabet (strict, no silent skipping).
 */
export function base32Decode(text: string): Buffer {
  const clean = text.toUpperCase().replace(/[\s=]/g, "");
  let bits = 0, value = 0;
  const out: number[] = [];
  for (const ch of clean) {
    const i = B32.indexOf(ch);
    if (i < 0) throw new Error("invalid base32");
    value = (value << 5) | i;
    bits += 5;
    if (bits >= 8) {
      out.push((value >>> (bits - 8)) & 255);
      bits -= 8;
    }
  }
  return Buffer.from(out);
}

/** HOTP value for one counter (RFC 4226 §5.3, dynamic truncation). */
export function hotp(secret: Buffer, counter: number, alg: TotpAlgorithm = "SHA1"): string {
  const msg = Buffer.alloc(8);
  msg.writeBigUInt64BE(BigInt(counter));
  const h = createHmac(alg === "SHA1" ? "sha1" : "sha256", secret).update(msg).digest();
  const off = h[h.length - 1] & 0x0f;
  const bin = ((h[off] & 0x7f) << 24) | (h[off + 1] << 16) | (h[off + 2] << 8) | h[off + 3];
  return String(bin % 10 ** DIGITS).padStart(DIGITS, "0");
}

export const timeStep = (nowMs = Date.now()) => Math.floor(nowMs / 1000 / PERIOD_SEC);

/** The current code. Used by tests only; the server never sends codes to clients. */
export const totp = (secret: Buffer, nowMs = Date.now(), alg: TotpAlgorithm = "SHA1") => hotp(secret, timeStep(nowMs), alg);

/**
 * Checks a user-typed code against the current step and one step either side (clock drift, RFC 6238 §5.2).
 * @param code untrusted input; anything but exactly 6 ASCII digits fails without any HMAC work.
 * @returns the matching time step (the caller stores it to refuse replays), or null.
 * SECURITY: every candidate is computed and compared in constant time, so timing does not reveal which
 * window matched (CWE-208).
 */
export function verifyTotp(secret: Buffer, code: string, nowMs = Date.now(), alg: TotpAlgorithm = "SHA1"): number | null {
  if (!/^\d{6}$/.test(code)) return null;
  const step = timeStep(nowMs);
  let match: number | null = null;
  for (const s of [step - 1, step, step + 1]) {
    const ok = timingSafeEqual(Buffer.from(hotp(secret, s, alg)), Buffer.from(code));
    if (ok && match === null) match = s;
  }
  return match;
}

/**
 * otpauth:// URI for authenticator apps (Key Uri Format). Labels are URI-encoded (no injection into the URI).
 */
export function otpauthUri(secretB32: string, account: string, issuer: string, alg: TotpAlgorithm = "SHA1"): string {
  const label = `${encodeURIComponent(issuer)}:${encodeURIComponent(account)}`;
  const q = new URLSearchParams({ secret: secretB32, issuer, algorithm: alg, digits: String(DIGITS), period: String(PERIOD_SEC) });
  return `otpauth://totp/${label}?${q.toString()}`;
}
