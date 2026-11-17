// File: decentralized/gateway/src/accounts.ts
// Purpose: optional user accounts for the decentralized gateway (DGW_ACCOUNTS=on), so people can sign in to the public web
//   app with an email address and a password instead of an API key, like P2P-Web. Each account is linked to its own
//   user-role API key in the base gateway's key store, so quotas, rate limits, usage, projects and the OpenAI/Ollama APIs
//   work unchanged; a session token stands in for the key and its secret is never shown to anyone.
// Inputs: email, password, name and 6-digit codes from the public internet (untrusted); the accounts file (DGW_ACCOUNTS_FILE).
// Outputs: session tokens (random, held in memory as SHA-256 digests), public account views, an owner-only accounts file.
// Trust boundary: everything from requests is validated here; the file is written only by this process (0600, atomic rename)
//   and validated on load (a damaged file stops start-up rather than silently dropping accounts: fail closed, CWE-636).
// Security controls:
//   - Passwords hashed with scrypt (N=2^17, r=8, p=1, 16-byte random salt, 32-byte output), the OWASP Password Storage
//     minimum; compared in constant time; at most 2 hashes run at once so sign-in floods cannot exhaust memory
//     (CWE-916, CWE-759, CWE-208, CWE-400, NIST SP 800-63B 5.1.1.2). FIPS deployments should note that scrypt is not a
//     FIPS-approved KDF (SP 800-132 names PBKDF2), so DGW_ACCOUNTS_HASH=pbkdf2 switches new hashes to
//     PBKDF2-HMAC-SHA-256 with 600000 iterations (the OWASP minimum for that hash; NIST SP 800-132, FIPS 140-3 approved
//     with a validated OpenSSL provider). Both formats always verify, and a successful sign-in re-hashes a password
//     stored with the other algorithm or a lower cost, so switching never locks anyone out. See
//     docs/features/decentralized-accounts.md.
//   - Password rules from SP 800-63B: 10-128 characters, any characters, no composition rules, a block-list of common
//     passwords and of the account's own email; no forced rotation.
//   - Sign-in answers the same "wrong email or password" for an unknown email, a wrong password and a disabled account, and
//     runs a hash for unknown emails too (CWE-204, CWE-208). 5 failures in 15 minutes lock that account for 15 minutes;
//     the gateway's per-IP lockout also counts them (CWE-307, NIST AC-7).
//   - Optional TOTP second factor per account (RFC 6238, 6 digits, each step accepted once: CWE-294, NIST IA-2(1)).
//   - Sessions: 256-bit random tokens ("dgs_" prefix), stored only as SHA-256 digests, end after 60 idle minutes or the
//     configured lifetime (default 12 h), at most 10 per account, all revoked on password change, disable and delete
//     (CWE-613, CWE-384, ASVS V3.3). Lost on restart by design (people sign in again).
//   - Accounts are always role "user"; nothing here can create an admin (CWE-269). Sign-up is closed unless the operator
//     opens it, is limited per IP and capped in total (OWASP API6:2023 unrestricted access to sensitive business flows).
//   - Events are logged with the account id only, never the email, password, code or token (CWE-532, NIST AU-2/AU-3).
// Dependencies: node:crypto (scrypt, pbkdf2, randomBytes, timingSafeEqual) and the TOTP helpers in totp.ts; no third-party code.
import { createHash, pbkdf2 as pbkdf2Cb, randomBytes, scrypt as scryptCb, timingSafeEqual } from "node:crypto";
import { existsSync, readFileSync, renameSync, statSync, writeFileSync } from "node:fs";
import { AuthFailTracker, type ApiKey } from "p2p-gateway/core";
import { base32Encode, base32Decode, hotp, STEP_S, DIGITS } from "./totp.js";

