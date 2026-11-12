// File: decentralized/gateway/src/account_routes.ts
// Purpose: HTTP routes of the optional user accounts (accounts.ts). All answer 404 while DGW_ACCOUNTS is off (deny by default).
//   Public:   GET  /v1/accounts/config                  {enabled, signup}
//             POST /v1/accounts/register {email, password, name?}   (only when sign-up is open)
//             POST /v1/accounts/login {email, password, code?}       -> {token, expires_in, account}
//   Session:  GET  /v1/accounts/me, POST /v1/accounts/logout, POST /v1/accounts/password {current, new},
//             POST /v1/accounts/totp/setup, POST /v1/accounts/totp/enable {code}, POST /v1/accounts/totp/disable {password, code}
//   Operator: GET /v1/admin/accounts, POST /v1/admin/accounts {email, name?} (one-time password returned once),
//             POST /v1/admin/accounts/<id>/disable | /enable, DELETE /v1/admin/accounts/<id>
// Inputs: request bodies (untrusted, validated in accounts.ts) and the session token in Authorization: Bearer dgs_...
// Security controls: session routes accept ONLY a session token (an API key cannot change an account's password, CWE-287);
//   operator routes go through the gateway's operator gate (network allow-list + admin key, and the admin TOTP when on);
//   failed sign-ins also count towards the gateway's per-IP lockout (CWE-307); errors use fixed texts (CWE-209).
import { ApiError, type Ctx } from "p2p-gateway";
import { AccountError, type AccountStore, type PublicAccount } from "./accounts.js";

/** The gateway functions these routes need (implemented by DecentralizedGateway). */
export interface AccountHost {
  body(c: Ctx): Promise<Record<string, unknown>>;
  send(res: Ctx["res"], status: number, body: unknown, headers?: Record<string, string>): void;
  operatorGate(c: Ctx): void;
  fails: { failure(ip: string): void; success(ip: string): void };
  /** Erases what belongs to a key (projects, missions) after its account is deleted. */
  purgeKey(keyId: string): void;
}

export const isAccountPath = (p: string): boolean => p.startsWith("/v1/accounts/") || p === "/v1/admin/accounts" || p.startsWith("/v1/admin/accounts/");

/** The Bearer value of the request (same parsing as the base gateway). */
export function bearerOf(c: Ctx): string {
  const h = String(c.req.headers["authorization"] ?? "");
  return h.slice(0, 7).toLowerCase() === "bearer " ? h.slice(7).trim() : "";
}

/**
 * Handles one account route. @throws ApiError (the caller's guard turns it into the JSON error answer).
 */
export async function accountRoute(host: AccountHost, store: AccountStore | undefined, c: Ctx): Promise<void> {
  if (!store) throw new ApiError(404, "not found", "not_found"); // SECURITY: deny by default
  const p = c.url.pathname, m = c.req.method ?? "GET";
  try {
    if (p === "/v1/accounts/config" && m === "GET") { host.send(c.res, 200, { enabled: true, signup: store.cfg.signup }); return; }
    if (p === "/v1/accounts/register" && m === "POST") {
      const b = await host.body(c);
      host.send(c.res, 201, { account: await store.register(b.email, b.password, b.name, c.ip) }); return;
    }
    if (p === "/v1/accounts/login" && m === "POST") {
      const b = await host.body(c);
      try { const r = await store.login(b.email, b.password, b.code, c.ip); host.fails.success(c.ip); host.send(c.res, 200, r); }
      catch (e) { if (e instanceof AccountError && e.status === 401 && e.code !== "totp_required") host.fails.failure(c.ip); throw e; } // SECURITY: per-IP lockout too (CWE-307)
      return;
    }
    if (p.startsWith("/v1/accounts/")) {
      // SECURITY: these routes need a session token; an API key (even an admin key) is not an account (CWE-287).
      const tok = bearerOf(c); const s = store.session(tok);
      if (!s) { host.fails.failure(c.ip); throw new ApiError(401, "sign in again", "unauthenticated"); }
      c.keyId = s.key.id;
      const me: PublicAccount = s.account;
      if (p === "/v1/accounts/me" && m === "GET") { host.send(c.res, 200, { account: me, signup: store.cfg.signup }); return; }
      if (p === "/v1/accounts/logout" && m === "POST") { store.logout(tok); host.send(c.res, 200, { signed_out: true }); return; }
      const b = await host.body(c);
      if (p === "/v1/accounts/password" && m === "POST") { await store.changePassword(me.id, tok, b.current, b.new); host.send(c.res, 200, { changed: true }); return; }
      if (p === "/v1/accounts/totp/setup" && m === "POST") { host.send(c.res, 200, store.totpSetup(me.id)); return; }
      if (p === "/v1/accounts/totp/enable" && m === "POST") { store.totpEnable(me.id, b.code); host.send(c.res, 200, { totp: true }); return; }
      if (p === "/v1/accounts/totp/disable" && m === "POST") { await store.totpDisable(me.id, b.password, b.code); host.send(c.res, 200, { totp: false }); return; }
      throw new ApiError(404, "not found", "not_found");
    }
    host.operatorGate(c); // network allow-list first, then the admin key (CWE-306, NIST AC-3)
    if (p === "/v1/admin/accounts" && m === "GET") { host.send(c.res, 200, { accounts: store.list(), signup: store.cfg.signup, max: store.cfg.max }); return; }
    if (p === "/v1/admin/accounts" && m === "POST") { const b = await host.body(c); host.send(c.res, 201, await store.adminCreate(b.email, b.name)); return; }
    const mm = /^\/v1\/admin\/accounts\/(acct_[0-9a-f]{16})(?:\/(disable|enable))?$/.exec(p);
    if (mm && m === "POST" && mm[2]) { host.send(c.res, 200, { account: store.setDisabled(mm[1], mm[2] === "disable") }); return; }
    if (mm && m === "DELETE" && !mm[2]) { host.purgeKey(store.remove(mm[1])); host.send(c.res, 200, { deleted: true }); return; }
    throw new ApiError(404, "not found", "not_found");
  } catch (e) {
    if (e instanceof AccountError) throw new ApiError(e.status, e.message, e.code, e.retryAfter);
    throw e;
  }
}
