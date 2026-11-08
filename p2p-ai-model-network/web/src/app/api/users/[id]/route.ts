import { z } from "zod";
import { audit, get, run } from "@/lib/db";
import { authed, json, readBody } from "@/lib/http";
import { ApiError } from "@/lib/errors";
import { revokeUserGatewayKey } from "@/lib/gateway-credentials";
import { adminResetMfa } from "@/lib/mfa";

// null = use the admin default; a number overrides it for this user.
const cap = z.number().int().min(0).max(1e12).nullable().optional();
const schema = z.object({ role: z.enum(["admin", "user"]).optional(), disabled: z.boolean().optional(), monthlyTokenCap: cap, dailyRequestCap: cap, maxConcurrent: cap, resetMfa: z.literal(true).optional() });

export const PATCH = authed<{ id: string }>(async (req, ctx, { id }) => {
  const b = await readBody(req, schema);
  if (!get("SELECT 1 FROM users WHERE id=?", id)) throw new ApiError(404, "User not found", "not_found");
  // Guard against an admin locking themselves out.
  if (id === ctx.id && (b.role === "user" || b.disabled)) throw new ApiError(400, "You cannot demote or disable yourself", "self_lockout");
  if (b.role) run("UPDATE users SET role=? WHERE id=?", b.role, id);
  if (b.disabled !== undefined) {
    run("UPDATE users SET disabled=? WHERE id=?", b.disabled ? 1 : 0, id);
    if (b.disabled) {
      run("DELETE FROM sessions WHERE user_id=?", id);
      // SECURITY: a disabled user's gateway key stops working at once in the web app and is deleted on the
      // gateway (retried until it succeeds), so it cannot be used directly either (NIST AC-2(3), CWE-613).
      await revokeUserGatewayKey(id, ctx.id);
    }
  }
  // Locked-out user (lost authenticator and recovery codes): an admin removes their MFA; they are signed out
  // everywhere and must enroll again. SECURITY: admin-only, audited (NIST AC-2, AU-2). Not for one's own account,
  // so a stolen admin session cannot strip the admin's own second factor this way.
  if (b.resetMfa) {
    if (id === ctx.id) throw new ApiError(400, "Turn off your own MFA from your security page", "self_mfa_reset");
    adminResetMfa(id, ctx.id);
  }
  if (b.monthlyTokenCap !== undefined) run("UPDATE users SET monthly_token_cap=? WHERE id=?", b.monthlyTokenCap, id);
  if (b.dailyRequestCap !== undefined) run("UPDATE users SET daily_request_cap=? WHERE id=?", b.dailyRequestCap, id);
  if (b.maxConcurrent !== undefined) run("UPDATE users SET max_concurrent=? WHERE id=?", b.maxConcurrent, id);
  audit(ctx.id, "user_update", `${id} ${JSON.stringify(b)}`);
  return json({ ok: true });
}, { role: "admin" });