export interface AccountsConfig {
  /** DGW_ACCOUNTS_FILE: absolute path of the accounts file (created 0600 on first write). */
  file: string;
  /** DGW_ACCOUNTS_SIGNUP: "closed" (default; the operator creates accounts) or "open" (anyone may register). */
  signup: "open" | "closed";
  /** DGW_ACCOUNTS_MAX: most accounts in total (default 1000). */
  max: number;
  /** DGW_ACCOUNTS_MONTHLY_CAP: monthly token cap of a new account's key (default 200000; null = none). */
  monthlyCap: number | null;
  /** DGW_ACCOUNTS_SESSION_HOURS: absolute session lifetime in hours (default 12). */
  sessionHours: number;
  /** DGW_ACCOUNTS_HASH: "scrypt" (default) or "pbkdf2" (PBKDF2-HMAC-SHA-256, for FIPS 140-3 deployments) for new hashes. */
  hash: "scrypt" | "pbkdf2";
  /** PBKDF2 iterations for new hashes (600000; tests pass a small value to run fast). Not settable from the environment. */
  pbkdf2Iterations: number;
}
/** PBKDF2-HMAC-SHA-256 iterations: the OWASP Password Storage Cheat Sheet minimum for SHA-256. */
export const PBKDF2_ITERATIONS = 600_000;
export const defaultAccountsConfig = (file: string): AccountsConfig => ({ file, signup: "closed", max: 1000, monthlyCap: 200_000, sessionHours: 12, hash: "scrypt", pbkdf2Iterations: PBKDF2_ITERATIONS });

/** The parts of the base gateway's KeyStore this module uses. */
export interface KeyBackend { keys: Map<string, ApiKey>; create(name: string, role?: string, cap?: number | null): [ApiKey, string]; delete(id: string): boolean }

export class AccountError extends Error {
  constructor(public status: number, message: string, public code: string, public retryAfter = 0) { super(message); }
}

interface Account {
  id: string; email: string; name: string; hash: string; key_id: string; created: number; last_login: number; disabled: boolean;
  /** Base32 TOTP secret once enabled; pending holds a secret being set up until the first correct code. */
  totp: string | null; totp_pending: string | null; totp_last_step: number;
}
export interface PublicAccount { id: string; email: string; name: string; created: number; last_login: number; disabled: boolean; totp: boolean; key_id: string }
interface Session { account: string; created: number; last: number }

export const IDLE_MS = 60 * 60_000, MAX_SESSIONS_PER_ACCOUNT = 10, MAX_SESSIONS = 100_000, MAX_FILE_BYTES = 64 << 20;
const EMAIL_RE = /^[^\s@\x00-\x1f]{1,64}@[^\s@\x00-\x1f]{1,189}\.[^\s@\x00-\x1f.]{2,63}$/;
const ID_RE = /^acct_[0-9a-f]{16}$/;
/** A short block-list of the most common passwords of 10+ characters (SP 800-63B 5.1.1.2: "commonly-used" values). */
const COMMON = new Set(["1234567890", "0123456789", "qwertyuiop", "password12", "password123", "password1234", "1q2w3e4r5t", "iloveyou12",
  "abcdefghij", "qwerty1234", "1111111111", "0000000000", "aaaaaaaaaa", "passw0rd12", "letmein123", "welcome123", "administrator", "p2p-ai-password"]);

/** Normalises and checks an email address. @returns the lowercased address or "" when it is not acceptable (CWE-20). */
export function normEmail(v: unknown): string {
  if (typeof v !== "string") return "";
  const e = v.trim().toLowerCase();
  return e.length <= 254 && EMAIL_RE.test(e) ? e : "";
}
/** A display name: 1-64 characters after trimming, no control characters. "" when not acceptable. */
export function normName(v: unknown): string {
  if (typeof v !== "string") return "";
  const n = v.trim();
  return n.length >= 1 && n.length <= 64 && !/[\x00-\x1f\x7f]/.test(n) ? n : "";
}
/**
 * Password rule from NIST SP 800-63B: 10-128 characters (counted as code points), not a common password, not the email.
 * @returns an error text, or "" when the password is acceptable. Pure, unit tested.
 */
export function passwordProblem(pw: unknown, email = ""): string {
  if (typeof pw !== "string") return "Password is required.";
  const n = [...pw].length;
  if (n < 10) return "Use at least 10 characters.";
  if (n > 128) return "Use at most 128 characters.";
  const low = pw.toLowerCase(); const local = email.split("@")[0] ?? "";
  if (COMMON.has(low) || /^(.)\1+$/.test(pw)) return "This password is too common; choose another.";
  if (email && (low === email || (local.length >= 4 && low.includes(local)))) return "Do not use your email address in the password.";
  return "";
}

