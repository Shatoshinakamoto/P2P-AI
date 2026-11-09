// Shared helpers for the MFA management routes.
// SECURITY: MFA can be changed only from a browser session, never with an API key, so a leaked API key cannot
// turn MFA off or enroll an attacker's authenticator (ASVS V2.5, NIST IA-2(1)).
import { SESSION_COOKIE, readCookie, type AuthContext } from "@/lib/auth";
import { sha256 } from "@/lib/crypto";
import { ApiError } from "@/lib/errors";

/** @returns SHA-256 of the caller's session id (to keep this session when others are signed out). */
export function sessionHash(req: Request, ctx: AuthContext): string {
  const t = readCookie(req, SESSION_COOKIE);
  if (ctx.via !== "session" || !t) throw new ApiError(403, "Sign in with your password to change two-factor settings", "session_required");
  return sha256(t);
}
