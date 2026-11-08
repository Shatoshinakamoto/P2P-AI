// POST /api/auth/mfa/recovery-codes {password, code} - replaces the recovery codes (old ones stop working).
// SECURITY: session only, password + current authenticator code (src/lib/mfa.ts).
import { z } from "zod";
import { authed, json, readBody } from "@/lib/http";
import { regenerateRecoveryCodes } from "@/lib/mfa";
import { sessionHash } from "../session";

const schema = z.object({ password: z.string().min(1).max(256), code: z.string().trim().regex(/^\d{6}$/) });

export const POST = authed(async (req, ctx) => {
  sessionHash(req, ctx);
  const b = await readBody(req, schema);
  return json({ recoveryCodes: regenerateRecoveryCodes(ctx.id, b.password, b.code) });
}, { limit: { perMin: 10 } });