const sha = (s: string) => createHash("sha256").update(s).digest("hex");
function scryptAsync(pw: string, salt: Buffer, logN: number): Promise<Buffer> {
  // maxmem above 128 * N * r so N=2^17 fits (128 MiB); a larger N would fail rather than allocate without bound.
  return new Promise((ok, fail) => scryptCb(pw.normalize("NFKC"), salt, 32, { N: 2 ** logN, r: 8, p: 1, maxmem: 2 ** (logN + 11) }, (e, k) => (e ? fail(e) : ok(k))));
}

/**
 * PBKDF2-HMAC-SHA-256, 32-byte output. @param iterations from the stored hash or the config, already range-checked.
 * Security: SP 800-132 approved KDF with a 16-byte random salt per password (CWE-759, CWE-916).
 */
function pbkdf2Async(pw: string, salt: Buffer, iterations: number): Promise<Buffer> {
  return new Promise((ok, fail) => pbkdf2Cb(pw.normalize("NFKC"), salt, iterations, 32, "sha256", (e, k) => (e ? fail(e) : ok(k))));
}
/** Stored hash formats: scrypt$<logN>$8$1$<salt>$<hash> and pbkdf2-sha256$<iterations>$<salt>$<hash> (base64; 16 and 32 bytes). */
const SCRYPT_HASH_RE = /^scrypt\$\d{2}\$8\$1\$[A-Za-z0-9+/=]{24}\$[A-Za-z0-9+/=]{44}$/;
const PBKDF2_HASH_RE = /^pbkdf2-sha256\$(\d{4,8})\$[A-Za-z0-9+/=]{24}\$[A-Za-z0-9+/=]{44}$/;
/** Lowest and highest PBKDF2 iteration counts accepted: a damaged or hostile file cannot make one sign-in run for minutes (CWE-400). */
const PBKDF2_MIN = 1000, PBKDF2_MAX = 10_000_000;
/** @returns true when a stored hash has one of the two formats and, for PBKDF2, an iteration count in range. */
export function validStoredHash(h: unknown): boolean {
  if (typeof h !== "string") return false;
  if (SCRYPT_HASH_RE.test(h)) return true;
  const m = PBKDF2_HASH_RE.exec(h);
  return !!m && Number(m[1]) >= PBKDF2_MIN && Number(m[1]) <= PBKDF2_MAX;
}

export class AccountStore {
  private accounts = new Map<string, Account>();
  private byEmail = new Map<string, string>();
  private sessions = new Map<string, Session>(); // sha256(token) -> session
  private accountFails: AuthFailTracker;
  private signups = new Map<string, number[]>(); // ip -> recent sign-up times (ms)
  private hashing = 0;
  /** Hash of a random password, made at start-up, so an unknown email costs the same as a known one (CWE-208). */
  private dummy?: Promise<string>;
  /**
   * @param cfg accounts settings. @param keys the base gateway's key store (accounts get user keys there).
   * @param logN scrypt cost as a power of two (17 in production; tests pass a smaller value to run fast).
   * @throws Error when the accounts file exists but is unsafe or damaged (fail closed; the message holds no file content).
   */
  constructor(public cfg: AccountsConfig, private keys: KeyBackend, private logN = 17, private clock: () => number = () => Date.now()) {
    this.accountFails = new AuthFailTracker(5, 900, 900, () => this.clock() / 1000);
    if (existsSync(cfg.file)) this.load();
    this.dummy = this.hash(randomBytes(12).toString("hex"));
    this.dummy.catch(() => { this.dummy = undefined; }); // retried on first use if the start-up hash failed
  }

