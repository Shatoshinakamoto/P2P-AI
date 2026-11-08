// Multi-factor authentication for web accounts: TOTP authenticator apps plus one-time recovery codes.
//
// Flows:
//   enroll   : setup(password) -> pending secret (sealed) -> enable(code) -> MFA on + 10 recovery codes shown once
//   sign-in  : password OK and MFA on -> short-lived challenge (no session yet) -> verify(challenge, code | recovery)
//              -> session. Without MFA, sign-in is unchanged.
//   disable  : password + current code (or a recovery code). Admins can reset a locked-out user's MFA.
//   policy   : MFA_REQUIRE_ADMIN=true blocks admin-only APIs for an admin without MFA (http.ts).
// Inputs: authenticated user ids, passwords and codes typed by users (untrusted), challenge tokens.
// Trust boundary: browser -> /api/auth/* routes. Secrets: TOTP seeds (sealed, secretbox.ts), recovery codes and
// challenges (stored only as SHA-256).
// SECURITY:
//   * NIST SP 800-63B AAL2 (two factors: memorized secret + OTP), OWASP ASVS V2.7/V2.8 (OTP lifetime, one-time
//     use, rate limiting), V2.5 (recovery), NIST SP 800-53 IA-2(1)/(2), AC-7, AU-2.
//   * Seeds encrypted at rest with AES-256-GCM bound to the user id (CWE-311/312); recovery codes and challenge
//     tokens are 80/256-bit CSPRNG values stored as SHA-256 only (CWE-330, CWE-256).
//   * Replay: a code's time step must be newer than the last accepted one (ASVS V2.8.4); reuse is audited.
//   * Brute force: 5 wrong codes per user per 15 minutes, 5 per challenge, 5-minute challenge lifetime (CWE-307).
//   * Re-authentication with the password before enrolling or turning MFA off (ASVS V2.5.x, V3.7.1).
//   * Enabling or disabling MFA signs out the user's other sessions (ASVS V3.3.3).
//   * Fail closed: an unreadable seed (data key changed) never counts as a pass; recovery codes still work.
// Dependencies: node:crypto via crypto.ts / secretbox.ts / totp.ts.
import { randomBytes } from "node:crypto";
import { all, audit, db, get, now, run } from "./db";
import { config } from "./config";
import { ApiError } from "./errors";
import { randomToken, safeEqual, sha256, verifyPassword } from "./crypto";
import { dataKey, open, seal } from "./secretbox";
import { assertNotThrottled, clearKey, recordFailure } from "./ratelimit";
import { base32Encode, base32Decode, otpauthUri, verifyTotp, type TotpAlgorithm } from "./totp";

type MfaRow = { user_id: string; secret_enc: string; algorithm: TotpAlgorithm; enabled_at: number | null; last_step: number; created_at: number };

const CHALLENGE_TTL_MS = 5 * 60_000;
const MAX_FAILS = 5;
const FAIL_WINDOW_MS = 15 * 60_000;
const RECOVERY_CODES = 10;
const ISSUER = "P2P AI Network";
const aad = (userId: string) => `mfa-totp:${userId}`;
const failKey = (userId: string) => `mfa-fail:${userId}`;

/** True when the user has MFA turned on (a pending, unconfirmed enrollment does not count). */
export function mfaEnabled(userId: string): boolean {
  return !!get("SELECT 1 x FROM user_mfa WHERE user_id=? AND enabled_at IS NOT NULL", userId);
}

/** Public status for the account page. */
export function mfaStatus(userId: string) {
  const r = get<MfaRow>("SELECT * FROM user_mfa WHERE user_id=?", userId);
  const left = get<{ c: number }>("SELECT COUNT(*) c FROM mfa_recovery_codes WHERE user_id=? AND used_at IS NULL", userId)!.c;
  return { enabled: !!r?.enabled_at, pending: !!r && !r.enabled_at, enabledAt: r?.enabled_at ?? null, recoveryCodesLeft: r?.enabled_at ? left : 0, available: dataKey() !== null };
}

/** Re-checks the password for a sensitive change. @throws 401 / 429. */
function reauth(userId: string, password: string) {
  const key = `reauth-fail:${userId}`;
  assertNotThrottled(key, MAX_FAILS, FAIL_WINDOW_MS);
  const u = get<{ password_hash: string }>("SELECT password_hash FROM users WHERE id=?", userId);
  if (!u || !verifyPassword(password, u.password_hash)) {
    recordFailure(key);
    audit(userId, "reauth_failed", "");
    throw new ApiError(401, "Password is incorrect", "bad_credentials");
  }
  clearKey(key);
}

/**
 * Step 1 of enrollment: creates (or replaces) a pending secret.
 * @returns the base32 secret and otpauth URI, shown to the user once to add to their authenticator.
 * @throws 409 if MFA is already on; 503 if no data key is configured (secrets cannot be stored safely).
 */
