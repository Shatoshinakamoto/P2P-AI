// POST /api/auth/mfa/verify {challenge, code} | {challenge, passkey} - sign-in step 2 for MFA accounts. On success:
// session cookie + CSRF token, exactly like a password-only login. code = 6-digit authenticator code or a recovery
// code; passkey = the browser's navigator.credentials.get answer to /api/auth/mfa/passkey-options (passkeys.ts).
// SECURITY: unauthenticated but needs a live challenge from a correct password; per-IP throttle here, per-user and
// per-challenge limits in mfa.ts (CWE-307); same-origin check (login CSRF); one generic error (CWE-204).
import { z } from "zod";
import { audit, get } from "@/lib/db";
import { cookieHeaders, createSession } from "@/lib/auth";
import { assertSameOrigin, clientIp, json, open, readBody } from "@/lib/http";
import { completeChallenge } from "@/lib/mfa";
import { finishPasskeyLogin } from "@/lib/passkeys";

const b64u = (max: number) => z.string().max(max).regex(/^[A-Za-z0-9_-]*$/);
// SECURITY: closed shapes with bounded base64url fields (CWE-20, CWE-400); exactly one of code and passkey.
const passkey = z.object({
  id: b64u(1400), rawId: b64u(1400), type: z.literal("public-key"),
  response: z.object({ clientDataJSON: b64u(6000), authenticatorData: b64u(22000), signature: b64u(1400) }).strict(),
}).strict();
const schema = z.union([
  z.object({ challenge: z.string().max(64), code: z.string().trim().min(1).max(32) }).strict(),
  z.object({ challenge: z.string().max(64), passkey }).strict(),
]);

export const POST = open(async (req) => {
  assertSameOrigin(req);
  const b = await readBody(req, schema);
  const userId = "passkey" in b
    ? completeChallenge(b.challenge, "", (uid, ref) => finishPasskeyLogin(uid, ref, b.passkey))
    : completeChallenge(b.challenge, b.code);
  const u = get<{ id: string; email: string; name: string; role: string }>("SELECT id,email,name,role FROM users WHERE id=?", userId)!;
  // SECURITY: a brand-new session id after the second factor (session fixation, CWE-384).
  const { token, csrf } = createSession(u.id);
  audit(u.id, "login", `${"passkey" in b ? "passkey" : "mfa"} ip=${clientIp(req)}`);
  return json({ user: { id: u.id, email: u.email, name: u.name, role: u.role }, csrf }, 200, { "Set-Cookie": cookieHeaders(token, csrf) });
}, 20, "mfa-verify");