  // ---- persistence
  private load(): void {
    const st = statSync(this.cfg.file);
    if (!st.isFile() || st.size > MAX_FILE_BYTES) throw new Error("accounts file must be a regular file under 64 MiB");
    if (process.platform !== "win32" && (st.mode & 0o077) !== 0) throw new Error("accounts file must not be readable by group or others (chmod 600)");
    let doc: unknown;
    try { doc = JSON.parse(readFileSync(this.cfg.file, "utf8")); } catch { throw new Error("accounts file is not valid JSON"); }
    const list = (doc as { version?: unknown; accounts?: unknown })?.accounts;
    if ((doc as { version?: unknown })?.version !== 1 || !Array.isArray(list)) throw new Error("accounts file has an unknown format");
    for (const raw of list) {
      const a = raw as Account;
      // SECURITY: every field is checked; one bad entry stops start-up instead of loading partly trusted data (CWE-20).
      const ok = a && ID_RE.test(a.id) && normEmail(a.email) === a.email && normName(a.name) === a.name && validStoredHash(a.hash) &&
        typeof a.key_id === "string" && a.key_id.length <= 64 && Number.isFinite(a.created) && Number.isFinite(a.last_login) && typeof a.disabled === "boolean" &&
        (a.totp === null || (typeof a.totp === "string" && (base32Decode(a.totp)?.length ?? 0) >= 10)) && (a.totp_pending === null || (typeof a.totp_pending === "string" && (base32Decode(a.totp_pending)?.length ?? 0) >= 10)) && Number.isInteger(a.totp_last_step);
      if (!ok || this.byEmail.has(a.email) || this.accounts.has(a.id)) throw new Error("accounts file has an invalid entry");
      this.accounts.set(a.id, { ...a }); this.byEmail.set(a.email, a.id);
    }
  }
  /** Atomic owner-only write (temp file + rename), CWE-367, CWE-732. @throws when the disk refuses; callers turn that into a 500. */
  private save(): void {
    const tmp = this.cfg.file + ".tmp";
    writeFileSync(tmp, JSON.stringify({ version: 1, accounts: [...this.accounts.values()] }), { mode: 0o600 });
    renameSync(tmp, this.cfg.file);
  }

