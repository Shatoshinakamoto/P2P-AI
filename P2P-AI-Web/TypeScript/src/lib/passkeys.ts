// passkeys.ts - passkeys (WebAuthn) as a second factor for web accounts, beside the authenticator app (mfa.ts).
// Closes the docs/features/mfa.md TODO(security) "TOTP is phishable": a passkey answer is bound to this app's origin,
// so a real-time phishing proxy cannot relay it.
//
// Flows:
//   register : options(password) -> browser navigator.credentials.create -> finish(answer, name) -> stored; when this
//              is the account's first factor, MFA turns on, 10 recovery codes are shown once and other sessions end.
//   sign-in  : password OK and MFA on -> mfa challenge (mfa.ts) -> loginOptions(challenge) -> navigator.credentials.get
//              -> /api/auth/mfa/verify {challenge, passkey} -> finishPasskeyLogin -> session.
//   remove   : password + a code (authenticator or recovery) -> passkey deleted; with no factor left MFA is off.
// Inputs: the signed-in user's id, passwords, browser answers (untrusted). Trust boundary: browser -> /api/auth/*.
// Stored: credential id, SPKI public key, algorithm, sign count, a user-chosen name. No secret is stored, so no data
// key is needed; the public key alone cannot sign anything.
// SECURITY:
//   * NIST SP 800-63B AAL2 (AAL3-capable with a hardware key), verifier-impersonation resistance; OWASP ASVS V2.7/V2.8;
//     NIST SP 800-53 IA-2(1)/(2), IA-2(8) (replay resistant), AC-7, AU-2.
//   * Checks in webauthn.ts: origin + RP ID fixed by the operator (WEB_WEBAUTHN_ORIGIN), user presence and
//     verification, allowed algorithms only, sign-count clone check, bounded CBOR (CWE-20, CWE-294, CWE-327, CWE-400).
//   * Challenges: 32 CSPRNG bytes, one live per user and ceremony, 5-minute lifetime, deleted on first use (CWE-294).
//     A sign-in challenge is bound to the password step's challenge, so it completes only that sign-in.
//   * Registration needs the session (never an API key, see api/auth/mfa/session.ts) and the password again (ASVS
//     V2.5, V3.7.1); removal needs the password and a second factor. Both are audited; credential ids are not logged.
//   * Bounded: at most 10 passkeys per account (CWE-770); a credential id may belong to one account only.
//   * Fail closed: a stored key that no longer parses, an unknown credential or any failed check is a plain refusal
//     with one generic message (CWE-204, CWE-209, CWE-636).
// Dependencies: webauthn.ts (node:crypto), db.ts (node:sqlite), mfa.ts.
import { createHash, randomBytes } from "node:crypto";
import { all, audit, db, get, now, run, uid } from "./db";
import { config } from "./config";
import { ApiError } from "./errors";
import { assertNotThrottled, clearKey, recordFailure } from "./ratelimit";
import { dropRecoveryCodesIfNoFactor, mfaEnabled, newRecoveryCodes, proveSecondFactor, reauth } from "./mfa";
import { ALLOWED_ALGS, PasskeyError, b64uDecode, b64uEncode, parseStoredKey, verifyAssertion, verifyRegistration, type RelyingParty } from "./webauthn";

const CHALLENGE_TTL_MS = 5 * 60_000;
const MAX_PASSKEYS = 10;
const MAX_FAILS = 5;
const FAIL_WINDOW_MS = 15 * 60_000;
const RP_NAME = "P2P AI Network";
const failKey = (userId: string) => `passkey-fail:${userId}`;

type Row = { id: string; user_id: string; cred_id: string; public_key: string; alg: number; sign_count: number };

/** The configured relying party. @throws 503 when WEB_WEBAUTHN_ORIGIN is not set (passkeys are off). */
function rp(): RelyingParty {
  if (!config.webauthn) throw new ApiError(503, "Passkeys are not available on this server (WEB_WEBAUTHN_ORIGIN is not set)", "passkeys_unavailable");
  return config.webauthn;
}

/** Stores a fresh challenge for one user and ceremony (replacing any older one) and returns it. */
function newChallenge(userId: string, kind: "register" | "login", mfaRef: string | null): Uint8Array {
  // SECURITY: 256-bit challenge from the CSPRNG (WebAuthn §13.4.3 asks for at least 16 random bytes; CWE-330).
  const c = new Uint8Array(randomBytes(32));
  run("DELETE FROM webauthn_challenges WHERE expires_at<?", now());
  run("INSERT INTO webauthn_challenges(user_id,kind,challenge,mfa_ref,expires_at) VALUES(?,?,?,?,?) ON CONFLICT(user_id,kind) DO UPDATE SET challenge=excluded.challenge, mfa_ref=excluded.mfa_ref, expires_at=excluded.expires_at",
    userId, kind, b64uEncode(c), mfaRef, now() + CHALLENGE_TTL_MS);
  return c;
}

/**
 * Takes (and deletes) the live challenge of one ceremony; single use whatever the outcome (CWE-294).
 * @returns the challenge bytes, or null when there is none, it expired, or it belongs to another sign-in.
 */
