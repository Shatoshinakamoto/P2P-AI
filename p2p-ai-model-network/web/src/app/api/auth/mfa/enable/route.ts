// POST /api/auth/mfa/enable {code} - confirms the authenticator, turns MFA on, returns 10 recovery codes once,
// and signs out the user's other sessions.
// SECURITY: session only; code is one-time and rate-limited (src/lib/mfa.ts).
import { z } from "zod";
import { authed, json, readBody } from "@/lib/http";
import { enableMfa } from "@/lib/mfa";
import { sessionHash } from "../session";

const schema = z.object({ code: z.string().trim().regex(/^\d{6}$/) });

export const POST = authed(async (req, ctx) => {
  const keep = sessionHash(req, ctx);
  const b = await readBody(req, schema);
  return json({ enabled: true, recoveryCodes: enableMfa(ctx.id, b.code, keep) });
}, { limit: { perMin: 10 } });