  // ---- helpers
  private log(action: string, id: string, ip = ""): void {
    // SECURITY: ids and fixed words only; never the email, password, code or token (CWE-532). ip is the socket address.
    console.error(JSON.stringify({ event: "account", action, account: id || "-", ip: ip.slice(0, 64), at: new Date(this.clock()).toISOString() }));
  }
  /** A new hash with the configured algorithm (cfg.hash) and cost, with a fresh 16-byte CSPRNG salt (CWE-759). */
  private async hash(pw: string): Promise<string> {
    const salt = randomBytes(16);
    if (this.cfg.hash === "pbkdf2") {
      const n = this.cfg.pbkdf2Iterations;
      return `pbkdf2-sha256$${n}$${salt.toString("base64")}$${(await this.slot(() => pbkdf2Async(pw, salt, n))).toString("base64")}`;
    }
    return `scrypt$${String(this.logN).padStart(2, "0")}$8$1$${salt.toString("base64")}$${(await this.slot(() => scryptAsync(pw, salt, this.logN))).toString("base64")}`;
  }
  /** Checks a password against a stored hash of either format, using the stored algorithm and cost. */
  private async verify(pw: string, stored: string): Promise<boolean> {
    // SECURITY: the format was checked on load or made by hash(); an unknown one never verifies (fail closed, CWE-636).
    if (!validStoredHash(stored)) return false;
    const parts = stored.split("$");
    let got: Buffer, h: string;
    if (parts[0] === "pbkdf2-sha256") {
      h = parts[3];
      got = await this.slot(() => pbkdf2Async(pw, Buffer.from(parts[2], "base64"), Number(parts[1])));
    } else {
      h = parts[5];
      got = await this.slot(() => scryptAsync(pw, Buffer.from(parts[4], "base64"), Number(parts[1])));
    }
    const want = Buffer.from(h, "base64");
    return got.length === want.length && timingSafeEqual(got, want); // SECURITY: constant-time compare (CWE-208)
  }
  /** True when a stored hash uses another algorithm or a lower cost than new hashes would, so it is re-hashed at sign-in. */
  private needsRehash(stored: string): boolean {
    const parts = stored.split("$");
    if (this.cfg.hash === "pbkdf2") return parts[0] !== "pbkdf2-sha256" || Number(parts[1]) < this.cfg.pbkdf2Iterations;
    return parts[0] !== "scrypt" || Number(parts[1]) < this.logN;
  }
  /** Runs at most 2 password hashes at once; others are refused with 429 (CWE-400: each hash holds 128 MiB). */
  private async slot<T>(fn: () => Promise<T>): Promise<T> {
    if (this.hashing >= 2) throw new AccountError(429, "the server is busy, try again in a moment", "busy", 2);
    this.hashing++;
    try { return await fn(); } finally { this.hashing--; }
  }
  private newKey(a: { id: string }): string {
    const [k] = this.keys.create("account " + a.id, "user", this.cfg.monthlyCap); // the secret is discarded: sessions stand in for it
    return k.id;
  }
  /** The account's key, recreated when the operator deleted it in the key store (the account keeps working, usage restarts). */
  private keyOf(a: Account): ApiKey {
    let k = this.keys.keys.get(a.key_id);
    if (!k) { a.key_id = this.newKey(a); this.save(); k = this.keys.keys.get(a.key_id)!; }
    return k;
  }
  private dropSessions(id: string, keep?: string): void { for (const [h, s] of this.sessions) if (s.account === id && h !== keep) this.sessions.delete(h); }
  private newSession(a: Account): { token: string; expires_in: number } {
    const now = this.clock();
    // Bound the table: expired sessions go first, then the account's oldest beyond 10 (CWE-770).
    if (this.sessions.size >= MAX_SESSIONS) this.prune();
    if (this.sessions.size >= MAX_SESSIONS) throw new AccountError(503, "too many sessions, try again later", "busy", 60);
    const mine = [...this.sessions.entries()].filter(([, s]) => s.account === a.id).sort((x, y) => x[1].created - y[1].created);
    while (mine.length >= MAX_SESSIONS_PER_ACCOUNT) this.sessions.delete(mine.shift()![0]);
    const token = "dgs_" + randomBytes(32).toString("base64url"); // SECURITY: 256-bit CSPRNG token (CWE-330); stored only as a digest
    this.sessions.set(sha(token), { account: a.id, created: now, last: now });
    return { token, expires_in: this.cfg.sessionHours * 3600 };
  }
  private prune(): void { const now = this.clock(); for (const [h, s] of this.sessions) if (now - s.last > IDLE_MS || now - s.created > this.cfg.sessionHours * 3_600_000) this.sessions.delete(h); }
  private checkCode(a: Account, secretB32: string, code: unknown): number {
    if (typeof code !== "string" || !/^[0-9]{6}$/.test(code)) return -1;
    const secret = base32Decode(secretB32)!; const step = Math.floor(this.clock() / 1000 / STEP_S); let hit = -1;
    for (const s of [step - 1, step, step + 1]) if (timingSafeEqual(Buffer.from(hotp(secret, s)), Buffer.from(code)) && hit < 0) hit = s;
    return hit < 0 || hit <= a.totp_last_step ? -1 : hit; // each step once (CWE-294)
  }
  static publicView(a: Account): PublicAccount {
    return { id: a.id, email: a.email, name: a.name, created: a.created, last_login: a.last_login, disabled: a.disabled, totp: a.totp !== null, key_id: a.key_id };
  }
  private must(id: string): Account { const a = this.accounts.get(id); if (!a) throw new AccountError(404, "account not found", "not_found"); return a; }