function takeChallenge(userId: string, kind: "register" | "login", mfaRef: string | null): Uint8Array | null {
  const r = get<{ challenge: string; mfa_ref: string | null; expires_at: number }>("SELECT challenge,mfa_ref,expires_at FROM webauthn_challenges WHERE user_id=? AND kind=?", userId, kind);
  run("DELETE FROM webauthn_challenges WHERE user_id=? AND kind=?", userId, kind);
  if (!r || r.expires_at < now() || r.mfa_ref !== mfaRef) return null;
  return b64uDecode(r.challenge, 64);
}

/** The user handle sent to authenticators: SHA-256 of the user id, stable and opaque, never the email (CWE-359). */
function userHandle(userId: string): string {
  return createHash("sha256").update(`p2p-web-passkey-user:${userId}`).digest("base64url");
}

/**
 * Registration step 1: re-checks the password and returns PublicKeyCredentialCreationOptions (binary fields as
 * base64url) for navigator.credentials.create.
 * @throws 503 when passkeys are off; 401/429 on a wrong password; 409 when the account already has 10 passkeys.
 */
export function registerOptions(userId: string, email: string, name: string, password: string) {
  const party = rp();
  reauth(userId, password);
  const existing = all<{ cred_id: string }>("SELECT cred_id FROM user_passkeys WHERE user_id=?", userId);
  if (existing.length >= MAX_PASSKEYS) throw new ApiError(409, `At most ${MAX_PASSKEYS} passkeys per account; remove one first`, "passkey_limit");
  const challenge = newChallenge(userId, "register", null);
  audit(userId, "passkey_setup_started", "");
  return {
    challenge: b64uEncode(challenge),
    rp: { id: party.rpId, name: RP_NAME },
    user: { id: userHandle(userId), name: email, displayName: name || email },
    pubKeyCredParams: ALLOWED_ALGS.map((alg) => ({ type: "public-key", alg })),
    timeout: CHALLENGE_TTL_MS,
    // SECURITY: the same authenticator cannot be registered twice on one account.
    excludeCredentials: existing.map((e) => ({ type: "public-key", id: e.cred_id })),
    // SECURITY: user verification required (PIN or biometric); no attestation, so no vendor tracking.
    authenticatorSelection: { userVerification: "required", residentKey: "preferred" },
    attestation: "none",
  };
}

/** A browser's registration answer (PublicKeyCredential, binary fields base64url). */
export type RegistrationAnswer = { id: string; rawId: string; type: string; response: { clientDataJSON: string; attestationObject: string } };

/**
 * Registration step 2: verifies the answer and stores the passkey.
 * @param name a label the user chose (cleaned, at most 64 characters)
 * @param keepSessionHash SHA-256 of the current session id; when MFA turns on, other sessions end.
 * @returns `{id, recoveryCodes}`: recovery codes only when this passkey turned MFA on (shown once).
 * @throws 400 on a failed check (one message), 409 when the credential is registered already.
 */
export function finishRegistration(userId: string, answer: RegistrationAnswer, name: string, keepSessionHash: string): { id: string; recoveryCodes: string[] } {
  const party = rp();
  const fail = () => new ApiError(400, "The passkey could not be verified", "passkey_invalid");
  const challenge = takeChallenge(userId, "register", null);
  if (!challenge || answer.type !== "public-key" || answer.id !== answer.rawId) throw fail();
  let cred;
  try {
    cred = verifyRegistration(answer.rawId, answer.response.clientDataJSON, answer.response.attestationObject, challenge, party);
  } catch (e) {
    if (e instanceof PasskeyError) { audit(userId, "passkey_setup_failed", ""); throw fail(); }
    throw e;
  }
  // SECURITY: control characters removed and length bounded before storing or showing the label (CWE-117, CWE-20).
  const label = name.replace(/[\u0000-\u001f\u007f-\u009f​-‏‪-‮⁦-⁩]/g, "").trim().slice(0, 64) || "Passkey";
  const id = uid();
  const wasOn = mfaEnabled(userId);
  let codes: string[] = [];
  db().exec("BEGIN IMMEDIATE");
  try {
    if (get("SELECT 1 x FROM user_passkeys WHERE cred_id=?", cred.id)) throw new ApiError(409, "This passkey is registered already", "passkey_exists");
    if (get<{ c: number }>("SELECT COUNT(*) c FROM user_passkeys WHERE user_id=?", userId)!.c >= MAX_PASSKEYS) throw new ApiError(409, `At most ${MAX_PASSKEYS} passkeys per account`, "passkey_limit");
    run("INSERT INTO user_passkeys(id,user_id,cred_id,public_key,alg,sign_count,name,synced,created_at,last_used_at) VALUES(?,?,?,?,?,?,?,?,?,NULL)",
      id, userId, cred.id, cred.publicKey, cred.alg, cred.signCount, label, cred.synced ? 1 : 0, now());
    if (!wasOn) {
      // First factor: recovery codes now, and other sessions end (ASVS V3.3.3), as for the authenticator app.
      codes = newRecoveryCodes(userId);
      run("DELETE FROM sessions WHERE user_id=? AND id_hash<>?", userId, keepSessionHash);
    }
    db().exec("COMMIT");
  } catch (e) {
    db().exec("ROLLBACK");
    throw e;
  }
  audit(userId, "passkey_added", wasOn ? "" : "mfa_enabled");
  return { id, recoveryCodes: codes };
}

