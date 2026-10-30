import { SESSION_COOKIE, cookieHeaders, destroySession, readCookie } from "@/lib/auth";
import { json, open } from "@/lib/http";

// Logout is safe to call unauthenticated: it only clears the caller's own cookie.
export const POST = open(async (req) => {
  const t = readCookie(req, SESSION_COOKIE);
  if (t) destroySession(t);
  return json({ ok: true }, 200, { "Set-Cookie": cookieHeaders(null, null) });
});