  // ---- public operations
  /** Self sign-up (only when DGW_ACCOUNTS_SIGNUP=open): at most 5 per IP per hour and DGW_ACCOUNTS_MAX in total. */
  async register(email: unknown, password: unknown, name: unknown, ip: string): Promise<PublicAccount> {
    if (this.cfg.signup !== "open") throw new AccountError(403, "sign-up is closed on this gateway; ask its operator for an account", "signup_closed");
    const now = this.clock(); const recent = (this.signups.get(ip) ?? []).filter((t) => now - t < 3_600_000);
    if (recent.length >= 5) throw new AccountError(429, "too many sign-ups from this address, try again later", "rate_limit_exceeded", 3600);
    if (this.signups.size > 50_000) this.signups.clear();
    const a = await this.create(email, password, name);
    recent.push(now); this.signups.set(ip, recent); this.log("register", a.id, ip);
    return a;
  }
  /** Operator-created account with a random one-time password, returned once (the person changes it after signing in). */
  async adminCreate(email: unknown, name: unknown): Promise<{ account: PublicAccount; password: string }> {
    const password = randomBytes(15).toString("base64url"); // 120 bits, CSPRNG
    const account = await this.create(email, password, name);
    this.log("admin_create", account.id);
    return { account, password };
  }
  private async create(email: unknown, password: unknown, name: unknown): Promise<PublicAccount> {
    const e = normEmail(email); if (!e) throw new AccountError(400, "enter a valid email address", "invalid_request");
    const n = name === undefined || name === "" ? e.split("@")[0].slice(0, 64) : normName(name); if (!n) throw new AccountError(400, "name must be 1-64 characters", "invalid_request");
    const bad = passwordProblem(password, e); if (bad) throw new AccountError(400, bad, "weak_password");
    if (this.accounts.size >= this.cfg.max) throw new AccountError(403, "this gateway has no room for new accounts", "accounts_full");
    // SECURITY: a taken email gets a clear answer here. Sign-up is rate limited per IP, which bounds enumeration (CWE-204 accepted, documented).
    if (this.byEmail.has(e)) throw new AccountError(409, "an account with this email already exists", "exists");
    const h = await this.hash(password as string);
    if (this.byEmail.has(e)) throw new AccountError(409, "an account with this email already exists", "exists"); // raced while hashing
    const a: Account = { id: "acct_" + randomBytes(8).toString("hex"), email: e, name: n, hash: h, key_id: "", created: Math.floor(this.clock() / 1000), last_login: 0, disabled: false, totp: null, totp_pending: null, totp_last_step: -1 };
    a.key_id = this.newKey(a);
    this.accounts.set(a.id, a); this.byEmail.set(e, a.id);
    try { this.save(); } catch (err) { this.accounts.delete(a.id); this.byEmail.delete(e); this.keys.delete(a.key_id); throw err; }
    return AccountStore.publicView(a);
  }

  /**
   * Sign in. @returns a session token and the account. @throws AccountError 401 "wrong email or password" for every
   * failure that could reveal whether an email exists (CWE-204), 401 totp_required when the account needs a code, 429 when locked.
   */
  async login(email: unknown, password: unknown, code: unknown, ip: string): Promise<{ token: string; expires_in: number; account: PublicAccount }> {
    const e = normEmail(email); const pw = typeof password === "string" && password.length <= 512 ? password : "";
    const lockKey = sha(e || "-");
    const lock = this.accountFails.lockedFor(lockKey);
    if (lock > 0) throw new AccountError(429, "too many failed sign-ins for this account, try again later", "locked_out", lock);
    const a = e ? this.accounts.get(this.byEmail.get(e) ?? "") : undefined;
    let ok: boolean;
    if (a) ok = await this.verify(pw, a.hash);
    else { this.dummy ??= this.hash(randomBytes(12).toString("hex")); await this.verify(pw, await this.dummy); ok = false; } // same work (CWE-208)
    if (!ok || !a || a.disabled) { this.accountFails.failure(lockKey); this.log("login_failed", a?.id ?? "", ip); throw new AccountError(401, "wrong email or password", "invalid_credentials"); }
    if (a.totp) {
      if (code === undefined || code === null || code === "") throw new AccountError(401, "enter the code from your authenticator app", "totp_required");
      const step = this.checkCode(a, a.totp, code);
      if (step < 0) { this.accountFails.failure(lockKey); this.log("totp_failed", a.id, ip); throw new AccountError(401, "wrong or used code", "invalid_code"); }
      a.totp_last_step = step;
    }
    this.accountFails.success(lockKey);
    // SECURITY: move the password to the configured algorithm and cost while the plain text is at hand (for example
    // scrypt to PBKDF2 after DGW_ACCOUNTS_HASH=pbkdf2). A busy hash slot only skips the upgrade; the next sign-in retries.
    if (this.needsRehash(a.hash)) {
      try { a.hash = await this.hash(pw); this.log("password_rehashed", a.id); } catch (err) { if (!(err instanceof AccountError)) throw err; }
    }
    a.last_login = Math.floor(this.clock() / 1000); this.keyOf(a); this.save();
    const s = this.newSession(a); this.log("login", a.id, ip);
    return { ...s, account: AccountStore.publicView(a) };
  }