/**
 * Sign-in with a passkey, step 1 (after the password step created an MFA challenge): request options for
 * navigator.credentials.get, limited to this account's passkeys.
 * @param userId owner of the live MFA challenge (mfa.ts liveChallenge)
 * @param mfaRef SHA-256 of that MFA challenge, so the passkey challenge completes only this sign-in
 * @throws 401 (generic) when the account has no passkeys; 503 when passkeys are off.
 */
export function loginOptions(userId: string, mfaRef: string) {
  const party = rp();
  const creds = all<{ cred_id: string }>("SELECT cred_id FROM user_passkeys WHERE user_id=?", userId);
  if (creds.length === 0) throw new ApiError(401, "Invalid or expired code", "mfa_invalid");
  const challenge = newChallenge(userId, "login", mfaRef);
  return {
    challenge: b64uEncode(challenge),
    rpId: party.rpId,
    timeout: CHALLENGE_TTL_MS,
    allowCredentials: creds.map((c) => ({ type: "public-key", id: c.cred_id })),
    userVerification: "required",
  };
}

/** A browser's sign-in answer (PublicKeyCredential from navigator.credentials.get, binary fields base64url). */
export type AssertionAnswer = { id: string; rawId: string; type: string; response: { clientDataJSON: string; authenticatorData: string; signature: string } };

/**
 * Sign-in with a passkey, step 2: verifies the answer for the user of the live MFA challenge.
 * @returns true when the passkey is this user's and every check passed (the sign count is then updated).
 * SECURITY: per-user failure throttle (CWE-307); a cloned authenticator (sign count did not grow) is refused and
 * audited (CWE-294); someone else's credential id fails like a wrong signature (CWE-639, CWE-204).
 */
export function finishPasskeyLogin(userId: string, mfaRef: string, answer: AssertionAnswer): boolean {
  const party = rp();
  assertNotThrottled(failKey(userId), MAX_FAILS, FAIL_WINDOW_MS);
  const challenge = takeChallenge(userId, "login", mfaRef);
  const failed = (action: string) => { recordFailure(failKey(userId)); audit(userId, action, ""); return false; };
  if (!challenge || answer.type !== "public-key" || answer.id !== answer.rawId) return failed("passkey_login_failed");
  const row = get<Row>("SELECT * FROM user_passkeys WHERE cred_id=? AND user_id=?", answer.rawId, userId);
  if (!row) return failed("passkey_login_failed");
  let count: number;
  try {
    const key = parseStoredKey(row.public_key, row.alg);
    count = verifyAssertion(answer.response.clientDataJSON, answer.response.authenticatorData, answer.response.signature, challenge, key, row.alg, row.sign_count, party);
  } catch (e) {
    if (e instanceof PasskeyError) return failed(e.cloned ? "passkey_clone_suspected" : "passkey_login_failed");
    throw e;
  }
  // SECURITY: compare-and-set on the counter so two concurrent uses of one answer cannot both pass (CWE-362).
  const res = run("UPDATE user_passkeys SET sign_count=?, last_used_at=? WHERE id=? AND sign_count=?", count, now(), row.id, row.sign_count);
  if (Number(res.changes) !== 1) return failed("passkey_login_failed");
  clearKey(failKey(userId));
  return true;
}

/**
 * Removes one of the user's passkeys after the password and a second factor (authenticator or recovery code).
 * When no factor is left, MFA is off and the recovery codes are deleted. Signs out other sessions.
 * @throws 404 for an unknown id or someone else's passkey; 401 on a wrong password or code.
 */
export function removePasskey(userId: string, passkeyId: string, password: string, code: string, keepSessionHash: string) {
  reauth(userId, password);
  if (!get("SELECT 1 x FROM user_passkeys WHERE id=? AND user_id=?", passkeyId, userId)) throw new ApiError(404, "Passkey not found", "not_found");
  if (!proveSecondFactor(userId, code)) throw new ApiError(401, "Invalid code", "mfa_invalid");
  run("DELETE FROM user_passkeys WHERE id=? AND user_id=?", passkeyId, userId);
  dropRecoveryCodesIfNoFactor(userId);
  run("DELETE FROM sessions WHERE user_id=? AND id_hash<>?", userId, keepSessionHash);
  audit(userId, "passkey_removed", mfaEnabled(userId) ? "" : "mfa_disabled");
}

/** True when the user can sign in with a passkey here (passkeys on and at least one registered). */
export const passkeyLoginAvailable = (userId: string) =>
  config.webauthn !== null && !!get("SELECT 1 x FROM user_passkeys WHERE user_id=?", userId);
