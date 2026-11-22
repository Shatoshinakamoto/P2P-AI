import { SESSION_COOKIE, authenticate, cookieHeaders, destroySession, readCookie } from "@/lib/auth";
import { signOutAccount } from "@/lib/universal-accounts";
import { json, open, assertSameOrigin } from "@/lib/http";

// Logout is safe to call unauthenticated: it only clears the caller's own cookie.
export const POST = open(async (req) => {
  assertSameOrigin(req); // blocks cross-site forced logout
  const t = readCookie(req, SESSION_COOKIE);
  // A universal-account user also ends their session at the account service (best effort, CWE-613).
  const who = t ? authenticate(req) : null;
  if (t) destroySession(t);
  if (who?.via === "session") await signOutAccount(who.id);
  return json({ ok: true }, 200, { "Set-Cookie": cookieHeaders(null, null) });
});
