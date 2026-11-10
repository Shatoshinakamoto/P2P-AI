// File: decentralized/gateway/src/totp.ts
// Purpose: second factor for the admin routes of the decentralized gateway: RFC 6238 time-based one-time passwords (TOTP),
//   exchanged for a short-lived admin session so the web app does not need a fresh code for every call.
// Inputs: the operator's secret file (DGW_ADMIN_TOTP_FILE, base32, owner-only), 6-digit codes typed by the operator.
// Outputs: session tokens (random, in memory only). Fails closed: a bad file stops start-up; a wrong code is a 401.
// Security controls:
//   - the secret lives in an owner-only file and is never logged or returned (CWE-798, CWE-532, CWE-732);
//   - codes are compared in constant time and each time step is accepted ONCE, so a shoulder-surfed or intercepted code
//     cannot be replayed (CWE-294); the window is the current step plus or minus one (clock drift);
//   - sessions are 256-bit random tokens held in memory, expire after 15 minutes (not extended), at most 8 at a time, and are
//     compared by SHA-256 digest (CWE-613, CWE-330, NIST IA-2(1), IA-5);
//   - failed codes count towards the gateway's per-IP lockout (the caller records them) (CWE-307).
// Dependencies: node:crypto. HMAC-SHA-1 is the algorithm authenticator apps implement (RFC 6238 default); HMAC-SHA-1 is
//   still approved for HMAC use (NIST SP 800-131A Rev. 2). 6 digits, 30 s step.
import { createHmac, createHash, randomBytes, timingSafeEqual } from "node:crypto";
import { readFileSync, statSync, existsSync, writeFileSync } from "node:fs";

export const STEP_S = 30, DIGITS = 6, SESSION_TTL_S = 900, MAX_SESSIONS = 8;
const B32 = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";

export function base32Decode(s: string): Buffer | null {
  const t = s.replace(/[\s=-]/g, "").toUpperCase();
  if (!t || /[^A-Z2-7]/.test(t)) return null;
  let bits = 0, val = 0; const out: number[] = [];
  for (const ch of t) { val = (val << 5) | B32.indexOf(ch); bits += 5; if (bits >= 8) { out.push((val >>> (bits - 8)) & 0xff); bits -= 8; } }
  return Buffer.from(out);
}
export function base32Encode(b: Buffer): string {
  let bits = 0, val = 0, out = "";
  for (const x of b) { val = (val << 8) | x; bits += 8; while (bits >= 5) { out += B32[(val >>> (bits - 5)) & 31]; bits -= 5; } }
  if (bits > 0) out += B32[(val << (5 - bits)) & 31];
  return out;
}

/** RFC 4226 HOTP with the RFC 6238 counter. */
export function hotp(secret: Buffer, counter: number): string {
  const c = Buffer.alloc(8); c.writeBigUInt64BE(BigInt(counter));
  const h = createHmac("sha1", secret).update(c).digest();
  const o = h[h.length - 1] & 0x0f;
  const n = ((h[o] & 0x7f) << 24) | (h[o + 1] << 16) | (h[o + 2] << 8) | h[o + 3];
  return String(n % 10 ** DIGITS).padStart(DIGITS, "0");
}

/** Creates the secret file (owner-only, 20 random bytes) when missing and returns the otpauth URI to enrol an authenticator app. */
export function setupSecret(path: string, account = "admin", issuer = "P2P-AI"): string {
  if (!existsSync(path)) writeFileSync(path, base32Encode(randomBytes(20)) + "\n", { flag: "wx", mode: 0o600 }); // wx: never overwrite (CWE-367)
  const secret = loadSecret(path);
  return `otpauth://totp/${encodeURIComponent(issuer)}:${encodeURIComponent(account)}?secret=${base32Encode(secret)}&issuer=${encodeURIComponent(issuer)}&digits=${DIGITS}&period=${STEP_S}`;
}

/** Loads the secret. @throws Error (no file content in the message) when the file is unsafe or malformed. */
export function loadSecret(path: string): Buffer {
  const st = statSync(path);
  if (!st.isFile()) throw new Error("TOTP secret file must be a regular file");
  if (process.platform !== "win32" && (st.mode & 0o077) !== 0) throw new Error("TOTP secret file must not be readable by group or others");
  const b = base32Decode(readFileSync(path, "utf8"));
  if (!b || b.length < 10 || b.length > 64) throw new Error("TOTP secret file must hold a base32 secret of 10-64 bytes");
  return b;
}

export class AdminSecondFactor {
  private secret: Buffer;
  private lastStep = -1;
  private sessions = new Map<string, number>(); // sha256(token) -> expiry (ms)
  constructor(path: string, private clock: () => number = () => Date.now()) { this.secret = loadSecret(path); }

  /** True once per time step for a correct code. */
  verifyCode(code: unknown): boolean {
    if (typeof code !== "string" || !/^[0-9]{6}$/.test(code)) return false;
    const step = Math.floor(this.clock() / 1000 / STEP_S);
    let hit = -1;
    for (const s of [step - 1, step, step + 1]) {
      const want = Buffer.from(hotp(this.secret, s)), got = Buffer.from(code);
      if (timingSafeEqual(want, got) && hit < 0) hit = s; // no early exit: constant work over the window
    }
    if (hit < 0 || hit <= this.lastStep) return false; // replay of a used step (CWE-294)
    this.lastStep = hit;
    return true;
  }

  /** A new session token, or null when 8 live sessions already exist (oldest expire first). */
  newSession(): { token: string; expiresIn: number } | null {
    this.prune();
    if (this.sessions.size >= MAX_SESSIONS) return null;
    const token = "adm-" + randomBytes(32).toString("base64url");
    this.sessions.set(createHash("sha256").update(token).digest("hex"), this.clock() + SESSION_TTL_S * 1000);
    return { token, expiresIn: SESSION_TTL_S };
  }
  validSession(token: unknown): boolean {
    if (typeof token !== "string" || token.length > 128) return false;
    const exp = this.sessions.get(createHash("sha256").update(token).digest("hex"));
    return exp !== undefined && exp > this.clock();
  }
  private prune(): void { const now = this.clock(); for (const [k, e] of this.sessions) if (e <= now) this.sessions.delete(k); }
}