export function setupMfa(userId: string, email: string, password: string) {
  if (!dataKey()) throw new ApiError(503, "MFA is not available on this server (no data key configured)", "mfa_unavailable");
  reauth(userId, password);
  if (mfaEnabled(userId)) throw new ApiError(409, "MFA is already on; turn it off first", "mfa_enabled");
  // SECURITY: 160-bit secret from the CSPRNG (RFC 4226 §4 recommends 160 bits).
  const secret = randomBytes(20);
  const b32 = base32Encode(secret);
  run("INSERT INTO user_mfa(user_id,secret_enc,algorithm,enabled_at,last_step,created_at) VALUES(?,?,?,NULL,0,?) ON CONFLICT(user_id) DO UPDATE SET secret_enc=excluded.secret_enc, algorithm=excluded.algorithm, enabled_at=NULL, last_step=0, created_at=excluded.created_at",
    userId, seal(b32, aad(userId)), config.mfaAlgorithm, now());
  audit(userId, "mfa_setup_started", "");
  return { secret: b32, otpauthUri: otpauthUri(b32, email, ISSUER, config.mfaAlgorithm), algorithm: config.mfaAlgorithm, digits: 6, period: 30 };
}

/**
 * Checks a TOTP code for a user and records its time step (one-time use).
 * @returns true on a fresh, valid code. Wrong, reused or unverifiable codes return false and count as failures.
 */
function checkCode(userId: string, code: string, requireEnabled: boolean): boolean {
  assertNotThrottled(failKey(userId), MAX_FAILS, FAIL_WINDOW_MS);
  const r = get<MfaRow>("SELECT * FROM user_mfa WHERE user_id=?", userId);
  if (!r || (requireEnabled && !r.enabled_at)) return false;
  const b32 = open(r.secret_enc, aad(userId));
  // SECURITY: an unreadable seed (data key changed or row tampered) fails closed (CWE-636).
  const step = b32 ? verifyTotp(base32Decode(b32), code.trim(), Date.now(), r.algorithm) : null;
  if (step === null || step <= r.last_step) {
    recordFailure(failKey(userId));
    audit(userId, step !== null ? "mfa_code_replayed" : "mfa_code_failed", "");
    return false;
  }
  // SECURITY: compare-and-set so two concurrent uses of one code cannot both pass (CWE-362, ASVS V2.8.4).
  const res = run("UPDATE user_mfa SET last_step=? WHERE user_id=? AND last_step<?", step, userId, step);
  if (Number(res.changes) !== 1) return false;
  clearKey(failKey(userId));
  return true;
}

/** Makes 10 recovery codes, stores their hashes and returns the plaintext (shown once). */
function newRecoveryCodes(userId: string): string[] {
  run("DELETE FROM mfa_recovery_codes WHERE user_id=?", userId);
  const codes: string[] = [];
  for (let i = 0; i < RECOVERY_CODES; i++) {
    // SECURITY: 80 random bits each; stored as SHA-256 only (high entropy, so a fast hash is sufficient).
    const c = base32Encode(randomBytes(10)).match(/.{4}/g)!.join("-");
    codes.push(c);
    run("INSERT INTO mfa_recovery_codes(user_id,code_hash,created_at) VALUES(?,?,?)", userId, sha256(normalizeRecovery(c)), now());
  }
  return codes;
}

const normalizeRecovery = (c: string) => c.toUpperCase().replace(/[^A-Z2-7]/g, "");

/** Uses a recovery code once. @returns true if it was valid and unused. */
function redeemRecoveryCode(userId: string, code: string): boolean {
  assertNotThrottled(failKey(userId), MAX_FAILS, FAIL_WINDOW_MS);
  const norm = normalizeRecovery(code);
  if (norm.length !== 16) { recordFailure(failKey(userId)); return false; }
  const res = run("UPDATE mfa_recovery_codes SET used_at=? WHERE user_id=? AND code_hash=? AND used_at IS NULL", now(), userId, sha256(norm));
  if (Number(res.changes) !== 1) {
    recordFailure(failKey(userId));
    audit(userId, "mfa_recovery_failed", "");
    return false;
  }
  clearKey(failKey(userId));
  audit(userId, "mfa_recovery_used", "");
  return true;
}

/**
 * Step 2 of enrollment: confirms the authenticator with a code, turns MFA on, signs out other sessions.
 * @param keepSessionHash SHA-256 of the current session id, which stays signed in.
 * @returns the recovery codes (plaintext, shown once).
 */
