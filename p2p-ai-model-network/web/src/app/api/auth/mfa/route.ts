// GET /api/auth/mfa - the signed-in user's MFA status (on, pending setup, recovery codes left, available).
// SECURITY: own account only (ctx.id); no secrets in the response (ASVS V2.8, CWE-200).
import { authed, json } from "@/lib/http";
import { mfaStatus } from "@/lib/mfa";

export const GET = authed(async (_req, ctx) => json(mfaStatus(ctx.id)));
