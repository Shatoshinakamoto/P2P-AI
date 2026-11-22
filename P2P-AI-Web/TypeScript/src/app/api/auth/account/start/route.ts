// GET /api/auth/account/start - starts "Sign in with a P2P-AI account": sends the browser to the account service.
// SECURITY: the state cookie is HttpOnly, SameSite=Lax (it must come back on the top-level redirect from the
// account service), path-scoped to the account routes and lives 10 minutes (CWE-352, CWE-1004). Rate-limited per
// client address (CWE-770). The target is the operator's configured account service only (CWE-601).
import { open } from "@/lib/http";
import { config } from "@/lib/config";
import { LOGIN_TTL_MS, STATE_COOKIE, startLogin } from "@/lib/universal-accounts";

export const GET = open(async () => {
  const { url, state } = startLogin();
  const secure = config.secureCookies ? "; Secure" : "";
  return new Response(null, {
    status: 302,
    headers: {
      Location: url,
      "Cache-Control": "no-store",
      "Set-Cookie": `${STATE_COOKIE}=${state}; Path=/api/auth/account; HttpOnly; SameSite=Lax; Max-Age=${LOGIN_TTL_MS / 1000}${secure}`,
    },
  });
}, 20, "account-start");