export function enableMfa(userId: string, code: string, keepSessionHash: string): string[] {
  const r = get<MfaRow>("SELECT * FROM user_mfa WHERE user_id=?", userId);
  if (!r) throw new ApiError(400, "Start MFA setup first", "mfa_not_setup");
  if (r.enabled_at) throw new ApiError(409, "MFA is already on", "mfa_enabled");
  if (!checkCode(userId, code, false)) throw new ApiError(401, "Invalid code", "mfa_invalid");
  db().exec("BEGIN IMMEDIATE");
  let codes: string[];
  try {
    run("UPDATE user_mfa SET enabled_at=? WHERE user_id=?", now(), userId);
    codes = newRecoveryCodes(userId);
    run("DELETE FROM sessions WHERE user_id=? AND id_hash<>?", userId, keepSessionHash);
    db().exec("COMMIT");
  } catch (e) {
    db().exec("ROLLBACK");
    throw e;
  }
  audit(userId, "mfa_enabled", "");
  return codes;
}

/** Turns MFA off after password + code (or recovery code). Signs out other sessions. */
export function disableMfa(userId: string, password: string, code: string, keepSessionHash: string) {
  reauth(userId, password);
  if (!mfaEnabled(userId)) {
    run("DELETE FROM user_mfa WHERE user_id=?", userId); // drop a pending setup
    return;
  }
  const ok = /^\d{6}$/.test(code.trim()) ? checkCode(userId, code, true) : redeemRecoveryCode(userId, code);
  if (!ok) throw new ApiError(401, "Invalid code", "mfa_invalid");
  run("DELETE FROM user_mfa WHERE user_id=?", userId);
  run("DELETE FROM mfa_recovery_codes WHERE user_id=?", userId);
  run("DELETE FROM sessions WHERE user_id=? AND id_hash<>?", userId, keepSessionHash);
  audit(userId, "mfa_disabled", "");
}

/** New recovery codes after password + current code; the old ones stop working. */
export function regenerateRecoveryCodes(userId: string, password: string, code: string): string[] {
  reauth(userId, password);
  if (!mfaEnabled(userId)) throw new ApiError(400, "MFA is not on", "mfa_not_enabled");
  if (!checkCode(userId, code, true)) throw new ApiError(401, "Invalid code", "mfa_invalid");
  const codes = newRecoveryCodes(userId);
  audit(userId, "mfa_recovery_regenerated", "");
  return codes;
}

/** Admin reset for a locked-out user: removes MFA and recovery codes and signs the user out everywhere. */
export function adminResetMfa(userId: string, actor: string) {
  run("DELETE FROM user_mfa WHERE user_id=?", userId);
  run("DELETE FROM mfa_recovery_codes WHERE user_id=?", userId);
  run("DELETE FROM sessions WHERE user_id=?", userId);
  audit(actor, "mfa_reset_by_admin", userId);
}

/**
 * Sign-in step 1 for an MFA user (after the password was verified): creates a challenge.
 * @returns the challenge token (256-bit, stored hashed), valid for 5 minutes and 5 attempts.
 */
export function createChallenge(userId: string): string {
  const token = randomToken(32);
  run("DELETE FROM mfa_challenges WHERE expires_at<? OR user_id=?", now(), userId); // one live challenge per user
  run("INSERT INTO mfa_challenges(id_hash,user_id,expires_at,attempts) VALUES(?,?,?,0)", sha256(token), userId, now() + CHALLENGE_TTL_MS);
  return token;
}

/**
 * Sign-in step 2: checks the challenge and the code (or a recovery code).
 * @returns the user id to create a session for.
 * @throws 401 for a bad, expired or used-up challenge or a wrong code (one generic message, CWE-204).
 */
export function completeChallenge(token: string, code: string): string {
  const fail = () => new ApiError(401, "Invalid or expired code", "mfa_invalid");
  if (!/^[A-Za-z0-9_-]{43}$/.test(token)) throw fail();
  const h = sha256(token);
  const c = get<{ id_hash: string; user_id: string; expires_at: number; attempts: number }>("SELECT * FROM mfa_challenges WHERE id_hash=?", h);
  if (!c || !safeEqual(c.id_hash, h) || c.expires_at < now() || c.attempts >= MAX_FAILS) {
    if (c) run("DELETE FROM mfa_challenges WHERE id_hash=?", h);
    throw fail();
  }
  const u = get<{ disabled: number }>("SELECT disabled FROM users WHERE id=?", c.user_id);
  if (!u || u.disabled) { run("DELETE FROM mfa_challenges WHERE id_hash=?", h); throw fail(); }
  run("UPDATE mfa_challenges SET attempts=attempts+1 WHERE id_hash=?", h);
  const trimmed = code.trim();
  const ok = /^\d{6}$/.test(trimmed) ? checkCode(c.user_id, trimmed, true) : redeemRecoveryCode(c.user_id, trimmed);
  if (!ok) throw fail();
  run("DELETE FROM mfa_challenges WHERE id_hash=?", h); // single use
  return c.user_id;
}

/** Users who have MFA on (admin view). */
export const mfaUserIds = () => new Set(all<{ user_id: string }>("SELECT user_id FROM user_mfa WHERE enabled_at IS NOT NULL").map((r) => r.user_id));