  /** Resolves a session token to its account and key, sliding the idle timer. null when unknown, expired or disabled. */
  session(token: string): { account: PublicAccount; key: ApiKey } | null {
    if (!token.startsWith("dgs_") || token.length > 100) return null;
    const h = sha(token); const s = this.sessions.get(h); if (!s) return null;
    const now = this.clock(); const a = this.accounts.get(s.account);
    if (!a || a.disabled || now - s.last > IDLE_MS || now - s.created > this.cfg.sessionHours * 3_600_000) { this.sessions.delete(h); return null; }
    s.last = now;
    return { account: AccountStore.publicView(a), key: this.keyOf(a) };
  }
  logout(token: string): void { this.sessions.delete(sha(token)); }

  /** Changes the password after checking the current one; every other session of the account ends (CWE-613). */
  async changePassword(id: string, token: string, current: unknown, next: unknown): Promise<void> {
    const a = this.must(id);
    if (typeof current !== "string" || !(await this.verify(current, a.hash))) throw new AccountError(401, "current password is wrong", "invalid_credentials");
    const bad = passwordProblem(next, a.email); if (bad) throw new AccountError(400, bad, "weak_password");
    a.hash = await this.hash(next as string); this.save(); this.dropSessions(id, sha(token)); this.log("password_changed", id);
  }

  /** Starts TOTP set-up: a new pending secret and the otpauth URI for an authenticator app. */
  totpSetup(id: string): { secret: string; otpauth_url: string } {
    const a = this.must(id);
    if (a.totp) throw new AccountError(409, "two-step sign-in is already on", "exists");
    a.totp_pending = base32Encode(randomBytes(20)); this.save();
    const label = encodeURIComponent("P2P-AI:" + a.email);
    return { secret: a.totp_pending, otpauth_url: `otpauth://totp/${label}?secret=${a.totp_pending}&issuer=P2P-AI&digits=${DIGITS}&period=${STEP_S}` };
  }
  /** Turns TOTP on once a correct code for the pending secret arrives. */
  totpEnable(id: string, code: unknown): void {
    const a = this.must(id);
    if (!a.totp_pending) throw new AccountError(400, "start the set-up first", "invalid_request");
    const step = this.checkCode(a, a.totp_pending, code);
    if (step < 0) throw new AccountError(400, "wrong code; check the time on your phone and try again", "invalid_code");
    a.totp = a.totp_pending; a.totp_pending = null; a.totp_last_step = step; this.save(); this.log("totp_enabled", id);
  }
  /** Turns TOTP off; needs the password and a current code so a stolen session alone cannot remove the factor. */
  async totpDisable(id: string, password: unknown, code: unknown): Promise<void> {
    const a = this.must(id);
    if (!a.totp) return;
    if (typeof password !== "string" || !(await this.verify(password, a.hash))) throw new AccountError(401, "password is wrong", "invalid_credentials");
    const step = this.checkCode(a, a.totp, code);
    if (step < 0) throw new AccountError(400, "wrong or used code", "invalid_code");
    a.totp = null; a.totp_last_step = step; this.save(); this.log("totp_disabled", id);
  }

  // ---- operator operations
  list(): PublicAccount[] { return [...this.accounts.values()].sort((x, y) => y.created - x.created).map(AccountStore.publicView); }
  setDisabled(id: string, disabled: boolean): PublicAccount {
    const a = this.must(id); a.disabled = disabled; this.save(); if (disabled) this.dropSessions(id); this.log(disabled ? "disabled" : "enabled", id);
    return AccountStore.publicView(a);
  }
  /** Deletes the account, its sessions and its key. @returns the key id so the caller can erase the key's projects too. */
  remove(id: string): string {
    const a = this.must(id);
    this.accounts.delete(id); this.byEmail.delete(a.email); this.dropSessions(id); this.keys.delete(a.key_id); this.save(); this.log("deleted", id);
    return a.key_id;
  }
  get size(): number { return this.accounts.size; }
  /** Live sessions (for tests and the admin view). */
  get sessionCount(): number { this.prune(); return this.sessions.size; }
}
