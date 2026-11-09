// GET /api/auth/me - the signed-in user, CSRF token, limits and MFA state (for the app shell).
import { authed, json } from "@/lib/http";
import { getLimits } from "@/lib/usage";
import { mfaEnabled } from "@/lib/mfa";
import { config } from "@/lib/config";

export const GET = authed(async (_req, ctx) =>
  json({
    user: { id: ctx.id, email: ctx.email, name: ctx.name, role: ctx.role }, csrf: ctx.csrf, limits: getLimits(ctx.id),
    // mfaRequired: this admin must turn MFA on before admin pages work (MFA_REQUIRE_ADMIN).
    mfa: { enabled: mfaEnabled(ctx.id), required: ctx.role === "admin" && config.mfaRequireAdmin },
  }),
);
