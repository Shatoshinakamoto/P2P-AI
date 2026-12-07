import { z } from "zod";
import { get, audit, run } from "@/lib/db";
import { createSession, cookieHeaders } from "@/lib/auth";
import { verifyPassword, hashPassword, needsRehash } from "@/lib/crypto";
import { json, open, readBody, clientIp, assertSameOrigin } from "@/lib/http";
import { assertNotThrottled, clearKey, recordFailure } from "@/lib/ratelimit";
import { ApiError } from "@/lib/errors";
import { createChallenge, mfaEnabled, totpEnabled } from "@/lib/mfa";
import { passkeyLoginAvailable } from "@/lib/passkeys";

const schema = z.object({ email: z.string().trim().toLowerCase().email().max(255), password: z.string().min(1).max(256) });
// SECURITY: unknown users are verified against a real hash so failure timing does not reveal account existence (CWE-208).
let dummy: string | undefined;

export const POST = open(async (req) => {
  assertSameOrigin(req); // login CSRF
  const body = await readBody(req, schema);
  // SECURITY: throttle per IP and per account to blunt credential stuffing/brute force (CWE-307, ASVS V2.2).
  const acct = `login-fail:${body.email}`;
  assertNotThrottled(acct, 8, 15 * 60_000); // only failed attempts count; success resets
  const u = get<{ id: string; name: string; role: string; password_hash: string; disabled: number }>("SELECT id,name,role,password_hash,disabled FROM users WHERE email=?", body.email);
  const ok = verifyPassword(body.password, u?.password_hash ?? (dummy ??= hashPassword("dummy-password-for-timing"))); // constant work whether or not user exists
  if (!u || !ok || u.disabled) {
    recordFailure(acct);
    audit(null, "login_failed", `${body.email} ip=${clientIp(req)}`);
    throw new ApiError(401, "Invalid email or password", "bad_credentials");
  }
  clearKey(acct);
  // Upgrade an old or weaker hash (e.g. scrypt from before 2026-11-08) now that the password is known to be right.
  // SECURITY: transparent migration to the current KDF (ASVS V2.4, docs/features/password-hashing.md).
  if (needsRehash(u.password_hash)) {
    run("UPDATE users SET password_hash=? WHERE id=? AND password_hash=?", hashPassword(body.password), u.id, u.password_hash);
    audit(u.id, "password_rehashed", "");
  }
  if (mfaEnabled(u.id)) {
    // SECURITY: the password alone does not create a session for an MFA account (NIST SP 800-63B AAL2).
    // The client must answer the challenge at /api/auth/mfa/verify within 5 minutes.
    audit(u.id, "login_mfa_challenge", `ip=${clientIp(req)}`);
    // methods: which second steps this account can use, so the page offers the passkey button only when it works
    // (recovery codes are always accepted). Reveals nothing before the password was right (CWE-204).
    const methods = [...(totpEnabled(u.id) ? ["totp"] : []), ...(passkeyLoginAvailable(u.id) ? ["passkey"] : []), "recovery"];
    return json({ mfaRequired: true, challenge: createChallenge(u.id), methods });
  }
  const { token, csrf } = createSession(u.id);
  audit(u.id, "login");
  return json({ user: { id: u.id, email: body.email, name: u.name, role: u.role }, csrf }, 200, { "Set-Cookie": cookieHeaders(token, csrf) });
}, 20, "login");
